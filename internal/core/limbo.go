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

type limboLease struct {
	manager   *Manager
	profileID string
	once      sync.Once
}

// Release gives up one room's use of the profile's limbo process.
func (l *limboLease) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() { l.manager.releaseLimbo(l.profileID) })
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

// ensureLimboProcess starts the profile's limbo if it is not running. It does
// not change the reference count; callers that own a room use acquireLimbo.
func (m *Manager) ensureLimboProcess(profile config.Profile) error {
	m.mu.Lock()
	group := m.limbos[profile.ID]
	if group != nil && group.process != nil {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	m.limboMu.Lock()
	defer m.limboMu.Unlock()

	m.mu.Lock()
	group = m.limbos[profile.ID]
	if group != nil && group.process != nil {
		m.mu.Unlock()
		return nil
	}
	if group == nil {
		group = &limboGroup{wait: make(chan struct{})}
		m.limbos[profile.ID] = group
	}
	group.starting = true
	group.err = nil
	group.wait = make(chan struct{})
	m.mu.Unlock()

	process, err := m.deps.Limbo.StartLimbo(m.dir, profile, m.logger, func(line string) {
		m.recordLimboLine(profile.Name, line)
	})

	m.mu.Lock()
	group.starting = false
	if err != nil {
		group.err = err
		close(group.wait)
		m.mu.Unlock()
		return err
	}
	group.process = process
	close(group.wait)
	m.mu.Unlock()
	go m.watchLimbo(profile.ID, group, process)
	return nil
}

func (m *Manager) watchLimbo(profileID string, group *limboGroup, process LimboHandle) {
	<-process.Done()
	m.mu.Lock()
	if group.process == process {
		group.process = nil
	}
	m.mu.Unlock()
}

// acquireLimbo registers one room's use of a profile's limbo process, starting
// the process when needed.
func (m *Manager) acquireLimbo(profile config.Profile) (*limboLease, error) {
	for {
		m.mu.Lock()
		group := m.limbos[profile.ID]
		if group != nil && group.starting {
			wait := group.wait
			m.mu.Unlock()
			<-wait
			continue
		}
		if group != nil && group.process != nil {
			group.refs++
			m.mu.Unlock()
			return &limboLease{manager: m, profileID: profile.ID}, nil
		}
		if group != nil && group.err != nil {
			// Retry a previous automatic start failure instead of pinning
			// the profile to a stale error forever.
			group.err = nil
			m.mu.Unlock()
			if err := m.ensureLimboProcess(profile); err != nil {
				return nil, err
			}
			continue
		}
		m.mu.Unlock()
		if err := m.ensureLimboProcess(profile); err != nil {
			return nil, err
		}
	}
}

func (m *Manager) releaseLimbo(profileID string) {
	m.mu.Lock()
	group := m.limbos[profileID]
	if group == nil {
		m.mu.Unlock()
		return
	}
	if group.refs > 0 {
		group.refs--
	}
	var process LimboHandle
	if group.refs == 0 && !group.starting {
		process = group.process
		delete(m.limbos, profileID)
	}
	m.mu.Unlock()
	if process != nil {
		process.Stop()
	}
}

// stopAllLimbos kills every helper, used when all rooms are stopped or the
// process exits.
func (m *Manager) stopAllLimbos() {
	m.limboMu.Lock()
	m.mu.Lock()
	groups := m.limbos
	m.limbos = make(map[string]*limboGroup)
	m.mu.Unlock()
	for _, group := range groups {
		if group.process != nil {
			group.process.Stop()
		}
	}
	m.limboMu.Unlock()
}

// recordLimboLine surfaces important limbo diagnostics in the console without
// forwarding the routine per-connection logs.
func (m *Manager) recordLimboLine(profileName, line string) {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "login"), strings.Contains(lower, "encryption"),
		strings.Contains(lower, "failed"), strings.Contains(lower, "panic"),
		strings.Contains(lower, "accept:"), strings.Contains(lower, "start game:"):
		m.record("limbo", line, false, 0, profileName)
	}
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
