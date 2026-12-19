# FlClash-NetBird

**English** · [简体中文](README_zh_CN.md)

FlClash-NetBird is a fork of [FlClash](https://github.com/concord-net/FlClash) v0.9.5 with an embedded [NetBird](https://github.com/netbirdio/netbird) client. Its goal is to solve the problem of FlClash and NetBird both requiring the Android VPN at the same time. Only the Android client is provided and maintained.

This project is not an official NetBird project.

## Added features

- **Embedded NetBird client**, using userspace/netstack mode; mihomo split routing.
- **Access control:** FlClash's built-in Android app allow/deny list applies to both NetBird outbound and inbound traffic.
- **Configuration:** currently Setup Key authentication only; optional Management URL, optional device name, and inbound toggle.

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

This is still early experimental software. Lots of vibe coding.

- Verified only on Android 15 (arm64); other Android ABIs and desktop builds have not been release-tested.
- NetBird runs in netstack mode: ICMP ping is not supported and multicast/broadcast forwarding is unavailable. Local discovery protocols such as LocalSend or KDE Connect may need manual IP entry.
- Network-switch reconnect and long-running background behavior still need broader testing.
- Upstream auto-update and update checks are intentionally disabled; this fork does not track upstream `main`.

## License and attribution

- This fork is licensed under the **GNU General Public License v3.0**; see `LICENSE`.
- FlClash is by the original FlClash authors and contributors: [concord-net/FlClash](https://github.com/concord-net/FlClash). Original contributors are credited on the About page.
- Built on Clash.Meta/mihomo and integrates NetBird, wireguard-go, and anet under their respective licenses.
- NetBird is a separate open-source project and a trademark of its respective owner(s).
