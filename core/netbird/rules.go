package netbird

import (
	"fmt"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/rules"
	RW "github.com/metacubex/mihomo/rules/wrapper"
)

func BuildRules(targets Targets, proxyName string) ([]C.Rule, error) {
	if proxyName == "" {
		return nil, fmt.Errorf("netbird: rule proxy name is required")
	}
	targets = targets.Normalize()
	injected := make([]C.Rule, 0, len(targets.ExactDomains)+len(targets.Domains)+len(targets.Prefixes))
	for _, domain := range targets.ExactDomains {
		rule, err := buildRule("DOMAIN", domain, proxyName)
		if err != nil {
			return nil, err
		}
		injected = append(injected, rule)
	}
	for _, domain := range targets.Domains {
		rule, err := buildRule("DOMAIN-SUFFIX", domain, proxyName)
		if err != nil {
			return nil, err
		}
		injected = append(injected, rule)
	}
	for _, prefix := range targets.Prefixes {
		ruleType := "IP-CIDR"
		if prefix.Addr().Is6() {
			ruleType = "IP-CIDR6"
		}
		rule, err := buildRule(ruleType, prefix.String(), proxyName)
		if err != nil {
			return nil, err
		}
		injected = append(injected, rule)
	}
	return injected, nil
}

func buildRule(ruleType, payload, proxyName string) (C.Rule, error) {
	var params []string
	if ruleType == "IP-CIDR" || ruleType == "IP-CIDR6" {
		params = []string{"no-resolve"}
	}
	rule, err := rules.ParseRule(ruleType, payload, proxyName, params, nil)
	if err != nil {
		return nil, fmt.Errorf("netbird: build rule %s,%s: %w", ruleType, payload, err)
	}
	return RW.NewRuleWrapper(rule), nil
}

func InjectConfig(cfg *config.Config, proxyName string, proxy C.Proxy, targets Targets) ([]C.Rule, error) {
	injected, err := BuildRules(targets, proxyName)
	if err != nil {
		return nil, err
	}
	if cfg.Proxies == nil {
		cfg.Proxies = make(map[string]C.Proxy)
	}
	cfg.Proxies[proxyName] = proxy
	rulesWithInjected := make([]C.Rule, 0, len(injected)+len(cfg.Rules))
	rulesWithInjected = append(rulesWithInjected, injected...)
	rulesWithInjected = append(rulesWithInjected, cfg.Rules...)
	cfg.Rules = rulesWithInjected
	return injected, nil
}

func StripRules(current []C.Rule, injected []C.Rule) ([]C.Rule, bool) {
	if len(injected) == 0 {
		return current, true
	}
	if len(current) < len(injected) {
		return current, false
	}
	for i := range injected {
		if current[i] != injected[i] {
			return current, false
		}
	}
	return current[len(injected):], true
}
