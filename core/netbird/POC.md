# NetBird integration: milestone 1 PoC

Status: verified on a real Android tablet against a self-hosted Management:
Setup Key login, saved-state reconnect, dynamic target publication, TUN routes,
outbound traffic over the NetBird outbound, and inbound connections from a
remote NetBird peer to local apps with access-control enforcement.

## Locked version

- `github.com/netbirdio/netbird` `v0.85.2` (`client/embed`, userspace netstack).
- Go core toolchain: Go 1.27.5 (`core/go.mod` asks for 1.27.0).
- Local patches: `core/third_party/anet` and `core/third_party/netbird`, both
  documented in their `PATCHES.md`.

## Findings

1. **Android / gomobile / netstack**
   - `client/embed.New` sets `NB_USE_NETSTACK_MODE=true` and
     `NB_NETSTACK_SKIP_PROXY=true`, so no local SOCKS5 listener is opened and the
     kernel TUN path is not used.
   - `GOOS=android CGO_ENABLED=0 go build ./...` passes for `arm64`, `amd64` and
     `arm`; the pruned `core/third_party/anet` fixes the Go 1.27 link failure
     (`invalid reference to net.zoneCache`).
   - `gomobile bind` for `android/arm,android/arm64,android/amd64` with
     `-tags=with_gvisor -ldflags="-w -s"` succeeds once `core/mobile` imports
     `core/netbird`.
   - On Android SELinux denies Go's netlink interface lookup, so the vendored
     `client/internal/stdnet/discover_pion.go` enumerates interfaces through
     `github.com/wlynxg/anet` (ioctl); ICE candidates and STUN probes work.
     Reconnect on network switch relies on the runtime's network-change path
     and NetBird's own retry loop.

2. **Setup Key login**
   - The host `TestLiveLogin` uses `NB_SETUP_KEY`; with it unset it skips.
   - With a deliberately invalid key, `Start` reaches
     `https://api.netbird.io:443`, performs the login RPC and returns
     `InvalidArgument: invalid setup-key ...`, so the auth path is wired.
   - A real one-time Setup Key login against a self-hosted Management was
     verified: the peer got an address and FQDN, reported connected, published
     its subnet prefix and exact FQDN as targets, wrote `config.json` under the
     state dir (0700 dir, 0600 file) and opened no local socks5 listener.
     Restarting with the saved state reconnected without using the Setup Key
     again (tested with a non-registering placeholder key).
   - The test network had no other peers, routes or custom domains, so peer
     data-plane traffic and domain DNS routing were not exercised.

3. **Socket protect / no loop**
   - FlClash's Android core installs `socketProtection` and activates
     `VpnService.protect(fd)` in `TunHandler.start`; mihomo sockets go through
     `dialer.DefaultSocketHook` (`core/lib.go`).
   - NetBird v0.85.2's `client/net/protectsocket_android.go` returns early from
     `ControlProtectSocket` when `netstack.IsEnabled()`. In embed mode that skips
     `SetAndroidProtectSocketFn` for management/signal/relay/ICE/WireGuard
     sockets, which would let FlClash's own TUN capture them and risk a loop.
   - `core/third_party/netbird` removes that early return. The vendored copy is
     used by every build (host and Android), and `core/netbird.SetProtectSocket`
     calls `client/net.SetAndroidProtectSocketFn`. FlClash's Android core should
     activate that callback together with `socketProtection.activate`.
   - Because protect is per socket at the Android VPN layer, NetBird sockets
     bypass the VPN regardless of the user's app allow/deny list; other apps'
     traffic still enters FlClash's TUN and is subject to the app list and mihomo
     rules. NetBird starts with the app process, independently of the VPN/TUN:
     while no TUN is active a process-level protector binds sockets to the
     non-VPN underlying network (`Network.bindSocket(FileDescriptor)`), and once
     `TunHandler.start` runs its `VpnService.protect` callback takes over and
     `networkChanged` reconnects NetBird with the TUN protector. Inbound is
     enabled only while the TUN is active and fails closed when no authorizer is
     installed.
   - NetBird's `client/grpc` (management), `client/internal/relay`,
     `client/internal/stdnet` (ICE bind) and `client/net` dial/listen paths all
     go through the protected `client/net` dialer/listener on Android.

4. **mihomo outbound and dynamic rule injection**
   - The pinned Clash.Meta fork (`fea29264`) has no proxy-type registration hook;
     `adapter.ParseProxy` is a closed switch, so `adapter.RegisterProxyAdapter`
     does not exist. No Clash.Meta modification is required for injection:
     after `config.ParseRawConfig`, assign
     `cfg.Proxies["NETBIRD"] = adapter.NewProxy(outboundAdapter)` and prepend
     `rules.ParseRule(...)` wrapped by `rules/wrapper.NewRuleWrapper`, then pass
     the config to `hub.ApplyConfig`. `TestInjectedProxyAndRuleReachMihomo`
     proves the proxy and rule become visible in `tunnel.Proxies()` /
     `tunnel.Rules()` and match.
   - The FlClash core controls `core/config.go`'s `applyConfig` and can inject
     there before `hub.ApplyConfig`; injected rules must come before the
     profile's rules.
   - NetBird's runtime targets should come from `Status()` (local/peer IPs and
     routes) and `GetLatestSyncResponse` (routing peers, DNS groups/domains).
     For target updates without tearing down listeners, mihomo exposes
     `tunnel.UpdateRules` / `tunnel.UpdateProxies`; a full `applyConfig` reload is
     the fallback. Which path is safe for live connections is to be verified in
     milestone 2.
   - The outbound adapter should be a thin `C.ProxyAdapter` (pooling through
     `adapter.NewProxy`), not a local TCP proxy listener.

5. **DNS / custom NetBird domains**
   - `metadata.RemoteAddress()` keeps `metadata.Host` when the domain is present,
     and NetBird's `embed.Client.DialContext` reaches wireguard-go netstack's
     `DialContext`, which resolves hostnames via NetBird's own netstack DNS
     (`LookupContextHost`). Domain rules that hit the NetBird outbound before
     mihomo resolves can therefore pass the hostname through to NetBird DNS.
   - If mihomo resolves first (normal TUN DNS hijack or redir-host), NetBird
     private domains need a custom DNS path: NetBird reports DNS group servers
     and domains in `FullStatus.NSGroupStates`; the plan is a netstack-backed
     resolver (or `nameserver-policy` routed through the NetBird outbound) in
     milestone 4.

## Risks and remaining verification

- Confirmed on the tablet: Setup Key login, saved-state reconnect, dynamic
  targets, TUN route convergence, outbound via the mixed proxy/`NETBIRD`
  outbound, real-peer inbound to LocalSend, and inbound denial for a non-listed
  app. Network switch/background stability and UDP inbound UID resolution on
  real peers still need longer soak testing.
- NetBird netstack does not answer ICMP ping; multicast discovery (for example
  LocalSend/KDE Connect discovery) is not forwarded, so peers may need a
  manually entered NetBird address.
- APK size: stripped `.so` grew from 59.7/63.6/68.4 MB to 91.6/97.3/103.9 MB
  (arm/arm64/x86_64) with netbird linked; the three-ABI AAR grew by 34 MB
  (71.0 MB -> 105.1 MB). `-ldflags="-w -s"` and `llvm-strip --strip-unneeded`
  leave the size unchanged; the arm64 release APK measures 72.9 MB.
- NetBird's MVS raised some existing core dependencies (for example
  `miekg/dns` 1.1.63 -> 1.1.72); host core tests pass except the pre-existing
  timing failure `TestTestDelayQueuesWhenTheTimeoutIsUnset`, which also fails on
  the untouched baseline.
- `client/embed` sets process-wide environment variables, so only one embedded
  client instance per process is supported.

## Reproduced commands

```bash
# host build, vet and tests (Go 1.27.5 on PATH)
cd core
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 go vet . ./netbird
CGO_ENABLED=0 go test -count=1 ./netbird/
CGO_ENABLED=0 go test -count=1 -skip TestTestDelayQueuesWhenTheTimeoutIsUnset .

# Android compile checks
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build ./...
GOOS=android GOARCH=amd64 CGO_ENABLED=0 go build ./...
GOOS=android GOARCH=arm GOARM=7 CGO_ENABLED=0 go build ./netbird
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go vet "-tags=with_gvisor" . ./mobile ./tun ./platform ./netbird

# gomobile bind (needs JDK 17, Android SDK platform, NDK 28.2.13676358)
export JAVA_HOME=/path/to/jdk17
export ANDROID_HOME=/path/to/android-sdk
export ANDROID_NDK_HOME=$ANDROID_HOME/ndk/28.2.13676358
gmb_dir="$(mktemp -d)"
PATH="$gmb_dir:$JAVA_HOME/bin:$PATH" go build -o "$gmb_dir/" golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
PATH="$gmb_dir:$JAVA_HOME/bin:$PATH" gomobile bind \
  -trimpath -target=android/arm,android/arm64,android/amd64 -androidapi=24 \
  -javapkg=com.follow.clash.core -tags=with_gvisor -ldflags="-w -s" \
  -o /tmp/core.aar ./mobile

# real login (needs a throwaway Key; never commit it)
NB_SETUP_KEY=... CGO_ENABLED=0 go test -count=1 -run TestLiveLogin -v ./netbird/
```
