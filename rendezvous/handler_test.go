package rendezvous

import (
	"go-rustdesk-server/protocol"
	"testing"
)

func TestUDPPunchDispatch(t *testing.T) {
	if rejectedOnUDP(protocol.TypeRendezvousMessagePunchHoleSent) {
		t.Fatal("UDP punch replies must reach the pending request check")
	}
	if !rejectedOnUDP(protocol.TypeRendezvousMessagePunchHoleRequest) {
		t.Fatal("UDP must not initiate a punch")
	}
}
