// Command cubedock runs the CubeDock room bridge and its web console.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/bridge"
	"github.com/emuyx/cubedock/internal/cli"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/console"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/engine"
	"github.com/emuyx/cubedock/internal/fileutil"
	"github.com/emuyx/cubedock/internal/platform"
	"github.com/emuyx/cubedock/internal/server"
	"github.com/emuyx/cubedock/internal/tui"
)

// Set by the release workflow; local builds keep the dev defaults.
var (
	version = "v0.5.0-dev"
	commit  = "unknown"
)

func main() {
	if cli.Handled(os.Args[1:]) {
		if err := cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	console.EnableUTF8()
	showVersion := flag.Bool("version", false, "显示版本和源代码提交")
	dataDir := flag.String("data-dir", "", "配置和日志目录（默认程序所在目录）")
	headless := flag.Bool("headless", false, "不自动打开浏览器")
	webPort := flag.Int("web-port", 0, "临时覆盖控制台端口")
	runNow := flag.Bool("run", false, "启动后自动开房")
	debug := flag.Bool("debug", false, "开启详细诊断日志（也可在控制台即时切换）")
	check := flag.Bool("check", false, "检查本地服务器和账号鉴权，然后退出")
	runSeconds := flag.Int("run-seconds", 0, "运行指定秒数后关房退出（测试用）")
	flag.Parse()

	if *showVersion {
		fmt.Printf("CubeDock %s (%s/%s, commit %s)\n", version, runtime.GOOS, runtime.GOARCH, commit)
		return nil
	}
	if *dataDir == "" {
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		*dataDir = filepath.Dir(executable)
	}
	dir, err := filepath.Abs(*dataDir)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// A crash during an atomic state write can leave a plaintext temp file.
	fileutil.CleanupStaleState(dir, 24*time.Hour)

	cfg, err := config.Load(filepath.Join(dir, "config.json"))
	if err != nil {
		return fmt.Errorf("配置读取失败: %w", err)
	}
	if *webPort != 0 {
		cfg.WebPort = *webPort
		if err = cfg.Validate(); err != nil {
			return err
		}
	}
	if *debug {
		cfg.Debug = true
	}

	secrets := platform.DesktopSecret{}
	locker := platform.DesktopLocker{}
	opener := platform.DesktopOpener{}

	bootstrap := os.Getenv("CUBEDOCK_TOKEN")
	_ = os.Unsetenv("CUBEDOCK_TOKEN")
	tokens, err := engine.LoadTokens(dir, secrets, bootstrap)
	if err != nil {
		return err
	}
	if *check {
		return checkRooms(dir, cfg, tokens, locker)
	}

	eng, err := engine.New(engine.Options{
		DataDir: dir,
		Config:  cfg,
		Tokens:  tokens,
		ReportPackDir: func(name, packDir string) {
			fmt.Printf("Limbo 资源包目录（%s）：%s\n", name, packDir)
		},
	})
	if err != nil {
		return err
	}
	defer eng.Close()
	manager := eng.Manager()
	listener, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", cfg.WebPort))
	if err != nil {
		return fmt.Errorf("控制台端口被占用: %w", err)
	}
	defer listener.Close()

	admin, err := server.LoadAdmin(dir)
	if err != nil {
		return err
	}
	// CUBEDOCK_ADMIN_PASSWORD is an initial-setup helper for headless runs.
	// It is only used when admin.json does not exist; it never resets an
	// existing password.
	adminPassword := os.Getenv("CUBEDOCK_ADMIN_PASSWORD")
	adminUsername := strings.TrimSpace(os.Getenv("CUBEDOCK_ADMIN_USERNAME"))
	_ = os.Unsetenv("CUBEDOCK_ADMIN_PASSWORD")
	_ = os.Unsetenv("CUBEDOCK_ADMIN_USERNAME")
	if adminPassword != "" {
		if admin.NeedsSetup() {
			if adminUsername == "" {
				adminUsername = "admin"
			}
			if err := admin.CompleteSetup(adminUsername, adminPassword); err != nil {
				return fmt.Errorf("初始化管理员账户失败: %w", err)
			}
		} else {
			fmt.Println("管理员账户已存在，已忽略 CUBEDOCK_ADMIN_PASSWORD（不会重置密码）。")
		}
	}
	httpServer := &http.Server{
		Handler:           server.NewHandler(manager, admin, server.RuntimeInfo{Version: version, Commit: commit}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      4 * time.Minute, // resource pack pulls can take a while
		IdleTimeout:       45 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- httpServer.Serve(listener) }()

	address := fmt.Sprintf("http://127.0.0.1:%d", cfg.WebPort)
	localURL := address + "/"
	addresses := console.IPv4Addresses()
	lanURLs := make([]string, 0, len(addresses))
	for _, ip := range addresses {
		lanURLs = append(lanURLs, fmt.Sprintf("http://%s:%d/", ip.String(), cfg.WebPort))
	}

	// The TUI is the default view on an interactive terminal. It coexists with
	// the web console: both drive the same Manager. Redirected output, CI and
	// dumb terminals keep the plain banner and log stream.
	useTUI := tui.Enabled()
	printPlainStatus := func() {
		console.Banner(os.Stdout, version, commit)
		console.URLs(os.Stdout, cfg.WebPort, addresses)
		fmt.Println("管理员账号：", admin.Username())
		if admin.NeedsSetup() {
			fmt.Println("管理员账户尚未创建：请打开控制台，按页面提示设置账号和密码。")
		} else {
			fmt.Println("管理员密码：已设置。忘记密码需停止程序后备份并删除 admin.json，重启后在控制台重新初始化。")
		}
	}
	if !useTUI {
		printPlainStatus()
	}
	if !*headless {
		_ = opener.OpenURL(localURL)
	}

	if *runNow || cfg.AutoStart {
		go func() {
			if err := manager.Start(); err != nil {
				manager.Record("系统", err.Error())
			}
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	if *runSeconds > 0 {
		timer := time.AfterFunc(time.Duration(*runSeconds)*time.Second, cancelRun)
		defer timer.Stop()
	}
	go func() {
		select {
		case <-manager.Exit():
			cancelRun()
		case <-runCtx.Done():
		}
	}()

	var serverFailureMu sync.Mutex
	var serverFailure error
	go func() {
		err := <-serverErr
		if err == nil {
			cancelRun()
			return
		}
		if !errors.Is(err, http.ErrServerClosed) {
			serverFailureMu.Lock()
			serverFailure = err
			serverFailureMu.Unlock()
			cancelRun()
		}
	}()

	if useTUI {
		err := tui.Run(runCtx, tui.Options{
			Manager:        manager,
			Version:        version,
			Commit:         commit,
			AdminName:      admin.Username(),
			SetupRequired:  admin.NeedsSetup(),
			LocalURL:       localURL,
			LANURLs:        lanURLs,
			OpenURL:        func(url string) { _ = opener.OpenURL(url) },
			CreateAdmin:    admin.CompleteSetup,
			ChangePassword: admin.ChangePassword,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "终端控制台不可用：", err)
			if runCtx.Err() == nil {
				printPlainStatus()
				<-runCtx.Done()
			}
		}
	} else {
		<-runCtx.Done()
	}

	eng.Stop(10 * time.Second)
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	shutdownErr := httpServer.Shutdown(shutdown)
	serverFailureMu.Lock()
	failure := serverFailure
	serverFailureMu.Unlock()
	if failure != nil {
		return failure
	}
	return shutdownErr
}

// checkRooms is a one-shot diagnostic for scripts and first-time setup.
func checkRooms(dataDir string, cfg config.Config, tokens []string, locker platform.Locker) error {
	if len(tokens) == 0 {
		return fmt.Errorf("请先在控制台添加网易账号")
	}
	profiles, err := core.AccountProfiles(dataDir, cfg, len(tokens))
	if err != nil {
		return err
	}
	leases := make([]platform.Lease, 0, len(tokens))
	defer func() {
		for _, lease := range leases {
			lease.Release()
		}
	}()
	for _, token := range tokens {
		lease, err := locker.Claim(token)
		if err != nil {
			return err
		}
		leases = append(leases, lease)
	}
	pinged := make(map[string]bool)
	for _, profile := range profiles {
		if profile.ConnectionMode == config.ConnectionTransfer || pinged[profile.Upstream] {
			continue
		}
		pinged[profile.Upstream] = true
		version, pingErr := bridge.PingServer(context.Background(), profile.Upstream)
		if pingErr != nil {
			return fmt.Errorf("配置方案「%s」的服务器 %s 不可达", profile.Name, profile.Upstream)
		}
		fmt.Printf("配置方案「%s」服务器在线，版本：%s\n", profile.Name, version)
	}

	players := map[string]int{}
	for index, token := range tokens {
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		info, err := auth.PrepareRoom(ctx, profiles[index].LobbyProtocolID, token)
		cancel()
		if err != nil {
			return fmt.Errorf("%s%w", roomPrefix(index, len(tokens)), err)
		}
		fmt.Printf("%s账号 %s；房间协议 %d；转发凭据校验通过\n",
			roomPrefix(index, len(tokens)), info.PlayerName, info.ProtocolID)
		if previous, duplicate := players[info.PlayerName]; duplicate {
			return fmt.Errorf("房间 %d 与房间 %d 使用了同一个网易账号，请为每个房间使用不同账号",
				previous+1, index+1)
		}
		players[info.PlayerName] = index
	}
	return nil
}

func roomPrefix(index, count int) string {
	if count <= 1 {
		return ""
	}
	return fmt.Sprintf("[房间 %d] ", index+1)
}
