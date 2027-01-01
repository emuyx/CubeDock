// Package engine owns the host-independent CubeDock runtime: data loading,
// logger setup, limbo pack directories and the room manager lifecycle.
//
// The desktop entry point, the HTTP console and a future Android host call
// this package instead of duplicating bootstrap logic. Platform-dependent
// operations stay behind internal/platform interfaces.
package engine

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/platform"
)

// Options are the inputs needed to start an engine instance.
type Options struct {
	DataDir string
	// LogDir overrides the default <DataDir>/logs directory. Android hosts can
	// point it at the app cache directory.
	LogDir string
	Config config.Config
	Tokens []string

	// Secrets defaults to the desktop DPAPI/0600 store when nil.
	Secrets platform.SecretStore
	// Locker defaults to the desktop process-scoped file lock when nil.
	Locker platform.Locker

	// ReportPackDir is optional; the desktop entry point uses it to print the
	// limbo resource pack directory for transfer profiles.
	ReportPackDir func(profileName, dir string)
}

// Engine owns one CubeDock runtime. It embeds the core manager so the HTTP and
// Android adapters share the same domain API without a second delegation layer.
type Engine struct {
	dir       string
	logger    *log.Logger
	logWriter *rotatingLog
	*core.Manager

	// stuckRooms records rooms that were still running when the last Shutdown
	// timed out. Close then uses a bounded wait instead of blocking forever.
	stuckMu    sync.Mutex
	stuckRooms []int
}

// New prepares the data directory runtime and starts the room manager.
// The caller is responsible for calling Stop before shutdown and Close to
// release the log file.
func New(opts Options) (*Engine, error) {
	dir := strings.TrimSpace(opts.DataDir)
	if dir == "" {
		return nil, errors.New("engine: data directory is required")
	}
	cfg := opts.Config.Clone()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("engine: invalid config: %w", err)
	}

	logger, logWriter, err := openLog(dir, opts.LogDir)
	if err != nil {
		return nil, err
	}
	for _, profile := range cfg.Profiles {
		if profile.ConnectionMode != config.ConnectionTransfer {
			continue
		}
		packsDir, packsErr := core.EnsureLimboPacksDir(dir, profile)
		if packsErr != nil {
			logger.Printf("配置方案「%s」的资源包目录创建失败: %v", profile.Name, packsErr)
			continue
		}
		if opts.ReportPackDir != nil {
			opts.ReportPackDir(profile.Name, packsDir)
		}
	}

	manager, err := core.NewWithDependencies(dir, cfg, opts.Tokens, logger, core.Dependencies{
		Secrets: opts.Secrets,
		Locker:  opts.Locker,
	})
	if err != nil {
		_ = logWriter.Close()
		return nil, err
	}
	return &Engine{
		dir:       dir,
		logger:    logger,
		logWriter: logWriter,
		Manager:   manager,
	}, nil
}

// Dir returns the data directory.
func (e *Engine) Dir() string { return e.dir }

// Config returns the engine's current configuration snapshot.
func (e *Engine) Config() config.Config { return e.Manager.Config() }

// Logger returns the engine logger.
func (e *Engine) Logger() *log.Logger { return e.logger }

// LogPath returns the active log file path.
func (e *Engine) LogPath() string {
	if e.logWriter == nil {
		return ""
	}
	return e.logWriter.Path()
}

// Shutdown asks every room to stop and waits for the runtime map to drain. If
// the timeout expires, the remaining room indexes are recorded so Close can
// avoid an unbounded wait.
func (e *Engine) Shutdown(timeout time.Duration) {
	stuck := stopManager(e.Manager, timeout)
	e.stuckMu.Lock()
	e.stuckRooms = stuck
	e.stuckMu.Unlock()
	if len(stuck) > 0 {
		e.logf("关闭超时：房间 %v 仍在运行；Close 将不再无限等待", stuck)
	}
}

// Close stops background maintenance and releases the log file. Stop must have
// been called first. When Shutdown already timed out, the wait for stuck rooms
// is bounded so the process can still exit.
func (e *Engine) Close() error {
	if e.Manager != nil {
		e.stuckMu.Lock()
		stuck := e.stuckRooms
		e.stuckRooms = nil
		e.stuckMu.Unlock()
		if len(stuck) > 0 {
			left := e.Manager.CloseTimed(0)
			if len(left) > 0 {
				e.logf("Close：房间 %v 仍未退出，不再等待", left)
			}
		} else {
			e.Manager.Close()
		}
	}
	if e.logWriter == nil {
		return nil
	}
	err := e.logWriter.Close()
	e.logWriter = nil
	return err
}

func (e *Engine) logf(format string, args ...any) {
	if e.logger != nil {
		e.logger.Printf(format, args...)
	}
}

// stopManager keeps calling Stop while waiting because an auto-start/auth flow
// that was already in progress can register a runtime just after the first
// Stop. It returns the indexes of rooms still running when the timeout expires
// (nil when everything drained in time).
func stopManager(manager *core.Manager, timeout time.Duration) []int {
	if manager == nil {
		return nil
	}
	manager.Stop()
	done := make(chan struct{})
	go func() {
		manager.Wait()
		close(done)
	}()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-done:
			return nil
		case <-ticker.C:
			manager.Stop()
		case <-timer.C:
			return manager.RunningRoomIndexes()
		}
	}
}
