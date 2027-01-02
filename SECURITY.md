# 安全问题反馈

不要在公开 Issue 中贴出可利用细节、真实会话、Cookie、密码或玩家数据。

报告请包含：版本、影响范围、最小复现步骤、脱敏后的错误信息。涉及凭据泄露时
先通过维护者 GitHub 主页确认私密渠道，再发送详情。

## 部署边界

- 控制台默认**只监听 `127.0.0.1:18321`**（仅本机）；只有在 `config.json` 设置
  `lan_access: true` 并重启后才监听 `0.0.0.0:18321` 并接受局域网 Host（Host 白名单仅包含
  回环名与本机当前接口地址）。除登录页、静态资源、`/api/login`、
  `/api/setup/status` 和 `/api/setup` 外，其余页面与 API 都需要管理员会话；
- 首个管理员的创建（`/api/setup`）只允许 loopback，远程访问者不能抢占初始化；
  账号密码保存与账号登录仍只允许 loopback，密码读取接口只返回「是否已保存」的标记、
  不返回明文（更新登录时留空密码由服务端使用已保存密码）。loopback 判定基于 TCP
  对端地址：使用 `adb forward`、端口转发或本地反向代理时，远端请求会被视为 loopback，
  请避免把这样的端口暴露给不受信任的网络；
- 登录有按 IP 的失败限速（仅失败计数，成功登录清零）与会话上限；
- 管理员密码使用 bcrypt 保存；Cookie 为 HttpOnly、SameSite=Strict、12 小时，
  进程重启后失效；修改密码会使全部旧会话失效；
- 登录页的「记住密码」会把管理员账号密码以明文保存在当前浏览器的 localStorage 中，
  仅适合个人独占设备；共用设备请不要勾选（修改密码时前端会清除该条记录）；
- Android 没有管理员注册/登录：控制台只监听 `127.0.0.1`，由应用宿主把随机
  长会话 Cookies（HttpOnly、SameSite=Strict）注入自己的 WebView；该模式下
  `/api/setup`、密码登录和改密均被禁用。注意 Android 的 loopback 由设备内各应用
  共享，其它应用可以连接公开端点，实际访问门禁是 256 位随机会话令牌；
  WebView 只在本应用控制台端口内加载页面，其它 loopback 端口与外部链接不会带入原生桥接；
- 有 Host 白名单、Origin/Content-Type 校验、登录限速和 CSP；
- 默认 HTTP **不加密**。限制为可信网络，跨不可信网络使用 SSH 隧道或 HTTPS
  反向代理；
- `/api/session/import` 与 `/api/session/interop-login` 只允许 loopback，避免
  密码/会话经局域网明文传输；
- 网易会话保存在 `room-tokens.dat`：Windows 用 DPAPI 绑定当前用户，其他平台
  为 0600 文件；这不等于磁盘加密；认证链由第一方 `internal/netease` 实现，
  不再包含 AGPL 组件；
- `interop-device.dat`、`admin.json`、日志和 `accounts.json`（含 `profile_id`）
  也可能含敏感信息，不要提交或分享；
- 房间管理接口（房间踢人、标签、准入等级、好友申请）与其他管理 API 一样需要
  管理员会话；房间踢出不会在服务端封禁玩家，玩家仍可能重新加入；
- 脱敏诊断包（`/api/diagnostics/bundle`）会移除配置与在线房间设置中的房间密码、
  账号邮箱/UID/头像，并脱敏日志；分享前仍建议自行检查内容；
- 配置备份（`/api/backup`）默认不包含房间密码，并隐去账号邮箱/UID/头像/备注（与诊断包一致）；
  只有显式 `?include_password=true` / `?include_pii=true`（WebUI 备份勾选、CLI `--include-pii`）
  才导出对应内容；
- 上游服务端的单段链/转发信任配置应限制在 CubeDock 所在地址或可信网络；
- Android Release 密钥只保存在本机 `android/keystore.properties` / `.jks`
  或 GitHub Actions encrypted secrets（`ANDROID_KEYSTORE_BASE64` 等），不要
  提交到仓库；APK/AAB 应使用一致证书签名；
- Android “电池优化设置”会把 CubeDock 加入系统白名单，让前台服务在锁屏/
  Doze 下继续运行；这是为了长时间开房，不会开放局域网控制台（仍只监听
  loopback）。

## 风险提示

- 自动化登录和开房可能触发网易风控（1351 安全验证）；
- 同一会话在官方客户端登录会挤掉 CubeDock 的房间；
- 使用自己的账号，并自行评估网易服务条款和账号风险。

