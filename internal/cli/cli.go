// Package cli provides non-interactive commands for headless CubeDock
// deployments. It is a thin client of the HTTP console API; it never starts a
// second room manager.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/discovery"
	"github.com/emuyx/cubedock/internal/fileutil"
)

const usage = `CubeDock 命令行（连接正在运行的控制台）

用法：
  cubedock status [--json] [--url URL] [--data-dir DIR]
  cubedock rooms [start|stop|restart] <序号|邮箱|名称> [选项]
  cubedock rooms discover [--kind related|recommend|info] [选项]
  cubedock accounts [import|login|remove] ... [选项]
  cubedock config [export|apply|get|set] ... [选项]
  cubedock diagnostics [--json] [--out FILE] [选项]
  cubedock logs [-f] [--room N] [--limit N] [--json] [--log-file FILE|auto] [选项]
  cubedock backup [--out FILE] [选项]
  cubedock help

选项：
  --url URL             控制台地址（默认 http://127.0.0.1:18321）
  --data-dir DIR        从 DIR/config.json 读取 web_port
  --username NAME       管理员账号（默认 admin 或 CUBEDOCK_ADMIN_USERNAME）
  --password-stdin      从标准输入读取管理员密码
  --json                输出原始 JSON
  --follow, -f          持续跟随日志
  --room N             只显示房间 N 的事件（1 起始；日志文件模式不筛选）
  --limit N            显示最近 N 条事件/日志行（事件默认 100、最大 300）
  --log-file FILE       直接 tail 日志文件；auto 表示从 --data-dir 或
                        /api/diagnostics 的 data_dir 推导 logs/cubedock.log
  --out FILE            backup 输出文件（默认 cubedock-backup-<时间>.json）；
                        diagnostics --out 导出脱敏诊断包 zip
  --include-pii         backup 包含完整账号邮箱/UID/头像（默认脱敏，与诊断包一致）
  --captcha-id ID       4399 图形验证码 ID（与 --captcha 一起使用）
  --captcha CODE        4399 图形验证码
  --captcha-out FILE    保存 4399 验证码图片的路径（默认当前目录 PNG）
  --kind KIND           房间发现类型：related 本地联机列表（默认）、
                        recommend 本地推荐、info 回读所选账号当前运行中的房间
  --account <序号|邮箱|名称>
                        房间发现使用的账号（只读取其 UID；只有一个账号时可省略）
  --filter-label N      recommend 的标签筛选：-1 全部（默认）或 0–7

房间发现（只读）：
  rooms discover [--kind related|recommend|info] [--account <序号|邮箱|名称>]
                 [--limit N] [--filter-label N] [--json]
      查询网易房间发现接口（本地联机列表 / 本地推荐 / 单房间信息），只读、
      不改变房间状态。结果可能包含其他玩家的房间信息，只显示在当前终端，
      不写入日志、事件、诊断包或备份。
      --limit 默认 20、最大 60（related/recommend 返回条目上限）。
      --kind info 回读所选账号当前运行中的房间（hid=账号 UID，rid=房间号）。

配置命令：
  config                            输出当前配置 JSON
  config export [--out FILE]        导出当前配置（默认输出到 stdout）
  config apply --file FILE          从 JSON 应用完整配置（携带 revision CAS）
  config get FIELD                  读取单个字段
  config set FIELD VALUE            修改单个字段（携带 revision CAS）

字段路径：全局字段如 web_port / lan_access / debug / auto_start / keep_alive /
keep_online / player_history / transfer_status_filter / ready_broadcast_seconds；方案字段使用
profiles.<方案ID>.<字段>，例如 profiles.default.room_name。
lan_access 默认 false（控制台仅监听 127.0.0.1）；设为 true 后监听 0.0.0.0 并接受局域网访问
（HTTP 明文，仅在可信网络使用），修改后需重启程序生效。
全局 ready_broadcast_seconds 为 1–300 秒（默认 2 秒）；方案级
profiles.<id>.ready_broadcast_seconds 为 0（跟随全局）或 1–300 秒。
profiles.<id>.room_refresh_minutes 为 0（关闭）或 1–1440 分钟；到期会断开
当前玩家并重建房间以刷新房间号。
方案字段另有 player_auth（0 访客/1 成员/2 管理员）、game_type
（0 生存/1 创造/2 冒险）、privacy（0 所有人/1 好友/2 仅受邀）、
allow_pc（是否允许电脑版玩家，创建时写入平台位）、lobby_platform
（TanLobby 登录平台字节：0 不发送/1 PC/2 PE）、auto_transfer
（转服模式下资源包完成后自动转服，不显示菜单）。
bool 接受 true/false/1/0/yes/no；room_tags 用逗号分隔，最多 2 个，如 1,3。
配置保存要求房间全部停止；控制台端口改动仍需重启程序。

账号命令：
  accounts                                    列出账号
  accounts import --file FILE [--method interop|mobile_netease|mobile_4399]
                  [--email E] [--label L] [--profile ID] [--replace N]
  accounts login --method interop|mobile_netease|mobile_4399 --email E
                 [--label L] [--profile ID] [--replace N] [--account-password-stdin]
                 [--captcha-id ID --captcha CODE] [--captcha-out FILE]
  accounts remove <序号|邮箱|名称>

4399 登录需要图形验证码：首次执行会保存 PNG 并提示，识别后用
--captcha-id/--captcha 重试。--email 在 4399 登录中表示 4399 账号。

导入的 sauth 文件用 - 表示标准输入。账号密码用
--account-password-stdin、CUBEDOCK_ACCOUNT_PASSWORD 或终端提示提供；
admin 密码仍用 --password-stdin/CUBEDOCK_ADMIN_PASSWORD 提供。
CLI 只连接已运行的 daemon，不启动第二个 Manager。
`

type options struct {
	url            string
	dataDir        string
	username       string
	passwordStdin  bool
	json           bool
	out            string
	help           bool
	follow         bool
	limit          int
	room           int
	file           string
	method         string
	email          string
	label          string
	profile        string
	replace        int
	accountStdin   bool
	captchaID      string
	captcha        string
	captchaOut     string
	logFile        string
	kind           string
	account        string
	filterLabel    int
	filterLabelSet bool
	includePII     bool
	positionals    []string
}

type client struct {
	base *url.URL
	http *http.Client
}

// Handled reports whether args start with a CLI subcommand.
func Handled(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "status", "rooms", "accounts", "config", "diagnostics", "logs", "backup", "help":
		return true
	default:
		return false
	}
}

// Run executes one CLI command. It returns an error when the command failed.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if !Handled(args) {
		return errors.New("未知命令")
	}
	command := args[0]
	opts, err := parseOptions(args[1:])
	if err != nil {
		return err
	}
	if opts.passwordStdin && opts.accountStdin {
		return errors.New("管理员密码与账号密码不能同时从标准输入读取；请用环境变量提供其中一个")
	}
	if opts.file == "-" && (opts.passwordStdin || opts.accountStdin) {
		return errors.New("文件/stdin 数据与密码不能同时从标准输入读取；请用环境变量提供密码")
	}
	if command == "help" || opts.help {
		_, err := io.WriteString(stdout, usage)
		return err
	}

	base, err := resolveURL(opts)
	if err != nil {
		return err
	}
	password, err := resolvePassword(stdin, stderr, opts.passwordStdin)
	if err != nil {
		return err
	}
	username := opts.username
	if username == "" {
		username = strings.TrimSpace(os.Getenv("CUBEDOCK_ADMIN_USERNAME"))
	}
	if username == "" {
		username = "admin"
	}

	cli, err := newClient(base)
	if err != nil {
		return err
	}
	if err := cli.login(username, password); err != nil {
		return err
	}

	switch command {
	case "status":
		if len(opts.positionals) != 0 {
			return errors.New("status 不接受额外参数")
		}
		return runStatus(cli, opts, stdout)
	case "rooms":
		return runRooms(cli, opts, stdout)
	case "diagnostics":
		if len(opts.positionals) != 0 {
			return errors.New("diagnostics 不接受额外参数")
		}
		return runDiagnostics(cli, opts, stdout)
	case "accounts":
		return runAccounts(cli, opts, stdin, stdout, stderr)
	case "config":
		return runConfig(cli, opts, stdin, stdout)
	case "logs":
		return runLogs(cli, opts, stdout, stderr)
	case "backup":
		if len(opts.positionals) != 0 {
			return errors.New("backup 不接受额外参数")
		}
		return runBackup(cli, opts, stdout)
	default:
		return errors.New("未知命令")
	}
}

func parseOptions(args []string) (options, error) {
	var opts options
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			opts.positionals = append(opts.positionals, args[index+1:]...)
			break
		}
		key, value, hasValue := strings.Cut(arg, "=")
		next := func() (string, error) {
			if hasValue {
				return value, nil
			}
			index++
			if index >= len(args) {
				return "", fmt.Errorf("%s 需要参数", key)
			}
			return args[index], nil
		}
		switch key {
		case "--url":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.url = value
		case "--data-dir":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.dataDir = value
		case "--username":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.username = value
		case "--out":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.out = value
		case "--password-stdin":
			opts.passwordStdin = true
		case "--json":
			opts.json = true
		case "--follow", "-f":
			opts.follow = true
		case "--limit":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.limit, err = strconv.Atoi(value)
			if err != nil || opts.limit <= 0 {
				return opts, errors.New("--limit 必须是正整数")
			}
		case "--room":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.room, err = strconv.Atoi(value)
			if err != nil || opts.room < 0 {
				return opts, errors.New("--room 必须是非负整数")
			}
		case "--file":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.file = value
		case "--method":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.method = value
		case "--email":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.email = value
		case "--label":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.label = value
		case "--profile":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.profile = value
		case "--replace":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.replace, err = strconv.Atoi(value)
			if err != nil || opts.replace <= 0 {
				return opts, errors.New("--replace 必须是正整数（1 起始）")
			}
		case "--account-password-stdin":
			opts.accountStdin = true
		case "--captcha-id":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.captchaID = value
		case "--captcha":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.captcha = value
		case "--captcha-out":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.captchaOut = value
		case "--log-file":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.logFile = value
		case "--kind":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.kind = value
		case "--account":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.account = value
		case "--filter-label":
			value, err := next()
			if err != nil {
				return opts, err
			}
			opts.filterLabel, err = strconv.Atoi(value)
			if err != nil {
				return opts, errors.New("--filter-label 必须是整数（-1 或 0–7）")
			}
			opts.filterLabelSet = true
		case "--include-pii":
			opts.includePII = true
		case "-h", "--help":
			opts.help = true
		default:
			if strings.HasPrefix(arg, "-") {
				return opts, fmt.Errorf("未知选项: %s", arg)
			}
			opts.positionals = append(opts.positionals, arg)
		}
	}
	return opts, nil
}

func resolveURL(opts options) (string, error) {
	if value := strings.TrimSpace(opts.url); value != "" {
		if !strings.Contains(value, "://") {
			value = "http://" + value
		}
		parsed, err := url.Parse(value)
		if err != nil || parsed.Host == "" {
			return "", fmt.Errorf("无效的控制台地址: %s", opts.url)
		}
		return parsed.String(), nil
	}
	if dir := strings.TrimSpace(opts.dataDir); dir != "" {
		raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
		if err != nil {
			return "", fmt.Errorf("读取配置失败: %w", err)
		}
		var cfg struct {
			WebPort int `json:"web_port"`
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return "", fmt.Errorf("解析配置失败: %w", err)
		}
		if cfg.WebPort <= 0 {
			return "", errors.New("配置中没有有效的 web_port")
		}
		return fmt.Sprintf("http://127.0.0.1:%d", cfg.WebPort), nil
	}
	return "http://127.0.0.1:18321", nil
}

func resolvePassword(stdin io.Reader, stderr io.Writer, fromStdin bool) (string, error) {
	if fromStdin {
		data, err := io.ReadAll(io.LimitReader(stdin, 4096))
		if err != nil {
			return "", err
		}
		value := strings.TrimRight(string(data), "\r\n")
		if value == "" {
			return "", errors.New("标准输入没有密码")
		}
		return value, nil
	}
	if value := os.Getenv("CUBEDOCK_ADMIN_PASSWORD"); value != "" {
		return value, nil
	}
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		_, _ = io.WriteString(stderr, "管理员密码: ")
		raw, err := term.ReadPassword(int(file.Fd()))
		_, _ = io.WriteString(stderr, "\n")
		if err != nil {
			return "", err
		}
		if len(raw) == 0 {
			return "", errors.New("密码为空")
		}
		return string(raw), nil
	}
	return "", errors.New("需要管理员密码：使用 --password-stdin 或设置 CUBEDOCK_ADMIN_PASSWORD")
}

func newClient(base string) (*client, error) {
	parsed, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("控制台地址只支持 http/https: %s", base)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("控制台地址缺少主机: %s", base)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &client{
		base: parsed,
		http: &http.Client{
			Timeout: 30 * time.Second,
			Jar:     jar,
			// Never follow redirects: a redirect would replay the admin
			// password/login body (and cookies) to another origin.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// resolveAPIURL builds an absolute API URL under the configured base path.
func (c *client) resolveAPIURL(path string) string {
	endpoint := *c.base
	pathPart, query, hasQuery := strings.Cut(path, "?")
	endpoint.Path = strings.TrimRight(c.base.Path, "/") + pathPart
	if hasQuery {
		endpoint.RawQuery = query
	}
	return endpoint.String()
}

func (c *client) login(username, password string) error {
	body := map[string]string{"username": username, "password": password}
	if _, err := c.do(http.MethodPost, "/api/login", body); err != nil {
		return fmt.Errorf("管理员登录失败: %w", err)
	}
	return nil
}

func (c *client) do(method, path string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = strings.NewReader(string(raw))
	}
	request, err := http.NewRequest(method, c.resolveAPIURL(path), reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", c.base.Scheme+"://"+c.base.Host)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return nil, fmt.Errorf("控制台返回重定向 HTTP %d（已拒绝跟随）", response.StatusCode)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		text := strings.TrimSpace(string(raw))
		if text == "" {
			text = response.Status
		}
		return nil, errors.New(text)
	}
	return raw, nil
}

func runStatus(c *client, opts options, out io.Writer) error {
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return err
	}
	if opts.json {
		_, err = out.Write(append(raw, '\n'))
		return err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return err
	}
	fmt.Fprintf(out, "阶段: %s\n", status.Phase)
	fmt.Fprintf(out, "账号: %d  运行房间: %d  玩家: %d\n", len(status.Accounts), countRunning(status.Rooms), status.Players)
	printRooms(out, status.Rooms)
	return nil
}

func runRooms(c *client, opts options, out io.Writer) error {
	if len(opts.positionals) > 0 && opts.positionals[0] == "discover" {
		return runRoomDiscover(c, opts, out)
	}
	if len(opts.positionals) == 0 {
		raw, err := c.do(http.MethodGet, "/api/status", nil)
		if err != nil {
			return err
		}
		if opts.json {
			_, err = out.Write(append(raw, '\n'))
			return err
		}
		var status core.Status
		if err := json.Unmarshal(raw, &status); err != nil {
			return err
		}
		printRooms(out, status.Rooms)
		return nil
	}
	if len(opts.positionals) != 2 {
		return errors.New("用法: cubedock rooms start|stop|restart <序号|邮箱|名称>")
	}
	action, target := opts.positionals[0], opts.positionals[1]
	endpoint := ""
	switch action {
	case "start":
		endpoint = "/api/room/start"
	case "stop":
		endpoint = "/api/room/stop"
	case "restart":
		endpoint = "/api/room/restart"
	default:
		return fmt.Errorf("未知房间操作: %s", action)
	}
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return err
	}
	account, err := resolveAccount(status.Accounts, target)
	if err != nil {
		return err
	}
	body := map[string]any{
		"index": account.Index,
		"uid":   account.UID,
		"email": account.Email,
	}
	if _, err := c.do(http.MethodPost, endpoint, body); err != nil {
		return err
	}
	actionLabel := map[string]string{"start": "启动", "stop": "停止", "restart": "重连"}[action]
	fmt.Fprintf(out, "已%s账号 %s（序号 %d）\n", actionLabel, accountLabel(account), account.Index+1)
	return nil
}

// runRoomDiscover runs one read-only room discovery query through the console
// API. Results may contain other players' room data and are printed only to
// the terminal; nothing is written to logs, events, diagnostics or backups.
func runRoomDiscover(c *client, opts options, out io.Writer) error {
	if len(opts.positionals) > 1 {
		return errors.New("用法: cubedock rooms discover --kind related|recommend|info " +
			"[--account <序号|邮箱|名称>] [--limit N] [--filter-label N] [--json]")
	}
	kind := strings.TrimSpace(opts.kind)
	if kind == "" {
		kind = core.DiscoveryKindRelated
	}
	switch kind {
	case core.DiscoveryKindRelated, core.DiscoveryKindRecommend, core.DiscoveryKindInfo:
	default:
		return fmt.Errorf("未知的房间发现类型: %s（可选 related|recommend|info）", opts.kind)
	}
	if opts.filterLabelSet && kind != core.DiscoveryKindRecommend {
		return errors.New("--filter-label 只能用于 --kind recommend")
	}
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return err
	}
	account, err := discoverAccount(status.Accounts, opts.account)
	if err != nil {
		return err
	}
	body := map[string]any{
		"index": account.Index,
		"uid":   account.UID,
		"email": account.Email,
		"kind":  kind,
	}
	if opts.limit > 0 {
		body["limit"] = opts.limit
	}
	if opts.filterLabelSet {
		body["filter_label"] = opts.filterLabel
	}
	raw, err = c.do(http.MethodPost, "/api/room/discover", body)
	if err != nil {
		return err
	}
	if opts.json {
		_, err = out.Write(append(raw, '\n'))
		return err
	}
	var result core.RoomDiscoveryResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return err
	}
	return printRoomDiscovery(out, result)
}

// discoverAccount picks the account whose UID identifies the discovery
// request: an explicit --account target, or the only account when ambiguous.
func discoverAccount(accounts []core.AccountStatus, target string) (core.AccountStatus, error) {
	if strings.TrimSpace(target) != "" {
		return resolveAccount(accounts, target)
	}
	switch len(accounts) {
	case 0:
		return core.AccountStatus{}, errors.New("没有可用账号：请先添加网易账号")
	case 1:
		return accounts[0], nil
	default:
		return core.AccountStatus{}, fmt.Errorf("有 %d 个账号，请用 --account <序号|邮箱|名称> 指定", len(accounts))
	}
}

func printRoomDiscovery(out io.Writer, result core.RoomDiscoveryResult) error {
	if result.Kind == core.DiscoveryKindInfo {
		if result.Room == nil {
			return errors.New("房间发现未返回房间信息")
		}
		fmt.Fprintf(out, "房间信息（%s）\n", result.Host)
		printRoomCardLine(out, 0, *result.Room)
		fmt.Fprintf(out, "  性能 perf_lv=%d owner_ping=%d platform=%d version=%d\n",
			result.Room.PerfLv, result.Room.OwnerPing, result.Room.Platform, result.Room.Version)
		return nil
	}
	fmt.Fprintf(out, "房间发现 %s（%s，协议 %d）：%d 个房间\n",
		result.Kind, result.Host, result.ProtocolVersion, len(result.Rooms))
	for index, card := range result.Rooms {
		printRoomCardLine(out, index+1, card)
	}
	return nil
}

// printRoomCardLine prints the summary fields of one discovered room card:
// name/slogan/cnt/cap/level/tag_ids/need_password/has_mods. Other players'
// owner UID and member lists are not printed.
func printRoomCardLine(out io.Writer, number int, card discovery.RoomCard) {
	prefix := ""
	if number > 0 {
		prefix = fmt.Sprintf("[%d] ", number)
	}
	var line strings.Builder
	fmt.Fprintf(&line, "房间 %s「%s」 %d/%d 等级 %d",
		card.Name, card.Slogan, card.Count, card.Cap, card.Level)
	if len(card.TagIDs) > 0 {
		fmt.Fprintf(&line, " 标签 %s", joinInts(card.TagIDs))
	}
	if card.NeedPassword {
		line.WriteString(" 需密码")
	}
	if card.HasMods() {
		fmt.Fprintf(&line, " 组件 %d 模组 %d", len(card.ItemIDs), len(card.ModIDList))
	}
	fmt.Fprintf(out, "%s%s\n", prefix, line.String())
}

func joinInts(values []int) string {
	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = strconv.Itoa(value)
	}
	return strings.Join(parts, ",")
}

func runLogs(c *client, opts options, out, stderr io.Writer) error {
	if len(opts.positionals) != 0 {
		return errors.New("logs 不接受额外参数")
	}
	if strings.TrimSpace(opts.logFile) != "" {
		return runLogFile(c, opts, out, stderr)
	}
	limit := opts.limit
	if limit == 0 {
		limit = 100
	}
	if limit > 300 {
		limit = 300
	}
	events, err := fetchEvents(c)
	if err != nil {
		return err
	}
	filtered := filterEvents(events, opts.room)
	if len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	if err := printEvents(out, filtered, opts.json); err != nil {
		return err
	}
	if !opts.follow {
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	last := maxEventSeq(events)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		events, err := fetchEvents(c)
		if err != nil {
			fmt.Fprintf(stderr, "获取日志失败: %v\n", err)
			continue
		}
		var fresh []core.Event
		for _, event := range filterEvents(events, opts.room) {
			if event.Seq > last {
				fresh = append(fresh, event)
			}
		}
		if next := maxEventSeq(events); next > last {
			last = next
		}
		if len(fresh) == 0 {
			continue
		}
		if err := printEvents(out, fresh, opts.json); err != nil {
			return err
		}
	}
}

func fetchEvents(c *client) ([]core.Event, error) {
	raw, err := c.do(http.MethodGet, "/api/status", nil)
	if err != nil {
		return nil, err
	}
	var status core.Status
	if err := json.Unmarshal(raw, &status); err != nil {
		return nil, err
	}
	return status.Events, nil
}

func filterEvents(events []core.Event, room int) []core.Event {
	if room == 0 {
		return events
	}
	filtered := make([]core.Event, 0, len(events))
	for _, event := range events {
		if event.Room == room {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func maxEventSeq(events []core.Event) uint64 {
	var max uint64
	for _, event := range events {
		if event.Seq > max {
			max = event.Seq
		}
	}
	return max
}

func printEvents(out io.Writer, events []core.Event, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(out).Encode(events)
	}
	for _, event := range events {
		room := ""
		if event.Room > 0 {
			room = fmt.Sprintf(" (房间 %d)", event.Room)
		}
		fmt.Fprintf(out, "%s [%s] %s%s\n", event.Time, event.Source, event.Message, room)
	}
	return nil
}

func runDiagnostics(c *client, opts options, out io.Writer) error {
	if path := strings.TrimSpace(opts.out); path != "" {
		raw, err := c.do(http.MethodGet, "/api/diagnostics/bundle", nil)
		if err != nil {
			return err
		}
		if err := fileutil.Replace(path, raw, 0600); err != nil {
			return err
		}
		fmt.Fprintf(out, "已写入 %s\n", path)
		return nil
	}
	raw, err := c.do(http.MethodGet, "/api/diagnostics", nil)
	if err != nil {
		return err
	}
	if opts.json {
		_, err = out.Write(append(raw, '\n'))
		return err
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	pretty, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	_, err = out.Write(append(pretty, '\n'))
	return err
}

func runBackup(c *client, opts options, out io.Writer) error {
	endpoint := "/api/backup"
	if opts.includePII {
		endpoint += "?include_pii=true"
	}
	raw, err := c.do(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	path := strings.TrimSpace(opts.out)
	if path == "" {
		path = fmt.Sprintf("cubedock-backup-%s.json", time.Now().Format("20060102-150405"))
	}
	if err := fileutil.Replace(path, raw, 0600); err != nil {
		return err
	}
	fmt.Fprintf(out, "已写入 %s\n", path)
	return nil
}

func resolveAccount(accounts []core.AccountStatus, target string) (core.AccountStatus, error) {
	if index, err := strconv.Atoi(target); err == nil {
		index--
		if index < 0 || index >= len(accounts) {
			return core.AccountStatus{}, fmt.Errorf("账号序号 %d 超出范围（共 %d 个）", index+1, len(accounts))
		}
		return accounts[index], nil
	}
	var matches []core.AccountStatus
	for _, account := range accounts {
		if strings.EqualFold(account.Email, target) || strings.EqualFold(account.Name, target) ||
			strings.EqualFold(account.Label, target) || account.UID == target {
			matches = append(matches, account)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return core.AccountStatus{}, fmt.Errorf("找不到账号: %s", target)
	default:
		return core.AccountStatus{}, fmt.Errorf("账号 %s 匹配到多个条目，请使用序号", target)
	}
}

func accountLabel(account core.AccountStatus) string {
	for _, value := range []string{account.Name, account.Label, account.Email, account.UID} {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return "?"
}

func countRunning(rooms []core.RoomStatus) int {
	count := 0
	for _, room := range rooms {
		if room.Phase == "online" || room.Phase == "creating" || room.Phase == "checking_upstream" || room.Phase == "refreshing" {
			count++
		}
	}
	return count
}

func printRooms(out io.Writer, rooms []core.RoomStatus) {
	if len(rooms) == 0 {
		fmt.Fprintln(out, "没有配置房间")
		return
	}
	for index, room := range rooms {
		account := strings.TrimSpace(room.Account)
		if account == "" {
			account = "-"
		}
		fmt.Fprintf(out, "[%d] %-10s 房间 %-8d 玩家 %-2d 账号 %s\n",
			index+1, room.Phase, room.RoomID, room.Players, account)
		if room.LastError != "" {
			fmt.Fprintf(out, "    错误: %s\n", room.LastError)
		}
		if room.RoomRefreshSeconds > 0 && room.NextRoomRefreshAt != "" {
			fmt.Fprintf(out, "    定时刷新: 每 %d 分钟，下次 %s\n",
				room.RoomRefreshSeconds/60, room.NextRoomRefreshAt)
		}
	}
}
