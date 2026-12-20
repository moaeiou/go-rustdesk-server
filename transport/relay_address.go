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
