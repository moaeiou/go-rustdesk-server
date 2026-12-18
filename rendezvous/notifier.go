package rendezvous

import (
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
type pendingReply struct {
	owner  *transport.Writer
	result chan notifyResult
}
type notifier struct {
	mu      sync.Mutex
	pending map[string]*pendingReply
}

var msgNotifier = notifier{pending: make(map[string]*pendingReply)}

func (n *notifier) subscribe(addr string, owner *transport.Writer) (*pendingReply, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if old := n.pending[addr]; old != nil && old.owner == owner {
		return old, false
	}
	p := &pendingReply{owner: owner, result: make(chan notifyResult, 1)}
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
