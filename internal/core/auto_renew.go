package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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
// console "refresh profile" action.
func (m *Manager) renewAccountWithSavedPassword(ctx context.Context, index int, expectedToken string, authMethod netease.AuthMethod, emit func(string)) (string, bool) {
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
		emit("网易登录凭据已过期，正在使用本机保存的密码自动更新登录")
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
				emit(message)
			} else {
				emit("自动更新登录失败：" + message)
			}
		}
		return "", false
	}
	if err := m.applyAutoRenewedToken(index, expectedToken, newToken, expiresAt); err != nil {
		if emit != nil {
			emit("自动更新登录失败：" + redact.Sanitize(err.Error(), password))
		}
		return "", false
	}
	m.dropSocialClient(index)
	if emit != nil {
		emit("已使用保存的密码自动更新登录凭据")
	}
	return newToken, true
}

// tryAutoRenewCredentials attempts to renew an expired session with the
// account's locally saved password from the room retry loop. ok reports
// whether a new session was persisted; the caller then retries with it.
func (s *roomSupervisor) tryAutoRenewCredentials(ctx context.Context, index int, oldToken string, authMethod netease.AuthMethod, rl roomLog) (string, bool) {
	return s.manager.renewAccountWithSavedPassword(ctx, index, oldToken, authMethod, rl.event)
}

// AutoRenewAccount replaces the stored session with a fresh password login
// using the saved password when available. It is used by the console refresh
// action and refuses while the account has a room runtime.
func (m *Manager) AutoRenewAccount(ctx context.Context, index int, emit func(string)) bool {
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

// autoRenewExpiredAccounts renews accounts whose stored expiry time has passed
// and that have a locally saved password. Accounts with a room that is online
// or authenticating are skipped (the room loop handles expired sessions
// reactively); rooms in the retry/upstream-offline phase pick up the new token
// from runtime.token on their next attempt.
func (m *Manager) autoRenewExpiredAccounts(ctx context.Context) int {
	now := time.Now()
	type renewTarget struct {
		index  int
		token  string
		method netease.AuthMethod
	}
	var targets []renewTarget
	m.mu.Lock()
	for index, account := range m.accounts {
		if index >= len(m.tokens) || m.tokens[index] == "" {
			continue
		}
		if strings.TrimSpace(account.ExpiresAt) == "" {
			continue
		}
		expires, err := time.Parse(time.RFC3339, account.ExpiresAt)
		if err != nil || expires.After(now) {
			continue
		}
		method, err := netease.ParseAuthMethod(account.AuthMethod)
		if err != nil {
			continue
		}
		if _, busy := m.rooms.runtimes[index]; busy {
			phase := ""
			if index < len(m.status.Rooms) {
				phase = m.status.Rooms[index].Phase
			}
			switch phase {
			case "online", "creating", "authenticating", "refreshing", "upstream_offline", "starting", "stopping":
				continue
			}
		}
		targets = append(targets, renewTarget{index: index, token: m.tokens[index], method: method})
	}
	m.mu.Unlock()
	renewed := 0
	for position, target := range targets {
		if ctx.Err() != nil {
			return renewed
		}
		if _, ok := m.renewAccountWithSavedPassword(ctx, target.index, target.token, target.method, func(message string) {
			m.Record("账号", message)
		}); ok {
			renewed++
		}
		if position == len(targets)-1 {
			break
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return renewed
		case <-timer.C:
		}
	}
	return renewed
}
