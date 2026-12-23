package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"google.golang.org/protobuf/proto"
	"reflect"
	"strings"
)

func handlerMsg(msg []byte, writer *transport.Writer) {

	envelope := protocol.RendezvousMessage{}
	if err := proto.Unmarshal(msg, &envelope); err != nil {
		transport.Error("unmarshal from %s: %v", writer.GetAddrStr(), err)
		return
	}
	if envelope.Union == nil {
		transport.Debug("empty Union from %s", writer.GetAddrStr())
		return
	}
	msgType := reflect.TypeOf(envelope.Union).String()
	if writer.Type() == transport.UDP && rejectedOnUDP(msgType) {
		transport.Warn("ignore %s over UDP from %s", msgType, writer.GetAddrStr())
		return
	}
	if writer.ListenPort() == transport.PortNAT {
		if msgType != protocol.TypeRendezvousMessageTestNatRequest &&
			msgType != protocol.TypeRendezvousMessageOnlineRequest {
			return
		}
	} else if msgType == protocol.TypeRendezvousMessageOnlineRequest {
		return
	}
	if writer.Type() != transport.UDP {
		switch msgType {
		case protocol.TypeRendezvousMessageRegisterPk:
			_ = writer.SendMsg(protocol.NewRendezvousMessage(&protocol.RegisterPkResponse{
				Result: protocol.RegisterPkResponse_NOT_SUPPORT,
			}))
			return
		case protocol.TypeRendezvousMessageRegisterPeer,
			protocol.TypeRendezvousMessageSoftwareUpdate,
			protocol.TypeRendezvousMessageConfigureUpdate:
			return
		}
	}
	transport.Debug("Received %s via %s from %s (%d bytes)", strings.TrimPrefix(msgType, "*protocol.RendezvousMessage_"), writer.Type(), writer.GetAddrStr(), len(msg))
	var response proto.Message
	switch msgType {
	case protocol.TypeRendezvousMessagePunchHoleRequest:
		if req := envelope.GetPunchHoleRequest(); req != nil {
			go func(r *protocol.PunchHoleRequest, w *transport.Writer) {
				resp := RendezvousMessagePunchHoleRequest(r, w)
				if resp != nil {
					w.SendMsg(protocol.NewRendezvousMessage(resp))
				}
			}(req, writer)
		}
		return
	case protocol.TypeRendezvousMessageRegisterPk:
		if req := envelope.GetRegisterPk(); req != nil {
			if result := RendezvousMessageRegisterPk(req, writer); result != nil {
				response = protocol.NewRendezvousMessage(result)
			}
		}
	case protocol.TypeRendezvousMessageRegisterPeer:
		if req := envelope.GetRegisterPeer(); req != nil {
			response = protocol.NewRendezvousMessage(RendezvousMessageRegisterPeer(req, writer))
			if update := configurationUpdate(req.GetSerial()); update != nil {
				writer.SendMsg(protocol.NewRendezvousMessage(update))
			}
		}
	case protocol.TypeRendezvousMessageSoftwareUpdate:
		if req := envelope.GetSoftwareUpdate(); req != nil {
			if result := RendezvousMessageSoftwareUpdate(req); result != nil {
				response = protocol.NewRendezvousMessage(result)
			}
		}
	case protocol.TypeRendezvousMessageTestNatRequest:
		if req := envelope.GetTestNatRequest(); req != nil {
			response = protocol.NewRendezvousMessage(RendezvousMessageTestNatRequest(req, writer))
		}
	case protocol.TypeRendezvousMessageLocalAddr:
		if req := envelope.GetLocalAddr(); req != nil {
			RendezvousMessageLocalAddr(req, writer)
		}
	case protocol.TypeRendezvousMessageRequestRelay:
		if req := envelope.GetRequestRelay(); req != nil {
			go func(r *protocol.RequestRelay, w *transport.Writer) {
				resp := RendezvousMessageRequestRelay(r, w)
				if resp != nil {
					w.SendMsg(protocol.NewRendezvousMessage(resp))
				}
			}(req, writer)
		}
		return
	case protocol.TypeRendezvousMessageRelayResponse:
		if req := envelope.GetRelayResponse(); req != nil {
			RendezvousMessageRelayResponse(writer, req)
		}
	case protocol.TypeRendezvousMessagePunchHoleSent:
		if req := envelope.GetPunchHoleSent(); req != nil {
			RendezvousMessagePunchHoleSent(req, writer)
		}
	case protocol.TypeRendezvousMessageConfigureUpdate:
		if req := envelope.GetConfigureUpdate(); req != nil {
			RendezvousMessageConfigureUpdate(req)
		}
	case protocol.TypeRendezvousMessageKeyExchange:
		if req := envelope.GetKeyExchange(); req != nil {
			if err := writer.CompleteKeyExchange(req); err != nil {
				transport.Error("key exchange failed from %s: %v", writer.GetAddrStr(), err)
				writer.Close()
			}
		}
	case protocol.TypeRendezvousMessageOnlineRequest:
		if req := envelope.GetOnlineRequest(); req != nil {
			response = protocol.NewRendezvousMessage(RendezvousMessageOnlineRequest(req))
		}
	default:
		transport.Debug("RX unknown type %s", msgType)
	}
	if response != nil {
		writer.SendMsg(response)
	}
}

func rejectedOnUDP(messageType string) bool {
	switch messageType {
	case protocol.TypeRendezvousMessagePunchHoleRequest,
		protocol.TypeRendezvousMessageLocalAddr,
		protocol.TypeRendezvousMessagePunchHoleSent,
		protocol.TypeRendezvousMessageRequestRelay,
		protocol.TypeRendezvousMessageRelayResponse,
		protocol.TypeRendezvousMessageOnlineRequest:
		return true
	default:
		return false
	}
}
