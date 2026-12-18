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
