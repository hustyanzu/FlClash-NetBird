package netbird

import (
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/tunnel"
)

func TestBuildRulesOrderAndTargets(t *testing.T) {
	targets := Targets{
		Prefixes:     []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")},
		Domains:      []string{"internal.test"},
		ExactDomains: []string{"peer.netbird.test"},
	}
	rules, err := BuildRules(targets, ProxyName)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("built %d rules", len(rules))
	}
	want := []struct {
		ruleType string
		payload  string
	}{
		{"Domain", "peer.netbird.test"},
		{"DomainSuffix", "internal.test"},
		{"IPCIDR", "100.64.0.0/10"},
	}
	for i, item := range want {
		if got := rules[i].RuleType().String(); got != item.ruleType {
			t.Fatalf("rule %d type = %s, want %s", i, got, item.ruleType)
		}
		if got := rules[i].Payload(); got != item.payload {
			t.Fatalf("rule %d payload = %s, want %s", i, got, item.payload)
		}
		if got := rules[i].Adapter(); got != ProxyName {
			t.Fatalf("rule %d adapter = %s", i, got)
		}
	}
}

func TestInjectConfigPrependsRulesAndStrips(t *testing.T) {
	cfg, err := config.Parse([]byte("mixed-port: 0\nrules:\n  - DOMAIN-SUFFIX,example.com,DIRECT\n  - MATCH,REJECT\n"))
	if err != nil {
		t.Fatal(err)
	}
	fake := &testAdapter{Base: newTestBase(ProxyName)}
	proxy := adapter.NewProxy(fake)
	targets := Targets{
		Prefixes: []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")},
		Domains:  []string{"internal.test"},
	}
	injected, err := InjectConfig(cfg, ProxyName, proxy, targets)
	if err != nil {
		t.Fatal(err)
	}
	if len(injected) != 2 || len(cfg.Rules) != 4 {
		t.Fatalf("injected=%d rules=%d", len(injected), len(cfg.Rules))
	}
	if cfg.Proxies[ProxyName] != proxy {
		t.Fatal("netbird proxy not injected")
	}
	base, ok := StripRules(cfg.Rules, injected)
	if !ok || len(base) != 2 {
		t.Fatalf("strip ok=%v base=%d", ok, len(base))
	}
	if _, ok := StripRules(base, injected); ok {
		t.Fatal("strip must fail when injected prefix is absent")
	}
}

func TestInjectedRulesWinBeforeSubscriptionRules(t *testing.T) {
	cfg, err := config.Parse([]byte("mixed-port: 0\nrules:\n  - DOMAIN-SUFFIX,example.com,DIRECT\n  - MATCH,REJECT\n"))
	if err != nil {
		t.Fatal(err)
	}
	proxy := adapter.NewProxy(NewOutbound(ProxyName, nil, nil))
	targets := Targets{
		Prefixes:     []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")},
		Domains:      []string{"internal.test"},
		ExactDomains: []string{"peer.netbird.test"},
	}
	if _, err := InjectConfig(cfg, ProxyName, proxy, targets); err != nil {
		t.Fatal(err)
	}
	hub.ApplyConfig(cfg)

	cases := []struct {
		metadata constant.Metadata
		want     string
	}{
		{constant.Metadata{Host: "svc.internal.test", DstPort: 80}, ProxyName},
		{constant.Metadata{Host: "peer.netbird.test", DstPort: 443}, ProxyName},
		{constant.Metadata{DstIP: netip.MustParseAddr("100.64.1.2"), DstPort: 80}, ProxyName},
		{constant.Metadata{Host: "other.example.com", DstPort: 443}, "DIRECT"},
		{constant.Metadata{Host: "unmatched.test", DstPort: 443}, "REJECT"},
	}
	for _, item := range cases {
		resolved, err := tunnel.ResolveRoute(&item.metadata)
		if err != nil {
			t.Fatalf("resolve %v: %v", item.metadata.String(), err)
		}
		if got := resolved.Name(); got != item.want {
			t.Fatalf("route for %v = %s, want %s", item.metadata.String(), got, item.want)
		}
	}
}
