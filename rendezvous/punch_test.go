package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"testing"
)

func TestPunchRoute(t *testing.T) {
	const v4, v6 = "192.0.2.1", "2001:db8::1"
	const direct, relay = protocol.NatType_ASYMMETRIC, protocol.NatType_SYMMETRIC
	for _, tc := range []struct {
		name, from, to                   string
		force, ws, peerLAN, requesterLAN bool
		input, want                      protocol.NatType
		local                            bool
	}{
		{"v4 to v6", v4, v6, false, false, false, false, direct, direct, false},
		{"v6 to v4", v6, v4, false, false, false, false, direct, direct, false},
		{"client symmetric", v4, v6, false, false, false, false, relay, relay, false},
		{"forced", v4, v6, true, false, false, false, direct, relay, false},
		{"LAN peer", v4, v6, false, false, true, false, direct, relay, false},
		{"LAN requester", v4, v6, false, false, false, true, direct, relay, false},
		{"both LAN", v4, v6, false, false, true, true, direct, direct, true},
		{"same address", v4, v4, true, false, false, false, direct, relay, true},
		{"websocket", v4, v4, false, true, false, false, direct, direct, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nat, local := punchRoute(tc.input, tc.force, tc.ws, tc.peerLAN, tc.requesterLAN, tc.from, tc.to)
			if nat != tc.want || local != tc.local {
				t.Fatalf("got NAT %v local %v, want %v %v", nat, local, tc.want, tc.local)
			}
		})
	}
}

func TestRelayReplyAddress(t *testing.T) {
	old := transport.Config
	defer func() { transport.Config = old }()
	transport.Config.DualStackRelay = false
	for _, addr := range []string{"", "relay.example:21117", "[2001:db8::1]:21117"} {
		if got := relayReplyAddress(addr, "192.0.2.1:21117"); got != addr {
			t.Fatalf("got %q want %q", got, addr)
		}
	}
}

func TestPunchRelayReply(t *testing.T) {
	for _, addr := range []string{"192.0.2.1:48582", "[2001:db8::1]:52324"} {
		writer := &transport.Writer{}
		p, first := msgNotifier.subscribe(addr, writer)
		if !first {
			t.Fatal("missing first subscription")
		}
		if retry, first := msgNotifier.subscribe(addr, writer); first || retry != p {
			t.Fatal("retry replaced pending request")
		}
		reply := &protocol.RelayResponse{SocketAddr: protocol.EncodeAddr(addr)}
		RendezvousMessageRelayResponse(nil, reply)
		select {
		case got := <-p.result:
			if got.Message != reply {
				t.Fatal("wrong response")
			}
		default:
			t.Fatalf("missed reply for %s", addr)
		}
		msgNotifier.cancel(addr, p)
	}
}

func TestReconnectDoesNotLoseReply(t *testing.T) {
	n := notifier{pending: make(map[string]*pendingReply)}
	const addr = "192.0.2.1:5000"
	old, newWriter := &transport.Writer{}, &transport.Writer{}
	previous, _ := n.subscribe(addr, old)
	closed := old.Done()
	old.Close()
	select {
	case <-closed:
	default:
		t.Fatal("disconnect did not release waiter")
	}
	current, first := n.subscribe(addr, newWriter)
	if !first {
		t.Fatal("new connection treated as retry")
	}
	n.cancel(addr, previous)
	n.publish(addr, nil, &protocol.RelayResponse{})
	select {
	case <-current.result:
	default:
		t.Fatal("old cancellation removed new connection")
	}
	if len(n.pending) != 0 {
		t.Fatal("completed request retained")
	}
}

func TestOfflinePeerUsesLocalizedFailure(t *testing.T) {
	const id = "987654321"
	memoryPeerMap.Store(id, &Peer{ID: id})
	defer memoryPeerMap.Delete(id)
	reply := RendezvousMessagePunchHoleRequest(&protocol.PunchHoleRequest{Id: id}, &transport.Writer{})
	got := protocol.NewRendezvousMessage(reply).GetPunchHoleResponse()
	// RustDesk displays OtherFailure verbatim before checking the localized code.
	if got.GetFailure() != protocol.PunchHoleResponse_OFFLINE || got.GetOtherFailure() != "" {
		t.Fatalf("expected only OFFLINE, got %v", got)
	}
}
