package transport

import (
	"bufio"
	"bytes"
	"go-rustdesk-server/protocol"
	"testing"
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
