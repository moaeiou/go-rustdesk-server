package protocol

import (
	"reflect"
)

var (
	TypeRendezvousMessagePunchHoleRequest = reflect.TypeOf(&RendezvousMessage_PunchHoleRequest{}).String()
	TypeRendezvousMessageRegisterPk       = reflect.TypeOf(&RendezvousMessage_RegisterPk{}).String()
	TypeRendezvousMessageRegisterPeer     = reflect.TypeOf(&RendezvousMessage_RegisterPeer{}).String()
	TypeRendezvousMessageSoftwareUpdate   = reflect.TypeOf(&RendezvousMessage_SoftwareUpdate{}).String()
	TypeRendezvousMessageTestNatRequest   = reflect.TypeOf(&RendezvousMessage_TestNatRequest{}).String()
	TypeRendezvousMessageLocalAddr        = reflect.TypeOf(&RendezvousMessage_LocalAddr{}).String()
	TypeRendezvousMessageRequestRelay     = reflect.TypeOf(&RendezvousMessage_RequestRelay{}).String()
	TypeRendezvousMessageRelayResponse    = reflect.TypeOf(&RendezvousMessage_RelayResponse{}).String()
	TypeRendezvousMessagePunchHoleSent    = reflect.TypeOf(&RendezvousMessage_PunchHoleSent{}).String()
	TypeRendezvousMessageConfigureUpdate  = reflect.TypeOf(&RendezvousMessage_ConfigureUpdate{}).String()
	TypeRendezvousMessageOnlineRequest    = reflect.TypeOf(&RendezvousMessage_OnlineRequest{}).String()
	TypeRendezvousMessageKeyExchange      = reflect.TypeOf(&RendezvousMessage_KeyExchange{}).String()
)
