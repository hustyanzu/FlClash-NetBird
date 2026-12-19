# FlClash-NetBird

[English](README.md) · **简体中文**

FlClash-NetBird 是基于 [FlClash](https://github.com/concord-net/FlClash) v0.9.5 的分支，内嵌了 [NetBird](https://github.com/netbirdio/netbird) 客户端。

本项目不是 FlClash 或 NetBird 的官方项目。本软件不提供 NetBird 管理、信令、中继或网络服务；Management URL（可选）、Setup Key 及相应网络均由使用者自行配置和负责。

## 这个 fork 改了什么

- **内嵌 NetBird 客户端**，使用 userspace/netstack 模式；FlClash 仍是唯一的 Android VPN/TUN 服务。
- **分流：** NetBird 目标流量走进程内 `NETBIRD` 出站和前置规则，其余流量继续遵循 mihomo 规则；不额外开放本地代理端口。
- **动态目标：** 路由、子网、地址和域名来自 NetBird 实时网络状态，并同步到 VPN 路由。
- **独立生命周期：** NetBird 随应用进程启动，不依赖 VPN/TUN 先启动；TUN 启动前通过进程级网络绑定保护 socket，TUN 启动后使用 `VpnService.protect`。
- **访问控制：** Android 应用允许/拒绝列表同时作用于 NetBird 出站；入站使用相同访问控制设置，并额外提供入站开关；没有授权器时默认拒绝。
- **配置：** 仅使用 Setup Key 认证；Management URL 可选、设备名称可配置、支持入站开关和本地清除凭据（不会从 NetBird 面板删除设备）。
- **fork 整理：** 移除上游自动更新和检查更新；关于页面同时列出本项目、原 FlClash 项目及原贡献者。
- **独立身份：** 显示名称 `FlClash-NetBird`，Android applicationId `io.github.hustyanzu.flclashnetbird`（debug 叠加 `.dev`），独立语义化版本从 `0.10.0` 开始。

## 使用

1. 从 [Releases](https://github.com/hustyanzu/FlClash-NetBird/releases) 安装 APK（发布后）。
2. 打开侧边栏的 **NetBird**。
3. 如使用自建或自定义 NetBird 服务，填写 **管理 URL**；设置 **设备名称** 和 **Setup Key**。
4. 启用 NetBird 并按平时方式启动 FlClash；VPN 的允许/拒绝列表同样作用于 NetBird 出站流量。
5. 打开 **开启入站** 可让远端 NetBird 对端访问本机服务，使用相同访问控制；关闭后拒绝入站。
6. **清除凭据** 会停止 NetBird 并删除本机 Setup Key 和 peer 状态，但不会删除 NetBird 面板中的设备。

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

目前仍是早期实验性版本，不要当作稳定版使用。

- 仅在 Android 平板（arm64）上验证；其他 ABI 和桌面版本未做发布验证。
- NetBird 运行在 netstack 模式，不支持 ICMP ping，也不转发组播/广播；LocalSend、KDE Connect 等局域网发现协议可能需要手动填写 IP。
- 网络切换重连和长时间后台运行稳定性还需要更多测试。
- 上游的发布/changelog 工具及部分技术标识（`com.follow.clash` namespace、`FlClashCore`、`FlClashHelperService`、`FlClash MITM CA`）仍为兼容性保留。
- 上游自动更新与更新检查已禁用；本 fork 不跟随上游 `main`。

## 许可与致谢

- 本 fork 使用 **GNU General Public License v3.0**，见 `LICENSE`。
- FlClash 由原作者及贡献者开发：[concord-net/FlClash](https://github.com/concord-net/FlClash)，原贡献者已在关于页面署名。
- 底层使用 Clash.Meta/mihomo，并集成 NetBird、wireguard-go 和 anet，分别遵循各自的开源协议。
- NetBird 是独立的开源项目及相关权利人的商标。本 fork 使用重新配色的 FlClash 图形，不使用 NetBird 图标，与 NetBird 官方无关联或背书关系。
