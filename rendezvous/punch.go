package rendezvous

import (
	"go-rustdesk-server/internal/network"
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"net/netip"
	"time"
)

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
	if startup := peer.startup; startup != nil && time.Now().Before(startup.deadline) {
		transport.Info("Waiting for first UDP registration after restart id=%s", peer.ID)
		select {
		case <-writer.Done():
			return nil
		case <-startup.ready:
		case <-time.After(time.Until(startup.deadline)):
		}
		if current, ok := memoryPeerMap.Load(req.Id); ok {
			peer = current.(*Peer)
		}
	}
	peerWriter, err := transport.GetWriter(peer.ID, transport.UDP)
	if err != nil {
		transport.Error("Punch failed id=%s requester=%s: peer offline", peer.ID, writer.GetAddrStr())
		res.Failure = protocol.PunchHoleResponse_OFFLINE
		res.OtherFailure = "No active UDP registration for the remote device"
		return res
	}

	peerIsLAN := network.OnLocalSubnet(peer.IP)
	requesterIP := writer.GetAddr().GetIP()
	requesterIsLAN := network.OnLocalSubnet(requesterIP)
	forceRelay := transport.Config.AlwaysUseRelay || differentFamilies(requesterIP, peer.IP)
	natType := req.GetNatType()
	if forceRelay || writer.IsWebSocket() || peerIsLAN != requesterIsLAN {
		natType = protocol.NatType_SYMMETRIC
	}
	sameIntranet := shouldFetchLocalAddr(
		forceRelay, writer.IsWebSocket(), peerIsLAN, requesterIsLAN,
		requesterIP, peer.IP,
	)
	relayAddress, peerRelay := transport.RelayServerAddresses(writer, peer.IP)
	transport.Info("Punch request id=%s advertised_relay=%s peer_relay=%s requester=%s peer=%s", req.GetId(), relayAddress, peerRelay, writer.GetAddrStr(), peer.IP)
	requester := writer.GetAddrStr()
	socket := protocol.EncodeAddr(requester)
	var msg protoreflect.ProtoMessage
	if sameIntranet {
		msg = &protocol.FetchLocalAddr{SocketAddr: socket, RelayServer: peerRelay}
	} else {
		msg = &protocol.PunchHole{SocketAddr: socket, RelayServer: peerRelay, NatType: natType}
	}
	pending, first := msgNotifier.subscribe(requester, writer)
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
	var result notifyResult
	select {
	case result = <-pending.result:
	case <-writer.Done():
		transport.Error("Requester disconnected before punch reply id=%s requester=%s", peer.ID, requester)
		return nil
	case <-time.After(signalingTimeout):
		transport.Error("Punch timeout id=%s requester=%s peer_udp=%s", peer.ID, requester, peerWriter.GetAddrStr())
		return &protocol.PunchHoleResponse{OtherFailure: "Peer did not respond within 30 seconds"}
	}
	replyWriter, reply := result.Writer, result.Message
	if local, ok := reply.(*protocol.LocalAddr); ok {
		res.SocketAddr = local.GetLocalAddr()
		res.RelayServer = relayReplyAddress(local.GetRelayServer(), relayAddress)
		res.Pk = transport.GetSignPK(local.GetVersion(), peer.ID, peer.PK)
		res.Union = &protocol.PunchHoleResponse_IsLocal{IsLocal: true}
		return res
	}
	if sent, ok := reply.(*protocol.PunchHoleSent); ok {
		res.SocketAddr = protocol.EncodeAddr(replyWriter.GetAddrStr())
		res.RelayServer = relayReplyAddress(sent.GetRelayServer(), relayAddress)
		res.Pk = transport.GetSignPK(sent.GetVersion(), peer.ID, peer.PK)
		res.Union = &protocol.PunchHoleResponse_NatType{NatType: sent.GetNatType()}
	}
	if relay, ok := reply.(*protocol.RelayResponse); ok {
		relay = proto.Clone(relay).(*protocol.RelayResponse)
		relay.SocketAddr = nil
		if relay.GetRefuseReason() != "" {
			transport.Error("Relay refused id=%s: %q", peer.ID, relay.GetRefuseReason())
			return relay
		}
		relay.RelayServer = relayReplyAddress(relay.GetRelayServer(), relayAddress)
		relay.Union = &protocol.RelayResponse_Pk{Pk: transport.GetSignPK(relay.GetVersion(), peer.ID, peer.PK)}
		return relay
	}
	return res
}

func shouldFetchLocalAddr(alwaysUseRelay, websocket, peerIsLAN, requesterIsLAN bool, requesterIP, peerIP string) bool {
	return !alwaysUseRelay && !websocket && (peerIsLAN && requesterIsLAN || requesterIP == peerIP)
}

func relayReplyAddress(echoed, selected string) string {
	if transport.Config.DualStackRelay || echoed == "" {
		return selected
	}
	return echoed
}

func differentFamilies(a, b string) bool {
	x, errX := netip.ParseAddr(a)
	y, errY := netip.ParseAddr(b)
	return errX == nil && errY == nil && x.Unmap().Is4() != y.Unmap().Is4()
}
