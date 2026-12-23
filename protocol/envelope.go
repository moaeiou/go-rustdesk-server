package protocol

import "google.golang.org/protobuf/reflect/protoreflect"

func NewRendezvousMessage(msg protoreflect.ProtoMessage) *RendezvousMessage {
	switch m := msg.(type) {
	case *RegisterPkResponse:
		return &RendezvousMessage{Union: &RendezvousMessage_RegisterPkResponse{RegisterPkResponse: m}}
	case *RegisterPeerResponse:
		return &RendezvousMessage{Union: &RendezvousMessage_RegisterPeerResponse{RegisterPeerResponse: m}}
	case *SoftwareUpdate:
		return &RendezvousMessage{Union: &RendezvousMessage_SoftwareUpdate{SoftwareUpdate: m}}
	case *FetchLocalAddr:
		return &RendezvousMessage{Union: &RendezvousMessage_FetchLocalAddr{FetchLocalAddr: m}}
	case *PunchHoleResponse:
		return &RendezvousMessage{Union: &RendezvousMessage_PunchHoleResponse{PunchHoleResponse: m}}
	case *TestNatResponse:
		return &RendezvousMessage{Union: &RendezvousMessage_TestNatResponse{TestNatResponse: m}}
	case *RequestRelay:
		return &RendezvousMessage{Union: &RendezvousMessage_RequestRelay{RequestRelay: m}}
	case *RelayResponse:
		return &RendezvousMessage{Union: &RendezvousMessage_RelayResponse{RelayResponse: m}}
	case *ConfigUpdate:
		return &RendezvousMessage{Union: &RendezvousMessage_ConfigureUpdate{ConfigureUpdate: m}}
	case *OnlineResponse:
		return &RendezvousMessage{Union: &RendezvousMessage_OnlineResponse{OnlineResponse: m}}
	case *KeyExchange:
		return &RendezvousMessage{Union: &RendezvousMessage_KeyExchange{KeyExchange: m}}
	case *PunchHoleSent:
		return &RendezvousMessage{Union: &RendezvousMessage_PunchHoleSent{PunchHoleSent: m}}
	case *PunchHole:
		return &RendezvousMessage{Union: &RendezvousMessage_PunchHole{PunchHole: m}}
	default:
		return nil
	}
}
