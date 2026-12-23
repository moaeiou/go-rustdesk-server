package transport

import (
	"context"
	"errors"
	"go-rustdesk-server/protocol"
	"go.uber.org/zap/buffer"
	"io"
	"net"
	"sync/atomic"
	"time"
)

const (
	frameReadTimeout = 30 * time.Second
)

var activeTCPConnections atomic.Int64

func (m *monitor) startTCP(ctx context.Context) error {
	listener, err := net.Listen(tcp, m.addr)
	if err != nil {
		return err
	}
	m.listen = listener
	defer listener.Close()
	go func() {
		<-ctx.Done()
		_ = listener.Close()
		m.connections.Range(func(key, _ any) bool { _ = key.(net.Conn).Close(); return true })
	}()
	Info("TCP listening %s", m.addr)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				Warn("TCP accept %s: %v", m.addr, err)
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if activeTCPConnections.Add(1) > Config.MaxConnections {
			Error("TCP connection limit reached for %s", conn.RemoteAddr())
			activeTCPConnections.Add(-1)
			_ = conn.Close()
			continue
		}
		m.connections.Store(conn, struct{}{})
		go m.acceptTCP(conn)
	}
}

func (m *monitor) acceptTCP(conn net.Conn) {
	writer := &Writer{_type: tcp, tConn: conn, listenPort: m.listenPort, loop: true, onClose: func() {
		activeTCPConnections.Add(-1)
		m.connections.Delete(conn)
	}}
	addWriter(conn.RemoteAddr().String(), tcp, writer)
	defer func() {
		if !writer.Detached() {
			writer.Close()
		}
	}()
	if m.listenPort == PortSignal && !m.relay {
		if err := writer.StartKeyExchange(); err != nil {
			Error("key exchange start failed for %s: %v", conn.RemoteAddr(), err)
			return
		}
	}
	buf := buffer.NewPool().Get()
	defer buf.Free()
	var frameLength uint
	temp := make([]byte, 4096)
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
	}
	_ = conn.SetReadDeadline(time.Now().Add(frameReadTimeout))
	for writer.loop {
		n, err := conn.Read(temp)
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				Error("TCP read %s: %v", conn.RemoteAddr(), err)
			}
			return
		}
		if n == 0 {
			continue
		}
		_, _ = buf.Write(temp[:n])
		_ = conn.SetReadDeadline(time.Now().Add(frameReadTimeout))
		for buf.Len() > 0 {
			maxFrameSize := Config.MaxFrameSize
			if m.relay {
				maxFrameSize = relayHandshakeMaxFrameSize
			}
			if frameLength == 0 {
				headerLength := int((buf.Bytes()[0] & 3) + 1)
				if buf.Len() < headerLength {
					break
				}
				_, frameLength, err = protocol.DecodeHead(buf.Bytes())
				if err != nil || frameLength < uint(headerLength) || frameLength > maxFrameSize {
					Error("Invalid TCP frame from %s length=%d limit=%d", conn.RemoteAddr(), frameLength, maxFrameSize)
					return
				}
			}
			if buf.Len() < int(frameLength) {
				break
			}
			frame := append([]byte(nil), buf.Bytes()[:frameLength]...)
			remaining := append([]byte(nil), buf.Bytes()[frameLength:]...)
			buf.Reset()
			_, _ = buf.Write(remaining)
			frameLength = 0
			if m.relay {
				prepareRelayStream(conn, writer, remaining)
				m.processTCPFrame(frame, writer)
				return
			}
			m.processTCPFrame(frame, writer)
		}
		if frameLength == 0 && buf.Len() == 0 {
			_ = conn.SetReadDeadline(time.Time{})
		}
	}
}

func prepareRelayStream(conn net.Conn, writer *Writer, pending []byte) {
	// The deadline in acceptTCP only protects the framed relay handshake. Once
	// handed to the raw relay copier, an idle session must not inherit it.
	_ = conn.SetReadDeadline(time.Time{})
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		// Keep small control/video packets moving promptly and give short bursts
		// room without imposing an application-level queue on the relay path.
		_ = tcpConn.SetNoDelay(true)
		_ = tcpConn.SetKeepAliveConfig(net.KeepAliveConfig{
			Enable: true, Idle: 30 * time.Second, Interval: 10 * time.Second, Count: 3,
		})
		if size := Config.RelayBufferSize; size > 0 {
			_ = tcpConn.SetReadBuffer(size)
			_ = tcpConn.SetWriteBuffer(size)
		}
	}
	// A TCP read can contain both the framed RequestRelay and the beginning of
	// the raw encrypted session. Preserve those coalesced bytes for Copy;
	// dropping them makes both peers pair successfully but their handshake time
	// out because its first packet is missing.
	writer.setPending(pending)
	writer.loop = false
}

func (m *monitor) processTCPFrame(frame []byte, writer *Writer) {
	conn := writer.tConn
	defer func() {
		if value := recover(); value != nil {
			Error("message from %s panicked: %v", conn.RemoteAddr(), value)
		}
	}()
	payload, err := protocol.Decode(frame)
	if err != nil {
		Error("Decode %s: %v", conn.RemoteAddr(), err)
		return
	}
	payload, err = writer.decryptPayload(payload)
	if err != nil {
		Error("Decrypt %s: %v", conn.RemoteAddr(), err)
		return
	}
	m.call(payload, writer)
}
