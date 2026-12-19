package netbird

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type fakeDialer struct {
	network string
	address string
	conn    net.Conn
	err     error
}

func (d *fakeDialer) DialContext(_ context.Context, network, address string) (net.Conn, error) {
	d.network = network
	d.address = address
	if d.err != nil {
		return nil, d.err
	}
	return d.conn, nil
}

func TestOutboundDialContextUsesManagerDialer(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	dialer := &fakeDialer{conn: client}
	outbound := NewOutbound(ProxyName, dialer, nil)
	conn, err := outbound.DialContext(context.Background(), &C.Metadata{Host: "peer.internal", DstPort: 443})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if dialer.network != "tcp" || dialer.address != "peer.internal:443" {
		t.Fatalf("dialed %s %s", dialer.network, dialer.address)
	}
	if chains := conn.Chains(); len(chains) != 1 || chains[0] != ProxyName {
		t.Fatalf("chains = %v", chains)
	}
	go func() { _, _ = server.Write([]byte("ok")) }()
	buf := make([]byte, 2)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "ok" {
		t.Fatalf("read %q err=%v", buf, err)
	}
}

func TestOutboundListenPacketContext(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	dialer := &fakeDialer{conn: client}
	outbound := NewOutbound(ProxyName, dialer, nil)
	metadata := &C.Metadata{Host: "dns.internal", DstPort: 53}
	pc, err := outbound.ListenPacketContext(context.Background(), metadata)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if dialer.network != "udp" || dialer.address != "dns.internal:53" {
		t.Fatalf("dialed %s %s", dialer.network, dialer.address)
	}
	if err := pc.ResolveUDP(context.Background(), metadata); err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, 4)
		n, _ := server.Read(buf)
		_, _ = server.Write(buf[:n])
	}()
	if _, err := pc.WriteTo([]byte("ping"), nil); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	n, addr, err := pc.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "ping" || addr.String() != "dns.internal:53" {
		t.Fatalf("read %q from %v err=%v", buf[:n], addr, err)
	}
}

func TestOutboundDoesNotFallBack(t *testing.T) {
	wantErr := errors.New("dial failed")
	outbound := NewOutbound(ProxyName, &fakeDialer{err: wantErr}, nil)
	if _, err := outbound.DialContext(context.Background(), &C.Metadata{Host: "peer.internal", DstPort: 443}); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v", err)
	}
	if _, err := NewOutbound(ProxyName, nil, nil).DialContext(context.Background(), &C.Metadata{DstIP: netip.MustParseAddr("100.64.0.1"), DstPort: 80}); err == nil {
		t.Fatal("expected error without dialer")
	}
}
