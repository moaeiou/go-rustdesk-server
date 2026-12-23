package transport

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go-rustdesk-server/protocol"
)

const relayHandshakeMaxFrameSize = 128 << 10

// WebSocket messages contain protobuf/session payloads without the TCP length
// header. Never stream arbitrary TCP chunks into WebSocket messages.
func (m *monitor) startWebSocket(ctx context.Context) error {
	upgrader := websocket.Upgrader{
		HandshakeTimeout: frameReadTimeout,
		// Browser clients may be hosted on a different origin. Authorization is
		// performed by the same licence-key checks as the TCP protocol.
		CheckOrigin: func(*http.Request) bool { return true },
	}
	server := &http.Server{Addr: m.addr, ReadHeaderTimeout: frameReadTimeout}
	server.Handler = http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if !websocket.IsWebSocketUpgrade(req) {
			if m.relay {
				rw.WriteHeader(http.StatusOK)
			} else {
				http.Error(rw, "WebSocket upgrade required", http.StatusUpgradeRequired)
			}
			return
		}
		if activeTCPConnections.Add(1) > Config.MaxConnections {
			activeTCPConnections.Add(-1)
			Error("WebSocket connection limit reached for %s", req.RemoteAddr)
			http.Error(rw, "connection limit", http.StatusServiceUnavailable)
			return
		}
		ws, err := upgrader.Upgrade(rw, req, nil)
		if err != nil {
			Error("WebSocket upgrade failed for %s: %v", req.RemoteAddr, err)
			activeTCPConnections.Add(-1)
			return
		}
		conn := ws.UnderlyingConn()
		m.connections.Store(conn, struct{}{})
		reportedAddr := req.RemoteAddr
		value := req.Header.Get("X-Real-IP")
		if value == "" {
			value = req.Header.Get("X-Forwarded-For")
		}
		if ip := net.ParseIP(value); ip != nil {
			if _, port, err := net.SplitHostPort(req.RemoteAddr); err == nil {
				reportedAddr = net.JoinHostPort(ip.String(), port)
			}
		}
		writer := &Writer{_type: tcp, tConn: conn, wsConn: ws, listenPort: m.listenPort, reportedAddr: reportedAddr, onClose: func() {
			activeTCPConnections.Add(-1)
			m.connections.Delete(conn)
		}}
		addWriter(conn.RemoteAddr().String(), tcp, writer)
		defer func() {
			if !writer.Detached() {
				writer.Close()
			}
		}()
		if ctx.Err() != nil {
			writer.Close()
			return
		}
		maxFrameSize := Config.MaxFrameSize
		if m.relay {
			maxFrameSize = relayHandshakeMaxFrameSize
		}
		ws.SetReadLimit(int64(maxFrameSize))
		if m.relay {
			_ = ws.SetReadDeadline(time.Now().Add(frameReadTimeout))
		}
		for {
			kind, payload, err := ws.ReadMessage()
			if err != nil {
				if ctx.Err() == nil && !normalStreamClose(err) {
					Error("WebSocket read %s: %v", req.RemoteAddr, err)
				}
				return
			}
			if kind != websocket.BinaryMessage {
				continue
			}
			if m.relay {
				_ = ws.SetReadDeadline(time.Time{})
			}
			m.call(payload, writer)
			if m.relay {
				return
			}
		}
	})
	listener, err := net.Listen("tcp", m.addr)
	if err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
		case <-done:
		}
		_ = server.Close()
		// net/http does not close hijacked WebSocket connections.
		m.connections.Range(func(key, _ any) bool { _ = key.(net.Conn).Close(); return true })
	}()
	Info("WebSocket listening %s", listener.Addr())
	err = server.Serve(listener)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func readSessionFrame(reader *bufio.Reader) ([]byte, error) {
	first, err := reader.ReadByte()
	if err != nil {
		return nil, err
	}
	header := make([]byte, int(first&3)+1)
	header[0] = first
	if _, err = io.ReadFull(reader, header[1:]); err != nil {
		return nil, err
	}
	size, _, err := protocol.DecodeHead(header)
	if err != nil {
		return nil, err
	}
	payload := make([]byte, size)
	_, err = io.ReadFull(reader, payload)
	return payload, err
}

func (w *Writer) copyMessages(peer *Writer) {
	started := time.Now()
	budget := newRelayBudget(w, peer)
	done := make(chan copyResult, 2)
	raw := !w.IsWebSocket() && !peer.IsWebSocket()
	activity := &relayActivity{last: time.Now()}
	copyDirection := func(dst, src *Writer) {
		reader := bufio.NewReader(io.MultiReader(bytes.NewReader(src.takePending()), src.tConn))
		var total int64
		lastBlocklistCheck := time.Now()
		for {
			var data []byte
			var err error
			setRelayReadDeadline(src, time.Now().Add(time.Second))
			data, err = relayRead(src, reader, raw)
			if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				if BlockedRelayAddress(src.GetAddrStr()) || BlockedRelayAddress(dst.GetAddrStr()) {
					done <- copyResult{bytes: total, err: errors.New("relay address blocked")}
					return
				}
				if activity.stale(30 * time.Second) {
					done <- copyResult{bytes: total, err: errors.New("relay idle timeout")}
					return
				}
				continue
			}
			if time.Since(lastBlocklistCheck) >= time.Second {
				if BlockedRelayAddress(src.GetAddrStr()) || BlockedRelayAddress(dst.GetAddrStr()) {
					done <- copyResult{bytes: total, err: errors.New("relay address blocked")}
					return
				}
				lastBlocklistCheck = time.Now()
			}
			// Like hbbr, consume empty framed keepalives locally.
			if err == nil && len(data) == 0 {
				continue
			}
			if err == nil {
				activity.touch()
				err = budget.wait(len(data))
				if err == nil && raw {
					// TCP peers already supply their own session framing.
					_, err = writeAll(dst.tConn, data)
				} else if err == nil {
					_, err = dst.Write(data)
				}
				total += int64(len(data))
			}
			if err != nil {
				done <- copyResult{bytes: total, err: err}
				return
			}
		}
	}
	go copyDirection(peer, w)
	go copyDirection(w, peer)
	first := <-done
	close(budget.stop)
	w.Close()
	peer.Close()
	second := <-done
	if !normalStreamClose(first.err) {
		Error("Relay stream failed after %s bytes=%d/%d: %v", time.Since(started).Round(time.Millisecond), first.bytes, second.bytes, first.err)
		return
	}
	Info("Relay stream closed raw_tcp=%t duration=%s bytes=%d/%d", raw, time.Since(started).Round(time.Millisecond), first.bytes, second.bytes)
}

type relayActivity struct {
	mu   sync.Mutex
	last time.Time
}

func (a *relayActivity) touch() {
	a.mu.Lock()
	a.last = time.Now()
	a.mu.Unlock()
}

func (a *relayActivity) stale(timeout time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Since(a.last) > timeout
}

func setRelayReadDeadline(writer *Writer, deadline time.Time) {
	if writer.IsWebSocket() {
		_ = writer.wsConn.SetReadDeadline(deadline)
	} else if writer.tConn != nil {
		_ = writer.tConn.SetReadDeadline(deadline)
	}
}

func relayRead(src *Writer, reader *bufio.Reader, raw bool) ([]byte, error) {
	if src.IsWebSocket() {
		kind, data, err := src.wsConn.ReadMessage()
		if err == nil && kind != websocket.BinaryMessage {
			return nil, nil
		}
		return data, err
	}
	if raw {
		buffer := make([]byte, 32*1024)
		n, err := reader.Read(buffer)
		if n > 0 {
			return buffer[:n], nil
		}
		return nil, err
	}
	return readSessionFrame(reader)
}
