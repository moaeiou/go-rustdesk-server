package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"testing"
	"time"
)

func TestPersistedPeerDoesNotWaitForRestartRegistration(t *testing.T) {
	const id = "123456"
	now := time.Now()
	memoryPeerMap.Store(id, &Peer{
		ID: id, IP: "192.0.2.1", PK: []byte("key"), LastRegTime: &now,
	})
	defer memoryPeerMap.Delete(id)

	writer := &transport.Writer{}
	writer.SetReportedAddr("192.0.2.2:2345")
	start := time.Now()
	response := RendezvousMessagePunchHoleRequest(&protocol.PunchHoleRequest{Id: id}, writer)
	if time.Since(start) > time.Second {
		t.Fatal("persisted peer request waited for restart registration")
	}
	if response == nil {
		t.Fatal("expected an immediate offline response")
	}
	if got := response.(*protocol.PunchHoleResponse).GetFailure(); got != protocol.PunchHoleResponse_OFFLINE {
		t.Fatalf("got %v, want OFFLINE", got)
	}
}
