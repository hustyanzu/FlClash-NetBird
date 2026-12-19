// Package netbird embeds the NetBird client (userspace netstack mode) into the
// FlClash core, so traffic bound for the NetBird network can leave through the
// NetBird tunnel while everything else keeps following the proxy rules.
package netbird

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	nbembed "github.com/netbirdio/netbird/client/embed"
	mgmProto "github.com/netbirdio/netbird/shared/management/proto"
)

const (
	statusPollInterval = 2 * time.Second
)

type Config struct {
	ManagementURL string
	SetupKey      string
	DeviceName    string
	StateDir      string
	DisableIPv6   bool
	BlockInbound  bool
	LogOutput     io.Writer
	LogLevel      string
}

func (c Config) validate() error {
	if c.SetupKey == "" {
		return fmt.Errorf("netbird: setup key is required")
	}
	if c.StateDir == "" {
		return fmt.Errorf("netbird: state dir is required")
	}
	return nil
}

type PeerStatus struct {
	PublicKey string         `json:"public-key"`
	FQDN      string         `json:"fqdn,omitempty"`
	IPs       []netip.Addr   `json:"ips,omitempty"`
	Routes    []netip.Prefix `json:"routes,omitempty"`
	Connected bool           `json:"connected"`
}

type Targets struct {
	Prefixes     []netip.Prefix `json:"prefixes,omitempty"`
	Domains      []string       `json:"domains,omitempty"`
	ExactDomains []string       `json:"exact-domains,omitempty"`
}

func (t Targets) Equal(other Targets) bool {
	return reflect.DeepEqual(t.Normalize(), other.Normalize())
}

func (t Targets) Normalize() Targets {
	prefixSet := make(map[netip.Prefix]struct{})
	for _, prefix := range t.Prefixes {
		if prefix.IsValid() {
			prefixSet[prefix.Masked()] = struct{}{}
		}
	}
	prefixes := make([]netip.Prefix, 0, len(prefixSet))
	for prefix := range prefixSet {
		prefixes = append(prefixes, prefix)
	}
	sort.Slice(prefixes, func(i, j int) bool { return prefixes[i].String() < prefixes[j].String() })

	normalizeDomains := func(values []string) []string {
		seen := make(map[string]struct{}, len(values))
		result := make([]string, 0, len(values))
		for _, value := range values {
			domain := normalizeDomain(value)
			if domain == "" {
				continue
			}
			if _, ok := seen[domain]; ok {
				continue
			}
			seen[domain] = struct{}{}
			result = append(result, domain)
		}
		sort.Strings(result)
		return result
	}

	return Targets{
		Prefixes:     prefixes,
		Domains:      normalizeDomains(t.Domains),
		ExactDomains: normalizeDomains(t.ExactDomains),
	}
}

func normalizeDomain(value string) string {
	domain := strings.ToLower(strings.TrimSpace(value))
	domain = strings.TrimSuffix(domain, ".")
	domain = strings.TrimPrefix(domain, "*.")
	if domain == "" || strings.ContainsAny(domain, " \t\r\n,\"'") {
		return ""
	}
	return domain
}

type Status struct {
	Running     bool           `json:"running"`
	Connected   bool           `json:"connected"`
	NetBirdIP   string         `json:"netbird-ip,omitempty"`
	NetBirdIPv6 string         `json:"netbird-ipv6,omitempty"`
	FQDN        string         `json:"fqdn,omitempty"`
	Peers       []PeerStatus   `json:"peers,omitempty"`
	Routes      []netip.Prefix `json:"routes,omitempty"`
	Domains     []string       `json:"domains,omitempty"`
	Targets     Targets        `json:"targets"`
}

type Manager struct {
	config Config

	mu          sync.Mutex
	client      *nbembed.Client
	watchCancel context.CancelFunc
	last        Status
	hasLast     bool
	onChange    func(Status)
}

func NewManager(config Config) (*Manager, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}
	return &Manager{config: config}, nil
}

func (m *Manager) SetOnChange(onChange func(Status)) {
	m.mu.Lock()
	m.onChange = onChange
	m.mu.Unlock()
}

func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.client != nil {
		m.mu.Unlock()
		return fmt.Errorf("netbird: already started")
	}
	m.mu.Unlock()

	client, err := newEmbedClient(m.config)
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("netbird: start: %w", err)
	}

	watchCtx, watchCancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.client = client
	m.watchCancel = watchCancel
	m.mu.Unlock()

	go m.watch(watchCtx, client)
	m.refresh(client)
	return nil
}

func newEmbedClient(config Config) (*nbembed.Client, error) {
	options := nbembed.Options{
		DeviceName:    config.DeviceName,
		SetupKey:      config.SetupKey,
		ManagementURL: config.ManagementURL,
		ConfigPath:    filepath.Join(config.StateDir, "config.json"),
		StatePath:     filepath.Join(config.StateDir, "state.json"),
		DisableIPv6:   config.DisableIPv6,
		BlockInbound:  config.BlockInbound,
		LogOutput:     config.LogOutput,
		LogLevel:      config.LogLevel,
	}
	client, err := nbembed.New(options)
	if err != nil {
		return nil, fmt.Errorf("netbird: new client: %w", err)
	}
	return client, nil
}

func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	client := m.client
	m.client = nil
	watchCancel := m.watchCancel
	m.watchCancel = nil
	m.hasLast = false
	m.mu.Unlock()

	if watchCancel != nil {
		watchCancel()
	}
	if client == nil {
		return nil
	}
	return client.Stop(ctx)
}

func (m *Manager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.client != nil
}

func (m *Manager) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	m.mu.Lock()
	client := m.client
	m.mu.Unlock()
	if client == nil {
		return nil, fmt.Errorf("netbird: not running")
	}
	return client.DialContext(ctx, network, address)
}

func (m *Manager) Snapshot() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.hasLast {
		return Status{Targets: Targets{}.Normalize()}
	}
	return m.last
}

func (m *Manager) Status() (Status, error) {
	m.mu.Lock()
	client := m.client
	hasLast := m.hasLast
	lastTargets := m.last.Targets
	m.mu.Unlock()
	if client == nil {
		return Status{Targets: Targets{}.Normalize()}, nil
	}
	status, ready, err := collectStatus(client)
	if err != nil {
		return Status{}, err
	}
	if !ready && hasLast {
		status.Targets = lastTargets
	}
	status.Targets = status.Targets.Normalize()
	return status, nil
}

func (m *Manager) watch(ctx context.Context, client *nbembed.Client) {
	ticker := time.NewTicker(statusPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.refresh(client)
		}
	}
}

func (m *Manager) refresh(client *nbembed.Client) {
	m.mu.Lock()
	if m.client != client {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()

	status, ready, err := collectStatus(client)
	if err != nil {
		return
	}

	m.mu.Lock()
	if m.client != client {
		m.mu.Unlock()
		return
	}
	if !ready && m.hasLast {
		status.Targets = m.last.Targets
	}
	status.Targets = status.Targets.Normalize()
	if m.hasLast && statusEqual(m.last, status) {
		m.mu.Unlock()
		return
	}
	m.last = status
	m.hasLast = true
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange(status)
	}
}

func statusEqual(a, b Status) bool {
	return reflect.DeepEqual(a, b)
}

func collectStatus(client *nbembed.Client) (Status, bool, error) {
	full, err := client.Status()
	if err != nil {
		return Status{}, false, fmt.Errorf("netbird: status: %w", err)
	}
	status := Status{
		Running:     true,
		Connected:   full.ManagementState.Connected,
		NetBirdIP:   full.LocalPeerState.IP,
		NetBirdIPv6: full.LocalPeerState.IPv6,
		FQDN:        full.LocalPeerState.FQDN,
		Routes:      parsePrefixes(full.LocalPeerState.Routes),
	}
	seenDomains := make(map[string]struct{})
	for _, group := range full.NSGroupStates {
		for _, domain := range group.Domains {
			normalized := normalizeDomain(domain)
			if normalized == "" {
				continue
			}
			if _, ok := seenDomains[normalized]; ok {
				continue
			}
			seenDomains[normalized] = struct{}{}
			status.Domains = append(status.Domains, normalized)
		}
	}
	for _, p := range full.Peers {
		ps := PeerStatus{
			PublicKey: p.PubKey,
			FQDN:      p.FQDN,
			Routes:    Targets{Prefixes: parsePrefixes(p.GetRoutes())}.Normalize().Prefixes,
			Connected: p.ConnStatus == nbembed.PeerStatusConnected,
		}
		for _, s := range []string{p.IP, p.IPv6} {
			if addr, err := netip.ParseAddr(s); err == nil {
				ps.IPs = append(ps.IPs, addr.Unmap())
			}
		}
		status.Peers = append(status.Peers, ps)
		status.Routes = append(status.Routes, ps.Routes...)
	}
	sort.Slice(status.Peers, func(i, j int) bool {
		if status.Peers[i].PublicKey != status.Peers[j].PublicKey {
			return status.Peers[i].PublicKey < status.Peers[j].PublicKey
		}
		return status.Peers[i].FQDN < status.Peers[j].FQDN
	})
	status.Routes = Targets{Prefixes: status.Routes}.Normalize().Prefixes
	sort.Slice(status.Domains, func(i, j int) bool { return status.Domains[i] < status.Domains[j] })
	syncResp, syncErr := client.GetLatestSyncResponse()
	ready := syncErr == nil && syncResp != nil && syncResp.GetNetworkMap() != nil
	if ready {
		status.Targets = buildTargets(status, syncResp)
	}
	status.Targets = status.Targets.Normalize()
	return status, ready, nil
}

func buildTargets(status Status, syncResp *mgmProto.SyncResponse) Targets {
	targets := Targets{
		Prefixes: append([]netip.Prefix(nil), status.Routes...),
		Domains:  append([]string(nil), status.Domains...),
	}

	addAddr := func(value string) {
		value = strings.TrimSpace(value)
		if addr, err := netip.ParseAddr(value); err == nil {
			addr = addr.Unmap()
			targets.Prefixes = append(targets.Prefixes, netip.PrefixFrom(addr, addr.BitLen()))
			return
		}
		if prefix, err := netip.ParsePrefix(value); err == nil {
			targets.Prefixes = append(targets.Prefixes, prefix.Masked())
		}
	}
	addPrefix := func(value string) {
		if prefix, err := netip.ParsePrefix(strings.TrimSpace(value)); err == nil {
			addr := prefix.Addr().Unmap()
			targets.Prefixes = append(targets.Prefixes, netip.PrefixFrom(addr, prefix.Bits()))
		}
	}
	addDomain := func(value string) {
		if domain := normalizeDomain(value); domain != "" {
			targets.Domains = append(targets.Domains, domain)
		}
	}
	addExact := func(value string) {
		if domain := normalizeDomain(value); domain != "" {
			targets.ExactDomains = append(targets.ExactDomains, domain)
		}
	}

	addAddr(status.NetBirdIP)
	addAddr(status.NetBirdIPv6)
	addExact(status.FQDN)
	for _, peer := range status.Peers {
		addExact(peer.FQDN)
		for _, ip := range peer.IPs {
			if ip.IsValid() {
				addr := ip.Unmap()
				targets.Prefixes = append(targets.Prefixes, netip.PrefixFrom(addr, addr.BitLen()))
			}
		}
		for _, route := range peer.Routes {
			if route.IsValid() {
				targets.Prefixes = append(targets.Prefixes, route)
			}
		}
	}

	if syncResp != nil && syncResp.NetworkMap != nil {
		networkMap := syncResp.NetworkMap
		if peerConfig := networkMap.PeerConfig; peerConfig != nil {
			addAddr(peerConfig.Address)
			addExact(peerConfig.Fqdn)
			if len(peerConfig.AddressV6) == 17 {
				var raw [16]byte
				copy(raw[:], peerConfig.AddressV6[:16])
				addr := netip.AddrFrom16(raw).Unmap()
				targets.Prefixes = append(targets.Prefixes, netip.PrefixFrom(addr, int(peerConfig.AddressV6[16])))
			}
		}
		for _, route := range networkMap.Routes {
			if route == nil {
				continue
			}
			addPrefix(route.Network)
			for _, domain := range route.Domains {
				addDomain(domain)
			}
		}
		for _, peer := range networkMap.RemotePeers {
			if peer == nil {
				continue
			}
			addExact(peer.Fqdn)
			for _, allowed := range peer.AllowedIps {
				addPrefix(allowed)
			}
		}
		for _, peer := range networkMap.OfflinePeers {
			if peer == nil {
				continue
			}
			addExact(peer.Fqdn)
			for _, allowed := range peer.AllowedIps {
				addPrefix(allowed)
			}
		}
		if dnsConfig := networkMap.DNSConfig; dnsConfig != nil {
			for _, group := range dnsConfig.NameServerGroups {
				if group == nil {
					continue
				}
				for _, domain := range group.Domains {
					addDomain(domain)
				}
			}
			for _, zone := range dnsConfig.CustomZones {
				if zone == nil {
					continue
				}
				addDomain(zone.Domain)
			}
		}
	}
	return targets.Normalize()
}

func parsePrefixes(networks map[string]struct{}) []netip.Prefix {
	var prefixes []netip.Prefix
	for network := range networks {
		if prefix, err := netip.ParsePrefix(network); err == nil {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}
