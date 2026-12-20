package transport

import (
	"errors"
	"github.com/gorilla/websocket"
	"io"
	"net"
	"time"
)

func normalStreamClose(err error) bool {
	return err == nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway)
}

type copyResult struct {
	bytes int64
	err   error
}

func (w *Writer) Copy(destination *Writer) {
	if w._type != tcp || w.tConn == nil || destination == nil || destination._type != tcp || destination.tConn == nil {
		return
	}
	if w.IsWebSocket() || destination.IsWebSocket() {
		w.copyMessages(destination)
		return
	}
	started := time.Now()
	budget := newRelayBudget(w, destination)
	done := make(chan copyResult, 2)
	copyStream := func(dst, src io.ReadWriteCloser, pending []byte) {
		var total int64
		var output io.Writer = dst
		if Config.SingleBandwidth > 0 || Config.TotalBandwidth > 0 || budget.blacklisted {
			output = pacedWriter{dst: dst, budget: budget}
		}
		if len(pending) > 0 {
			n, err := writeAll(output, pending)
			total += int64(n)
			if err != nil {
				done <- copyResult{bytes: total, err: err}
				return
			}
		}
		n, err := io.Copy(output, src)
		done <- copyResult{bytes: total + n, err: err}
	}
	go copyStream(destination.tConn, w.tConn, w.takePending())
	go copyStream(w.tConn, destination.tConn, destination.takePending())
	first := <-done
	close(budget.stop)
	// Closing both sides unblocks the other copy immediately and prevents a
	// half-closed client from retaining a relay goroutine indefinitely.
	w.Close()
	destination.Close()
	second := <-done
	if !normalStreamClose(first.err) {
		Error("Relay stream failed after %s bytes=%d/%d: %v", time.Since(started).Round(time.Millisecond), first.bytes, second.bytes, first.err)
		return
	}
	Info("Relay stream closed duration=%s bytes=%d/%d", time.Since(started).Round(time.Millisecond), first.bytes, second.bytes)
}

func writeAll(writer io.Writer, data []byte) (int, error) {
	written := 0
	for written < len(data) {
		n, err := writer.Write(data[written:])
		written += n
		if err != nil {
			return written, err
		}
		if n == 0 {
			return written, io.ErrShortWrite
		}
	}
	return written, nil
}
