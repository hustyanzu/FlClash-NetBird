package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"core/netbird"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/constant"
	mlog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
)

const (
	netBirdDirName      = "netbird"
	netBirdSettingsName = "settings.json"
	netBirdStartTimeout = 30 * time.Second
	netBirdStopTimeout  = 10 * time.Second
	netBirdRetryDelay   = 15 * time.Second
	netBirdDefaultName  = "FlClash"
)

type NetBirdParams struct {
	Enabled       bool   `json:"enabled"`
	ManagementURL string `json:"management-url"`
	DeviceName    string `json:"device-name"`
	SetupKey      string `json:"setup-key"`
	Inbound       bool   `json:"inbound"`
}

type NetBirdStatus struct {
	Enabled        bool                 `json:"enabled"`
	Configured     bool                 `json:"configured"`
	ManagementURL  string               `json:"management-url,omitempty"`
	DeviceName     string               `json:"device-name,omitempty"`
	Running        bool                 `json:"running"`
	Connected      bool                 `json:"connected"`
	Starting       bool                 `json:"starting"`
	NetBirdIP      string               `json:"netbird-ip,omitempty"`
	NetBirdIPv6    string               `json:"netbird-ipv6,omitempty"`
	FQDN           string               `json:"fqdn,omitempty"`
	Peers          []netbird.PeerStatus `json:"peers,omitempty"`
	Routes         []netip.Prefix       `json:"routes,omitempty"`
	Domains        []string             `json:"domains,omitempty"`
	TargetPrefixes []netip.Prefix       `json:"target-prefixes,omitempty"`
	HasIdentity    bool                 `json:"has-identity"`
	Error          string               `json:"error,omitempty"`
}

type netBirdSettings struct {
	Enabled       bool   `json:"enabled"`
	ManagementURL string `json:"management-url"`
	DeviceName    string `json:"device-name"`
	Inbound       *bool  `json:"inbound,omitempty"`
}

func (s netBirdSettings) inboundEnabled() bool {
	if s.Inbound == nil {
		return true
	}
	return *s.Inbound
}

type netBirdRuntime struct {
	mu           sync.Mutex
	wake         chan struct{}
	workerOnce   sync.Once
	proxy        constant.Proxy
	outbound     *netbird.Outbound
	version      uint64
	epoch        uint64
	closed       bool
	configured   bool
	params       NetBirdParams
	manager      *netbird.Manager
	managerKey   string
	managerEpoch uint64
	starting     bool
	stopping     bool
	startCancel  context.CancelFunc
	lastStatus   netbird.Status
	lastTargets  netbird.Targets
	lastError    string
	retryAt      time.Time
}

var netbirdRuntime *netBirdRuntime

var (
	netbirdInjectedRules   []constant.Rule
	netbirdInjectedTargets netbird.Targets
	netbirdProxyInjected   bool
)

func init() {
	netbirdRuntime = newNetBirdRuntime()
}

func newNetBirdRuntime() *netBirdRuntime {
	runtime := &netBirdRuntime{wake: make(chan struct{}, 1)}
	runtime.outbound = netbird.NewOutbound(netbird.ProxyName, runtime, runtime.networkChanged)
	runtime.proxy = adapter.NewProxy(runtime.outbound)
	return runtime
}

func netBirdStateDir() string {
	return filepath.Join(constant.Path.HomeDir(), netBirdDirName)
}

func netBirdSettingsPath() string {
	return filepath.Join(netBirdStateDir(), netBirdSettingsName)
}

func (r *netBirdRuntime) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	r.mu.Lock()
	manager := r.manager
	r.mu.Unlock()
	if manager == nil {
		return nil, fmt.Errorf("netbird: not connected")
	}
	return manager.DialContext(ctx, network, address)
}

func (r *netBirdRuntime) desiredKey(params NetBirdParams) string {
	return strings.Join([]string{
		strings.TrimSpace(params.ManagementURL),
		strings.TrimSpace(params.DeviceName),
		params.SetupKey,
		netBirdStateDir(),
	}, "\x00")
}

func (r *netBirdRuntime) kick() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *netBirdRuntime) ensureWorker() {
	r.workerOnce.Do(func() {
		go r.run()
	})
}

func (r *netBirdRuntime) run() {
	for {
		wait := r.reconcile()
		if wait == 0 {
			continue
		}
		if wait < 0 {
			<-r.wake
			continue
		}
		timer := time.NewTimer(wait)
		select {
		case <-r.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (r *netBirdRuntime) reconcile() time.Duration {
	r.mu.Lock()
	shouldRun := !r.closed && r.configured && r.params.Enabled
	params := r.params
	key := r.desiredKey(params)
	version := r.version
	epoch := r.epoch
	manager := r.manager
	managerKey := r.managerKey
	managerEpoch := r.managerEpoch
	retryAt := r.retryAt
	starting := r.starting
	r.mu.Unlock()

	if starting {
		return -1
	}
	if manager != nil && (!shouldRun || managerKey != key || managerEpoch != epoch) {
		r.mu.Lock()
		if r.manager == manager {
			r.manager = nil
			r.managerKey = ""
			r.managerEpoch = 0
			r.stopping = true
			if !shouldRun || managerKey != key {
				r.lastStatus = netbird.Status{}
				r.lastTargets = netbird.Targets{}
				r.lastError = ""
			}
		}
		r.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), netBirdStopTimeout)
		if err := manager.Stop(ctx); err != nil {
			mlog.Warnln("[NetBird] stop: %v", err)
		}
		cancel()
		r.mu.Lock()
		r.stopping = false
		r.mu.Unlock()
		refreshNetBirdInjection()
		r.emitStatus()
		return 0
	}
	if !shouldRun || manager != nil {
		return -1
	}
	if strings.TrimSpace(params.SetupKey) == "" {
		r.mu.Lock()
		errorChanged := r.lastError != "netbird: setup key is required"
		r.lastError = "netbird: setup key is required"
		r.mu.Unlock()
		if errorChanged {
			r.emitStatus()
		}
		return -1
	}
	if time.Now().Before(retryAt) {
		return time.Until(retryAt)
	}

	stateDir := netBirdStateDir()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		r.setFailure(fmt.Sprintf("netbird: state dir: %v", err))
		return netBirdRetryDelay
	}
	managerConfig := netbird.Config{
		ManagementURL: params.ManagementURL,
		SetupKey:      params.SetupKey,
		DeviceName:    params.DeviceName,
		StateDir:      stateDir,
	}
	newManager, err := netbird.NewManager(managerConfig)
	if err != nil {
		r.setFailure(err.Error())
		return netBirdRetryDelay
	}
	newManager.SetOnChange(func(status netbird.Status) {
		r.onManagerStatus(newManager, status)
	})

	startCtx, cancelStart := context.WithTimeout(context.Background(), netBirdStartTimeout)
	r.mu.Lock()
	r.starting = true
	r.startCancel = cancelStart
	r.mu.Unlock()
	r.emitStatus()

	done := make(chan error, 1)
	go func() {
		done <- newManager.Start(startCtx)
	}()

	var startErr error
	aborted := false
	for {
		select {
		case startErr = <-done:
		case <-r.wake:
			r.mu.Lock()
			changed := r.version != version || r.epoch != epoch || r.closed || !r.configured || !r.params.Enabled || r.desiredKey(r.params) != key
			r.mu.Unlock()
			if !changed {
				continue
			}
			aborted = true
			cancelStart()
			startErr = <-done
		}
		break
	}
	cancelStart()

	r.mu.Lock()
	r.starting = false
	r.startCancel = nil
	if aborted {
		if startErr == nil {
			r.stopping = true
		}
		r.mu.Unlock()
		if startErr == nil {
			stopCtx, stopCancel := context.WithTimeout(context.Background(), netBirdStopTimeout)
			_ = newManager.Stop(stopCtx)
			stopCancel()
			r.mu.Lock()
			r.stopping = false
			r.mu.Unlock()
		}
		r.emitStatus()
		return 0
	}
	if startErr != nil {
		r.mu.Unlock()
		r.setFailure(fmt.Sprintf("netbird: %v", startErr))
		return netBirdRetryDelay
	}
	if r.version != version || r.epoch != epoch || r.closed || !r.configured || !r.params.Enabled || r.desiredKey(r.params) != key {
		r.stopping = true
		r.mu.Unlock()
		stopCtx, stopCancel := context.WithTimeout(context.Background(), netBirdStopTimeout)
		_ = newManager.Stop(stopCtx)
		stopCancel()
		r.mu.Lock()
		r.stopping = false
		r.mu.Unlock()
		r.emitStatus()
		return 0
	}
	r.manager = newManager
	r.managerKey = key
	r.managerEpoch = epoch
	r.lastError = ""
	r.retryAt = time.Time{}
	snapshot := newManager.Snapshot()
	r.applyStickyTargetsLocked(&snapshot)
	r.lastStatus = snapshot
	r.mu.Unlock()

	refreshNetBirdInjection()
	r.emitStatus()
	if status, err := newManager.Status(); err == nil {
		r.onManagerStatus(newManager, status)
	}
	return 0
}

func (r *netBirdRuntime) setFailure(message string) {
	r.mu.Lock()
	r.lastError = message
	r.retryAt = time.Now().Add(netBirdRetryDelay)
	r.mu.Unlock()
	r.emitStatus()
}

func (r *netBirdRuntime) applyStickyTargetsLocked(status *netbird.Status) {
	if len(status.Targets.Prefixes)+len(status.Targets.Domains)+len(status.Targets.ExactDomains) == 0 {
		status.Targets = r.lastTargets
		return
	}
	r.lastTargets = status.Targets
}

func (r *netBirdRuntime) onManagerStatus(manager *netbird.Manager, status netbird.Status) {
	r.mu.Lock()
	if r.manager != manager {
		r.mu.Unlock()
		return
	}
	r.applyStickyTargetsLocked(&status)
	r.lastStatus = status
	r.lastError = ""
	r.mu.Unlock()
	refreshNetBirdInjection()
	r.emitStatus()
}

func (r *netBirdRuntime) cancelStart() {
	r.mu.Lock()
	cancel := r.startCancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (r *netBirdRuntime) configure(params NetBirdParams) error {
	params.ManagementURL = strings.TrimSpace(params.ManagementURL)
	params.DeviceName = strings.TrimSpace(params.DeviceName)
	if params.DeviceName == "" {
		params.DeviceName = netBirdDefaultName
	}
	if params.Enabled {
		if strings.TrimSpace(params.SetupKey) == "" {
			return &MethodError{Code: "netbird_setup_key_required", Message: "NetBird setup key is required"}
		}
		if params.ManagementURL != "" {
			parsed, err := url.Parse(params.ManagementURL)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				return &MethodError{Code: "netbird_invalid_url", Message: "NetBird management URL is invalid"}
			}
		}
	} else {
		params.SetupKey = ""
	}
	inbound := params.Inbound
	if err := writeNetBirdSettings(netBirdSettings{
		Enabled:       params.Enabled,
		ManagementURL: params.ManagementURL,
		DeviceName:    params.DeviceName,
		Inbound:       &inbound,
	}); err != nil {
		return fmt.Errorf("netbird: save settings: %w", err)
	}

	r.mu.Lock()
	resetTargets := !params.Enabled || r.desiredKey(r.params) != r.desiredKey(params)
	r.configured = true
	r.params = params
	r.version++
	r.retryAt = time.Time{}
	if resetTargets {
		r.lastTargets = netbird.Targets{}
		r.lastStatus.Targets = netbird.Targets{}
	}
	cancel := r.startCancel
	r.mu.Unlock()

	r.ensureWorker()
	if cancel != nil {
		cancel()
	}
	refreshNetBirdInjection()
	r.emitStatus()
	r.kick()
	return nil
}

func writeNetBirdSettings(settings netBirdSettings) error {
	stateDir := netBirdStateDir()
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	tempFile, err := os.CreateTemp(stateDir, "settings-*.tmp")
	if err != nil {
		return err
	}
	tempName := tempFile.Name()
	defer os.Remove(tempName)
	if err := tempFile.Chmod(0o600); err != nil {
		tempFile.Close()
		return err
	}
	if _, err := tempFile.Write(data); err != nil {
		tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, netBirdSettingsPath())
}

func (r *netBirdRuntime) loadSettings() {
	data, err := os.ReadFile(netBirdSettingsPath())
	if err != nil {
		r.mu.Lock()
		r.configured = false
		r.params = NetBirdParams{}
		r.lastError = ""
		r.mu.Unlock()
		return
	}
	var settings netBirdSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		r.mu.Lock()
		r.configured = false
		r.lastError = fmt.Sprintf("netbird: read settings: %v", err)
		r.mu.Unlock()
		return
	}
	r.mu.Lock()
	r.configured = true
	r.params = NetBirdParams{
		Enabled:       settings.Enabled,
		ManagementURL: settings.ManagementURL,
		DeviceName:    settings.DeviceName,
		Inbound:       settings.inboundEnabled(),
	}
	r.version++
	r.mu.Unlock()
}

func (r *netBirdRuntime) open() {
	r.mu.Lock()
	r.closed = false
	r.version++
	r.retryAt = time.Time{}
	cancel := r.startCancel
	r.mu.Unlock()
	r.ensureWorker()
	if cancel != nil {
		cancel()
	}
	r.kick()
}

func (r *netBirdRuntime) networkChanged() {
	r.mu.Lock()
	r.epoch++
	r.retryAt = time.Time{}
	cancel := r.startCancel
	r.mu.Unlock()
	r.ensureWorker()
	if cancel != nil {
		cancel()
	}
	r.kick()
}

func (r *netBirdRuntime) shutdown() {
	r.mu.Lock()
	r.closed = true
	r.version++
	r.retryAt = time.Time{}
	cancel := r.startCancel
	r.mu.Unlock()
	r.ensureWorker()
	if cancel != nil {
		cancel()
	}
	r.kick()
	deadline := time.Now().Add(netBirdStopTimeout + time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		active := r.manager != nil || r.starting || r.stopping
		r.mu.Unlock()
		if !active {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (r *netBirdRuntime) inboundEnabled() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.closed && r.configured && r.params.Enabled && r.params.Inbound
}

func (r *netBirdRuntime) injectionState() (bool, netbird.Targets) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.configured || !r.params.Enabled {
		return false, netbird.Targets{}
	}
	return true, r.lastStatus.Targets
}

func (r *netBirdRuntime) status() NetBirdStatus {
	r.mu.Lock()
	params := r.params
	configured := r.configured
	managerRunning := r.manager != nil
	starting := r.starting
	lastStatus := r.lastStatus
	lastError := r.lastError
	targetPrefixes := append([]netip.Prefix(nil), lastStatus.Targets.Prefixes...)
	r.mu.Unlock()

	status := NetBirdStatus{
		Enabled:        params.Enabled,
		Configured:     configured,
		ManagementURL:  params.ManagementURL,
		DeviceName:     params.DeviceName,
		Running:        managerRunning,
		Connected:      managerRunning && lastStatus.Connected,
		Starting:       starting,
		NetBirdIP:      lastStatus.NetBirdIP,
		NetBirdIPv6:    lastStatus.NetBirdIPv6,
		FQDN:           lastStatus.FQDN,
		Peers:          lastStatus.Peers,
		Routes:         lastStatus.Routes,
		Domains:        lastStatus.Domains,
		TargetPrefixes: targetPrefixes,
		HasIdentity:    netBirdIdentityExists(),
		Error:          lastError,
	}
	return status
}

func (r *netBirdRuntime) emitStatus() {
	sendMessage(NetBirdMessage, r.status())
}

func handleNetBirdSetup(params *NetBirdParams) error {
	return netbirdRuntime.configure(*params)
}

func handleClearNetBird() (any, error) {
	return nil, netbirdRuntime.clear()
}

func netBirdIdentityExists() bool {
	info, err := os.Stat(filepath.Join(netBirdStateDir(), "config.json"))
	return err == nil && !info.IsDir()
}

func removeNetBirdIdentityFiles() error {
	stateDir := netBirdStateDir()
	entries, err := os.ReadDir(stateDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.Name() == netBirdSettingsName {
			continue
		}
		if err := os.RemoveAll(filepath.Join(stateDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func (r *netBirdRuntime) clear() error {
	r.mu.Lock()
	params := r.params
	params.Enabled = false
	params.SetupKey = ""
	r.params = params
	r.configured = true
	r.version++
	r.epoch++
	r.retryAt = time.Time{}
	r.lastStatus = netbird.Status{}
	r.lastTargets = netbird.Targets{}
	r.lastError = ""
	cancel := r.startCancel
	r.mu.Unlock()
	r.ensureWorker()
	if cancel != nil {
		cancel()
	}
	r.kick()
	deadline := time.Now().Add(netBirdStopTimeout + time.Second)
	for {
		r.mu.Lock()
		active := r.manager != nil || r.starting || r.stopping
		r.mu.Unlock()
		if !active {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("netbird: stop timed out while clearing credentials")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := writeNetBirdSettings(netBirdSettings{
		Enabled:       false,
		ManagementURL: params.ManagementURL,
		DeviceName:    params.DeviceName,
		Inbound:       boolPtr(params.Inbound),
	}); err != nil {
		return fmt.Errorf("netbird: save settings: %w", err)
	}
	if err := removeNetBirdIdentityFiles(); err != nil {
		return fmt.Errorf("netbird: remove identity files: %w", err)
	}
	refreshNetBirdInjection()
	r.emitStatus()
	return nil
}

func boolPtr(value bool) *bool {
	return &value
}

func handleGetNetBirdStatus() *NetBirdStatus {
	status := netbirdRuntime.status()
	return &status
}

func (r *netBirdRuntime) injectIntoConfig(cfg *config.Config) {
	active, targets := r.injectionState()
	netbirdInjectedRules = nil
	netbirdInjectedTargets = netbird.Targets{}
	netbirdProxyInjected = false
	if !active {
		return
	}
	injected, err := netbird.InjectConfig(cfg, netbird.ProxyName, r.proxy, targets)
	if err != nil {
		mlog.Errorln("[NetBird] inject config: %v", err)
		return
	}
	netbirdInjectedRules = injected
	netbirdInjectedTargets = targets.Normalize()
	netbirdProxyInjected = true
}

func refreshNetBirdInjection() {
	configMu.Lock()
	defer configMu.Unlock()
	if currentConfig == nil {
		return
	}
	active, targets := netbirdRuntime.injectionState()
	if active == netbirdProxyInjected &&
		(!active && len(netbirdInjectedRules) == 0 || active && targets.Equal(netbirdInjectedTargets)) {
		proxies := tunnel.Proxies()
		if active && proxies[netbird.ProxyName] == netbirdRuntime.proxy || !active && proxies[netbird.ProxyName] == nil {
			return
		}
	}
	liveRules := tunnel.Rules()
	baseRules, stripped := netbird.StripRules(liveRules, netbirdInjectedRules)
	if !stripped {
		baseRules = liveRules
	}
	proxiesChanged := false
	proxies := tunnel.Proxies()
	var newProxies map[string]constant.Proxy
	if active {
		if !netbirdProxyInjected || proxies[netbird.ProxyName] != netbirdRuntime.proxy {
			newProxies = make(map[string]constant.Proxy, len(proxies)+1)
			for name, proxy := range proxies {
				newProxies[name] = proxy
			}
			newProxies[netbird.ProxyName] = netbirdRuntime.proxy
			proxiesChanged = true
		}
	} else if netbirdProxyInjected {
		newProxies = make(map[string]constant.Proxy, len(proxies))
		for name, proxy := range proxies {
			if name == netbird.ProxyName {
				continue
			}
			newProxies[name] = proxy
		}
		proxiesChanged = true
	}
	if !active && len(netbirdInjectedRules) == 0 && !proxiesChanged {
		return
	}

	var injected []constant.Rule
	built := false
	if active {
		var err error
		injected, err = netbird.BuildRules(targets, netbird.ProxyName)
		if err != nil {
			mlog.Errorln("[NetBird] build rules: %v", err)
			injected = nil
		} else {
			built = true
		}
	}
	newRules := make([]constant.Rule, 0, len(injected)+len(baseRules))
	newRules = append(newRules, injected...)
	newRules = append(newRules, baseRules...)

	if proxiesChanged {
		tunnel.UpdateProxies(newProxies, tunnel.Providers())
		currentConfig.Proxies = newProxies
		netbirdProxyInjected = active
	}
	tunnel.UpdateRules(newRules, currentConfig.SubRules, tunnel.RuleProviders())
	currentConfig.Rules = newRules
	netbirdInjectedRules = injected
	if built {
		netbirdInjectedTargets = targets.Normalize()
	} else if !active {
		netbirdInjectedTargets = netbird.Targets{}
	}
	currentRuleTable.observe()
	bumpRouteEpoch()
}

func initNetBird() {
	netbirdRuntime.loadSettings()
	netbirdRuntime.open()
	refreshNetBirdInjection()
	netbirdRuntime.emitStatus()
}

func shutdownNetBird() {
	netbirdRuntime.shutdown()
}

func resetNetBirdNetwork() {
	netbirdRuntime.networkChanged()
}
