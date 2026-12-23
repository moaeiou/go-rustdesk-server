package transport

import (
	"bufio"
	"bytes"
	"go-rustdesk-server/protocol"
	"io"
	"net"
	"testing"
	"time"
)

func TestRelayReadRawTCP(t *testing.T) {
	const payload = "raw relay session"
	reader := bufio.NewReader(bytes.NewBufferString(payload))
	got, err := relayRead(&Writer{}, reader, true)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload {
		t.Fatalf("got %q, want %q", got, payload)
	}
}

func TestRelayReadFramedTCP(t *testing.T) {
	const payload = "framed relay session"
	frame, err := protocol.Encoder([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(bytes.NewReader(frame))
	got, err := relayRead(&Writer{}, reader, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload {
		t.Fatalf("got %q, want %q", got, payload)
	}
}

func TestRelaySessionFrameIsNotBoundByHandshakeLimit(t *testing.T) {
	oldLimit := Config.MaxFrameSize
	Config.MaxFrameSize = 1
	defer func() { Config.MaxFrameSize = oldLimit }()

	payload := bytes.Repeat([]byte{'x'}, 4096)
	frame, err := protocol.Encoder(payload)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readSessionFrame(bufio.NewReader(bytes.NewReader(frame)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("relay session frame was unexpectedly bounded")
	}
}

func TestTCPRelayPreservesHandshake(t *testing.T) {
	a, left := net.Pipe()
	b, right := net.Pipe()
	deadline := time.Now().Add(3 * time.Second)
	left.SetDeadline(deadline)
	right.SetDeadline(deadline)
	src := &Writer{_type: tcp, tConn: a}
	dst := &Writer{_type: tcp, tConn: b}
	frame, err := protocol.Encoder(bytes.Repeat([]byte{42}, 116))
	if err != nil {
		t.Fatal(err)
	}
	// The relay request and first session frame may arrive in one read.
	src.setPending(frame)
	done := make(chan struct{})
	go func() { defer close(done); src.Copy(dst) }()
	defer func() { left.Close(); right.Close(); <-done }()
	check := func(c net.Conn, want []byte) {
		t.Helper()
		got := make([]byte, len(want))
		if _, err := io.ReadFull(c, got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("relay changed stream prefix: got %x want %x", got[:min(4, len(got))], want[:min(4, len(want))])
		}
	}
	check(right, frame)
	for _, part := range [][]byte{frame[:1], frame[1:]} {
		if _, err := right.Write(part); err != nil {
			t.Fatal(err)
		}
		check(left, part)
	}
}
