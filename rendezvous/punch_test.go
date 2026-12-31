package rendezvous

import (
	"bytes"
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"net/netip"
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
		{"same address", v4, v4, false, false, false, false, direct, direct, true},
		{"forced same address", v4, v4, true, false, false, false, direct, relay, true},
		{"same IPv6 subnet", v6, "2001:db8::2", false, false, false, false, direct, direct, true},
		{"other IPv6 subnet", v6, "2001:db8:0:1::2", false, false, false, false, direct, direct, false},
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

func TestPunchExtensions(t *testing.T) {
	const from = "192.0.2.1:44100"
	v6 := protocol.EncodeAddr("[2001:db8::1]:54321")
	req := &protocol.PunchHoleRequest{SocketAddrV6: v6, WebrtcSdpOffer: "private offer", UdpPort: 40000}
	ph := punchMessage(req, from, "", protocol.NatType_ASYMMETRIC)
	if !bytes.Equal(ph.SocketAddrV6, v6) || ph.WebrtcSdpOffer != "" || ph.UdpPort != 0 {
		t.Fatal("missing v6, plaintext SDP or unobserved UDP mapping")
	}
	local := localProbeMessage(ph)
	if len(local.SocketAddrV6) != 0 || protocol.DecodeAddr(local.SocketAddr) != from {
		t.Fatal("expected hbbs local address request without IPv6 punch")
	}
	if ph.ForceRelay || ph.NatType != protocol.NatType_ASYMMETRIC || !bytes.Equal(ph.SocketAddr, local.SocketAddr) || ph.RelayServer != local.RelayServer || !bytes.Equal(ph.SocketAddrV6, v6) {
		t.Fatal("LAN probe must preserve the direct punch fallback")
	}
	req.ForceRelay = true
	ph = punchMessage(req, from, "", protocol.NatType_SYMMETRIC)
	if !ph.ForceRelay || ph.UdpPort != 0 || len(ph.SocketAddrV6) > 0 {
		t.Fatal("forced relay offered direct endpoints")
	}
	for _, addr := range []string{"[::1]:443", "[::ffff:192.0.2.1]:443", "[ff02::1]:443", "[2001:db8::1]:0", "192.0.2.1:443"} {
		if ipv6Candidate(protocol.EncodeAddr(addr)) != nil {
			t.Errorf("accepted %s", addr)
		}
	}
}

func TestUDPPunchCorrelation(t *testing.T) {
	n := notifier{pending: make(map[string]*pendingReply)}
	const addr = "192.0.2.1:41234"
	const ip = "192.0.2.2"
	socket := protocol.EncodeAddr(addr)
	p, _ := n.subscribePunch(addr, &transport.Writer{}, nil, &udpExpectation{id: "123456", ip: ip, socket: socket})
	sent := &protocol.PunchHoleSent{Id: "123456", SocketAddr: socket}
	if n.publishUDP(addr, "192.0.2.3", nil, sent) ||
		n.publishUDP(addr, ip, nil, &protocol.PunchHoleSent{Id: "654321", SocketAddr: socket}) ||
		n.publishUDP(addr, ip, nil, &protocol.PunchHoleSent{Id: sent.Id}) {
		t.Fatal("unrelated UDP response consumed pending request")
	}
	if !n.publishUDP(addr, ip, nil, sent) || (<-p.result).Message != sent || n.publishUDP(addr, ip, nil, sent) {
		t.Fatal("expected exactly one matched response")
	}
	n.subscribe(addr, &transport.Writer{})
	if n.publishUDP(addr, ip, nil, sent) {
		t.Fatal("accepted UDP without negotiation")
	}
}

func TestPendingPunchRefresh(t *testing.T) {
	n := notifier{pending: make(map[string]*pendingReply)}
	peer := &Peer{ID: "123456", IP: "192.0.2.1", UUID: "device", PK: []byte("key")}
	owner, next := &transport.Writer{}, &transport.Writer{}
	p, _ := n.subscribePunch("requester", owner, peer, nil)
	cancelled, _ := n.subscribePunch("cancelled", owner, peer, nil)
	n.cancel("cancelled", cancelled)
	answered, _ := n.subscribePunch("answered", owner, peer, nil)
	n.publish("answered", next, &protocol.LocalAddr{})
	for _, field := range []string{"id", "ip", "uuid", "key"} {
		other := *peer
		switch field {
		case "id":
			other.ID = "123457"
		case "ip":
			other.IP = "192.0.2.2"
		case "uuid":
			other.UUID = "other"
		case "key":
			other.PK = []byte("other")
		}
		n.registered(&other, next)
		if len(p.refresh) != 0 {
			t.Fatalf("accepted changed %s", field)
		}
	}
	n.registered(peer, next)
	select {
	case w := <-p.refresh:
		if w != next {
			t.Fatal("wrong destination")
		}
	default:
		t.Fatal("no refresh")
	}
	n.registered(peer, next)
	if len(p.refresh)+len(cancelled.refresh)+len(answered.refresh) != 0 {
		t.Fatal("repeated or stale refresh")
	}
}

func TestDualStackNeighbors(t *testing.T) {
	old := transport.Config.LANGroups
	defer func() { transport.Config.LANGroups = old }()
	transport.Config.LANGroups = [][]netip.Prefix{
		{netip.MustParsePrefix("192.0.2.1/32"), netip.MustParsePrefix("2001:db8::/64")},
		{netip.MustParsePrefix("192.0.2.2/32"), netip.MustParsePrefix("2001:db8:1::/64")},
	}
	if _, local := punchRoute(protocol.NatType_ASYMMETRIC, false, false, false, false, "2001:db8::42", "192.0.2.1"); !local {
		t.Fatal("configured dual-stack neighbors should probe LAN")
	}
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"192.0.2.1", "2001:db8::42", true},
		{"::ffff:192.0.2.1", "2001:db8::42", true},
		{"192.0.2.2", "2001:db8::42", false},
		{"192.0.2.1", "2001:db8:1::42", false},
		{"192.0.2.1", "invalid", false},
	} {
		if lanNeighbors(tc.a, tc.b) != tc.want || lanNeighbors(tc.b, tc.a) != tc.want {
			t.Errorf("wrong grouping %s %s", tc.a, tc.b)
		}
	}
}

func TestLocalProbePreservesUDPAttempt(t *testing.T) {
	if useLocalProbe(true, &protocol.PunchHole{UdpPort: 54321}) || !useLocalProbe(true, &protocol.PunchHole{}) || useLocalProbe(false, &protocol.PunchHole{}) {
		t.Fatal("only the LAN TCP attempt should probe local addresses")
	}
}

func TestUnansweredPunchFallback(t *testing.T) {
	ph := &protocol.PunchHole{SocketAddr: protocol.EncodeAddr("[2001:db8::2]:12345"), RelayServer: "relay.example", NatType: protocol.NatType_ASYMMETRIC, SocketAddrV6: []byte{1}}
	got := unansweredPunchFallback(ph)
	if got == nil || !got.ForceRelay || got.NatType != protocol.NatType_SYMMETRIC || !bytes.Equal(got.SocketAddr, ph.SocketAddr) || got.RelayServer != ph.RelayServer || len(got.SocketAddrV6) != 0 || ph.ForceRelay {
		t.Fatalf("bad relay fallback: %v", got)
	}
	for _, skip := range []*protocol.PunchHole{got, {UdpPort: 12345}, {ForceRelay: true}, {NatType: protocol.NatType_SYMMETRIC}} {
		if unansweredPunchFallback(skip) != nil {
			t.Fatal("duplicate relay attempt")
		}
	}
}
