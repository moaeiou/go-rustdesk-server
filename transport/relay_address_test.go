package transport

import (
	"net"
	"net/netip"
	"testing"
)

func TestDualStackRelay(t *testing.T) {
	const v4 = "192.0.2.1:21117"
	const v6 = "[2001:db8::1]:21117"
	clients := map[string]string{"192.0.2.2": v4, "::ffff:192.0.2.2": v4, "2001:db8::2": v6}
	for x, wantX := range clients {
		for y, wantY := range clients {
			a, b, ok := dualStackRelay(v6, v4, x, y)
			if !ok || a != wantX || b != wantY {
				t.Errorf("%s / %s got %s / %s", x, y, a, b)
			}
		}
	}
	for _, other := range []string{"192.0.2.3:21117", "relay.example:21117"} {
		if _, _, ok := dualStackRelay(v4, other, "192.0.2.2", "2001:db8::2"); ok {
			t.Errorf("unexpected pair with %s", other)
		}
	}
}

func TestRelayDefaults(t *testing.T) {
	old := Config
	defer func() { Config = old }()
	Config = RuntimeConfig{}
	if a, b := RelayServerAddresses(nil, "192.0.2.2"); a != "" || b != "" {
		t.Fatal(a, b)
	}
	Config.RelayServers = []string{"192.0.2.1:21117", "[2001:db8::1]:21117"}
	a, b := RelayServerAddresses(nil, "")
	c, d := RelayServerAddresses(nil, "")
	if a != b || c != d || a == c {
		t.Fatal(a, b, c, d)
	}
}

func TestLocalRelayAddress(t *testing.T) {
	addrs := func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("2001:db8::1")}, &net.IPNet{IP: net.ParseIP("192.0.2.1")}}, nil
	}
	const v6 = "[2001:db8::1]:21117"
	const v4 = "192.0.2.1:21117"
	for _, tc := range []struct{ local, target, want string }{
		{"192.0.2.1", v6, v4},
		{"2001:db8::1", v4, v6},
		{"10.0.0.1", v6, v6},
		{"192.0.2.1", "[2001:db8::2]:21117", "[2001:db8::2]:21117"},
	} {
		if got := localRelayAddress(netip.MustParseAddr(tc.local), netip.MustParseAddrPort(tc.target), addrs); got != tc.want {
			t.Errorf("%+v got %s", tc, got)
		}
	}
}
