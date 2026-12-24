package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/netease"
)

// keepAliveLoop refreshes idle account profiles so sessions and the console's
// name/avatar/expiry information do not go stale while no room is running.
// It deliberately skips every account while any room is active: a second PE
// authentication can disturb an online room, and the running account already
// re-authenticates on its retry loop.
func (m *Manager) keepAliveLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	last := time.Now()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-m.exit:
			return
		case now := <-ticker.C:
			m.mu.Lock()
			cfg := m.config.Config()
			busy := m.rooms.anyRunningLocked()
			m.mu.Unlock()
			if busy || !cfg.KeepAlive {
				continue
			}
			minutes := cfg.KeepAliveMinutes
			if minutes < 5 {
				minutes = 30
			}
			if now.Sub(last) < time.Duration(minutes)*time.Minute {
				continue
			}
			last = now
			m.keepAliveIdleAccounts()
		}
	}
}

type keepAliveTarget struct {
	index  int
	token  string
	method netease.AuthMethod
}

func (m *Manager) keepAliveIdleAccounts() {
	m.mu.Lock()
	cfg := m.config.Config()
	if m.rooms.anyRunningLocked() || !cfg.KeepAlive {
		m.mu.Unlock()
		return
	}
	now := time.Now()
	targets := make([]keepAliveTarget, 0, len(m.accounts))
	var expiredTargets []keepAliveTarget
	for index, account := range m.accounts {
		if index >= len(m.tokens) || m.tokens[index] == "" {
			continue
		}
		method, err := netease.ParseAuthMethod(account.AuthMethod)
		if err != nil {
			continue
		}
		if account.ExpiresAt != "" {
			expires, parseErr := time.Parse(time.RFC3339, account.ExpiresAt)
			if parseErr == nil && !expires.After(now) {
				expiredTargets = append(expiredTargets, keepAliveTarget{index: index, token: m.tokens[index], method: method})
				continue
			}
		}
		targets = append(targets, keepAliveTarget{index: index, token: m.tokens[index], method: method})
	}
	m.mu.Unlock()

	if len(targets) == 0 && len(expiredTargets) == 0 {
		return
	}

	base := m.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, 10*time.Minute)
	defer cancel()
	updated, failed := 0, 0
	wait := func() bool {
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-m.exit:
			timer.Stop()
			return false
		case <-ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
			return true
		}
	}
	// Expired accounts with a saved password are renewed automatically;
	// accounts without one are skipped as before.
	for position, target := range expiredTargets {
		select {
		case <-m.exit:
			return
		case <-ctx.Done():
			return
		default:
		}
		m.mu.Lock()
		busy := m.rooms.anyRunningLocked()
		m.mu.Unlock()
		if busy {
			return
		}
		if _, saved, err := m.AccountPassword(target.index); err != nil || !saved {
			continue
		}
		if _, ok := m.renewAccountWithSavedPassword(ctx, target.index, target.token, target.method, func(message string) {
			m.Record("账号", message)
		}); ok {
			updated++
		} else if ctx.Err() == nil {
			failed++
		}
		if position < len(expiredTargets)-1 || len(targets) > 0 {
			if !wait() {
				return
			}
		}
	}
	for position, target := range targets {
		select {
		case <-m.exit:
			return
		case <-ctx.Done():
			return
		default:
		}
		m.mu.Lock()
		busy := m.rooms.anyRunningLocked()
		m.mu.Unlock()
		if busy {
			return
		}
		authCtx, authCancel := context.WithTimeout(ctx, 45*time.Second)
		profile, err := auth.LookupProfileFor(authCtx, target.method, target.token)
		authCancel()
		if err != nil && !errors.Is(err, netease.ErrProfileNameMissing) {
			failed++
		} else {
			profileErr := ""
			if errors.Is(err, netease.ErrProfileNameMissing) {
				profileErr = netease.ErrProfileNameMissing.Error()
			}
			if updateErr := m.UpdateAccountProfileForToken(
				target.index, target.token, profile.Name, profile.UID, profile.Level, profile.AvatarURL, profileErr,
			); updateErr != nil {
				failed++
			} else {
				updated++
			}
		}
		if position < len(targets)-1 {
			if !wait() {
				return
			}
		}
	}
	if updated > 0 || failed > 0 {
		m.Record("账号", fmt.Sprintf("空闲账号保活：刷新 %d 个，失败 %d 个", updated, failed))
	}
}
