# CubeDock 方块码头

<p align="center">
  <a href="https://github.com/emuyx/CubeDock/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/emuyx/CubeDock?color=f2a0bc&label=release"></a>
  <a href="https://github.com/emuyx/CubeDock/releases"><img alt="Total downloads" src="https://img.shields.io/github/downloads/emuyx/CubeDock/total?color=f2a0bc&label=downloads"></a>
  <a href="https://github.com/emuyx/CubeDock/actions/workflows/release.yml?query=branch%3Amain"><img alt="Build" src="https://img.shields.io/github/actions/workflow/status/emuyx/CubeDock/release.yml?branch=main&label=build"></a>
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27.5-8fe3d2?logo=go&logoColor=white">
  <img alt="MIT" src="https://img.shields.io/badge/license-MIT-f2a0bc">
  <a href="https://emuyx.github.io/CubeDock/"><img alt="Pages" src="https://img.shields.io/badge/docs-GitHub%20Pages-8fe3d2"></a>
</p>

把网易版 Minecraft 的「本地联机」房间，接到你自己的 Bedrock 服务器上。
下载、打开、按向导点几下，就能开房啦 (｡•ᴗ•｡)

[项目主页](https://emuyx.github.io/CubeDock/) · [使用文档](https://emuyx.github.io/CubeDock/docs.html) · [下载](https://github.com/emuyx/CubeDock/releases/latest) · [测试版构建](https://github.com/emuyx/CubeDock/actions/workflows/release.yml?query=branch%3Amain) · [Issues](https://github.com/emuyx/CubeDock/issues)

> 稳定版 **v0.6.9**：推荐日常使用，去 [Releases](https://github.com/emuyx/CubeDock/releases/latest) 下载对应系统的包就好。
> `main` 当前是开发版 **v0.7.1-dev**；想尝鲜也可以看 [GitHub Actions 的测试版构建](https://github.com/emuyx/CubeDock/actions/workflows/release.yml?query=branch%3Amain)，只是可能不太稳定 (｡•́︿•̀｡)

## 它适合谁

- 服务器已经原生支持网易协议（RakNet v8），想让网易玩家从「本地联机」进来。
- 不想研究协议、抓包或改客户端，希望有个网页控制台点点点。
- 需要同时管理多个网易账号 / 多个房间，或想先试代理模式再切到转服模式。

> 标准 Bedrock Dedicated Server（BDS）不能直接用哦，服务端必须支持网易协议。

## 第一次使用

1. 去 [Releases](https://github.com/emuyx/CubeDock/releases/latest) 下载对应系统的包。
2. Windows 双击 `CubeDock.exe`；Linux / macOS 解压后在终端运行（必要时先 `chmod +x`）；Android 安装匹配架构的 APK（真机一般选 arm64）。
3. 桌面端会自动打开控制台（默认 `http://127.0.0.1:18321/`），第一次按页面提示创建管理员；Android 打开即用，无需管理员注册或登录。
4. 按向导填好服务器地址、登录网易账号、启动房间。手机在游戏「本地联机」里搜索房间号就能进。

> Android 使用 Keystore 保存凭据，并通过前台服务在锁屏/后台保持运行；MIUI / HyperOS、ColorOS、OriginOS、EMUI / HarmonyOS、Flyme 等厂商系统还需在系统设置里允许 CubeDock 自启动和后台运行。
> 桌面端和 Android 共用同一套引擎、账号、配置和房间逻辑。控制台以浏览器为主；此外还提供非交互式 CLI，详见使用文档。

更细的步骤、常见问题和故障排查都在 [使用文档](https://emuyx.github.io/CubeDock/docs.html)。第一次用不用着急，慢慢来 (｡•ᴗ•｡)

## 两种连接方式

| | 代理模式（推荐先试） | 转服模式 |
| --- | --- | --- |
| 怎么走 | 玩家 → CubeDock → 你的服务器 | 玩家 → 本地大厅 → 你的服务器 |
| 优点 | 配置最少、开房快；可选 PROXY v2 透传真实 IP | 可预载资源包、玩家直连（天然真实 IP） |
| 适合 | 想尽快开起来 | 需要大厅、资源包或玩家直连 |

拿不准就先用代理模式，之后在「配置方案」里随时能改。

## 当前状态

| 能力 | 状态 |
| --- | --- |
| 代理 / 转服真实进服、资源包（含可选 PROXY v2 真实 IP） | ✅ 实机验证 |
| 互通版 / 网易手游 / 4399 手游登录 | ✅ 真机验证登录、开房、进服 |
| 多账号 / 多房间、配置方案与房间管理、房间组件 | ✅ 实机验证 |
| 转服多目标选服菜单（最多 8 个目标） | ✅ 实机验证 |
| 玩家观测快照与本地玩家档案（仅本机，不进备份/诊断包） | ✅ 可用（字段以客户端上报为准） |
| 房间发现查询（只读 CLI）与诊断检查 | ✅ 可用（真实账号实测） |
| 平台 | ✅ Windows / Linux / macOS；Android arm64 / x86_64 |
| 加密 / 动态资源包 | 🚧 暂不支持 |

> 这是目前的验证范围，不代表所有服务器/客户端组合都一定顺利。遇到问题欢迎带「诊断」页导出的脱敏诊断包来提 Issue，但请不要发账号、token 或数据目录。

## 给开发者

需要 Go 1.27.5 和 Node.js 24。

```powershell
# Windows 一键构建
.\scripts\build.ps1
.\build\CubeDock.exe
```

```bash
# Linux / macOS
git clone https://github.com/emuyx/CubeDock.git
cd CubeDock
go build -trimpath -o build/bin/CubeDockMain ./cmd/cubedock
./build/bin/CubeDockMain
```

Android 构建（需要 JDK 21、Android SDK/NDK、gomobile）：`.\scripts\build_android.ps1`，正式签名加 `-Release`。常用检查：

```bash
go test ./... && go vet ./...
go -C limbo test ./... && go -C limbo vet ./...
npm --prefix webui-src ci && npm --prefix webui-src run lint && npm --prefix webui-src run build
```

站点文件在 `site/`，`docs.html` 是使用文档；更完整的开发说明见 `webui-src/README.md`。

> 本项目使用 AI 辅助开发：代码、文档与说明都有 AI 参与生成和整理；想理解实现或二次改写时，建议同样借助 AI 一起阅读和修改。

## 许可

CubeDock 原创代码（含 `internal/netease` 认证链）使用 MIT，`Copyright (c) 2026 emuyx`；第三方组件各自保留其许可证，详见 [NOTICE](NOTICE)、[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 和 [LICENSE](LICENSE)。

> CubeDock 是独立项目，与 Mojang、Microsoft、网易无隶属关系；不附带游戏客户端或官方资源。使用网易账号与本地联机功能可能受网易服务条款约束，风险由使用者承担。
