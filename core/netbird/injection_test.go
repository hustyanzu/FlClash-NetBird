package netbird

import (
	"context"
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/rules"
	RW "github.com/metacubex/mihomo/rules/wrapper"
	"github.com/metacubex/mihomo/tunnel"
)

type testAdapter struct {
	*outbound.Base
}

func (a *testAdapter) DialContext(ctx context.Context, metadata *constant.Metadata) (constant.Conn, error) {
	return nil, constant.ErrNotSupport
}

func (a *testAdapter) ListenPacketContext(ctx context.Context, metadata *constant.Metadata) (constant.PacketConn, error) {
	return nil, constant.ErrNotSupport
}

func TestInjectedProxyAndRuleReachMihomo(t *testing.T) {
	cfg, err := config.Parse([]byte("mixed-port: 0\nrules:\n  - MATCH,DIRECT\n"))
	if err != nil {
		t.Fatal(err)
	}
	probe := &testAdapter{Base: outbound.NewBase(outbound.BaseOption{
		Name: "NETBIRD",
		Type: constant.AdapterType(999),
		UDP:  true,
	})}
	rule, err := rules.ParseRule("IP-CIDR", "100.64.0.0/10", "NETBIRD", []string{"no-resolve"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Proxies["NETBIRD"] = adapter.NewProxy(probe)
	cfg.Rules = append([]constant.Rule{RW.NewRuleWrapper(rule)}, cfg.Rules...)

	hub.ApplyConfig(cfg)
	if got := tunnel.Proxies()["NETBIRD"]; got == nil || got.Name() != "NETBIRD" {
		t.Fatal("netbird proxy was not applied")
	}
	meta := &constant.Metadata{DstIP: netip.MustParseAddr("100.64.1.1"), DstPort: 80}
	matched, _ := tunnel.Rules()[0].Match(meta, constant.RuleMatchHelper{})
	if !matched {
		t.Fatal("injected rule did not match")
	}
	if tunnel.Rules()[0].Adapter() != "NETBIRD" {
		t.Fatalf("injected rule adapter = %q", tunnel.Rules()[0].Adapter())
	}
}

func newTestBase(name string) *outbound.Base {
	return outbound.NewBase(outbound.BaseOption{
		Name: name,
		Type: constant.AdapterType(999),
		UDP:  true,
	})
}
