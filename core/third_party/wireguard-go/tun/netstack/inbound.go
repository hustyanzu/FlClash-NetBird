package netstack

import (
	"io"
	"net"
	"net/netip"
	"sync"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

// InboundHandler opens a local connection for a peer session addressed to a
// local netstack address. network is "tcp" or "udp".
type InboundHandler func(network string, source, destination netip.AddrPort) (net.Conn, error)

var (
	inboundMu      sync.RWMutex
	inboundHandler InboundHandler
)

// SetInboundHandler installs the handler used by subsequently created nets.
func SetInboundHandler(handler InboundHandler) {
	inboundMu.Lock()
	inboundHandler = handler
	inboundMu.Unlock()
}

func getInboundHandler() InboundHandler {
	inboundMu.RLock()
	handler := inboundHandler
	inboundMu.RUnlock()
	return handler
}

func installInboundForwarders(s *stack.Stack, localAddresses []netip.Addr, handler InboundHandler) {
	tcpForwarder := tcp.NewForwarder(s, 0, 1024, func(req *tcp.ForwarderRequest) {
		id := req.ID()
		if !isLocalAddress(localAddresses, id.LocalAddress) {
			req.Complete(true)
			return
		}
		source := netip.AddrPortFrom(addressToNetip(id.RemoteAddress), id.RemotePort)
		destination := netip.AddrPortFrom(addressToNetip(id.LocalAddress), id.LocalPort)
		local, err := handler("tcp", source, destination)
		if err != nil {
			req.Complete(true)
			return
		}
		var wq waiter.Queue
		ep, tcpErr := req.CreateEndpoint(&wq)
		if tcpErr != nil {
			req.Complete(true)
			_ = local.Close()
			return
		}
		req.Complete(false)
		go proxyStream(gonet.NewTCPConn(&wq, ep), local)
	})
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tcpForwarder.HandlePacket)

	udpForwarder := udp.NewForwarder(s, func(req *udp.ForwarderRequest) bool {
		id := req.ID()
		if !isLocalAddress(localAddresses, id.LocalAddress) {
			return false
		}
		source := netip.AddrPortFrom(addressToNetip(id.RemoteAddress), id.RemotePort)
		destination := netip.AddrPortFrom(addressToNetip(id.LocalAddress), id.LocalPort)
		local, err := handler("udp", source, destination)
		if err != nil {
			return true
		}
		var wq waiter.Queue
		ep, tcpErr := req.CreateEndpoint(&wq)
		if tcpErr != nil {
			_ = local.Close()
			return true
		}
		go proxyDatagrams(gonet.NewUDPConn(&wq, ep), local)
		return true
	})
	s.SetTransportProtocolHandler(udp.ProtocolNumber, udpForwarder.HandlePacket)
}

func addressToNetip(addr tcpip.Address) netip.Addr {
	value, _ := netip.AddrFromSlice(addr.AsSlice())
	return value.Unmap()
}

func isLocalAddress(localAddresses []netip.Addr, addr tcpip.Address) bool {
	value := addressToNetip(addr)
	for _, local := range localAddresses {
		if local.Unmap() == value {
			return true
		}
	}
	return false
}

type closeWriter interface {
	CloseWrite() error
}

func proxyStream(peer, local net.Conn) {
	defer peer.Close()
	defer local.Close()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(peer, local)
		if conn, ok := peer.(closeWriter); ok {
			_ = conn.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(local, peer)
		if conn, ok := local.(closeWriter); ok {
			_ = conn.CloseWrite()
		}
	}()
	wg.Wait()
}

func proxyDatagrams(peer, local net.Conn) {
	defer peer.Close()
	defer local.Close()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		buf := make([]byte, 65535)
		for {
			n, err := peer.Read(buf)
			if err != nil {
				return
			}
			if _, err := local.Write(buf[:n]); err != nil {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		buf := make([]byte, 65535)
		for {
			n, err := local.Read(buf)
			if err != nil {
				return
			}
			if _, err := peer.Write(buf[:n]); err != nil {
				return
			}
		}
	}()
	wg.Wait()
}
