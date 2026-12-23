package transport

import (
	"context"
	"net"
	"strconv"
	"sync"
)

const (
	tcp = "tcp"
	udp = "udp"
	TCP = tcp
	UDP = udp
)

var (
	PortHTTPAPI, PortNAT, PortSignal, PortRelay, PortWS, PortWebAPI int
)

type monitor struct {
	network     string
	addr        string
	listen      net.Listener
	conn        *net.UDPConn
	call        func([]byte, *Writer)
	relay       bool
	listenPort  int
	connections sync.Map
}

func NewMonitor(relay bool, network, addr string, call func([]byte, *Writer)) *monitor {
	port := 0
	if _, portString, err := net.SplitHostPort(addr); err == nil {
		if parsed, err := strconv.Atoi(portString); err == nil {
			port = parsed
		}
	}
	return &monitor{network: network, addr: addr, call: call, relay: relay, listenPort: port}
}

func (m *monitor) Run(ctx context.Context) error {
	if m.network == "ws" {
		return m.startWebSocket(ctx)
	}
	if m.network == udp {
		return m.startUDP(ctx)
	}
	return m.startTCP(ctx)
}
