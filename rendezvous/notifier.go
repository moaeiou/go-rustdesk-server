package rendezvous

import (
	"bytes"
	"go-rustdesk-server/protocol"
	"go-rustdesk-server/transport"
	"google.golang.org/protobuf/reflect/protoreflect"
	"sync"
	"time"
)

// The client's three punch attempts share a TCP connection. Forward each
// attempt, but keep only one reply destination for the connection.
const signalingTimeout = 30 * time.Second

type notifyResult struct {
	Writer  *transport.Writer
	Message protoreflect.ProtoMessage
}
type udpExpectation struct {
	id, ip string
	socket []byte
}

type pendingReply struct {
	peer    *Peer
	refresh chan *transport.Writer
	udp     *udpExpectation
	owner   *transport.Writer
	result  chan notifyResult
}
type notifier struct {
	mu      sync.Mutex
	pending map[string]*pendingReply
}

var msgNotifier = notifier{pending: make(map[string]*pendingReply)}

func (n *notifier) subscribe(addr string, owner *transport.Writer) (*pendingReply, bool) {
	return n.subscribePunch(addr, owner, nil, nil)
}

func (n *notifier) subscribePunch(addr string, owner *transport.Writer, peer *Peer, udp *udpExpectation) (*pendingReply, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if old := n.pending[addr]; old != nil && old.owner == owner {
		return old, false
	}
	p := &pendingReply{udp: udp, owner: owner, result: make(chan notifyResult, 1)}
	if peer != nil {
		p.peer = peer
		p.refresh = make(chan *transport.Writer, 1)
	}
	n.pending[addr] = p
	return p, true
}
func (n *notifier) cancel(addr string, p *pendingReply) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.pending[addr] == p {
		delete(n.pending, addr)
	}
}
func (n *notifier) publish(addr string, writer *transport.Writer, message protoreflect.ProtoMessage) {
	n.mu.Lock()
	p := n.pending[addr]
	if p != nil {
		delete(n.pending, addr)
	}
	n.mu.Unlock()
	if p == nil {
		transport.Warn("Unmatched rendezvous reply requester=%s type=%T", addr, message)
		return
	}
	p.result <- notifyResult{writer, message}
}

// A UDP reply may complete only a TCP-originated punch that negotiated UDP.
// The peer uses a new source port, so match its registered IP, ID and echoed socket.
func (n *notifier) publishUDP(addr, ip string, writer *transport.Writer, sent *protocol.PunchHoleSent) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	p := n.pending[addr]
	if p == nil || p.udp == nil || p.udp.ip != ip || p.udp.id != sent.Id || !bytes.Equal(p.udp.socket, sent.SocketAddr) {
		return false
	}
	delete(n.pending, addr)
	p.result <- notifyResult{Writer: writer, Message: sent}
	return true
}

// A successful RegisterPk can restore the peer's UDP route between client retries.
// Wake only the pending exchanges for the same identity and IP. A different IP
// needs a new route decision. Ordinary heartbeats never trigger a resend.
func (n *notifier) registered(peer *Peer, writer *transport.Writer) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, p := range n.pending {
		old := p.peer
		if old == nil || old.ID != peer.ID || old.IP != peer.IP || old.UUID != peer.UUID ||
			len(old.PK) == 0 || !bytes.Equal(old.PK, peer.PK) {
			continue
		}
		p.refresh <- writer
		p.peer = nil // At most one resend per pending request.
	}
}
