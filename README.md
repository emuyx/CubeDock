# CubeDock 方块码头

<p align="center">
  <a href="https://github.com/emuyx/CubeDock/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/emuyx/CubeDock?color=f2a0bc&label=release"></a>
  <a href="https://github.com/emuyx/CubeDock/releases"><img alt="Total downloads" src="https://img.shields.io/github/downloads/emuyx/CubeDock/total?color=f2a0bc&label=downloads"></a>
  <a href="https://github.com/emuyx/CubeDock/actions/workflows/release.yml?query=branch%3Amain"><img alt="Build" src="https://img.shields.io/github/actions/workflow/status/emuyx/CubeDock/release.yml?branch=main&label=build"></a>
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27.4-8fe3d2?logo=go&logoColor=white">
  <img alt="MIT" src="https://img.shields.io/badge/license-MIT-f2a0bc">
  <a href="https://emuyx.github.io/CubeDock/"><img alt="Pages" src="https://img.shields.io/badge/docs-GitHub%20Pages-8fe3d2"></a>
</p>

把网易版 Minecraft 的「本地联机」房间，接到你自己的 Bedrock 服务器上。
下载、打开、按向导点几下，就能开房啦 (｡•ᴗ•｡)

[项目主页](https://emuyx.github.io/CubeDock/) · [使用文档](https://emuyx.github.io/CubeDock/docs.html) · [界面演示](https://emuyx.github.io/CubeDock/demo.html) · [下载](https://github.com/emuyx/CubeDock/releases/latest) · [测试版构建](https://github.com/emuyx/CubeDock/actions/workflows/release.yml?query=branch%3Amain) · [Issues](https://github.com/emuyx/CubeDock/issues)

> 当前稳定版是 **v0.5.7**，去 [Releases](https://github.com/emuyx/CubeDock/releases/latest) 下载对应系统的包就好。
> `main` 是开发版 **v0.6.2-dev**，包含尚未正式发布的新改动，偶尔也可能不太稳定。
> 想尝鲜的话，普通用户也可以直接去 [GitHub Actions 的测试版构建](https://github.com/emuyx/CubeDock/actions/workflows/release.yml?query=branch%3Amain) 下载 artifacts，解压方式和稳定版一样；只是不保证稳定，长期用还是推荐 Releases。

## 它适合谁

- 服务器已经原生支持网易 RakNet v8，想让网易玩家通过「本地联机」进来。
- 不想研究协议、抓包或者改客户端，希望有个网页控制台点点点。
- 需要同时管理多个网易账号 / 多个房间。
- 想先用最简单的代理模式，之后再按需要切到转服模式。

> 标准 Bedrock Dedicated Server（BDS）不能直接用哦，服务端必须支持网易协议。

## 第一次使用

1. 去 [Releases](https://github.com/emuyx/CubeDock/releases/latest) 下载对应系统的包。
2. Windows 双击 `CubeDock.exe`；Linux / macOS 在终端运行解压出的程序，必要时先 `chmod +x`；Android 安装与手机架构匹配的 APK（真机一般选 arm64）。桌面端第一次启动会创建管理员；Android 打开后直接进入控制台，无需管理员注册或登录。
3. 桌面端浏览器打开控制台（一般会自动打开，默认 `http://127.0.0.1:18321/`），第一次会让你创建管理员密码；Android 无需这一步。
4. 按页面向导填服务器地址、登录网易账号、启动房间。手机在网易版 Minecraft 的「本地联机」里搜索房间号就能进。

> 桌面端和 Android 版共用同一套引擎、账号、配置和房间逻辑。Android 使用 Keystore 保存凭据、系统文件选择器导入资源包，并通过前台服务在锁屏/后台保持运行。
>
> 控制台以浏览器为主。`main` 开发版同时提供非交互式 CLI（`cubedock status`、`rooms`、`logs`、`accounts`、`config`、`diagnostics`、`backup` 等）；旧版 TUI 已在 v0.5.x 移除。

更细的步骤在 [使用文档](https://emuyx.github.io/CubeDock/docs.html)。第一次用不用着急，慢慢来 (｡•ᴗ•｡)

## 两种连接方式

| | 代理模式（推荐先试） | 转服模式 |
| --- | --- | --- |
| 怎么走 | 玩家 → CubeDock → 你的服务器 | 玩家 → 本地大厅 → 你的服务器 |
| 优点 | 配置最少、开房快；可选 PROXY v2 透传真实 IP | 可预载资源包、玩家直连（天然真实 IP） |
| 适合 | 想尽快开起来 | 需要大厅、资源包或玩家直连 |

拿不准就先用代理模式，之后在「配置方案」里随时能改。

## 常见问题

- **标准 BDS 能直接用吗？** 不能，服务器要原生支持网易 RakNet v8；两种模式都一样。
- **网易客户端搜不到房间 / 开房失败？** 确认账号能登录、没在其他设备上登录、房间已经在线；提示 1351 时按页面完成验证，再点一次「登录并添加」。
- **玩家进来就断？** 先检查服务器协议、版本和资源包；转服模式还要确认玩家能直连服务器。
- **控制台打不开 / 忘记密码？** 默认 `http://127.0.0.1:18321/`；忘记密码就停止程序、备份数据目录、删除 `admin.json`，重启后重新创建（仅桌面端；Android 由应用托管本地会话，没有管理员密码）。
- **一个账号能开几个房间？** 一个账号一间房；多开几个账号就能多开几间。
- **自动加好友安全吗？** 自动向房间成员发送好友申请可能触发网易风控，存在封号风险。该开关默认关闭，只对当前运行房间生效，停止房间后自动归零；好友判定使用云端好友列表，已是好友的成员会跳过。请自行评估风险。
- **怎么反馈问题？** 控制台「诊断」页可以导出一份脱敏诊断包（包含当前/轮转日志、配置与诊断检查；不含 token、密码和完整 UID），也可以使用 CLI `cubedock diagnostics --out 文件`。附上诊断包更容易定位问题，请不要发送账号、token 或数据目录。
- **数据安全吗？** 凭证保存在本机数据目录，Windows 用 DPAPI，Android 用 Keystore，其他平台用 `0600` 权限。密码默认不保存；可选保存到 `account-passwords.dat`，同样受本机保护。不要把这些文件发给别人。

更多问题可以看 [文档的故障排查](https://emuyx.github.io/CubeDock/docs.html#troubleshooting) 或控制台里的「常见问题」页。先别急 (・∀・)

## 给开发者

从源码构建：

Windows：

```powershell
git clone https://github.com/emuyx/CubeDock.git
cd CubeDock
.\scripts\build.ps1
.\build\CubeDock.exe
```

Linux / macOS：

```bash
git clone https://github.com/emuyx/CubeDock.git
cd CubeDock
go build -trimpath -o build/bin/CubeDockMain ./cmd/cubedock
(cd limbo && go build -trimpath -o ../build/bin/limbo .)
./build/bin/CubeDockMain
```

Android（需要 JDK 21、Android SDK/NDK、gomobile）：

```powershell
.\scripts\build_android.ps1
.\scripts\build_android.ps1 -Release
```

需要 Go 1.27.4（`go.mod` 工具链）和 Node.js 24。常用检查：

```bash
go test ./...
go vet ./...
go -C limbo test ./...
go -C limbo vet ./...

npm --prefix webui-src ci
npm --prefix webui-src run lint
npm --prefix webui-src run format:check
npm --prefix webui-src run test:e2e:install   # 首次运行前安装 Chromium
npm --prefix webui-src run test:e2e
npm --prefix webui-src run build
```

Windows 一键构建：`.\scripts\build.ps1`。站点文件在 `site/`，`docs.html` 是使用文档，`demo.html` 是控制台演示。想提前试新代码可以看 GitHub Actions 的测试版构建，但那边不保证稳定。

## 当前状态

| 能力 | 状态 |
| --- | --- |
| 代理模式真实进服（含可选 PROXY v2 真实 IP）/ 转服 + 资源包 | ✅ 实机验证 |
| 多账号 / 多房间并发 | ✅ 多个真实 4399 账号同时开房 45 秒，0 掉线 |
| 互通版 / 网易手游 / 4399 手游登录 | ✅ 真机验证登录、开房、进服 |
| 配置方案 + 账号仪表盘 + 房间管理 | ✅ 实机验证 |
| 房间 A 类（默认成员权限 / 游戏模式 / 方案级就绪间隔） | ✅ 真实账号开房 |
| 三态公开性 + 仅 PE 平台位 + 在线平台切换 | ✅ 实机验证 |
| 自动转服（默认不显示转服菜单）/ 定时刷新房间号 | ✅ 本地测试 + 真机时序验证 |
| 房间组件 + 组件中心（方案级 `item_ids`，可选功能） | ✅ 实机验证：仅大厅卡片展示；客户端只下载不加载，实际加载取决于后端资源包 |
| 自动好友邀请（房间级一次性开关，默认关闭，有封号风险） | ✅ 真实账号验证（`main`，v0.6.0-dev） |
| 诊断包导出 / 日志轮转 | ✅ 本地测试（`main`，v0.6.0-dev） |
| 平台 | ✅ Windows / Linux / macOS 桌面端；Android arm64 / x86_64（真机登录/开房/进房、Keystore、SAF、后台保活已验证；签名 APK/AAB 随 v0.5.7 提供） |
| 命令行 | ✅ `main` 提供非交互式 CLI；旧版 TUI 已移除 |
| 房间玩家区分 / 自动刷新 / 头像 / 二维码 / 保活 / 本地密码 | ✅ 本地测试与 demo 验证 |
| 加密 / 动态资源包 | 🚧 暂不支持 |
| Linux WSL2（test/vet/race/构建/运行时冒烟） | ✅ 通过 |
| macOS 实机 | ⏳ 仅交叉编译/vet |
| `go test -race` | ✅ Linux WSL2（root + limbo） |

> 这些是目前的验证范围，不代表所有服务器/客户端组合都一定顺利。
> 遇到问题欢迎带「诊断」页导出的脱敏诊断包来提 Issue，但请不要发账号、token 或数据目录。

## 许可

CubeDock 原创代码（含 `internal/netease` 认证链）使用 MIT，`Copyright (c) 2026 emuyx`。
`vendor-src/nemc-tan-lobby-solver` 和 `limbo/third_party/gophertunnel` 仍是 MIT，各自保留 LICENSE。
v0.5.6 起的发布包只带程序 + 一份合并的 `THIRD_PARTY_NOTICES.txt`；v0.4.5 及更早的稳定版还包含 `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES.md` 和 `licenses/`。完整归属见 [NOTICE](NOTICE)、[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 和 [LICENSE](LICENSE)。

> CubeDock 是独立项目，与 Mojang、Microsoft、网易无隶属关系；不附带游戏客户端或官方资源。
> 使用网易账号与本地联机功能可能受网易服务条款约束，风险由使用者承担。
