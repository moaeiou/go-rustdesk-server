package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"testing"
)

func resetRegistrationLimits() {
	registrationMu.Lock()
	ipRegistrations = make(map[string]*ipRegistration)
	peerRegistrations = make(map[string]*peerRegistration)
	registrationMu.Unlock()
}

func TestRegisterPeerSameIPDifferentPortDoesNotRequestPK(t *testing.T) {
	const id = "123456"
	memoryPeerMap.Store(id, &Peer{ID: id, IP: "192.0.2.1", PK: []byte("key")})
	defer memoryPeerMap.Delete(id)

	writer := &transport.Writer{}
	writer.SetReportedAddr("192.0.2.1:2345")
	response := RendezvousMessageRegisterPeer(&protocol.RegisterPeer{Id: id}, writer)
	if response.GetRequestPk() {
		t.Fatal("same-IP registration requested a public key")
	}
}

func TestRegisterPkEmptyFieldsAreIgnored(t *testing.T) {
	writer := &transport.Writer{}
	writer.SetReportedAddr("192.0.2.1:2345")
	if got := RendezvousMessageRegisterPk(&protocol.RegisterPk{Id: "123456"}, writer); got != nil {
		t.Fatalf("empty UUID/PK returned response: %+v", got)
	}
}

func TestRegisterPkUUIDMismatch(t *testing.T) {
	const id = "123456"
	memoryPeerMap.Store(id, &Peer{ID: id, IP: "192.0.2.1", UUID: "old", PK: []byte("key")})
	defer memoryPeerMap.Delete(id)
	resetRegistrationLimits()

	writer := &transport.Writer{}
	writer.SetReportedAddr("192.0.2.1:2345")
	response := RendezvousMessageRegisterPk(&protocol.RegisterPk{
		Id: id, Uuid: []byte("new"), Pk: []byte("key"),
	}, writer)
	if response.GetResult() != protocol.RegisterPkResponse_UUID_MISMATCH {
		t.Fatalf("got %v, want UUID_MISMATCH", response.GetResult())
	}
}

func TestRegistrationLimits(t *testing.T) {
	resetRegistrationLimits()
	for i := 0; i < 31; i++ {
		if !registrationAllowed("192.0.2.1", "peer-"+string(rune(i))) {
			t.Fatalf("attempt %d was rejected", i+1)
		}
	}
	if registrationAllowed("192.0.2.1", "peer-31") {
		t.Fatal("IP attempt limit was not enforced")
	}

	resetRegistrationLimits()
	for i := 0; i < 3; i++ {
		if !registrationAllowed("192.0.2.2", "same-peer") {
			t.Fatalf("peer attempt %d was rejected", i+1)
		}
	}
	if registrationAllowed("192.0.2.2", "same-peer") {
		t.Fatal("peer attempt limit was not enforced")
	}
}
