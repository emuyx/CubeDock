# CubeDock 控制台（React + 自研 HyperOS/MIUIX 风格 UI 层）

`webui-src` 是 CubeDock 浏览器控制台源码，构建产物写入
`internal/webui/dist`，再由 `internal/webui/embed.go` 内嵌进 Go 二进制。

```bash
cd webui-src
npm install
npm run build
npm run build:demo   # 本地测试用 demo 包，输出到 build/demo（不发布）

# 工程检查（CI 也执行）
npm run lint           # ESLint（src/）
npm run format:check   # Prettier
npm run test:e2e       # Playwright 关键冒烟（demo API，默认 Chromium）
npm run test:e2e:install  # 首次运行前安装 Chromium

cd ..
.\scripts\build.ps1   # Windows：构建 launcher + 主程序 + limbo
```

Playwright 使用 `vite dev` + `demo.html`（内存模拟 API），不连接真实账号；
本地 Windows 可用 `PLAYWRIGHT_CHANNEL=msedge npm run test:e2e` 复用已安装的
Edge，避免下载浏览器。

开发模式（Vite 5173，API 代理到本机 18321）：

```bash
npm run dev
```

页面结构：

- `/login`：桌面端管理员登录；首次启动时在本机创建管理员账号和密码；
  Android 由宿主注入本地会话 Cookie，直接进入控制台，无需管理员注册/登录；
- `/`：侧边导航 **主页 / 账号与房间 / 配置方案 / 组件中心 / 控制台 / 诊断 / 常见问题 / 设置**；
  移动端用汉堡按钮打开抽屉；
- 首次启动（无账号）自动进入设置向导：连接设置 → 添加账号 → 运行预检 → 开始房间；
  还没有配置方案时，向导会提示先到「配置方案」页添加；
- 主页显示房间号、全局启动/停止、上游状态和统计卡；
- 账号页支持搜索、状态筛选、排序、批量粘贴 sauth 导入，并为账号选择/切换配置方案；
- 配置方案页支持新建、复制、删除方案，按「连接 / 房间 / 资源包 / 提示页面」编辑服务器、
  房间名、人数、标签、准入等级、公开性/平台位、房间组件、自动转服和 limbo 表单；
  只有绑定了运行中房间的方案会被锁定，其他方案仍可编辑；可按方案扫描/拉取资源包；
- 组件中心页可选择账号浏览，搜索关键词 / 组件 ID / 组件码、只看免费、查看开发者主页并免费领取；
  配置方案「房间组件」可粘贴 ID 或跳转组件中心；
- 侧边栏每个账号可打开独立仪表盘：单账号启动/停止/重连、切换方案、资源包、好友申请、
  诊断和房间日志；
- 设置页只保留全局项（控制台端口、limbo 路径、自动启动全部房间）以及配置备份/恢复；
- 控制台显示事件日志并可输入 `help` / `list` / `kick`，支持 ↑/↓ 历史；
- 玩家弹窗分「已进入世界 / 网易房间成员」两个标签；房间成员包含未进入世界的玩家，
  可按房间玩家 ID 踢出；世界玩家列表、踢人和请求转服只适用于代理模式；
- 诊断页只读检查服务器、中转房间、资源包、账号、占用和本地环境，可复制/下载脱敏报告；
  房间停止时不会误报“中转房间不可达”；
- 账号登录支持互通版邮箱、网易手游、4399 手游邮箱/密码，以及 sauth/会话导入；
- Playwright 测试复用 `demo.html` + `src/demoApi.js` 的内存模拟 API，不连接真实服务；
  公开站点不再提供 demo 页面，`build:demo` 仅输出到忽略目录 `build/demo`。

安全约束：

- 控制台登录页与主界面是同一个 SPA；服务器对 `/login` 返回 `dist/index.html`；
- 首个管理员初始化只允许 loopback；登录有按 IP 的限速和会话上限；
  Android 宿主托管本地会话，跳过初始化/密码登录；
- 生产 CSP 允许 `style-src 'unsafe-inline'`（界面运行时样式类），脚本仍只允许同源；
- `/assets/` 和 `/favicon.svg` 免登录访问，其余页面和 API 需要管理员会话
  （Android 由应用宿主注入会话 Cookie）；
- `/api/session/*` 只允许本机访问，避免网易密码/会话经局域网明文传输；
- 前端依赖全部来自本地 `node_modules`，不访问外部 CDN。
