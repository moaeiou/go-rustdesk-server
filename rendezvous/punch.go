package rendezvous

import (
	"go-rustdesk-server/internal/network"
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"google.golang.org/protobuf/reflect/protoreflect"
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
		return res
	}

	peerIsLAN := network.OnLocalSubnet(peer.IP)
	requesterIP := writer.GetAddr().GetIP()
	requesterIsLAN := network.OnLocalSubnet(requesterIP)
	natType, sameIntranet := punchRoute(req.GetNatType(), transport.Config.AlwaysUseRelay,
		writer.IsWebSocket(), peerIsLAN, requesterIsLAN, requesterIP, peer.IP)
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
	transport.Info("Connection request id=%s requester=%s peer=%s route=%s relay=%q", req.Id, writer.GetAddrStr(), peer.IP, route, offer)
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
		transport.Debug("Requester disconnected before punch reply id=%s requester=%s", peer.ID, requester)
		return nil
	case <-time.After(signalingTimeout):
		transport.Error("Punch timeout id=%s requester=%s peer_udp=%s", peer.ID, requester, peerWriter.GetAddrStr())
		return &protocol.PunchHoleResponse{OtherFailure: "No response to connection request received within 30 seconds"}
	}
	replyWriter, reply := result.Writer, result.Message
	if local, ok := reply.(*protocol.LocalAddr); ok {
		res.SocketAddr = local.GetLocalAddr()
		res.RelayServer = relayReplyAddress(local.GetRelayServer(), relayAddress)
		res.Pk = transport.GetSignPK(local.GetVersion(), peer.ID, peer.PK)
		logRelayTarget(requester, res.RelayServer, "")
		res.Union = &protocol.PunchHoleResponse_IsLocal{IsLocal: true}
		return res
	}
	if sent, ok := reply.(*protocol.PunchHoleSent); ok {
		res.SocketAddr = protocol.EncodeAddr(replyWriter.GetAddrStr())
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
	local := !websocket && (peerLAN && requesterLAN || requesterIP == peerIP)
	return nat, local
}

func relayReplyAddress(echoed, selected string) string {
	// An empty relay is valid in an acknowledgement of RequestRelay.
	if echoed != "" && transport.Config.DualStackRelay && len(transport.Config.RelayServers) == 2 {
		return selected
	}
	return echoed
}
