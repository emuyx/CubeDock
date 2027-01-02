package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"strings"
	"time"

	goraknet "github.com/sandertv/go-raknet"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/limboruntime"
)

// emitWriter adapts gophertunnel's error logger to CubeDock's limbo line sink.
type emitWriter struct {
	emit func(string)
}

func (w emitWriter) Write(p []byte) (int, error) {
	if line := strings.TrimSpace(string(p)); line != "" && w.emit != nil {
		w.emit(line)
	}
	return len(p), nil
}

// ReloadPacks lets a running in-process limbo pick up a new pack directory.
func (p *limboProcess) ReloadPacks(dir string) (int, error) {
	if p == nil || p.reload == nil {
		return 0, errors.New("当前 limbo 不支持热重载")
	}
	return p.reload(dir)
}

// limboFormTargets maps the profile's transfer menu targets for limbo (S3).
func limboFormTargets(profile config.Profile) []limboruntime.FormTarget {
	targets := make([]limboruntime.FormTarget, 0, len(profile.TransferTargets))
	for _, target := range profile.TransferTargets {
		targets = append(targets, limboruntime.FormTarget{Name: target.Name, Address: target.Address})
	}
	return targets
}

// startLimboEmbedded starts limbo in the current process.
func startLimboEmbedded(dataDir string, profile config.Profile, logger *log.Logger, onLine func(string)) (LimboHandle, error) {
	packsDir, err := EnsureLimboPacksDir(dataDir, profile)
	if err != nil {
		return nil, err
	}
	emit := func(line string) {
		if logger != nil {
			logger.Print(line)
		}
		if onLine != nil {
			onLine(line)
		}
	}
	// S3: the transfer menu targets; auto_transfer=true keeps transferring to
	// Upstream directly and ignores the menu.
	formTargets := limboFormTargets(profile)
	server, err := limboruntime.Start(context.Background(), limboruntime.Options{
		Listen:       profile.LimboUpstream,
		Target:       profile.Upstream,
		PacksDir:     packsDir,
		PacksMode:    "netease",
		PacksSettle:  3 * time.Second,
		FormTitle:    profile.LimboFormTitle,
		FormContent:  profile.LimboFormContent,
		FormButton:   profile.LimboFormButton,
		FormTargets:  formTargets,
		AutoTransfer: profile.EffectiveAutoTransfer(),
		Logger:       slog.New(slog.NewTextHandler(emitWriter{emit: emit}, nil)),
		Logf: func(format string, args ...any) {
			emit(fmt.Sprintf(format, args...))
		},
	})
	if err != nil {
		return nil, fmt.Errorf("启动进程内 limbo 失败: %w", err)
	}

	deadline := time.Now().Add(6 * time.Second)
	for {
		if _, err := goraknet.PingTimeout(profile.LimboUpstream, 400*time.Millisecond); err == nil {
			done := make(chan struct{})
			go func() {
				<-server.Done()
				close(done)
			}()
			return &limboProcess{
				cleanup: func() { _ = server.Close() },
				done:    done,
				reload:  server.ReloadPacks,
			}, nil
		}
		select {
		case <-server.Done():
			return nil, fmt.Errorf("进程内 limbo 启动后立即退出")
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			_ = server.Close()
			return nil, fmt.Errorf("进程内 limbo 未在 %s 响应", profile.LimboUpstream)
		}
	}
}
