package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"google.golang.org/protobuf/proto"
	"net/netip"
	"time"
)

func RendezvousMessageLocalAddr(req *protocol.LocalAddr, writer *transport.Writer) {
	msgNotifier.publish(protocol.DecodeAddr(req.GetSocketAddr()), writer, req)
}

func RendezvousMessageRequestRelay(req *protocol.RequestRelay, writer *transport.Writer) *protocol.RelayResponse {
	if !protocol.ValidPeerID(req.GetId()) || !protocol.ValidRelayUUID(req.GetUuid()) {
		transport.Error("reject invalid relay request from %s", writer.GetAddrStr())
		return &protocol.RelayResponse{RefuseReason: "Invalid relay request"}
	}
	refuse := func(reason string) *protocol.RelayResponse {
		transport.Error("Relay failed id=%s requester=%s: %s", req.Id, writer.GetAddrStr(), reason)
		return &protocol.RelayResponse{RefuseReason: reason}
	}
	value, exists := memoryPeerMap.Load(req.Id)
	if !exists {
		return refuse("ID does not exist")
	}
	peerWriter, err := transport.GetWriter(req.Id, transport.UDP)
	if err != nil {
		return refuse("Peer is offline")
	}
	peer := value.(*Peer)
	relayAddress, peerRelay := req.GetRelayServer(), req.GetRelayServer()
	if transport.Config.DualStackRelay && len(transport.Config.RelayServers) == 2 {
		relayAddress, peerRelay = transport.RelayServerAddresses(writer, peer.IP)
	}
	transport.Info("Relay requested session=%s id=%s requester=%s peer=%s relay=%q", transport.RelaySessionID(req.GetUuid()), req.Id, writer.GetAddrStr(), peer.IP, peerRelay)
	forwarded := proto.Clone(req).(*protocol.RequestRelay)
	// The peer echoes this address in RelayResponse. It is the correlation key
	// for the requesting TCP connection; RelayResponse.id is optional.
	forwarded.Token = ""
	forwarded.ProtoReflect().SetUnknown(nil)
	forwarded.SocketAddr = protocol.EncodeAddr(writer.GetAddrStr())
	forwarded.RelayServer = peerRelay
	requester := writer.GetAddrStr()
	pending, first := msgNotifier.subscribe(requester, writer)
	if first {
		defer msgNotifier.cancel(requester, pending)
	}
	if err := peerWriter.SendMsg(protocol.NewRendezvousMessage(forwarded)); err != nil {
		if !first {
			return nil
		}
		return refuse("Failed to send relay request to peer")
	}
	if !first {
		return nil
	}
	var response *protocol.RelayResponse
	select {
	case <-writer.Done():
		transport.Debug("Requester closed signalling connection before relay reply id=%s", req.Id)
		return nil
	case result := <-pending.result:
		response, _ = result.Message.(*protocol.RelayResponse)
		if response == nil {
			return refuse("Unexpected relay response")
		}
	case <-time.After(signalingTimeout):
		return refuse("No relay acknowledgement received within 30 seconds")
	}
	if response.GetRefuseReason() != "" {
		transport.Error("Relay refused id=%s: %q", req.Id, response.GetRefuseReason())
		return &protocol.RelayResponse{RefuseReason: response.GetRefuseReason()}
	}
	transport.Info("Relay acknowledged session=%s requester=%s requester_relay=%q peer_relay=%q", transport.RelaySessionID(req.Uuid), requester, req.RelayServer, peerRelay)
	return relayForRequester(response, relayAddress, peer)
}

func relayForRequester(reply *protocol.RelayResponse, relayAddress string, peer *Peer) *protocol.RelayResponse {
	response := proto.Clone(reply).(*protocol.RelayResponse)
	// socket_addr only routes the response inside the rendezvous server and
	// must not be exposed back to the requester as a peer endpoint.
	response.SocketAddr = nil
	response.SocketAddrV6 = ipv6Candidate(reply.SocketAddrV6)
	response.WebrtcSdpAnswer = "" // No encrypted SDP channel is negotiated here.
	response.RelayServer = relayReplyAddress(response.GetRelayServer(), relayAddress)
	response.Union = nil
	if reply.GetId() != "" && reply.GetId() == peer.ID {
		response.Union = &protocol.RelayResponse_Pk{Pk: transport.GetSignPK(response.GetVersion(), peer.ID, peer.PK)}
	}
	return response
}

func RendezvousMessageRelayResponse(writer *transport.Writer, req *protocol.RelayResponse) {
	if !(req.GetUuid() == "" && req.GetRelayServer() == "") && !protocol.ValidRelayUUID(req.GetUuid()) {
		transport.Error("reject invalid relay response from %s", writer.GetAddrStr())
		return
	}
	correlation := req.GetId()
	if socketAddr := req.GetSocketAddr(); len(socketAddr) > 0 {
		if requester := protocol.DecodeAddr(socketAddr); requester != "0.0.0.0:0" && requester != "[::]:0" {
			correlation = requester
		}
	}
	msgNotifier.publish(correlation, writer, req)
}

func RendezvousMessagePunchHoleSent(req *protocol.PunchHoleSent, writer *transport.Writer) {
	transport.Debug("Punch reply id=%s relay=%q nat=%v", req.Id, req.GetRelayServer(), req.GetNatType())
	requester := protocol.DecodeAddr(req.GetSocketAddr())
	if writer.Type() == transport.UDP {
		if msgNotifier.publishUDP(requester, writer.GetAddr().GetIP(), writer, req) {
			transport.Info("Matched UDP punch reply id=%s requester=%s", req.Id, requester)
		}
		return
	}
	msgNotifier.publish(requester, writer, req)
}

// A different address family is diagnostic context, not proof of a failed connection.
func logRelayTarget(requester, target, uuid string) {
	if target == "" {
		return
	}
	session := ""
	if uuid != "" {
		session = " session=" + transport.RelaySessionID(uuid)
	}
	if differentRelayFamily(requester, target) {
		transport.Warn("Relay address family differs from signalling%s requester=%s relay=%q (check reachability from requester)", session, requester, target)
		return
	}
	transport.Info("Relay address returned%s requester=%s relay=%q", session, requester, target)
}

func differentRelayFamily(requester, target string) bool {
	src, err := netip.ParseAddrPort(requester)
	if err != nil {
		return false
	}
	dst, err := netip.ParseAddr(target)
	if err != nil {
		endpoint, err := netip.ParseAddrPort(target)
		if err != nil {
			return false
		}
		dst = endpoint.Addr()
	}
	return src.Addr().Unmap().Is4() != dst.Unmap().Is4()
}
