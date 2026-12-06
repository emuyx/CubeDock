package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	nemcraknet "github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"
	goraknet "github.com/sandertv/go-raknet"

	"github.com/emuyx/cubedock/internal/bridge"
	"github.com/emuyx/cubedock/internal/config"
)

type limboProcess struct {
	cleanup func()
	done    chan struct{}
	once    sync.Once
	reload  func(dir string) (int, error)
}

// limboGroup tracks one profile's limbo process and how many running rooms use
// it. The process is stopped only after the last reference is released.
type limboGroup struct {
	process  LimboHandle
	refs     int
	starting bool
	wait     chan struct{}
	err      error
}

func safeProfileID(id string) string {
	var builder strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			builder.WriteRune(r)
		default:
			builder.WriteByte('_')
		}
	}
	value := builder.String()
	if value == "" || value == "." || value == ".." {
		return "default"
	}
	return value
}

// ProfilePacksDir returns the resource pack directory for one profile. An
// explicit directory wins; otherwise packs live under the data directory so
// different upstream servers do not mix their packs.
func ProfilePacksDir(dataDir string, profile config.Profile) string {
	if dir := strings.TrimSpace(profile.LimboPacksDir); dir != "" {
		if absolute, err := filepath.Abs(dir); err == nil {
			return absolute
		}
		return dir
	}
	return filepath.Join(dataDir, "packs", safeProfileID(profile.ID))
}

// EnsureLimboPacksDir creates the profile's resource pack directory.
func EnsureLimboPacksDir(dataDir string, profile config.Profile) (string, error) {
	dir := ProfilePacksDir(dataDir, profile)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return dir, fmt.Errorf("创建资源包目录 %s 失败: %w", dir, err)
	}
	return dir, nil
}

func dialUpstream(ctx context.Context, profile config.Profile) (relayStream, error) {
	if profile.ConnectionMode == config.ConnectionTransfer {
		return goraknet.DialContext(ctx, profile.LimboUpstream)
	}
	return nemcraknet.DialContext(ctx, profile.Upstream)
}

// relayStream is the subset of relay.Stream used by dialUpstream.
type relayStream = interface {
	ReadPacket() ([]byte, error)
	Write([]byte) (int, error)
	Close() error
}

func upstreamAddress(profile config.Profile) string {
	if profile.ConnectionMode == config.ConnectionTransfer {
		return profile.LimboUpstream
	}
	return profile.Upstream
}

func upstreamDescription(profile config.Profile) string {
	if profile.ConnectionMode == config.ConnectionTransfer {
		return fmt.Sprintf("limbo %s → %s", profile.LimboUpstream, profile.Upstream)
	}
	return profile.Upstream
}

func pingUpstream(ctx context.Context, profile config.Profile) (string, error) {
	if profile.ConnectionMode == config.ConnectionTransfer {
		// go-raknet's PingContext may wait indefinitely on a silent endpoint.
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if _, err := goraknet.PingContext(pingCtx, profile.LimboUpstream); err != nil {
			return "", err
		}
		return "limbo", nil
	}
	return bridge.PingServer(ctx, profile.Upstream)
}

// Done closes when the embedded limbo server exits.
func (p *limboProcess) Done() <-chan struct{} {
	if p == nil {
		return nil
	}
	return p.done
}

// Stop shuts the embedded limbo server down.
func (p *limboProcess) Stop() { p.stop() }

func (p *limboProcess) stop() {
	if p == nil {
		return
	}
	p.once.Do(func() {
		if p.cleanup != nil {
			p.cleanup()
		}
		if p.done != nil {
			select {
			case <-p.done:
			case <-time.After(3 * time.Second):
			}
		}
	})
}
