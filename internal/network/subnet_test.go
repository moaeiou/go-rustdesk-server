package network

import (
	"net"
	"net/netip"
	"testing"
)

func BenchmarkPrivateSubnet(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		OnLocalSubnet("10.23.45.67")
	}
}

func TestContainsPrivate(t *testing.T) {
	for _, cidr := range []string{"10.0.0.1/24", "fd00::1/64", "192.0.2.1/24"} {
		ip, n, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		for _, peer := range []string{"10.0.0.2", "10.0.1.1", "fd00::2", "fd01::1", "192.0.2.2"} {
			if containsPrivate([]net.Addr{n}, netip.MustParseAddr(peer)) != (ip.IsPrivate() && n.Contains(net.ParseIP(peer))) {
				t.Error(cidr, peer)
			}
		}
	}
}
