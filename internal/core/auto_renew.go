package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/interoplogin"
	"github.com/emuyx/cubedock/internal/m4399login"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/platform"
	"github.com/emuyx/cubedock/internal/redact"
)

// ErrAutoRenewManual marks a password login that needs a human (a 4399 image
// captcha or a NetEase security verification) and therefore cannot renew the
// session automatically.
var ErrAutoRenewManual = errors.New("自动更新登录需要手动验证")

// autoRenewCooldown limits automatic password logins for one room run. After
// a renewal attempt (successful or not) the normal retry/backoff path runs
// until the cooldown expires, so a broken or rejected session cannot trigger
// repeated password logins.
const autoRenewCooldown = 10 * time.Minute

// passwordRenewer performs a full password login with the saved account
// password using the same services as the console login endpoints. It returns
// a normalized session token and its expiry; the room's normal PrepareRoom
// call validates the session afterwards.
type passwordRenewer struct {
	dir     string
	secrets platform.SecretStore
}

func (r *passwordRenewer) Renew(ctx context.Context, method netease.AuthMethod, account, password string) (string, string, error) {
	account = strings.TrimSpace(account)
	if account == "" || password == "" {
		return "", "", fmt.Errorf("账号或保存的密码为空")
	}
	var sauth map[string]any
	var err error
	switch method {
	case netease.AuthInterop:
		svc := interoplogin.NewWithSecrets(r.dir, r.secrets)
		sauth, err = svc.Login(ctx, account, password)
		if err != nil {
			var verify *interoplogin.VerifyRequired
			if errors.As(err, &verify) {
				return "", "", fmt.Errorf("%w：互通版登录需要安全验证（1351），请在控制台手动更新登录", ErrAutoRenewManual)
			}
			return "", "", err
		}
	case netease.AuthMobileNetEase:
		svc := netease.NewMobileLoginServiceWithSecrets(r.dir, r.secrets)
		sauth, err = svc.Login(ctx, account, password)
		if err != nil {
			var verify *netease.MobileVerifyRequired
			if errors.As(err, &verify) {
				return "", "", fmt.Errorf("%w：手游登录需要安全验证，请在控制台手动更新登录", ErrAutoRenewManual)
			}
			return "", "", err
		}
	case netease.AuthMobile4399:
		svc := m4399login.New()
		sauth, err = svc.Login(ctx, account, password, "", "")
		if err != nil {
			var captcha *m4399login.CaptchaRequired
			if errors.As(err, &captcha) {
				return "", "", fmt.Errorf("%w：4399 登录需要图形验证码，请在控制台手动更新登录", ErrAutoRenewManual)
			}
			return "", "", err
		}
	default:
		return "", "", fmt.Errorf("登录方式 %q 不支持密码自动更新", method)
	}
	inner, err := json.Marshal(sauth)
	if err != nil {
		return "", "", fmt.Errorf("序列化会话失败: %w", err)
	}
	token, _, expiresAt, err := netease.NormalizeSession(string(inner), method)
	if err != nil {
		return "", "", err
	}
	return token, expiresAt, nil
}

// applyAutoRenewedToken stores a fresh session obtained with the saved
// password. It only applies when the account still holds the token the room
// authenticated with, so a concurrent manual update is never overwritten, and
// it is allowed while other rooms are running (only the calling room is in
// its authentication retry path, not online).
func (m *Manager) applyAutoRenewedToken(index int, oldToken, newToken, expiresAt string) error {
	newToken = strings.TrimSpace(newToken)
	if newToken == "" {
		return fmt.Errorf("自动更新后的会话为空")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.tokens) || m.tokens[index] != oldToken {
		return fmt.Errorf("账号会话已变化")
	}
	for i, existing := range m.tokens {
		if i != index && existing == newToken {
			return fmt.Errorf("新会话已被房间 %d 使用", i+1)
		}
	}
	nextTokens := append([]string(nil), m.tokens...)
	nextTokens[index] = newToken
	nextAccounts := append([]accountRecord(nil), m.accounts...)
	nextAccounts[index].ExpiresAt = expiresAt
	nextAccounts[index].VerifiedAt = time.Now().Format(time.RFC3339)
	nextAccounts[index].SessionCheckedAt = time.Now().Format(time.RFC3339)
	nextAccounts[index].SessionError = ""
	nextAccounts[index].ProfileError = ""
	if err := m.persistIdentityLocked(nextTokens, nextAccounts); err != nil {
		return err
	}
	m.tokens, m.accounts = nextTokens, nextAccounts
	if runtime := m.rooms.runtimes[index]; runtime != nil {
		runtime.token = newToken
	}
	return nil
}

// renewAccountWithSavedPassword performs the password login with the saved
// password and persists the new token when it still matches expectedToken.
// It is shared by the room retry loop, startup refresh, idle keepalive and the
// console "refresh profile" action. emit receives an event level and message.
func (m *Manager) renewAccountWithSavedPassword(ctx context.Context, index int, expectedToken string, authMethod netease.AuthMethod, emit func(level, message string)) (string, bool) {
	m.mu.Lock()
	if index < 0 || index >= len(m.accounts) || index >= len(m.tokens) || m.tokens[index] != expectedToken {
		m.mu.Unlock()
		return "", false
	}
	account := strings.TrimSpace(m.accounts[index].Email)
	m.mu.Unlock()
	if account == "" {
		return "", false
	}
	password, saved, err := m.AccountPassword(index)
	if err != nil || !saved || password == "" {
		return "", false
	}
	renewer := m.deps.Renewer
	if renewer == nil {
		return "", false
	}
	if emit != nil {
		emit(EventLevelWarn, "网易登录凭据已过期，正在使用本机保存的密码自动更新登录")
	}
	m.renewMu.Lock()
	renewCtx, cancel := context.WithTimeout(ctx, 100*time.Second)
	newToken, expiresAt, err := renewer.Renew(renewCtx, authMethod, account, password)
	cancel()
	m.renewMu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			return "", false
		}
		message := redact.Sanitize(err.Error(), password)
		message = redact.Sanitize(message, account)
		if emit != nil {
			if errors.Is(err, ErrAutoRenewManual) {
				emit(EventLevelWarn, message)
			} else {
				emit(EventLevelError, "自动更新登录失败："+message)
			}
		}
		return "", false
	}
	if err := m.applyAutoRenewedToken(index, expectedToken, newToken, expiresAt); err != nil {
		if emit != nil {
			emit(EventLevelError, "自动更新登录失败："+redact.Sanitize(err.Error(), password))
		}
		return "", false
	}
	m.dropSocialClient(index)
	if emit != nil {
		emit(EventLevelInfo, "已使用保存的密码自动更新登录凭据")
	}
	return newToken, true
}

// tryAutoRenewCredentials attempts to renew an expired session with the
// account's locally saved password from the room retry loop. ok reports
// whether a new session was persisted; the caller then retries with it.
func (s *roomSupervisor) tryAutoRenewCredentials(ctx context.Context, index int, oldToken string, authMethod netease.AuthMethod, rl roomLog) (string, bool) {
	return s.manager.renewAccountWithSavedPassword(ctx, index, oldToken, authMethod, func(level, message string) {
		rl.record(level, message)
	})
}

// AutoRenewAccount replaces the stored session with a fresh password login
// using the saved password when available. It is used by the console refresh
// action and refuses while the account has a room runtime. emit receives an
// event level and message.
func (m *Manager) AutoRenewAccount(ctx context.Context, index int, emit func(level, message string)) bool {
	m.mu.Lock()
	if index < 0 || index >= len(m.tokens) || index >= len(m.accounts) {
		m.mu.Unlock()
		return false
	}
	if _, busy := m.rooms.runtimes[index]; busy {
		m.mu.Unlock()
		return false
	}
	token := m.tokens[index]
	method, err := netease.ParseAuthMethod(m.accounts[index].AuthMethod)
	m.mu.Unlock()
	if err != nil {
		return false
	}
	_, ok := m.renewAccountWithSavedPassword(ctx, index, token, method, emit)
	return ok
}

func (m *Manager) probeAccount(ctx context.Context, method netease.AuthMethod, token string) (auth.Profile, error) {
	if m.deps.Prober != nil {
		return m.deps.Prober.ProbeAccount(ctx, method, token)
	}
	return auth.LookupProfileFor(ctx, method, token)
}

// UpdateAccountHealthForToken applies a successful live health check (or
// profile refresh) for the account at index, provided its token is unchanged.
// It records the check time and clears any previous session error.
func (m *Manager) UpdateAccountHealthForToken(index int, token, name, uid string, level int, avatarURL, profileErr string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.tokens) || m.tokens[index] != token {
		return fmt.Errorf("账号已变化")
	}
	if index >= len(m.accounts) {
		return fmt.Errorf("账号已变化")
	}
	next := append([]accountRecord(nil), m.accounts...)
	now := time.Now().Format(time.RFC3339)
	next[index].Name = name
	next[index].UID = uid
	next[index].Level = level
	next[index].AvatarURL = avatarURL
	next[index].ProfileError = profileErr
	if profileErr == "" && name != "" {
		next[index].VerifiedAt = now
	}
	next[index].SessionCheckedAt = now
	next[index].SessionError = ""
	if err := m.store.SaveAccounts(next); err != nil {
		return err
	}
	m.accounts = next
	return nil
}

// SetAccountProfileError records a profile lookup failure without touching the
// stored identity (name/UID/level/avatar) or verification timestamps. It is
// guarded by the session token so a concurrent re-login is never overwritten.
func (m *Manager) SetAccountProfileError(index int, token, message string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.tokens) || m.tokens[index] != token || index >= len(m.accounts) {
		return fmt.Errorf("账号已变化")
	}
	next := append([]accountRecord(nil), m.accounts...)
	next[index].ProfileError = message
	if err := m.store.SaveAccounts(next); err != nil {
		return err
	}
	m.accounts = next
	return nil
}

// SetAccountSessionError records that a live health check proved the stored
// session is no longer accepted by NetEase.
func (m *Manager) SetAccountSessionError(index int, token, message string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.tokens) || m.tokens[index] != token || index >= len(m.accounts) {
		return fmt.Errorf("账号已变化")
	}
	next := append([]accountRecord(nil), m.accounts...)
	next[index].SessionError = message
	next[index].SessionCheckedAt = time.Now().Format(time.RFC3339)
	if err := m.store.SaveAccounts(next); err != nil {
		return err
	}
	m.accounts = next
	return nil
}

// accountHealthGap spaces live credential probes so NetEase's PE rate limit
// (code 2100) is not hit when several accounts are checked together.
var accountHealthGap = 5 * time.Second

// checkIdleAccounts performs a live health check of every account that has no
// room runtime (starting/online/retrying). A successful probe refreshes the
// profile metadata and marks the session verified; a credential error marks
// the session expired and, when a local password is saved, renews it with a
// full password login. Accounts with active rooms are skipped because their
// room loop already authenticates (and renews) the session.
func (m *Manager) checkIdleAccounts(parent context.Context) {
	type healthTarget struct {
		index       int
		token       string
		method      netease.AuthMethod
		expiresPast bool
		hadError    bool
	}
	m.mu.Lock()
	targets := make([]healthTarget, 0, len(m.accounts))
	now := time.Now()
	for index, account := range m.accounts {
		if index >= len(m.tokens) || m.tokens[index] == "" {
			continue
		}
		if _, busy := m.rooms.runtimes[index]; busy {
			continue
		}
		method, err := netease.ParseAuthMethod(account.AuthMethod)
		if err != nil {
			continue
		}
		expiresPast := false
		if strings.TrimSpace(account.ExpiresAt) != "" {
			if expires, parseErr := time.Parse(time.RFC3339, account.ExpiresAt); parseErr == nil && !expires.After(now) {
				expiresPast = true
			}
		}
		targets = append(targets, healthTarget{
			index: index, token: m.tokens[index], method: method,
			expiresPast: expiresPast, hadError: account.SessionError != "",
		})
	}
	m.mu.Unlock()
	if len(targets) == 0 {
		return
	}
	base := parent
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, 30*time.Minute)
	defer cancel()
	checked, healthy, renewed, failed := 0, 0, 0, 0
	for position, target := range targets {
		if ctx.Err() != nil {
			break
		}
		// Re-check that the account is still idle and unchanged before the
		// network probe (a room may have started in the meantime).
		m.mu.Lock()
		idle := true
		if _, busy := m.rooms.runtimes[target.index]; busy {
			idle = false
		}
		if target.index >= len(m.tokens) || m.tokens[target.index] != target.token {
			idle = false
		}
		m.mu.Unlock()
		if !idle {
			continue
		}
		probeCtx, probeCancel := context.WithTimeout(ctx, 45*time.Second)
		profile, err := m.probeAccount(probeCtx, target.method, target.token)
		probeCancel()
		checked++
		switch {
		case err == nil || errors.Is(err, netease.ErrProfileNameMissing):
			profileErr := ""
			if errors.Is(err, netease.ErrProfileNameMissing) {
				profileErr = netease.ErrProfileNameMissing.Error()
			}
			if updateErr := m.UpdateAccountHealthForToken(target.index, target.token,
				profile.Name, profile.UID, profile.Level, profile.AvatarURL, profileErr); updateErr != nil {
				failed++
				break
			}
			healthy++
			if target.hadError {
				m.Record("账号", fmt.Sprintf("账号 %d 登录凭据已验证有效", target.index+1))
			}
			// The recorded expiry time has passed, but the session still works;
			// refresh it with the saved password to get a fresh expiry time.
			if target.expiresPast {
				if _, saved, passErr := m.AccountPassword(target.index); passErr == nil && saved {
					if _, ok := m.renewAccountWithSavedPassword(ctx, target.index, target.token, target.method, func(level, message string) {
						m.RecordLevel("账号", level, message)
					}); ok {
						renewed++
					}
				}
			}
		case netease.IsCredentialError(err):
			_, saved, passErr := m.AccountPassword(target.index)
			renewedOK := false
			if passErr == nil && saved {
				if _, ok := m.renewAccountWithSavedPassword(ctx, target.index, target.token, target.method, func(level, message string) {
					m.RecordLevel("账号", level, message)
				}); ok {
					renewed++
					renewedOK = true
				}
			}
			if !renewedOK {
				if markErr := m.SetAccountSessionError(target.index, target.token, "登录已过期，请更新登录"); markErr == nil && !target.hadError {
					m.RecordLevel("账号", EventLevelWarn, fmt.Sprintf("账号 %d 登录凭据已过期，请更新登录", target.index+1))
				}
				failed++
			}
		default:
			// Network, rate-limit or service-discovery failures do not prove
			// the credentials are invalid; keep the previous session state.
			failed++
		}
		if position < len(targets)-1 {
			timer := time.NewTimer(accountHealthGap)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
	}
	if checked > 0 {
		m.Record("账号", fmt.Sprintf("账号健康检查：检查 %d 个，有效 %d 个，自动更新 %d 个，失败 %d 个",
			checked, healthy, renewed, failed))
	}
}
