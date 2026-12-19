# Local patches to github.com/netbirdio/wireguard-go

Pinned from `v0.0.0-20261021152105-0de46b309cdb` (see `core/go.mod`).

- `tun/netstack/inbound.go` / `tun.go`: add a process-wide inbound TCP/UDP
  forwarder hook. When a handler is installed, traffic from peers addressed to
  a local netstack address is offered to it before gVisor would reset or drop
  the connection, so FlClash can forward same-port connections to local apps.
