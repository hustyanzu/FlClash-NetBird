# netbird (vendored, patched, pruned)

Upstream: https://github.com/netbirdio/netbird tag `v0.85.2` (MIT, kept in LICENSE).
Used through `replace github.com/netbirdio/netbird => ./third_party/netbird`
in `core/go.mod`.

## Patch

`client/net/protectsocket_android.go`: removed the early return

    if netstack.IsEnabled() {
        return nil
    }

NetBird's embed mode (`client/embed`) forces `NB_USE_NETSTACK_MODE=true` and
`NB_NETSTACK_SKIP_PROXY=true`. With that environment the original
`ControlProtectSocket` silently skipped Android's `VpnService.protect` for every
NetBird control-plane, relay and WireGuard socket. In FlClash the same process
owns the VPN, so an unprotected NetBird socket is captured by FlClash's own TUN
and can loop back into its own NetBird outbound. Keeping the protect call makes
`client/net.SetAndroidProtectSocketFn` effective in netstack mode.

`client/internal/stdnet/discover_pion.go`: uses `github.com/wlynxg/anet` for
interface enumeration and addresses. Embed mode runs NetBird in netstack mode, so
`stdnet.NewNetWithDiscover` picks `pionDiscover`; on Android the standard
`net.Interfaces`/`Interface.Addrs` call netlink, which SELinux denies with
`route ip+net: netlinkrib: permission denied`, leaving ICE agents unable to
start and peers unreachable. The vendored `anet` uses ioctl on Android and
falls back to the standard library elsewhere.

## Pruning

Only the packages reachable from `core/netbird` (plus the files their
`//go:embed` directives reference) are kept; tests, `testdata`, `docs`, `e2e`,
the tray UI, the web proxy and the desktop client binaries are removed. The
module `go.mod` keeps the upstream requirement pins but drops the `toolchain`
line and `tool` block.

To refresh the copy, start from the module cache of the pinned version, copy the
packages `core` imports (checking every GOOS the FlClash core builds for), apply
the patch above, and rerun `go mod tidy` in `core`.
