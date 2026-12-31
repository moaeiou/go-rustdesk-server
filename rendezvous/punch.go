package rendezvous

import (
	"encoding/binary"
	"go-rustdesk-server/internal/network"
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"google.golang.org/protobuf/reflect/protoreflect"
	"net/netip"
	"time"
)

// Give a local listener time to reply before the client's first 3s retry.
const localProbeTimeout = 650 * time.Millisecond

// Leave time for the peer to establish a relay before the first 3s retry.
const relayFallbackDelay = 1500 * time.Millisecond

func unansweredPunchFallback(ph *protocol.PunchHole) *protocol.PunchHole {
	// The parallel UDP attempt must not start a second relay session.
	if ph.ForceRelay || ph.UdpPort != 0 || ph.NatType == protocol.NatType_SYMMETRIC {
		return nil
	}
	return &protocol.PunchHole{
		SocketAddr: ph.SocketAddr, RelayServer: ph.RelayServer,
		NatType: protocol.NatType_SYMMETRIC, ForceRelay: true,
	}
}

func RendezvousMessagePunchHoleRequest(req *protocol.PunchHoleRequest, writer *transport.Writer) protoreflect.ProtoMessage {
	res := &protocol.PunchHoleResponse{}
	if !protocol.ValidPeerID(req.GetId()) {
		transport.Error("reject invalid punch peer id of length %d from %s", len(req.GetId()), writer.GetAddrStr())
		res.Failure = protocol.PunchHoleResponse_ID_NOT_EXIST
		return res
	}
	if !transport.KeyMatches(req.GetLicenceKey()) {
		transport.Error("Punch authentication failed from %s for peer %s: invalid key", writer.GetAddrStr(), req.GetId())
		res.Failure = protocol.PunchHoleResponse_LICENSE_MISMATCH
		return res
	}
	value, exists := memoryPeerMap.Load(req.Id)
	if !exists {
		transport.Error("Punch failed id=%s requester=%s: ID not found", req.Id, writer.GetAddrStr())
		res.Failure = protocol.PunchHoleResponse_ID_NOT_EXIST
		return res
	}
	peer := value.(*Peer)
	peerWriter, err := transport.GetWriter(peer.ID, transport.UDP)
	if err != nil {
		transport.Error("Punch failed id=%s requester=%s: peer offline", peer.ID, writer.GetAddrStr())
		res.Failure = protocol.PunchHoleResponse_OFFLINE
		return res
	}

	peerIsLAN := network.OnLocalSubnet(peer.IP)
	requesterIP := writer.GetAddr().GetIP()
	requesterIsLAN := network.OnLocalSubnet(requesterIP)
	natType, sameIntranet := punchRoute(req.GetNatType(), transport.Config.AlwaysUseRelay,
		writer.IsWebSocket(), peerIsLAN, requesterIsLAN, requesterIP, peer.IP)
	if req.GetForceRelay() {
		sameIntranet = false
		natType = protocol.NatType_SYMMETRIC
	}
	relayAddress, peerRelay := transport.RelayServerAddresses(writer, peer.IP)
	route := "punch"
	if sameIntranet {
		route = "local"
	} else if natType == protocol.NatType_SYMMETRIC {
		route = "relay"
	}
	offer := peerRelay
	if offer == "" {
		offer = "client default"
	}
	requester := writer.GetAddrStr()
	ph := punchMessage(req, requester, peerRelay, natType)
	var udp *udpExpectation
	// FetchLocalAddr cannot carry the verified UDP mapping. Keep the
	// UDP attempt independent of the TCP attempt's LAN probe.
	if ph.GetUdpPort() != 0 {
		route = "udp"
		udp = &udpExpectation{id: peer.ID, ip: peer.IP, socket: ph.SocketAddr}
	}
	transport.Info("Connection request id=%s requester=%s peer=%s route=%s relay=%q version=%.48q nat=%s force_relay=%t udp=%t", req.Id, requester, peer.IP, route, offer, req.Version, req.NatType, req.ForceRelay, udp != nil)
	pending, first := msgNotifier.subscribePunch(requester, writer, peer, udp)
	if !first && udp != nil {
		// Reuse the original correlation bytes across retransmissions.
		if old := pending.udp; old != nil && old.id == udp.id && old.ip == udp.ip {
			ph.SocketAddr = old.socket
		} else {
			ph.UdpPort = 0
		}
	}
	probeLocal := useLocalProbe(sameIntranet, ph)
	var msg protoreflect.ProtoMessage = ph
	if probeLocal {
		msg = localProbeMessage(ph)
	}
	if first {
		defer msgNotifier.cancel(requester, pending)
	}
	if err := peerWriter.SendMsg(protocol.NewRendezvousMessage(msg)); err != nil {
		transport.Error("Punch send failed id=%s peer=%s: %v", peer.ID, peerWriter.GetAddrStr(), err)
		if !first {
			return nil
		}
		return &protocol.PunchHoleResponse{OtherFailure: "Failed to send request to peer"}
	}
	if !first {
		return nil
	}
	var fallback <-chan time.Time
	if probeLocal {
		timer := time.NewTimer(localProbeTimeout)
		defer timer.Stop()
		fallback = timer.C
	}
	var relayDeadline <-chan time.Time
	relayProbe := unansweredPunchFallback(ph)
	if relayProbe != nil {
		timer := time.NewTimer(relayFallbackDelay)
		defer timer.Stop()
		relayDeadline = timer.C
	}
	var result notifyResult
	timeout := time.NewTimer(signalingTimeout)
	defer timeout.Stop()
wait:
	for {
		select {
		case result = <-pending.result:
			break wait
		case <-relayDeadline:
			relayDeadline = nil
			fallback = nil
			msg = relayProbe
			transport.Info("No punch reply after %s, requesting relay id=%s requester=%s", relayFallbackDelay, peer.ID, requester)
		case <-fallback:
			fallback = nil
			// A late LAN response and the punch response share one reply slot.
			msg = ph
			transport.Info("No local address after %s, retrying id=%s requester=%s nat=%s udp=%t", localProbeTimeout, peer.ID, requester, ph.NatType, ph.UdpPort != 0)
		case refreshed := <-pending.refresh:
			peerWriter = refreshed
			transport.Debug("Retry after UDP registration id=%s requester=%s", peer.ID, requester)
		case <-writer.Done():
			transport.Debug("Requester disconnected before punch reply id=%s requester=%s", peer.ID, requester)
			return nil
		case <-timeout.C:
			transport.Error("Punch timeout id=%s requester=%s peer_udp=%s", peer.ID, requester, peerWriter.GetAddrStr())
			return &protocol.PunchHoleResponse{OtherFailure: "No response to connection request received within 30 seconds"}
		}
		// A reply or disconnect may have raced with either retry.
		select {
		case result = <-pending.result:
			break wait
		case <-writer.Done():
			return nil
		default:
		}
		if err := peerWriter.SendMsg(protocol.NewRendezvousMessage(msg)); err != nil {
			transport.Warn("Connection retry failed id=%s: %v", peer.ID, err)
		}
	}
	replyWriter, reply := result.Writer, result.Message
	if local, ok := reply.(*protocol.LocalAddr); ok {
		transport.Info("Local address returned id=%s requester=%s", peer.ID, requester)
		res.SocketAddr = local.GetLocalAddr()
		res.SocketAddrV6 = ipv6Candidate(local.SocketAddrV6)
		res.RelayServer = relayReplyAddress(local.GetRelayServer(), relayAddress)
		res.Pk = transport.GetSignPK(local.GetVersion(), peer.ID, peer.PK)
		logRelayTarget(requester, res.RelayServer, "")
		res.Union = &protocol.PunchHoleResponse_IsLocal{IsLocal: true}
		return res
	}
	if sent, ok := reply.(*protocol.PunchHoleSent); ok {
		res.SocketAddr = protocol.EncodeAddr(replyWriter.GetAddrStr())
		res.IsUdp = replyWriter.Type() == transport.UDP
		res.SocketAddrV6 = ipv6Candidate(sent.SocketAddrV6)
		res.RelayServer = relayReplyAddress(sent.GetRelayServer(), relayAddress)
		res.Pk = transport.GetSignPK(sent.GetVersion(), peer.ID, peer.PK)
		logRelayTarget(requester, res.RelayServer, "")
		res.Union = &protocol.PunchHoleResponse_NatType{NatType: sent.GetNatType()}
	}
	if relay, ok := reply.(*protocol.RelayResponse); ok {
		if relay.GetRefuseReason() != "" {
			transport.Error("Relay refused id=%s: %q", peer.ID, relay.GetRefuseReason())
		}
		reply := relayForRequester(relay, relayAddress, peer)
		if reply.GetRefuseReason() == "" {
			// Only a ready relay session has no later RequestRelay that
			// must echo the peer's original advertised address.
			if reply.Uuid != "" {
				reply.RelayServer = writer.RequesterRelay(reply.RelayServer)
			}
			logRelayTarget(requester, reply.RelayServer, reply.Uuid)
		}
		return reply
	}
	return res
}

// Match hbbs: the address family used for registration does not determine NAT type.
func punchRoute(nat protocol.NatType, alwaysRelay, websocket, peerLAN, requesterLAN bool, requesterIP, peerIP string) (protocol.NatType, bool) {
	if alwaysRelay || peerLAN != requesterLAN {
		nat = protocol.NatType_SYMMETRIC
	}
	local := !websocket && (peerLAN && requesterLAN || requesterIP == peerIP ||
		!alwaysRelay && lanNeighbors(requesterIP, peerIP))
	return nat, local
}

// Only use source addresses observed by the server. A client-supplied
// candidate must not grant access to another peer's local address.
func lanNeighbors(from, to string) bool {
	a, err := netip.ParseAddr(from)
	if err != nil {
		return false
	}
	b, err := netip.ParseAddr(to)
	if err != nil {
		return false
	}
	a, b = a.Unmap(), b.Unmap()
	if a == b {
		return true
	}
	if a.Is6() && a.IsGlobalUnicast() && !a.IsPrivate() && netip.PrefixFrom(a, 64).Contains(b) {
		return true
	}
	for _, group := range transport.Config.LANGroups {
		var left, right bool
		for _, prefix := range group {
			left = left || prefix.Contains(a)
			right = right || prefix.Contains(b)
		}
		if left && right {
			return true
		}
	}
	return false
}

func relayReplyAddress(echoed, selected string) string {
	// An empty relay is valid in an acknowledgement of RequestRelay.
	if echoed != "" && transport.Config.DualStackRelay && len(transport.Config.RelayServers) == 2 {
		return selected
	}
	return echoed
}

func useLocalProbe(local bool, ph *protocol.PunchHole) bool {
	return local && ph.GetUdpPort() == 0
}

// Keep the same correlation bytes for the probe and its fallback.
func localProbeMessage(ph *protocol.PunchHole) *protocol.FetchLocalAddr {
	return &protocol.FetchLocalAddr{SocketAddr: ph.SocketAddr, RelayServer: ph.RelayServer}
}

func punchMessage(req *protocol.PunchHoleRequest, requester, relay string, nat protocol.NatType) *protocol.PunchHole {
	socket := protocol.EncodeAddr(requester)
	// SDP contains interface addresses and requires encrypted signalling.
	ph := &protocol.PunchHole{SocketAddr: socket, RelayServer: relay, NatType: nat, ForceRelay: req.ForceRelay || transport.Config.AlwaysUseRelay}
	if ph.ForceRelay {
		return ph
	}
	ph.SocketAddrV6 = ipv6Candidate(req.SocketAddrV6)
	if nat != protocol.NatType_SYMMETRIC && observedUDPPort(requester, req.UdpPort) {
		ph.UdpPort = req.UdpPort
	}
	return ph
}

// Only advertise a mapping recently observed on this server's UDP socket.
func observedUDPPort(requester string, port int32) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	src, err := netip.ParseAddrPort(requester)
	if err != nil {
		return false
	}
	addr := netip.AddrPortFrom(src.Addr(), uint16(port)).String()
	w, err := transport.GetWriter(addr, transport.UDP)
	return err == nil && w.GetAddrStr() == addr
}

// RustDesk encodes a native IPv6 socket as 16 address bytes and a little-endian port.
func ipv6Candidate(raw []byte) []byte {
	if len(raw) != 18 || binary.LittleEndian.Uint16(raw[16:]) == 0 {
		return nil
	}
	ip := netip.AddrFrom16([16]byte(raw[:16]))
	if ip.Is4In6() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return nil
	}
	return raw
}
