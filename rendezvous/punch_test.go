package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"testing"
)

func TestDifferentFamilies(t *testing.T) {
	if !differentFamilies("192.0.2.1", "2001:db8::1") || !differentFamilies("2001:db8::1", "192.0.2.1") || differentFamilies("::ffff:192.0.2.1", "192.0.2.2") {
		t.Fatal("unexpected relay selection")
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
