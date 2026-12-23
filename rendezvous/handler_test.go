package rendezvous

import (
	"go-rustdesk-server/protocol"
	"testing"
)

func TestPunchHoleSentRejectedOnUDP(t *testing.T) {
	if !rejectedOnUDP(protocol.TypeRendezvousMessagePunchHoleSent) {
		t.Fatal("UDP PunchHoleSent was accepted")
	}
}
