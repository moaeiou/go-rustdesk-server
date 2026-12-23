package rendezvous

import (
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"net/netip"
	"sync"
	"time"
)

var (
	memoryPeerMap     sync.Map
	registrationMu    sync.Mutex
	ipRegistrations   = make(map[string]*ipRegistration)
	peerRegistrations = make(map[string]*peerRegistration)
)

const (
	registrationAttemptWindow  = 60 * time.Second
	registrationDistinctWindow = 24 * time.Hour
	maxRegistrationAttempts    = 30
	maxDistinctIDs             = 300
	peerRegistrationWindow     = 6 * time.Second
	maxPeerRegistrations       = 2
)

type ipRegistration struct {
	attempts    int
	attemptedAt time.Time
	distinct    map[string]struct{}
	distinctAt  time.Time
}

type peerRegistration struct {
	attempts    int
	attemptedAt time.Time
}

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
	now := time.Now()
	newIP := writer.GetAddr().GetIP()
	ipChanged := peer.IP != newIP
	if addr, err := netip.ParseAddr(newIP); err == nil && addr.IsLoopback() {
		ipChanged = false
	}
	response.RequestPk = len(peer.PK) == 0 || ipChanged
	if response.RequestPk {
		return response
	}
	updated := *peer
	updated.LastRegTime = &now
	publishRegistration(&updated, writer)
	return response
}

func RendezvousMessageRegisterPk(req *protocol.RegisterPk, writer *transport.Writer) *protocol.RegisterPkResponse {
	response := &protocol.RegisterPkResponse{Result: protocol.RegisterPkResponse_SERVER_ERROR}
	if len(req.GetUuid()) == 0 || len(req.GetPk()) == 0 {
		return nil
	}
	if len(req.GetId()) < 6 || !protocol.ValidPeerID(req.GetId()) {
		transport.Warn("reject invalid peer id of length %d from %s", len(req.GetId()), writer.GetAddrStr())
		response.Result = protocol.RegisterPkResponse_UUID_MISMATCH
		return response
	}
	if !registrationAllowed(writer.GetAddr().GetIP(), req.GetId()) {
		response.Result = protocol.RegisterPkResponse_TOO_FREQUENT
		return response
	}
	peer := findPeer(req.GetId())
	changing := false
	if peer != nil && !changing {
		if peer.UUID != string(req.GetUuid()) {
			response.Result = protocol.RegisterPkResponse_UUID_MISMATCH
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

func findPeer(id string) *Peer {
	if value, found := memoryPeerMap.Load(id); found {
		return value.(*Peer)
	}
	return nil
}

func registrationAllowed(ip, id string) bool {
	registrationMu.Lock()
	defer registrationMu.Unlock()
	now := time.Now()
	ipEntry := ipRegistrations[ip]
	if ipEntry == nil {
		ipEntry = &ipRegistration{distinct: make(map[string]struct{}), attemptedAt: now, distinctAt: now}
		ipRegistrations[ip] = ipEntry
	}
	if now.Sub(ipEntry.attemptedAt) > registrationAttemptWindow {
		ipEntry.attempts = 0
		ipEntry.attemptedAt = now
	}
	if ipEntry.attempts > maxRegistrationAttempts {
		return false
	}
	ipEntry.attempts++
	if now.Sub(ipEntry.distinctAt) > registrationDistinctWindow {
		ipEntry.distinct = make(map[string]struct{})
		ipEntry.distinctAt = now
	}
	if _, found := ipEntry.distinct[id]; !found {
		if len(ipEntry.distinct) > maxDistinctIDs {
			return false
		}
		ipEntry.distinct[id] = struct{}{}
	}
	peerEntry := peerRegistrations[id]
	if peerEntry == nil {
		peerEntry = &peerRegistration{attemptedAt: now}
		peerRegistrations[id] = peerEntry
	}
	if now.Sub(peerEntry.attemptedAt) > peerRegistrationWindow {
		peerEntry.attempts = 0
		peerEntry.attemptedAt = now
	}
	if peerEntry.attempts > maxPeerRegistrations {
		return false
	}
	peerEntry.attempts++
	return true
}

// Registration runs serially on the UDP reader. Refresh the live route even
// when the public key and persisted peer record have not changed.
func publishRegistration(peer *Peer, writer *transport.Writer) {
	memoryPeerMap.Store(peer.ID, peer)
	writer.SetKey(peer.ID)
}
