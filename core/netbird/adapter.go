package netbird

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
)

const (
	ProxyName   = "NETBIRD"
	adapterType = C.AdapterType(999)
)

type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

type Outbound struct {
	*outbound.Base
	dialer  Dialer
	onReset func()
}

func NewOutbound(name string, dialer Dialer, onReset func()) *Outbound {
	return &Outbound{
		Base: outbound.NewBase(outbound.BaseOption{
			Name: name,
			Addr: "netbird",
			Type: adapterType,
			UDP:  true,
		}),
		dialer:  dialer,
		onReset: onReset,
	}
}

func (o *Outbound) TypeName() string {
	return "NetBird"
}

func (o *Outbound) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	if o.dialer == nil {
		return nil, fmt.Errorf("netbird outbound is not configured")
	}
	if metadata == nil || metadata.RemoteAddress() == "" {
		return nil, fmt.Errorf("netbird outbound: missing destination")
	}
	conn, err := o.dialer.DialContext(ctx, "tcp", metadata.RemoteAddress())
	if err != nil {
		return nil, err
	}
	return outbound.NewConn(conn, o), nil
}

func (o *Outbound) ListenPacketContext(ctx context.Context, metadata *C.Metadata) (C.PacketConn, error) {
	if o.dialer == nil {
		return nil, fmt.Errorf("netbird outbound is not configured")
	}
	if metadata == nil || metadata.RemoteAddress() == "" {
		return nil, fmt.Errorf("netbird outbound: missing destination")
	}
	conn, err := o.dialer.DialContext(ctx, "udp", metadata.RemoteAddress())
	if err != nil {
		return nil, err
	}
	pc := &connectedPacketConn{
		conn:   conn,
		remote: packetAddr{network: "udp", address: metadata.RemoteAddress()},
	}
	return outbound.NewPacketConn(pc, o), nil
}

func (o *Outbound) ResolveUDP(context.Context, *C.Metadata) error {
	return nil
}

func (o *Outbound) ResetNetwork() {
	if o.onReset != nil {
		o.onReset()
	}
}

type packetAddr struct {
	network string
	address string
}

func (a packetAddr) Network() string { return a.network }
func (a packetAddr) String() string  { return a.address }

type connectedPacketConn struct {
	conn   net.Conn
	remote net.Addr
}

func (c *connectedPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	n, err := c.conn.Read(p)
	if err != nil {
		return n, nil, err
	}
	return n, c.RemoteAddr(), nil
}

func (c *connectedPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	return c.conn.Write(p)
}

func (c *connectedPacketConn) Close() error                       { return c.conn.Close() }
func (c *connectedPacketConn) LocalAddr() net.Addr                { return c.conn.LocalAddr() }
func (c *connectedPacketConn) RemoteAddr() net.Addr               { return c.remote }
func (c *connectedPacketConn) SetDeadline(t time.Time) error      { return c.conn.SetDeadline(t) }
func (c *connectedPacketConn) SetReadDeadline(t time.Time) error  { return c.conn.SetReadDeadline(t) }
func (c *connectedPacketConn) SetWriteDeadline(t time.Time) error { return c.conn.SetWriteDeadline(t) }
