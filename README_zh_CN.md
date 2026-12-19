# FlClash-NetBird

[English](README.md) · **简体中文**

FlClash-NetBird 是基于 [FlClash](https://github.com/concord-net/FlClash) v0.9.5 的分支，内嵌了 [NetBird](https://github.com/netbirdio/netbird) 客户端。目的是解决 FlClash 和 NetBird 同时使用时都需要占用 Android VPN 的问题。只提供与维护 Android 客户端。

本项目不是 NetBird 的官方项目。

## 增加功能

- **内嵌 NetBird 客户端**，使用 userspace/netstack 模式；Mihomo 分流。
- **访问控制：** Flclash 内置的Android 应用允许/拒绝列表同时作用于 NetBird 出站与入站
- **配置：** 暂时仅使用 Setup Key 认证；可选 Management URL、可选设备名称、入站开关。

## 从源码构建

需要 Flutter 3.50.x、Go 1.27.x、Android NDK r28c、JDK 17 及 Git 子模块。

```bash
git submodule update --init --recursive
flutter pub get
flutter build apk --release --target-platform android-arm64
```

正式签名需将 keystore 放到 `android/app/keystore.jks`，并在 `android/local.properties` 写入 `storePassword`、`keyAlias`、`keyPassword`。这两个文件都在 gitignore 中，不要提交。

本 fork 在 `core/third_party/` 下自带修改过的 NetBird、`wireguard-go` 和 `anet`，补丁说明见各自的 `PATCHES.md`。技术记录和设备验证见 `core/netbird/POC.md`。

## 状态与已知限制

目前仍是早期实验性版本。大量 Vibe Code。

- 仅在 Android 15（arm64）上验证；其他 ABI 和桌面版本未做发布验证。
- NetBird 运行在 netstack 模式，不支持 ICMP ping，也不转发组播/广播；LocalSend、KDE Connect 等局域网发现协议可能需要手动填写 IP。
- 网络切换重连和长时间后台运行稳定性还需要更多测试。
- 上游自动更新与更新检查已禁用；本 fork 不跟随上游 `main`。

## 许可与致谢

- 本 fork 使用 **GNU General Public License v3.0**，见 `LICENSE`。
- FlClash 由原作者及贡献者开发：[concord-net/FlClash](https://github.com/concord-net/FlClash)，原贡献者已在关于页面署名。
- 底层使用 Clash.Meta/mihomo，并集成 NetBird、wireguard-go 和 anet，分别遵循各自的开源协议。
- NetBird 是独立的开源项目及相关权利人的商标。
