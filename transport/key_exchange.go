package transport

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"go-rustdesk-server/protocol"
	"golang.org/x/crypto/blake2b"
	"golang.org/x/crypto/nacl/box"
	"golang.org/x/crypto/nacl/secretbox"
	"google.golang.org/protobuf/proto"
)

const (
	keyExchangeVersionLatest   uint32 = 1
	keyExchangeVersionOriginal uint32 = 0
	keyExchangeSplitContext           = "rdkx-spl"
	keyExchangeSplitInitiator         = 1
	keyExchangeSplitResponder         = 2
)

var keyExchangeParamsDomain = []byte("rdkx-params")

type keyExchangeState struct {
	public  [32]byte
	private [32]byte
}

type negotiatedCipher struct {
	sendKey     [32]byte
	receiveKey  [32]byte
	sendCounter uint64
	recvCounter uint64
}

func newKeyExchangeState() (*keyExchangeState, error) {
	public, private, err := box.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	public[31] |= 0x80
	state := &keyExchangeState{}
	copy(state.public[:], public[:])
	copy(state.private[:], private[:])
	return state, nil
}

func (w *Writer) StartKeyExchange() error {
	state, err := newKeyExchangeState()
	if err != nil {
		return err
	}
	message, err := keyExchangeMessage(state)
	if err != nil {
		return err
	}
	w.mu.Lock()
	w.keyExchange = state
	w.mu.Unlock()
	return w.SendMsg(protocol.NewRendezvousMessage(message))
}

func keyExchangeMessage(state *keyExchangeState) (*protocol.KeyExchange, error) {
	params, err := proto.Marshal(&protocol.KxParams{
		Pk: state.public[:], Version: keyExchangeVersionLatest,
	})
	if err != nil {
		return nil, err
	}
	signedParams := append(append([]byte(nil), keyExchangeParamsDomain...), params...)
	return &protocol.KeyExchange{
		Keys:         [][]byte{Sign(state.public[:])},
		Version:      keyExchangeVersionLatest,
		SignedParams: Sign(signedParams),
	}, nil
}

func (w *Writer) CompleteKeyExchange(exchange *protocol.KeyExchange) error {
	if exchange == nil || exchange.GetVersion() > keyExchangeVersionLatest ||
		len(exchange.GetKeys()) != 2 {
		return errors.New("unsupported key exchange")
	}
	clientPublic := exchange.GetKeys()[0]
	sealedKey := exchange.GetKeys()[1]
	if len(clientPublic) != 32 {
		return errors.New("invalid key exchange client public key")
	}

	w.mu.Lock()
	state := w.keyExchange
	w.mu.Unlock()
	if state == nil {
		return errors.New("key exchange not started")
	}
	var client [32]byte
	copy(client[:], clientPublic)
	var nonce [24]byte
	keyData, ok := box.Open(nil, sealedKey, &nonce, &client, &state.private)
	if !ok || len(keyData) != 32 {
		return errors.New("key exchange decryption failed")
	}
	var key [32]byte
	copy(key[:], keyData)
	if exchange.GetVersion() == keyExchangeVersionOriginal {
		w.mu.Lock()
		w.keyExchange = nil
		w.negotiatedCipher = &negotiatedCipher{
			sendKey: key, receiveKey: key,
		}
		w.mu.Unlock()
		return nil
	}
	receiveKey, err := deriveSubkey(key, keyExchangeSplitInitiator, 1, 1, clientPublic, state.public[:])
	if err != nil {
		return err
	}
	sendKey, err := deriveSubkey(key, keyExchangeSplitResponder, 1, 1, clientPublic, state.public[:])
	if err != nil {
		return err
	}

	w.mu.Lock()
	w.keyExchange = nil
	w.negotiatedCipher = &negotiatedCipher{
		sendKey: sendKey, receiveKey: receiveKey,
	}
	w.mu.Unlock()
	return nil
}

func deriveSubkey(key [32]byte, direction byte, advertised, picked uint32, initiator, responder []byte) ([32]byte, error) {
	if len(initiator) != 32 || len(responder) != 32 {
		return [32]byte{}, errors.New("invalid key exchange transcript")
	}
	hash, err := blake2b.New256(key[:])
	if err != nil {
		return [32]byte{}, err
	}
	var advertisedBytes, pickedBytes [4]byte
	binary.LittleEndian.PutUint32(advertisedBytes[:], advertised)
	binary.LittleEndian.PutUint32(pickedBytes[:], picked)
	for _, part := range [][]byte{
		[]byte(keyExchangeSplitContext), []byte{direction},
		advertisedBytes[:], pickedBytes[:], initiator, responder,
	} {
		_, _ = hash.Write(part)
	}
	var subkey [32]byte
	copy(subkey[:], hash.Sum(nil))
	return subkey, nil
}

func (w *Writer) encryptPayload(payload []byte) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.encryptPayloadLocked(payload)
}

func (w *Writer) encryptPayloadLocked(payload []byte) ([]byte, error) {
	if w.negotiatedCipher == nil {
		return payload, nil
	}
	w.negotiatedCipher.sendCounter++
	var nonce [24]byte
	binary.LittleEndian.PutUint64(nonce[:8], w.negotiatedCipher.sendCounter)
	return secretbox.Seal(nil, payload, &nonce, &w.negotiatedCipher.sendKey), nil
}

func (w *Writer) decryptPayload(payload []byte) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.negotiatedCipher == nil {
		return payload, nil
	}
	w.negotiatedCipher.recvCounter++
	var nonce [24]byte
	binary.LittleEndian.PutUint64(nonce[:8], w.negotiatedCipher.recvCounter)
	plaintext, ok := secretbox.Open(nil, payload, &nonce, &w.negotiatedCipher.receiveKey)
	if !ok {
		return nil, errors.New("decryption failed")
	}
	return plaintext, nil
}
