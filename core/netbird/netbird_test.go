package netbird

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

func TestNewManagerValidation(t *testing.T) {
	if _, err := NewManager(Config{}); err == nil {
		t.Fatal("expected error without setup key")
	}
	if _, err := NewManager(Config{SetupKey: "key"}); err == nil {
		t.Fatal("expected error without state dir")
	}
	m, err := NewManager(Config{SetupKey: "key", StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if m.Running() {
		t.Fatal("fresh manager must not be running")
	}
	status, err := m.Status()
	if err != nil || status.Running {
		t.Fatalf("status before start: %v %v", status, err)
	}
	if _, err := m.DialContext(context.Background(), "tcp", "100.64.0.1:80"); err == nil {
		t.Fatal("dial before start must fail")
	}
	if err := m.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestEmbedNewSetsNetstackMode(t *testing.T) {
	if _, err := NewManager(Config{SetupKey: "key", StateDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NB_USE_NETSTACK_MODE", "")
	dir := t.TempDir()
	if _, err := newEmbedClient(Config{SetupKey: "key", DeviceName: "test", StateDir: dir}); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("NB_USE_NETSTACK_MODE") != "true" {
		t.Fatal("embed client must enable netstack mode")
	}
	if os.Getenv("NB_NETSTACK_SKIP_PROXY") != "true" {
		t.Fatal("embed client must skip the local socks5 listener")
	}
	if _, err := os.Stat(dir + "/config.json"); err != nil {
		t.Fatalf("config must persist under state dir: %v", err)
	}
	for _, listener := range []string{"127.0.0.1:1080", "[::1]:1080"} {
		conn, err := net.DialTimeout("tcp", listener, 50*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Fatalf("netbird netstack socks5 listener is listening on %s", listener)
		}
	}
}

// TestLiveLogin exercises a real NetBird login, tunnel start, status and
// netstack dial. It needs a throwaway setup key and direct internet access
// (the embed client skips the proxy environment). NB_TEST_STATE_DIR keeps the
// NetBird state for a later reconnect; NB_TEST_PEER and NB_TEST_PORT name an
// optional peer service to dial through the tunnel.
func TestLiveLogin(t *testing.T) {
	key := os.Getenv("NB_SETUP_KEY")
	if key == "" {
		t.Skip("NB_SETUP_KEY not set")
	}
	stateDir := os.Getenv("NB_TEST_STATE_DIR")
	if stateDir == "" {
		stateDir = t.TempDir()
	} else if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(Config{
		SetupKey:      key,
		ManagementURL: os.Getenv("NB_MANAGEMENT_URL"),
		DeviceName:    "netbird-test-device",
		StateDir:      stateDir,
		LogLevel:      "info",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer stopCancel()
		if err := m.Stop(stopCtx); err != nil {
			t.Error(err)
		}
	}()

	syncDeadline := time.Now().Add(15 * time.Second)
	for {
		syncResp, syncErr := m.client.GetLatestSyncResponse()
		if syncErr == nil && syncResp.GetNetworkMap() != nil {
			break
		}
		if time.Now().After(syncDeadline) {
			t.Fatalf("netbird did not publish a network map: %v", syncErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	var status Status
	deadline := time.Now().Add(15 * time.Second)
	for {
		status, err = m.Status()
		if err != nil {
			t.Fatal(err)
		}
		if status.Connected && len(status.Targets.Prefixes) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("netbird did not connect and publish targets: %+v", status)
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Logf("netbird ip=%s ipv6=%s fqdn=%s connected=%v peers=%d routes=%v domains=%v targets=%+v",
		status.NetBirdIP, status.NetBirdIPv6, status.FQDN, status.Connected,
		len(status.Peers), status.Routes, status.Domains, status.Targets)
	if status.NetBirdIP == "" {
		t.Fatal("no netbird address assigned")
	}
	if _, err := os.Stat(stateDir + "/config.json"); err != nil {
		t.Fatalf("netbird config was not written under the state dir: %v", err)
	}
	for _, listener := range []string{"127.0.0.1:1080", "[::1]:1080"} {
		conn, err := net.DialTimeout("tcp", listener, 50*time.Millisecond)
		if err == nil {
			conn.Close()
			t.Fatalf("netbird netstack socks5 listener is listening on %s", listener)
		}
	}
	if peer := os.Getenv("NB_TEST_PEER"); peer != "" {
		port := os.Getenv("NB_TEST_PORT")
		if port == "" {
			port = "80"
		}
		conn, err := m.DialContext(ctx, "tcp", net.JoinHostPort(peer, port))
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
	}
	if os.Getenv("NB_TEST_DUMP_SYNC") != "" {
		syncResp, syncErr := m.client.GetLatestSyncResponse()
		if syncErr != nil {
			t.Logf("sync error: %v", syncErr)
		} else if nm := syncResp.GetNetworkMap(); nm != nil {
			t.Logf("sync routes=%d remote=%d offline=%d dns=%v",
				len(nm.Routes), len(nm.RemotePeers), len(nm.OfflinePeers), nm.DNSConfig)
			for _, route := range nm.Routes {
				if route != nil {
					t.Logf("sync route: id=%s network=%s type=%d peer=%s domains=%v masquerade=%v metric=%d keep=%v skip=%v",
						route.ID, route.Network, route.NetworkType, route.Peer, route.Domains,
						route.Masquerade, route.Metric, route.KeepRoute, route.SkipAutoApply)
				}
			}
			for _, peer := range nm.RemotePeers {
				if peer != nil {
					t.Logf("sync remote peer: pubkey=%s fqdn=%s allowedIps=%v", peer.WgPubKey, peer.Fqdn, peer.AllowedIps)
				}
			}
			for _, rule := range nm.FirewallRules {
				if rule != nil {
					t.Logf("sync firewall rule: peer=%s dir=%v action=%v proto=%v port=%s", rule.PeerIP, rule.Direction, rule.Action, rule.Protocol, rule.Port)
				}
			}
			for _, rule := range nm.RoutesFirewallRules {
				if rule != nil {
					t.Logf("sync route firewall rule: src=%v dst=%s action=%v proto=%v port=%v route=%s domains=%v dynamic=%v",
						rule.SourceRanges, rule.Destination, rule.Action, rule.Protocol, rule.PortInfo, rule.RouteID, rule.Domains, rule.IsDynamic)
				}
			}
			for _, peer := range nm.OfflinePeers {
				if peer != nil {
					t.Logf("sync offline peer: fqdn=%s allowedIps=%v", peer.Fqdn, peer.AllowedIps)
				}
			}
			if nm.PeerConfig != nil {
				t.Logf("sync local peer: address=%s v6=%v fqdn=%s dns=%s",
					nm.PeerConfig.Address, nm.PeerConfig.AddressV6, nm.PeerConfig.Fqdn, nm.PeerConfig.Dns)
			}
			for _, rule := range nm.ForwardingRules {
				if rule != nil {
					t.Logf("sync forwarding rule: proto=%v dstPort=%v translated=%v:%v",
						rule.Protocol, rule.DestinationPort, rule.TranslatedAddress, rule.TranslatedPort)
				}
			}
		}
		full, fullErr := m.client.Status()
		if fullErr != nil {
			t.Logf("full status error: %v", fullErr)
		} else {
			t.Logf("full status: mgmt=%+v local=%+v peers=%d nsgroups=%+v",
				full.ManagementState, full.LocalPeerState, len(full.Peers), full.NSGroupStates)
			for _, peer := range full.Peers {
				t.Logf("status peer: pubkey=%s fqdn=%s ip=%s conn=%v routes=%v",
					peer.PubKey, peer.FQDN, peer.IP, peer.ConnStatus, peer.GetRoutes())
			}
		}
	}
	if targets := os.Getenv("NB_TEST_TARGETS"); targets != "" {
		for _, target := range strings.Split(targets, ",") {
			target = strings.TrimSpace(target)
			if target == "" {
				continue
			}
			dialCtx, dialCancel := context.WithTimeout(ctx, 5*time.Second)
			conn, err := m.DialContext(dialCtx, "tcp", target)
			dialCancel()
			if err != nil {
				t.Logf("dial %s failed: %v", target, err)
				continue
			}
			t.Logf("dial %s ok: local=%s remote=%s", target, conn.LocalAddr(), conn.RemoteAddr())
			conn.Close()
		}
	}
	if pings := os.Getenv("NB_TEST_PINGS"); pings != "" {
		for _, host := range strings.Split(pings, ",") {
			host = strings.TrimSpace(host)
			if host == "" {
				continue
			}
			latency, err := pingNetBird(m, host, 4*time.Second)
			if err != nil {
				t.Logf("ping %s failed: %v", host, err)
				continue
			}
			t.Logf("ping %s ok: %s", host, latency)
		}
	}
	if urls := os.Getenv("NB_TEST_HTTP"); urls != "" {
		client := &http.Client{
			Transport: &http.Transport{DialContext: m.DialContext},
			Timeout:   8 * time.Second,
		}
		for _, url := range strings.Split(urls, ",") {
			url = strings.TrimSpace(url)
			if url == "" {
				continue
			}
			resp, err := client.Get(url)
			if err != nil {
				t.Logf("http %s failed: %v", url, err)
				continue
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
			resp.Body.Close()
			t.Logf("http %s status=%d body=%q", url, resp.StatusCode, string(body))
		}
	}
}

func pingNetBird(m *Manager, host string, timeout time.Duration) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := m.DialContext(ctx, "ping4", host)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	request := icmp.Message{
		Type: ipv4.ICMPTypeEcho,
		Code: 0,
		Body: &icmp.Echo{
			ID:   os.Getpid() & 0xffff,
			Seq:  1,
			Data: []byte("flclash-netbird"),
		},
	}
	data, err := request.Marshal(nil)
	if err != nil {
		return 0, err
	}
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return 0, err
	}
	start := time.Now()
	if _, err := conn.Write(data); err != nil {
		return 0, err
	}
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil {
		return 0, err
	}
	reply, err := icmp.ParseMessage(1, buf[:n])
	if err != nil {
		return 0, err
	}
	echo, ok := reply.Body.(*icmp.Echo)
	if !ok || echo.Seq != 1 {
		return 0, net.ErrClosed
	}
	return time.Since(start), nil
}

func TestLiveInboundForwarding(t *testing.T) {
	stateDir := os.Getenv("NB_TEST_STATE_DIR")
	if stateDir == "" {
		t.Skip("NB_TEST_STATE_DIR not set")
	}
	key := os.Getenv("NB_SETUP_KEY")
	if key == "" {
		key = "saved-state-reconnect"
	}
	m, err := NewManager(Config{
		SetupKey:      key,
		ManagementURL: os.Getenv("NB_MANAGEMENT_URL"),
		DeviceName:    "netbird-test-device",
		StateDir:      stateDir,
		LogLevel:      "info",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer stopCancel()
		if err := m.Stop(stopCtx); err != nil {
			t.Error(err)
		}
	}()
	var status Status
	deadline := time.Now().Add(15 * time.Second)
	for {
		syncResp, syncErr := m.client.GetLatestSyncResponse()
		if syncErr == nil && syncResp.GetNetworkMap() != nil {
			status, err = m.Status()
			if err == nil && status.Connected {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("netbird did not connect: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	host := strings.Split(status.NetBirdIP, "/")[0]
	if host == "" {
		t.Fatal("no netbird address")
	}

	tcpListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcpListener.Close()
	go func() {
		for {
			conn, err := tcpListener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(conn)
		}
	}()
	tcpPort := strconv.Itoa(tcpListener.Addr().(*net.TCPAddr).Port)

	SetInboundAuthorizer(func(int, string, string) bool { return false })
	deniedCtx, deniedCancel := context.WithTimeout(ctx, 3*time.Second)
	deniedConn, deniedErr := m.DialContext(deniedCtx, "tcp", net.JoinHostPort(host, tcpPort))
	deniedCancel()
	if deniedErr == nil {
		_ = deniedConn.SetDeadline(time.Now().Add(time.Second))
		_, deniedErr = deniedConn.Write([]byte("x"))
		if deniedErr == nil {
			buf := make([]byte, 1)
			_, deniedErr = deniedConn.Read(buf)
		}
		_ = deniedConn.Close()
	}
	SetInboundAuthorizer(func(int, string, string) bool { return true })
	if deniedErr == nil {
		t.Fatal("denied inbound connection unexpectedly succeeded")
	}

	tcpConn, err := m.DialContext(ctx, "tcp", net.JoinHostPort(host, tcpPort))
	if err != nil {
		t.Fatal(err)
	}
	defer tcpConn.Close()
	_ = tcpConn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := tcpConn.Write([]byte("netbird-inbound")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len("netbird-inbound"))
	if _, err := io.ReadFull(tcpConn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "netbird-inbound" {
		t.Fatalf("tcp echo mismatch: %q", buf)
	}

	udpListener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer udpListener.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := udpListener.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = udpListener.WriteToUDP(buf[:n], addr)
		}
	}()
	udpPort := strconv.Itoa(udpListener.LocalAddr().(*net.UDPAddr).Port)
	udpConn, err := m.DialContext(ctx, "udp", net.JoinHostPort(host, udpPort))
	if err != nil {
		t.Fatal(err)
	}
	defer udpConn.Close()
	_ = udpConn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := udpConn.Write([]byte("netbird-udp")); err != nil {
		t.Fatal(err)
	}
	udpBuf := make([]byte, len("netbird-udp"))
	if _, err := io.ReadFull(udpConn, udpBuf); err != nil {
		t.Fatal(err)
	}
	if string(udpBuf) != "netbird-udp" {
		t.Fatalf("udp echo mismatch: %q", udpBuf)
	}
}
