package transport

import (
	"errors"
	"google.golang.org/protobuf/proto"
)

func (w *Writer) SendMsg(message proto.Message) error {
	if message == nil || !message.ProtoReflect().IsValid() {
		err := errors.New("empty protocol message")
		Error("send failed to %s: %v", w.GetAddrStr(), err)
		return err
	}
	payload, err := proto.Marshal(message)
	if err == nil {
		_, err = w.Write(payload)
	}
	if err != nil {
		Error("send %T to %s %s failed: %v", message, w.Type(), w.GetAddrStr(), err)
	} else {
		Debug("Sent %T to %s %s", message, w.Type(), w.GetAddrStr())
	}
	return err
}
