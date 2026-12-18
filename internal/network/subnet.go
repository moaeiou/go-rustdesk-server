package network

import (
	"net"
	"net/netip"
	"strings"
)

// OnLocalSubnet checks private peers against the current interface addresses.
func OnLocalSubnet(ip string) bool {
	remote, err := netip.ParseAddr(strings.Trim(ip, "[]"))
	if err != nil || !remote.Unmap().IsPrivate() {
		return false
	}
	addrs, err := net.InterfaceAddrs()
	return err == nil && containsPrivate(addrs, remote.Unmap())
}

func containsPrivate(addrs []net.Addr, remote netip.Addr) bool {
	for _, addr := range addrs {
		n, ok := addr.(*net.IPNet)
		if ok && n.IP.IsPrivate() && n.Contains(remote.AsSlice()) {
			return true
		}
	}
	return false
}
