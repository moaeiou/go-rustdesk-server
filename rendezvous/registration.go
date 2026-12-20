package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"sync"
	"time"
)

var (
	memoryPeerMap sync.Map
)

func RendezvousMessageRegisterPeer(req *protocol.RegisterPeer, writer *transport.Writer) *protocol.RegisterPeerResponse {
	response := &protocol.RegisterPeerResponse{}
	if !protocol.ValidPeerID(req.GetId()) {
		transport.Warn("reject invalid peer id of length %d from %s", len(req.GetId()), writer.GetAddrStr())
		return response
	}
	value, found := memoryPeerMap.Load(req.GetId())
	if !found {
		response.RequestPk = true
		return response
	}
	peer := value.(*Peer)
	oldWriter, err := transport.GetWriter(req.GetId(), transport.UDP)
	changed := err != nil || oldWriter.GetAddrStr() != writer.GetAddrStr()
	now := time.Now()
	response.RequestPk = len(peer.PK) == 0 || changed
	updated := *peer
	updated.LastRegTime = &now
	if changed {
		updated.IP = writer.GetAddr().GetIP()
	}
	publishRegistration(&updated, writer)
	return response
}

func RendezvousMessageRegisterPk(req *protocol.RegisterPk, writer *transport.Writer) *protocol.RegisterPkResponse {
	response := &protocol.RegisterPkResponse{Result: protocol.RegisterPkResponse_SERVER_ERROR}
	if len(req.GetId()) < 6 || !protocol.ValidPeerID(req.GetId()) {
		transport.Warn("reject invalid peer id of length %d from %s", len(req.GetId()), writer.GetAddrStr())
		response.Result = protocol.RegisterPkResponse_UUID_MISMATCH
		return response
	}
	lookupID, changing := req.GetId(), req.GetOldId() != ""
	if changing {
		lookupID = req.GetOldId()
	}
	peer := findPeer(lookupID, string(req.GetUuid()))
	if peer != nil && !changing {
		if peer.UUID != string(req.GetUuid()) {
			response.Result = protocol.RegisterPkResponse_ID_EXISTS
			return response
		}
		if string(peer.PK) != string(req.GetPk()) {
			if peer.IP != writer.GetAddr().GetIP() {
				response.Result = protocol.RegisterPkResponse_UUID_MISMATCH
				return response
			}
			changing = true
		}
		response.Result = protocol.RegisterPkResponse_OK
	}
	if peer != nil && !changing && peer.ID != req.Id {
		response.Result = protocol.RegisterPkResponse_ID_EXISTS
		return response
	}
	now := time.Now()
	ip := writer.GetAddr().GetIP()
	dirty := peer == nil || changing || peer.IP != ip
	updated := Peer{}
	if peer != nil {
		updated = *peer
	}
	updated.ID = req.Id
	updated.IP = ip
	updated.LastRegTime = &now
	updated.UUID = string(req.Uuid)
	updated.PK = req.Pk
	if lookupID != req.Id {
		memoryPeerMap.Delete(lookupID)
	}
	publishRegistration(&updated, writer)
	if peer != nil && !changing {
		msgNotifier.registered(&updated, writer)
	}
	response.Result = protocol.RegisterPkResponse_OK
	if dirty {
		if err := savePeers(); err != nil {
			transport.Error("save peers: %v", err)
		}
	}
	return response
}

func findPeer(id, uuid string) *Peer {
	if value, found := memoryPeerMap.Load(id); found {
		return value.(*Peer)
	}
	var result *Peer
	memoryPeerMap.Range(func(_, value interface{}) bool {
		peer := value.(*Peer)
		if peer.UUID == uuid {
			result = peer
			return false
		}
		return true
	})
	return result
}

// Registration runs serially on the UDP reader. Refresh the live route even
// when the public key and persisted peer record have not changed.
func publishRegistration(peer *Peer, writer *transport.Writer) {
	startup := peer.startup
	peer.startup = nil
	memoryPeerMap.Store(peer.ID, peer)
	writer.SetKey(peer.ID)
	if startup != nil {
		close(startup.ready)
		transport.Info("Restored UDP registration id=%s", peer.ID)
	}
}
