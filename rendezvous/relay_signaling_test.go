package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"google.golang.org/protobuf/proto"
	"testing"
)

func TestRelayFailureResponse(t *testing.T) {
	for _, tc := range []struct{ id, uuid, reason string }{
		{"123456789", "", "Invalid relay request"},
		{"123456789", "test-uuid", "ID does not exist"},
	} {
		resp := RendezvousMessageRequestRelay(&protocol.RequestRelay{Id: tc.id, Uuid: tc.uuid}, &transport.Writer{})
		data, err := proto.Marshal(protocol.NewRendezvousMessage(resp))
		if err != nil {
			t.Fatal(err)
		}
		var wire protocol.RendezvousMessage
		if err := proto.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		if got := wire.GetRelayResponse().GetRefuseReason(); got != tc.reason {
			t.Fatalf("got %q want %q", got, tc.reason)
		}
	}
}

func TestRelayAcknowledgement(t *testing.T) {
	reply := &protocol.RelayResponse{SocketAddr: protocol.EncodeAddr("192.0.2.1:1234"), Version: "1.4.6"}
	got := relayForRequester(reply, "relay.example:21117", &Peer{ID: "123456789"})
	if !proto.Equal(got, &protocol.RelayResponse{Version: reply.Version}) {
		t.Fatalf("unexpected acknowledgement: %v", got)
	}
	if len(reply.SocketAddr) == 0 {
		t.Fatal("original reply mutated")
	}
}

func TestDifferentRelayFamily(t *testing.T) {
	for target, want := range map[string]bool{"2001:db8::1": true, "[2001:db8::1]:21117": true, "[::ffff:192.0.2.1]:21117": false, "192.0.2.1": false, "relay.example:21117": false, "": false} {
		if differentRelayFamily("192.0.2.2:1234", target) != want {
			t.Errorf("unexpected result for %q", target)
		}
	}
	if !differentRelayFamily("[2001:db8::2]:1234", "192.0.2.1:21117") {
		t.Error("missed IPv6 requester")
	}
}

func TestRelayCandidateWithoutPlaintextSDP(t *testing.T) {
	v6 := protocol.EncodeAddr("[2001:db8::2]:54321")
	reply := &protocol.RelayResponse{SocketAddrV6: v6, WebrtcSdpAnswer: "private answer"}
	got := relayForRequester(reply, "", &Peer{})
	if !proto.Equal(got, &protocol.RelayResponse{SocketAddrV6: v6}) {
		t.Fatal("unexpected relay extensions")
	}
}
