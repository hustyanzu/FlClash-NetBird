# FlClash-NetBird

**English** · [简体中文](README_zh_CN.md)

FlClash-NetBird is a fork of [FlClash](https://github.com/concord-net/FlClash) v0.9.5 with an embedded [NetBird](https://github.com/netbirdio/netbird) client.

It is not an official FlClash or NetBird project. NetBird management, signal, relay, and network services are not provided by this app; you supply your own Management URL (optional) and Setup Key.

## What this fork changes

- **Embedded NetBird client** in userspace/netstack mode. FlClash remains the only Android VPN/TUN service.
- **Split routing:** NetBird target traffic goes through an in-process `NETBIRD` outbound with prepended rules; everything else follows the mihomo rules. No extra local proxy port is opened.
- **Dynamic targets:** routes, subnets, addresses, and domains come from the live NetBird network map and are published to the VPN routes.
- **Independent lifecycle:** NetBird starts with the app process, not only after the VPN/TUN starts. Sockets use a process-level Android network bind before TUN, then `VpnService.protect`.
- **Access control:** the Android app allow/deny list applies to outbound traffic; inbound sessions use the same access-control settings plus an explicit inbound toggle. Inbound fails closed without an authorizer.
- **Setup:** Setup Key authentication only, optional Management URL, configurable Device Name, inbound toggle, and local credential clearing (does not delete the device from the NetBird panel).
- **Fork hygiene:** upstream update checks and update settings are removed. The About page lists this fork, the original FlClash project, and original contributors.
- **Identity:** display name `FlClash-NetBird`, Android application ID `io.github.hustyanzu.flclashnetbird` (debug builds add `.dev`), independent semantic versioning starting at `0.10.0`.

## Usage

1. Install an APK from the [Releases](https://github.com/hustyanzu/FlClash-NetBird/releases) page (once published).
2. Open **NetBird** in the sidebar.
3. Set **Management URL** if using a self-hosted or custom NetBird service, set **Device Name**, and enter a **Setup Key**.
4. Enable NetBird and start FlClash as usual. The VPN allow/deny list applies to NetBird outbound traffic as well.
5. Use **Enable inbound** to allow remote NetBird peers to reach local services; it uses the same access-control settings. Turning it off denies inbound sessions.
6. **Clear credentials** stops NetBird and removes the local Setup Key and peer state. It does not remove the device from the NetBird panel.

## Build from source

Requirements: Flutter 3.50.x, Go 1.27.x, Android NDK r28c, JDK 17, and Git submodules.

```bash
git submodule update --init --recursive
flutter pub get
flutter build apk --release --target-platform android-arm64
```

For release signing, put the keystore at `android/app/keystore.jks` and add `storePassword`, `keyAlias`, and `keyPassword` to `android/local.properties`. Both files are gitignored; never commit them.

The fork vendors patched copies of NetBird, `wireguard-go`, and `anet` under `core/third_party/`; see each `PATCHES.md`. Technical notes and device findings live in `core/netbird/POC.md`.

## Status and known limitations

This is still early, experimental software; do not treat it as a stable release.

- Verified on one Android tablet (arm64) only; other Android ABIs and desktop builds have not been release-tested.
- NetBird runs in netstack mode: ICMP ping is not supported and multicast/broadcast forwarding is unavailable. Local discovery protocols such as LocalSend or KDE Connect may need manual IP entry.
- Network-switch reconnect and long-running background behavior still need broader testing.
- Upstream release/changelog tooling and some technical identifiers (`com.follow.clash` namespace, `FlClashCore`, `FlClashHelperService`, `FlClash MITM CA`) remain for compatibility.
- Upstream auto-update and update checks are intentionally disabled; this fork does not track upstream `main`.

## License and attribution

- This fork is licensed under the **GNU General Public License v3.0**; see `LICENSE`.
- FlClash is by the original FlClash authors and contributors: [concord-net/FlClash](https://github.com/concord-net/FlClash). Original contributors are credited on the About page.
- Built on Clash.Meta/mihomo and integrates NetBird, wireguard-go, and anet under their respective licenses.
- NetBird is a separate open-source project and trademark of its owners. This fork uses a recolored FlClash glyph, not the NetBird logo, and is not affiliated with or endorsed by NetBird.
