package core

import (
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"core/netbird"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/tunnel"
)

func setupNetBirdTestRuntime(t *testing.T) *netBirdRuntime {
	t.Helper()
	home := t.TempDir()
	previousHome := constant.Path.HomeDir()
	constant.SetHomeDir(home)
	previousRuntime := netbirdRuntime
	runtime := newNetBirdRuntime()
	netbirdRuntime = runtime
	runtime.loadSettings()
	t.Cleanup(func() {
		shutdownNetBird()
		netbirdRuntime = previousRuntime
		constant.SetHomeDir(previousHome)
	})
	return runtime
}

func TestNetBirdSetupRejectsMissingKeyAndInvalidURL(t *testing.T) {
	setupNetBirdTestRuntime(t)

	err := handleNetBirdSetup(&NetBirdParams{Enabled: true})
	var methodErr *MethodError
	if !errors.As(err, &methodErr) || methodErr.Code != "netbird_setup_key_required" {
		t.Fatalf("missing key = %v", err)
	}
	if _, statErr := os.Stat(netBirdSettingsPath()); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("settings written on rejected setup: %v", statErr)
	}

	err = handleNetBirdSetup(&NetBirdParams{Enabled: true, SetupKey: "key", ManagementURL: "ftp://bad"})
	if !errors.As(err, &methodErr) || methodErr.Code != "netbird_invalid_url" {
		t.Fatalf("bad url = %v", err)
	}
}

func TestNetBirdSetupPersistsSettingsWithoutSetupKey(t *testing.T) {
	setupNetBirdTestRuntime(t)

	if err := handleNetBirdSetup(&NetBirdParams{
		Enabled:       false,
		ManagementURL: "https://mgm.example.test",
		DeviceName:    "laptop",
		SetupKey:      "SECRET-SETUP-KEY",
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(netBirdSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SECRET-SETUP-KEY") || strings.Contains(string(data), "setup-key") {
		t.Fatalf("settings leaked setup key: %s", data)
	}
	status := handleGetNetBirdStatus()
	if !status.Configured || status.Enabled || status.Running {
		t.Fatalf("status = %+v", status)
	}
	if status.ManagementURL != "https://mgm.example.test" || status.DeviceName != "laptop" {
		t.Fatalf("status fields = %+v", status)
	}
}

func TestRefreshNetBirdInjectionUpdatesAndRemovesRules(t *testing.T) {
	runtime := setupNetBirdTestRuntime(t)
	withCurrentConfig(t, nil)
	keepTunnel(t)
	previousRules := netbirdInjectedRules
	previousTargets := netbirdInjectedTargets
	previousProxy := netbirdProxyInjected
	t.Cleanup(func() {
		netbirdInjectedRules = previousRules
		netbirdInjectedTargets = previousTargets
		netbirdProxyInjected = previousProxy
	})

	cfg, err := config.Parse([]byte("mixed-port: 0\nrules:\n  - DOMAIN-SUFFIX,example.com,DIRECT\n  - MATCH,REJECT\n"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.mu.Lock()
	runtime.configured = true
	runtime.params = NetBirdParams{Enabled: true, DeviceName: "dev"}
	runtime.lastStatus.Targets = netbird.Targets{
		Prefixes: []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")},
		Domains:  []string{"internal.test"},
	}
	runtime.mu.Unlock()
	status := handleGetNetBirdStatus()
	if len(status.TargetPrefixes) != 1 || status.TargetPrefixes[0] != netip.MustParsePrefix("100.64.0.0/10") {
		t.Fatalf("target prefixes = %v", status.TargetPrefixes)
	}
	runtime.injectIntoConfig(cfg)
	currentConfig = cfg
	hub.ApplyConfig(cfg)

	if tunnel.Proxies()[netbird.ProxyName] == nil {
		t.Fatal("netbird proxy missing")
	}
	if got := tunnel.Rules()[0].Adapter(); got != netbird.ProxyName {
		t.Fatalf("first rule adapter = %s", got)
	}
	if resolved, err := tunnel.ResolveRoute(&constant.Metadata{DstIP: netip.MustParseAddr("100.64.1.1"), DstPort: 80}); err != nil || resolved.Name() != netbird.ProxyName {
		t.Fatalf("old target route = %v err=%v", resolved, err)
	}
	beforeEpoch, beforeVersion := routeStamp()
	refreshNetBirdInjection()
	if epoch, version := routeStamp(); epoch != beforeEpoch || version != beforeVersion {
		t.Fatalf("unchanged targets bumped route: epoch %d->%d version %d->%d", beforeEpoch, epoch, beforeVersion, version)
	}

	runtime.mu.Lock()
	runtime.lastStatus.Targets = netbird.Targets{
		Prefixes: []netip.Prefix{netip.MustParsePrefix("10.99.0.0/16")},
	}
	runtime.mu.Unlock()
	refreshNetBirdInjection()

	if resolved, err := tunnel.ResolveRoute(&constant.Metadata{DstIP: netip.MustParseAddr("10.99.1.1"), DstPort: 80}); err != nil || resolved.Name() != netbird.ProxyName {
		t.Fatalf("new target route = %v err=%v", resolved, err)
	}
	if resolved, err := tunnel.ResolveRoute(&constant.Metadata{DstIP: netip.MustParseAddr("100.64.1.1"), DstPort: 80}); err != nil || resolved.Name() != "REJECT" {
		t.Fatalf("removed target route = %v err=%v", resolved, err)
	}
	if len(tunnel.Rules()) != 3 {
		t.Fatalf("rules = %d, want injected+base", len(tunnel.Rules()))
	}

	runtime.mu.Lock()
	runtime.params.Enabled = false
	runtime.mu.Unlock()
	refreshNetBirdInjection()

	if tunnel.Proxies()[netbird.ProxyName] != nil {
		t.Fatal("netbird proxy still present after disable")
	}
	rules := tunnel.Rules()
	if len(rules) != 2 || rules[0].Adapter() != "DIRECT" || rules[1].Adapter() != "REJECT" {
		t.Fatalf("rules after disable = %d", len(rules))
	}
}

func TestNetBirdShutdownDoesNotStartManager(t *testing.T) {
	runtime := newNetBirdRuntime()
	runtime.mu.Lock()
	runtime.configured = true
	runtime.params = NetBirdParams{Enabled: true, SetupKey: "key"}
	runtime.closed = true
	runtime.mu.Unlock()
	if wait := runtime.reconcile(); wait != -1 {
		t.Fatalf("closed runtime wait = %v", wait)
	}
	runtime.mu.Lock()
	running := runtime.manager != nil || runtime.starting
	runtime.mu.Unlock()
	if running {
		t.Fatal("closed runtime started a manager")
	}
}

func TestNetBirdInboundSettingDefaultsAndPersists(t *testing.T) {
	runtime := setupNetBirdTestRuntime(t)
	if err := os.MkdirAll(netBirdStateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(netBirdSettingsPath(), []byte(`{"enabled":false,"management-url":"","device-name":"box"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime.loadSettings()
	runtime.mu.Lock()
	legacyInbound := runtime.params.Inbound
	runtime.mu.Unlock()
	if !legacyInbound {
		t.Fatal("legacy settings must default inbound to enabled")
	}
	runtime.mu.Lock()
	runtime.configured = true
	runtime.params.Enabled = true
	runtime.mu.Unlock()
	if !runtime.inboundEnabled() {
		t.Fatal("enabled inbound setting must allow inbound")
	}
	runtime.mu.Lock()
	runtime.params.Inbound = false
	runtime.mu.Unlock()
	if runtime.inboundEnabled() {
		t.Fatal("disabled inbound setting must deny inbound")
	}

	if err := handleNetBirdSetup(&NetBirdParams{Enabled: false, Inbound: false}); err != nil {
		t.Fatal(err)
	}
	reloaded := newNetBirdRuntime()
	reloaded.loadSettings()
	reloaded.mu.Lock()
	persistedInbound := reloaded.params.Inbound
	reloaded.mu.Unlock()
	if persistedInbound {
		t.Fatal("disabled inbound setting was not persisted")
	}
}

func TestNetBirdClearRemovesIdentityAndDisables(t *testing.T) {
	runtime := setupNetBirdTestRuntime(t)
	if err := os.MkdirAll(netBirdStateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(netBirdStateDir(), "config.json"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(netBirdStateDir(), "state.json"), []byte("state"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := handleNetBirdSetup(&NetBirdParams{
		Enabled:       false,
		ManagementURL: "https://mgm.example.test",
		DeviceName:    "box",
		Inbound:       true,
	}); err != nil {
		t.Fatal(err)
	}
	runtime.mu.Lock()
	runtime.params.Enabled = true
	runtime.params.SetupKey = "secret-key"
	runtime.lastStatus = netbird.Status{Running: true, Connected: true, Targets: netbird.Targets{
		Prefixes: []netip.Prefix{netip.MustParsePrefix("10.10.0.0/16")},
	}}
	runtime.lastTargets = runtime.lastStatus.Targets
	runtime.mu.Unlock()
	if !handleGetNetBirdStatus().HasIdentity {
		t.Fatal("identity must be reported before clear")
	}
	if err := runtime.clear(); err != nil {
		t.Fatal(err)
	}
	status := handleGetNetBirdStatus()
	if status.Enabled || status.Running || status.Connected || status.HasIdentity || len(status.TargetPrefixes) != 0 || status.Error != "" {
		t.Fatalf("status after clear = %+v", status)
	}
	if status.ManagementURL != "https://mgm.example.test" || status.DeviceName != "box" {
		t.Fatalf("preferences changed by clear: %+v", status)
	}
	if _, err := os.Stat(filepath.Join(netBirdStateDir(), "config.json")); !os.IsNotExist(err) {
		t.Fatalf("config.json remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(netBirdStateDir(), "state.json")); !os.IsNotExist(err) {
		t.Fatalf("state.json remains: %v", err)
	}
	data, err := os.ReadFile(netBirdSettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var settings netBirdSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Enabled || settings.ManagementURL != "https://mgm.example.test" || settings.DeviceName != "box" || !settings.inboundEnabled() {
		t.Fatalf("settings after clear = %+v", settings)
	}
	if err := runtime.clear(); err != nil {
		t.Fatalf("idempotent clear: %v", err)
	}
}

func TestNetBirdSettingsSurviveReload(t *testing.T) {
	runtime := setupNetBirdTestRuntime(t)
	if err := os.MkdirAll(netBirdStateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(netBirdSettingsPath(), []byte(`{"enabled":true,"management-url":"https://mgm.example.test","device-name":"box"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime.loadSettings()
	status := handleGetNetBirdStatus()
	if !status.Configured || !status.Enabled || status.ManagementURL != "https://mgm.example.test" || status.DeviceName != "box" {
		t.Fatalf("status = %+v", status)
	}
}

func TestApplyConfigInjectsNetBirdRules(t *testing.T) {
	runtime := setupNetBirdTestRuntime(t)
	withCurrentConfig(t, nil)
	keepTunnel(t)
	previousRules := netbirdInjectedRules
	previousTargets := netbirdInjectedTargets
	previousProxy := netbirdProxyInjected
	t.Cleanup(func() {
		netbirdInjectedRules = previousRules
		netbirdInjectedTargets = previousTargets
		netbirdProxyInjected = previousProxy
	})

	if err := os.WriteFile(filepath.Join(constant.Path.HomeDir(), "config.yaml"), []byte("mixed-port: 0\nrules:\n  - MATCH,DIRECT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime.mu.Lock()
	runtime.configured = true
	runtime.params = NetBirdParams{Enabled: true, DeviceName: "dev"}
	runtime.lastStatus.Targets = netbird.Targets{
		Prefixes: []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10")},
	}
	runtime.mu.Unlock()

	if err := applyConfig(&SetupParams{}); err != nil {
		t.Fatal(err)
	}
	if tunnel.Proxies()[netbird.ProxyName] == nil {
		t.Fatal("netbird proxy not injected by applyConfig")
	}
	resolved, err := tunnel.ResolveRoute(&constant.Metadata{DstIP: netip.MustParseAddr("100.64.0.1"), DstPort: 80})
	if err != nil || resolved.Name() != netbird.ProxyName {
		t.Fatalf("target route = %v err=%v", resolved, err)
	}
	resolved, err = tunnel.ResolveRoute(&constant.Metadata{Host: "other.test", DstPort: 443})
	if err != nil || resolved.Name() != "DIRECT" {
		t.Fatalf("other route = %v err=%v", resolved, err)
	}
}

func TestNetBirdTargetsSurvivePauseAndClearOnDisable(t *testing.T) {
	runtime := setupNetBirdTestRuntime(t)
	targets := netbird.Targets{
		Prefixes: []netip.Prefix{netip.MustParsePrefix("10.10.0.0/16")},
		Domains:  []string{"internal.test"},
	}
	runtime.mu.Lock()
	runtime.configured = true
	runtime.params = NetBirdParams{Enabled: true, DeviceName: "dev"}
	runtime.lastStatus = netbird.Status{Running: true, Connected: true, Targets: targets}
	runtime.lastTargets = targets
	runtime.mu.Unlock()

	status := handleGetNetBirdStatus()
	if len(status.TargetPrefixes) != 1 || status.TargetPrefixes[0] != netip.MustParsePrefix("10.10.0.0/16") {
		t.Fatalf("target prefixes before pause = %v", status.TargetPrefixes)
	}

	var reconnecting netbird.Status
	runtime.mu.Lock()
	runtime.applyStickyTargetsLocked(&reconnecting)
	runtime.lastStatus = reconnecting
	runtime.mu.Unlock()
	status = handleGetNetBirdStatus()
	if len(status.TargetPrefixes) != 1 || status.TargetPrefixes[0] != netip.MustParsePrefix("10.10.0.0/16") {
		t.Fatalf("target prefixes during reconnect = %v", status.TargetPrefixes)
	}

	if err := handleNetBirdSetup(&NetBirdParams{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	status = handleGetNetBirdStatus()
	if len(status.TargetPrefixes) != 0 {
		t.Fatalf("target prefixes after disable = %v", status.TargetPrefixes)
	}
}
