package transport

import (
	"net"
	"strconv"
)

type Addr struct {
	ip   string
	port uint32
}

func (a *Addr) GetIP() string        { return a.ip }
func (a *Addr) GetPort() uint32      { return a.port }
func (a *Addr) Parsing(value string) { ip, port := GetHostPort(value); a.ip, a.port = ip, uint32(port) }

func (w *Writer) GetAddrStr() string {
	if w.reportedAddr != "" {
		return w.reportedAddr
	}
	if w._type == udp {
		return w.addr.String()
	}
	if w._type == tcp {
		return w.tConn.RemoteAddr().String()
	}
	return ""
}

func (w *Writer) GetAddr() *Addr { address := &Addr{}; address.Parsing(w.GetAddrStr()); return address }

func GetHostPort(addr string) (string, uint64) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return "", 0
	}
	p, _ := strconv.ParseUint(portStr, 10, 32)
	return host, p
}
