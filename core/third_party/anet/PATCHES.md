# anet (vendored, patched)

Upstream: https://github.com/wlynxg/anet v0.0.5 (BSD 3-Clause, kept in LICENSE).

Patched copy used through `replace github.com/wlynxg/anet => ./third_party/anet`
in `core/go.mod`. NetBird's ICE stack (pion/transport stdnet) depends on anet,
and anet v0.0.5 fails to link on Go 1.27+ for `GOOS=android`:

    link: github.com/wlynxg/anet: invalid reference to net.zoneCache

Changes from upstream:

- `interface_android.go`: dropped the `//go:linkname` aliases of
  `net.zoneCache` and `golang.org/x/net/internal/socket.zoneCache`; both are
  now plain local variables. The aliases only kept the stdlib IPv6 zone cache
  warm; interface enumeration itself is unchanged. This mirrors what the
  in-tree copy in `core/Clash.Meta/component/iface/anet` does.
- Removed `mobile/` (gobind bindings, unused) and `go.sum` (module is
  consumed through the parent's sums).
