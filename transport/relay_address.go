package transport

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/netip"

	"strconv"
	"strings"
	"sync/atomic"
)

// RelaySessionID correlates signalling and data connections without logging the pairing token.
func RelaySessionID(uuid string) string {
	sum := sha256.Sum256([]byte(uuid))
	return hex.EncodeToString(sum[:6])
}

// RelayServerAddresses returns endpoints for the requester and peer respectively.
func RelayServerAddresses(writer *Writer, peerIP string) (string, string) {
	if Config.DualStackRelay && len(Config.RelayServers) == 2 && writer != nil {
		if a, b, ok := dualStackRelay(Config.RelayServers[0], Config.RelayServers[1], writer.GetAddr().GetIP(), peerIP); ok {
			return a, b
		}
	}
	// Select once so both connections reach the same relay when rotating.
	address := RelayServerAddress(writer, peerIP)
	return address, address
}

func dualStackRelay(first, second, requester, peer string) (string, string, bool) {
	a, errA := netip.ParseAddrPort(normalizeRelayAddress(first))
	b, errB := netip.ParseAddrPort(normalizeRelayAddress(second))
	if errA != nil || errB != nil || a.Addr().Unmap().Is4() == b.Addr().Unmap().Is4() {
		return "", "", false
	}
	if b.Addr().Unmap().Is4() {
		a, b = b, a
	}
	endpoint := func(ip string) string {
		addr, err := netip.ParseAddr(strings.Trim(ip, "[]"))
		if err == nil && addr.Unmap().Is6() {
			return b.String()
		}
		return a.String()
	}
	return endpoint(requester), endpoint(peer), true
}

var relayRotation atomic.Uint64

func RelayServerAddress(_ *Writer, _ string) string {
	if len(Config.RelayServers) > 0 {
		return normalizeRelayAddress(Config.RelayServers[(relayRotation.Add(1)-1)%uint64(len(Config.RelayServers))])
	}
	return ""
}

func normalizeRelayAddress(value string) string {
	if _, _, err := net.SplitHostPort(value); err == nil {
		return value
	}
	if ip := net.ParseIP(strings.Trim(value, "[]")); ip != nil {
		return net.JoinHostPort(ip.String(), strconv.Itoa(PortRelay))
	}
	return net.JoinHostPort(value, strconv.Itoa(PortRelay))
}

// RequesterRelay handles a peer reporting this server's other IP family.
// Only substitute a locally owned endpoint on the built-in relay port.
func (w *Writer) RequesterRelay(echo string) string {
	if len(Config.RelayServers) != 0 || w.tConn == nil || w.IsWebSocket() {
		return echo
	}
	local, ok := w.tConn.LocalAddr().(*net.TCPAddr)
	target, err := netip.ParseAddrPort(echo)
	if !ok || err != nil || int(target.Port()) != PortRelay {
		return echo
	}
	return localRelayAddress(local.AddrPort().Addr().Unmap(), target, net.InterfaceAddrs)
}

func localRelayAddress(ip netip.Addr, target netip.AddrPort, interfaces func() ([]net.Addr, error)) string {
	echo := target.String()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is4() == target.Addr().Unmap().Is4() {
		return echo
	}
	addrs, err := interfaces()
	if err == nil {
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.Equal(net.IP(target.Addr().AsSlice())) {
				return netip.AddrPortFrom(ip, target.Port()).String()
			}
		}
	}
	return echo
}
