package protocol

import (
	"google.golang.org/protobuf/proto"
	"testing"
)

func BenchmarkEnvelope(b *testing.B) {
	msg := &RegisterPeerResponse{}
	b.ReportAllocs()
	for b.Loop() {
		NewRendezvousMessage(msg)
	}
}
func TestEnvelope(t *testing.T) {
	if m := (&RegisterPkResponse{}); NewRendezvousMessage(m).GetRegisterPkResponse() != m {
		t.Error("RegisterPkResponse")
	}
	if m := (&RegisterPeerResponse{}); NewRendezvousMessage(m).GetRegisterPeerResponse() != m {
		t.Error("RegisterPeerResponse")
	}
	if m := (&SoftwareUpdate{}); NewRendezvousMessage(m).GetSoftwareUpdate() != m {
		t.Error("SoftwareUpdate")
	}
	if m := (&FetchLocalAddr{}); NewRendezvousMessage(m).GetFetchLocalAddr() != m {
		t.Error("FetchLocalAddr")
	}
	if m := (&PunchHoleResponse{}); NewRendezvousMessage(m).GetPunchHoleResponse() != m {
		t.Error("PunchHoleResponse")
	}
	if m := (&TestNatResponse{}); NewRendezvousMessage(m).GetTestNatResponse() != m {
		t.Error("TestNatResponse")
	}
	if m := (&RequestRelay{}); NewRendezvousMessage(m).GetRequestRelay() != m {
		t.Error("RequestRelay")
	}
	if m := (&RelayResponse{}); NewRendezvousMessage(m).GetRelayResponse() != m {
		t.Error("RelayResponse")
	}
	if m := (&ConfigUpdate{}); NewRendezvousMessage(m).GetConfigureUpdate() != m {
		t.Error("ConfigUpdate")
	}
	if m := (&OnlineResponse{}); NewRendezvousMessage(m).GetOnlineResponse() != m {
		t.Error("OnlineResponse")
	}
	if m := (&PunchHoleSent{}); NewRendezvousMessage(m).GetPunchHoleSent() != m {
		t.Error("PunchHoleSent")
	}
	if m := (&PunchHole{}); NewRendezvousMessage(m).GetPunchHole() != m {
		t.Error("PunchHole")
	}
	if m := (&KeyExchange{Keys: [][]byte{{1, 2, 3}}, Version: 1}); NewRendezvousMessage(m).GetKeyExchange() != m {
		t.Error("KeyExchange")
	}
	if NewRendezvousMessage(nil) != nil {
		t.Error("nil message")
	}
}

func TestKeyExchangeEnvelopeWireRoundTrip(t *testing.T) {
	message := NewRendezvousMessage(&KeyExchange{
		Keys: [][]byte{{1, 2, 3}}, Version: 1,
	})
	data, err := proto.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	var decoded RendezvousMessage
	if err := proto.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.GetKeyExchange() == nil || decoded.GetKeyExchange().GetVersion() != 1 {
		t.Fatal("key exchange envelope did not round trip")
	}
}
