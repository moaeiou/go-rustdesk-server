package transport

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"go-rustdesk-server/protocol"
	"golang.org/x/crypto/nacl/box"
	"golang.org/x/crypto/nacl/secretbox"
	"google.golang.org/protobuf/proto"
	"io"
	"net"
	"testing"
)

func readRendezvousMessage(reader *bufio.Reader) (*protocol.RendezvousMessage, []byte, []byte, error) {
	first, err := reader.ReadByte()
	if err != nil {
		return nil, nil, nil, err
	}
	headerLength := int(first&3) + 1
	header := make([]byte, headerLength)
	header[0] = first
	if _, err := io.ReadFull(reader, header[1:]); err != nil {
		return nil, nil, nil, err
	}
	_, frameLength, err := protocol.DecodeHead(header)
	if err != nil {
		return nil, nil, nil, err
	}
	frame := make([]byte, frameLength)
	copy(frame, header)
	if _, err := io.ReadFull(reader, frame[headerLength:]); err != nil {
		return nil, nil, nil, err
	}
	payload, err := protocol.Decode(frame)
	if err != nil {
		return nil, nil, nil, err
	}
	message := &protocol.RendezvousMessage{}
	err = proto.Unmarshal(payload, message)
	return message, frame, payload, err
}

func TestStartKeyExchangeFrame(t *testing.T) {
	oldSK := sk
	defer func() { sk = oldSK }()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sk = private

	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	writer := &Writer{_type: tcp, tConn: serverConn}
	done := make(chan error, 1)
	go func() { done <- writer.StartKeyExchange() }()

	message, frame, payload, err := readRendezvousMessage(bufio.NewReader(clientConn))
	if err != nil {
		t.Fatalf("%v frame_len=%d payload_len=%d frame=%x payload=%x", err, len(frame), len(payload), frame, payload)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	exchange := message.GetKeyExchange()
	if exchange == nil || len(exchange.GetKeys()) != 1 || exchange.GetVersion() != keyExchangeVersionLatest {
		t.Fatalf("unexpected key exchange frame: %+v", exchange)
	}
	if !ed25519.Verify(public, exchange.GetKeys()[0][64:], exchange.GetKeys()[0][:64]) {
		t.Fatal("key exchange public key signature did not verify")
	}
}

func TestDeriveSubkeyWireVector(t *testing.T) {
	key := [32]byte{0x11}
	for i := range key {
		key[i] = 0x11
	}
	initiator := bytes.Repeat([]byte{0x22}, 32)
	responder := bytes.Repeat([]byte{0x33}, 32)
	got, err := deriveSubkey(key, keyExchangeSplitInitiator, 1, 1, initiator, responder)
	if err != nil {
		t.Fatal(err)
	}
	want := [32]byte{
		0xc1, 0x89, 0xec, 0x6e, 0x19, 0x35, 0xc0, 0x75,
		0x1c, 0xfc, 0x85, 0xa0, 0xf0, 0x75, 0x40, 0x5c,
		0xae, 0x50, 0x7d, 0x79, 0x25, 0xbb, 0x19, 0x68,
		0x7c, 0xaf, 0x56, 0xcb, 0xb5, 0x4e, 0x0e, 0xcf,
	}
	if got != want {
		t.Fatalf("subkey mismatch: got %x, want %x", got, want)
	}
}

func TestSecretboxWireVector(t *testing.T) {
	key := [32]byte{0x11}
	for i := range key {
		key[i] = 0x11
	}
	var nonce [24]byte
	binary.LittleEndian.PutUint64(nonce[:8], 1)
	got := secretbox.Seal(nil, []byte("hello"), &nonce, &key)
	want, err := hex.DecodeString("3b768f827fdcc4af555b9e42533be6611e2c333481")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("ciphertext mismatch: got %x, want %x", got, want)
	}
}

func TestKeyExchangeRoundTrip(t *testing.T) {
	state, err := newKeyExchangeState()
	if err != nil {
		t.Fatal(err)
	}

	clientPublic, clientPrivate, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var symmetricKey [32]byte
	copy(symmetricKey[:], bytes.Repeat([]byte{0x44}, 32))
	var nonce [24]byte
	sealed := box.Seal(nil, symmetricKey[:], &nonce, &state.public, clientPrivate)
	writer := &Writer{keyExchange: state}
	if err := writer.CompleteKeyExchange(&protocol.KeyExchange{
		Keys: [][]byte{clientPublic[:], sealed}, Version: keyExchangeVersionLatest,
	}); err != nil {
		t.Fatal(err)
	}
	clientSend, err := deriveSubkey(symmetricKey, keyExchangeSplitInitiator, 1, 1, clientPublic[:], state.public[:])
	if err != nil {
		t.Fatal(err)
	}
	clientReceive, err := deriveSubkey(symmetricKey, keyExchangeSplitResponder, 1, 1, clientPublic[:], state.public[:])
	if err != nil {
		t.Fatal(err)
	}

	serverToClient, err := writer.encryptPayload([]byte("server"))
	if err != nil {
		t.Fatal(err)
	}
	var clientNonce [24]byte
	binary.LittleEndian.PutUint64(clientNonce[:8], 1)
	plaintext, ok := secretbox.Open(nil, serverToClient, &clientNonce, &clientReceive)
	if !ok || string(plaintext) != "server" {
		t.Fatalf("client decryption failed: %q", plaintext)
	}

	var serverNonce [24]byte
	binary.LittleEndian.PutUint64(serverNonce[:8], 1)
	clientToServer := secretbox.Seal(nil, []byte("client"), &serverNonce, &clientSend)
	plaintext, err = writer.decryptPayload(clientToServer)
	if err != nil || string(plaintext) != "client" {
		t.Fatalf("server decryption failed: %q, %v", plaintext, err)
	}
}

func TestKeyExchangeOriginalVersion(t *testing.T) {
	state, err := newKeyExchangeState()
	if err != nil {
		t.Fatal(err)
	}
	clientPublic, clientPrivate, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	copy(key[:], bytes.Repeat([]byte{0x55}, 32))
	var nonce [24]byte
	sealed := box.Seal(nil, key[:], &nonce, &state.public, clientPrivate)
	writer := &Writer{keyExchange: state}
	if err := writer.CompleteKeyExchange(&protocol.KeyExchange{
		Keys: [][]byte{clientPublic[:], sealed}, Version: keyExchangeVersionOriginal,
	}); err != nil {
		t.Fatal(err)
	}
	ciphertext, err := writer.encryptPayload([]byte("shared"))
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := writer.decryptPayload(ciphertext)
	if err != nil || string(plaintext) != "shared" {
		t.Fatalf("original-version round trip failed: %q, %v", plaintext, err)
	}
}

func TestKeyExchangeSignatureAndParams(t *testing.T) {
	oldSK := sk
	defer func() { sk = oldSK }()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sk = private

	state, err := newKeyExchangeState()
	if err != nil {
		t.Fatal(err)
	}
	message, err := keyExchangeMessage(state)
	if err != nil {
		t.Fatal(err)
	}
	envelope := protocol.NewRendezvousMessage(message)
	data, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	var decoded protocol.RendezvousMessage
	if err := proto.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.GetKeyExchange() == nil {
		t.Fatal("key exchange envelope did not round trip")
	}
	signedPublic := message.GetKeys()[0]
	if !ed25519.Verify(public, signedPublic[64:], signedPublic[:64]) {
		t.Fatal("ephemeral public key signature did not verify")
	}
	signedParams := message.GetSignedParams()
	if !ed25519.Verify(public, signedParams[64:], signedParams[:64]) {
		t.Fatal("key exchange params signature did not verify")
	}
	if !bytes.HasPrefix(signedParams[64:], keyExchangeParamsDomain) {
		t.Fatal("key exchange params domain missing")
	}
	var params protocol.KxParams
	if err := proto.Unmarshal(signedParams[64+len(keyExchangeParamsDomain):], &params); err != nil {
		t.Fatal(err)
	}
	if params.GetVersion() != keyExchangeVersionLatest || !bytes.Equal(params.GetPk(), state.public[:]) {
		t.Fatal("key exchange params mismatch")
	}
}
