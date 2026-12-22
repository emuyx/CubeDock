// Package mobile exposes the CubeDock engine to an Android host via gomobile
// bind. The host owns the process and foreground notification; this package
// starts the same engine and WebUI used on desktop on 127.0.0.1 only.
package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/engine"
	"github.com/emuyx/cubedock/internal/platform"
	"github.com/emuyx/cubedock/internal/server"
)

// preferredPort keeps WebView localStorage stable across app restarts. It is
// deliberately different from the desktop default (18321): an Android debug
// workflow commonly runs `adb forward tcp:18321 tcp:18321`, and a host browser
// connecting to that port would otherwise reach the emulator app instead of
// the desktop console.
const preferredPort = 18421

// SecretStore mirrors platform.SecretStore for the gomobile boundary. Android
// implements it with Keystore-backed AES-GCM.
type SecretStore interface {
	Save(path, value string) error
	Load(path string) (string, error)
	Description() string
}

type secretStoreAdapter struct {
	store SecretStore
}

func (a secretStoreAdapter) Save(path, value string) error    { return a.store.Save(path, value) }
func (a secretStoreAdapter) Load(path string) (string, error) { return a.store.Load(path) }
func (a secretStoreAdapter) Description() string              { return a.store.Description() }

type runtimeState struct {
	engine       *engine.Engine
	http         *http.Server
	listener     net.Listener
	port         int
	dataDir      string
	sessionToken string
}

var (
	mu      sync.Mutex
	actions sync.Mutex
	current *runtimeState
	lastErr string
)

func setLastErr(err error) {
	mu.Lock()
	if err == nil {
		lastErr = ""
	} else {
		lastErr = err.Error()
	}
	mu.Unlock()
}

// Start boots the engine and the console on a loopback-only random port.
// configJSON may be empty to load or create <dataDir>/config.json. logDir may
// be empty to use <dataDir>/logs.
func Start(dataDir, logDir, configJSON, version string) error {
	return start(dataDir, logDir, configJSON, version, nil)
}

// StartWithSecretStore boots the engine with a host-provided credential store.
// Android passes a Keystore-backed implementation; Start keeps the desktop
// 0600 fallback for host-side tests.
func StartWithSecretStore(dataDir, logDir, configJSON, version string, store SecretStore) error {
	if store == nil {
		return Start(dataDir, logDir, configJSON, version)
	}
	return start(dataDir, logDir, configJSON, version, store)
}

func start(dataDir, logDir, configJSON, version string, store SecretStore) error {
	actions.Lock()
	defer actions.Unlock()

	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return errors.New("data directory is required")
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	if strings.TrimSpace(logDir) != "" {
		if err := os.MkdirAll(logDir, 0700); err != nil {
			return fmt.Errorf("create log directory: %w", err)
		}
	}

	stopLocked()

	cfg, err := loadConfig(dataDir, configJSON)
	if err != nil {
		setLastErr(err)
		return err
	}
	// A stable loopback port keeps WebView localStorage (theme, background and
	// the setup-wizard flag) scoped to the same origin across app restarts.
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", preferredPort))
	if err != nil {
		listener, err = net.Listen("tcp4", "127.0.0.1:0")
	}
	if err != nil {
		setLastErr(err)
		return err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	// The console derives its allowed Host header from config.WebPort. Use the
	// actual random loopback port so the WebView's requests are accepted.
	cfg.WebPort = port

	var secrets platform.SecretStore = platform.DesktopSecret{}
	if store != nil {
		secrets = secretStoreAdapter{store}
	}
	// Android has no user cache directory guaranteed; keep the process lock
	// files inside the app data directory instead.
	locker := platform.DesktopLocker{Dir: filepath.Join(dataDir, "sessions")}
	tokens, err := engine.LoadTokens(dataDir, secrets, "")
	if err != nil {
		_ = listener.Close()
		setLastErr(err)
		return err
	}
	eng, err := engine.New(engine.Options{
		DataDir: dataDir,
		LogDir:  strings.TrimSpace(logDir),
		Config:  cfg,
		Tokens:  tokens,
		Secrets: secrets,
		Locker:  locker,
	})
	if err != nil {
		_ = listener.Close()
		setLastErr(err)
		return err
	}
	admin, err := server.LoadAdmin(dataDir)
	if err != nil {
		// Android does not use admin.json; tolerate an unreadable legacy file
		// so upgrades from older builds still start.
		admin = server.NewHostAdmin()
	}
	// Android has no administrator registration: the host injects this
	// long-lived session into its own WebView and password setup/login stays
	// disabled. The listener is loopback-only, but Android shares loopback
	// between apps, so other apps can reach the public endpoints; the 256-bit
	// per-process session token is the actual access gate.
	sessionToken, err := admin.IssueHostSession()
	if err != nil {
		_ = eng.Close()
		_ = listener.Close()
		setLastErr(err)
		return err
	}
	httpServer := &http.Server{
		Handler: server.NewHandler(eng, admin, server.RuntimeInfo{
			Version: version,
			Commit:  "android",
			OS:      runtime.GOOS,
			Arch:    runtime.GOARCH,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      4 * time.Minute,
		IdleTimeout:       45 * time.Second,
	}
	go func() {
		if serveErr := httpServer.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			setLastErr(serveErr)
		}
	}()

	mu.Lock()
	current = &runtimeState{
		engine:       eng,
		http:         httpServer,
		listener:     listener,
		port:         port,
		dataDir:      dataDir,
		sessionToken: sessionToken,
	}
	lastErr = ""
	mu.Unlock()
	if cfg.AutoStart {
		go func() {
			if startErr := eng.Start(); startErr != nil {
				eng.Record("系统", startErr.Error())
			}
		}()
	}
	return nil
}

func loadConfig(dataDir, raw string) (config.Config, error) {
	if strings.TrimSpace(raw) == "" {
		return config.Load(filepath.Join(dataDir, "config.json"))
	}
	cfg, _, err := config.Decode([]byte(raw))
	if err != nil {
		return config.Config{}, fmt.Errorf("parse config: %w", err)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return config.Config{}, err
	}
	return cfg, nil
}

// Stop shuts the console and engine down. It is safe to call more than once.
func Stop() error {
	actions.Lock()
	defer actions.Unlock()
	return stopLocked()
}

func stopLocked() error {
	mu.Lock()
	state := current
	current = nil
	mu.Unlock()
	if state == nil {
		return nil
	}
	var firstErr error
	if state.http != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := state.http.Shutdown(ctx); err != nil {
			firstErr = err
		}
		cancel()
	}
	if state.engine != nil {
		state.engine.Shutdown(10 * time.Second)
		if err := state.engine.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if state.listener != nil {
		_ = state.listener.Close()
	}
	mu.Lock()
	lastErr = ""
	mu.Unlock()
	return firstErr
}

// Port returns the loopback console port, or 0 when stopped.
func Port() int {
	mu.Lock()
	defer mu.Unlock()
	if current == nil {
		return 0
	}
	return current.port
}

// SessionToken returns the host-managed console session token, or "" when the
// engine is stopped.
func SessionToken() string {
	mu.Lock()
	defer mu.Unlock()
	if current == nil {
		return ""
	}
	return current.sessionToken
}

// SessionCookie returns the Set-Cookie value the Android host injects into its
// WebView before loading the console.
func SessionCookie() string {
	token := SessionToken()
	if token == "" {
		return ""
	}
	// Keep the cookie HttpOnly/SameSite=Strict like the desktop Set-Cookie so
	// page scripts in the WebView cannot read the long-lived host token.
	return server.ConsoleCookieName + "=" + token + "; Path=/; HttpOnly; SameSite=Strict"
}

// PackDir returns the profile's resource-pack directory while the engine is
// running. The Android SAF importer copies selected files here.
func PackDir(profileID string) string {
	mu.Lock()
	state := current
	mu.Unlock()
	if state == nil || state.engine == nil {
		return ""
	}
	profile, ok := state.engine.Snapshot().Config.Profile(profileID)
	if !ok {
		return ""
	}
	return core.ProfilePacksDir(state.engine.Dir(), profile)
}

// StatusJSON returns the engine snapshot as JSON. It returns a small error
// object when the engine is not running.
func StatusJSON() string {
	mu.Lock()
	state := current
	errText := lastErr
	mu.Unlock()
	if state == nil || state.engine == nil {
		payload := map[string]any{"running": false}
		if errText != "" {
			payload["error"] = errText
		}
		raw, _ := json.Marshal(payload)
		return string(raw)
	}
	raw, err := json.Marshal(state.engine.Snapshot())
	if err != nil {
		payload, _ := json.Marshal(map[string]any{"running": true, "error": err.Error()})
		return string(payload)
	}
	return string(raw)
}

// Call dispatches one engine action for the Android service.
//
// Supported actions: status, start, stop, startRoom, stopRoom, restartRoom,
// exit. Room actions accept {"index":N}.
func Call(action, payloadJSON string) (string, error) {
	switch action {
	case "status", "snapshot":
		return StatusJSON(), nil
	}

	actions.Lock()
	defer actions.Unlock()
	mu.Lock()
	state := current
	mu.Unlock()
	if state == nil || state.engine == nil {
		return "", errors.New("engine is not running")
	}
	var payload struct {
		Index int `json:"index"`
	}
	if strings.TrimSpace(payloadJSON) != "" {
		if err := json.Unmarshal([]byte(payloadJSON), &payload); err != nil {
			return "", fmt.Errorf("invalid payload: %w", err)
		}
	}
	switch action {
	case "start":
		if err := state.engine.Start(); err != nil {
			return "", err
		}
	case "stop":
		state.engine.Stop()
	case "startRoom":
		if err := state.engine.StartAccount(payload.Index); err != nil {
			return "", err
		}
	case "stopRoom":
		if err := state.engine.StopAccount(payload.Index); err != nil {
			return "", err
		}
	case "restartRoom":
		if err := state.engine.RestartAccount(payload.Index); err != nil {
			return "", err
		}
	case "exit":
		state.engine.RequestExit()
	default:
		return "", fmt.Errorf("unknown action %q", action)
	}
	return `{"ok":true}`, nil
}
