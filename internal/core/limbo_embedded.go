package core

import (
	"context"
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

// startLimboEmbedded starts limbo in the current process. The second path
// argument mirrors startLimboProcess; the embedded runner ignores it.
func startLimboEmbedded(dataDir string, profile config.Profile, _ string, logger *log.Logger, onLine func(string)) (*limboProcess, error) {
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
	server, err := limboruntime.Start(context.Background(), limboruntime.Options{
		Listen:      profile.LimboUpstream,
		Target:      profile.Upstream,
		PacksDir:    packsDir,
		PacksMode:   "netease",
		PacksSettle: 3 * time.Second,
		FormTitle:   profile.LimboFormTitle,
		FormContent: profile.LimboFormContent,
		FormButton:  profile.LimboFormButton,
		Logger:      slog.New(slog.NewTextHandler(emitWriter{emit: emit}, nil)),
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
