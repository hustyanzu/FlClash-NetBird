package netbird

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	wgnetstack "github.com/netbirdio/wireguard-go/tun/netstack"
)

var (
	inboundAuthorizerMu sync.RWMutex
	inboundAuthorizer   func(protocol int, local, remote string) bool
)

// SetInboundAuthorizer installs the permission check run after a loopback
// connection is opened for an inbound peer session. local is the local service
// endpoint and remote is the peer-facing side of the loopback connection.
func SetInboundAuthorizer(authorizer func(protocol int, local, remote string) bool) {
	inboundAuthorizerMu.Lock()
	inboundAuthorizer = authorizer
	inboundAuthorizerMu.Unlock()
}

func init() {
	wgnetstack.SetInboundHandler(forwardInbound)
}

func forwardInbound(network string, _, destination netip.AddrPort) (net.Conn, error) {
	if destination.Port() == 0 {
		return nil, fmt.Errorf("netbird: inbound destination has no port")
	}
	var protocol int
	switch network {
	case "tcp", "tcp4", "tcp6":
		network = "tcp"
		protocol = 6
	case "udp", "udp4", "udp6":
		network = "udp"
		protocol = 17
	default:
		return nil, fmt.Errorf("netbird: unsupported inbound network %q", network)
	}
	targets := loopbackTargets(destination)
	var lastErr error
	for _, target := range targets {
		dialer := net.Dialer{Timeout: 5 * time.Second}
		conn, err := dialer.Dial(network, target)
		if err != nil {
			lastErr = err
			continue
		}
		if !allowInbound(protocol, conn) {
			_ = conn.Close()
			lastErr = fmt.Errorf("netbird: inbound connection to port %d is not allowed", destination.Port())
			continue
		}
		return conn, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("netbird: inbound connection to port %d failed", destination.Port())
	}
	return nil, lastErr
}

func loopbackTargets(destination netip.AddrPort) []string {
	port := strconv.Itoa(int(destination.Port()))
	if destination.Addr().Is6() {
		return []string{
			net.JoinHostPort("::1", port),
			net.JoinHostPort("127.0.0.1", port),
		}
	}
	return []string{
		net.JoinHostPort("127.0.0.1", port),
		net.JoinHostPort("::1", port),
	}
}

func allowInbound(protocol int, conn net.Conn) bool {
	inboundAuthorizerMu.RLock()
	authorizer := inboundAuthorizer
	inboundAuthorizerMu.RUnlock()
	if authorizer == nil {
		return false
	}
	return authorizer(protocol, conn.RemoteAddr().String(), conn.LocalAddr().String())
}
