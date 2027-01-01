package core

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/session"
)

type fakeRenewer struct {
	mu        sync.Mutex
	calls     int
	method    netease.AuthMethod
	account   string
	password  string
	token     string
	expiresAt string
	err       error
}

func (f *fakeRenewer) Renew(_ context.Context, method netease.AuthMethod, account, password string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.method, f.account, f.password = method, account, password
	return f.token, f.expiresAt, f.err
}

func (f *fakeRenewer) snapshot() (int, string, string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, string(f.method), f.account, f.password
}

func newAutoRenewManager(t *testing.T, authFn func(token string) (auth.RoomInfo, error), renewer AccountRenewer, savedPassword string) *Manager {
	t.Helper()
	manager := newTestManager(t)
	addTestAccounts(t, manager, 1)
	if savedPassword != "" {
		if err := manager.SaveAccountPassword(0, savedPassword); err != nil {
			t.Fatal(err)
		}
	}
	lockDir := t.TempDir()
	manager.deps.Locker = lockerFunc(func(token string) (leaseHandle, error) {
		return session.ClaimIn(lockDir, token)
	})
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	manager.deps.Auth = roomAuthenticatorFunc(func(_ context.Context, _ netease.AuthMethod, _ uint8, token string, _ bool) (auth.RoomInfo, error) {
		return authFn(token)
	})
	manager.deps.Rooms = roomOpenerFunc(func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error) {
		return newFakeRoomHost(900001), nil
	})
	if renewer != nil {
		manager.deps.Renewer = renewer
	}
	return manager
}

func TestAutoRenewExpiredSessionUsesSavedPassword(t *testing.T) {
	renewer := &fakeRenewer{token: "token-00-renewed", expiresAt: "2026-12-23T00:00:00Z"}
	manager := newAutoRenewManager(t, func(token string) (auth.RoomInfo, error) {
		if token != "token-00-renewed" {
			return auth.RoomInfo{}, fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"})
		}
		return auth.RoomInfo{UserID: 1, PlayerName: "bot", ProtocolID: 43}, nil
	}, renewer, "saved-password")

	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not reach online after automatic renewal")

	calls, method, account, password := renewer.snapshot()
	if calls != 1 || method != string(netease.AuthInterop) || account != "user00@example.com" || password != "saved-password" {
		t.Fatalf("renewer calls=%d method=%q account=%q password=%q", calls, method, account, password)
	}
	if token, err := manager.Token(0); err != nil || token != "token-00-renewed" {
		t.Fatalf("stored token = %q, %v", token, err)
	}
	accounts := manager.Accounts()
	if len(accounts) != 1 || accounts[0].ExpiresAt != "2026-12-23T00:00:00Z" {
		t.Fatalf("accounts after renewal = %+v", accounts)
	}
	found := false
	for _, event := range manager.Snapshot().Events {
		if strings.Contains(event.Message, "自动更新登录凭据") {
			found = true
		}
		if strings.Contains(event.Message, "saved-password") {
			t.Fatalf("event leaked password: %+v", event)
		}
	}
	if !found {
		t.Fatalf("missing auto-renew event: %+v", manager.Snapshot().Events)
	}

	manager.Stop()
	waitForStop(t, manager)
}

func TestAutoRenewSkipsManualVerificationAndCoolsDown(t *testing.T) {
	renewer := &fakeRenewer{err: fmt.Errorf("%w：4399 登录需要图形验证码", ErrAutoRenewManual)}
	manager := newAutoRenewManager(t, func(string) (auth.RoomInfo, error) {
		return auth.RoomInfo{}, fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"})
	}, renewer, "saved-password")
	cfg := manager.Config()
	cfg.Profiles[0].RetrySeconds = 5
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}

	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	// The first failure triggers one renewal attempt; the retry after
	// RetrySeconds must not start another password login within the cooldown.
	waitFor(t, 15*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Attempts >= 2
	}, "room did not retry after the failed renewal")
	if calls, _, _, _ := renewer.snapshot(); calls != 1 {
		t.Fatalf("renewer calls = %d, want 1 within cooldown", calls)
	}
	found := false
	for _, event := range manager.Snapshot().Events {
		if strings.Contains(event.Message, "手动") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing manual verification event: %+v", manager.Snapshot().Events)
	}

	manager.Stop()
	waitForStop(t, manager)
}

func TestAutoRenewRequiresSavedPassword(t *testing.T) {
	renewer := &fakeRenewer{token: "should-not-be-used"}
	manager := newAutoRenewManager(t, func(string) (auth.RoomInfo, error) {
		return auth.RoomInfo{}, fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"})
	}, renewer, "")

	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Attempts >= 1 && rooms[0].LastError != ""
	}, "room did not record the authentication failure")
	time.Sleep(200 * time.Millisecond)
	if calls, _, _, _ := renewer.snapshot(); calls != 0 {
		t.Fatalf("renewer called %d times without a saved password", calls)
	}
	if token, _ := manager.Token(0); token != "token-00" {
		t.Fatalf("token changed without a saved password: %q", token)
	}
	roomStatus := manager.Snapshot().Rooms[0]
	if roomStatus.ErrorStage != ErrorStageLogin || roomStatus.ErrorHint == "" {
		t.Fatalf("error guidance missing: stage=%q hint=%q", roomStatus.ErrorStage, roomStatus.ErrorHint)
	}
	if top := manager.Snapshot(); top.ErrorStage != ErrorStageLogin || top.ErrorHint == "" {
		t.Fatalf("top-level error guidance missing: stage=%q hint=%q", top.ErrorStage, top.ErrorHint)
	}

	manager.Stop()
	waitForStop(t, manager)
}

func TestCredentialErrorClassification(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"session expired", netease.ErrSessionExpired, true},
		{"wrapped session expired", fmt.Errorf("x: %w", netease.ErrSessionExpired), true},
		{"pe auth rejected", &netease.PEAuthError{Code: 2001, Message: "expired"}, true},
		{"pe rate limit", &netease.PEAuthError{Code: 2100, Message: "too frequent"}, false},
		{"profile api error", &netease.ProfileAPIError{Code: 22, Message: "x"}, true},
		{"profile rate limit", &netease.ProfileAPIError{Code: 2100, Message: "x"}, false},
		{"transport", fmt.Errorf("dial tcp: timeout"), false},
	}
	for _, tc := range cases {
		if got := netease.IsCredentialError(tc.err); got != tc.want {
			t.Fatalf("%s: IsCredentialError = %v, want %v", tc.name, got, tc.want)
		}
	}
}

type fakeProber struct {
	mu      sync.Mutex
	calls   int
	tokens  []string
	profile auth.Profile
	err     error
}

func (f *fakeProber) set(err error, profile auth.Profile) {
	f.mu.Lock()
	f.err = err
	f.profile = profile
	f.mu.Unlock()
}

func (f *fakeProber) ProbeAccount(_ context.Context, _ netease.AuthMethod, token string) (auth.Profile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.tokens = append(f.tokens, token)
	return f.profile, f.err
}

func (f *fakeProber) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeProber) lastToken() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.tokens) == 0 {
		return ""
	}
	return f.tokens[len(f.tokens)-1]
}

func TestStartupHealthCheckRenewsActuallyExpiredSession(t *testing.T) {
	manager := newTestManager(t)
	prober := &fakeProber{}
	credErr := fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"})
	prober.set(credErr, auth.Profile{})
	manager.deps.Prober = prober
	if _, err := manager.AddAccount("old-token", AccountMeta{
		Email: "user@example.com", Name: "User", AuthMethod: "interop",
		ExpiresAt: "2099-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.SaveAccountPassword(0, "saved-password"); err != nil {
		t.Fatal(err)
	}
	renewer := &fakeRenewer{token: "new-token", expiresAt: "2099-01-02T00:00:00Z"}
	manager.deps.Renewer = renewer

	manager.checkIdleAccounts(context.Background())
	if prober.count() != 1 || prober.lastToken() != "old-token" {
		t.Fatalf("prober calls=%d token=%q", prober.count(), prober.lastToken())
	}
	calls, method, account, password := renewer.snapshot()
	if calls != 1 || method != string(netease.AuthInterop) || account != "user@example.com" || password != "saved-password" {
		t.Fatalf("renewer calls=%d method=%q account=%q password=%q", calls, method, account, password)
	}
	if token, err := manager.Token(0); err != nil || token != "new-token" {
		t.Fatalf("stored token = %q, %v", token, err)
	}
	accountStatus := manager.Accounts()[0]
	if accountStatus.SessionError != "" || accountStatus.SessionCheckedAt == "" ||
		accountStatus.ExpiresAt != "2099-01-02T00:00:00Z" {
		t.Fatalf("account after live renewal = %+v", accountStatus)
	}
	events := manager.Snapshot().Events
	if !hasEvent(events, "自动更新登录凭据") || !hasEvent(events, "账号健康检查：检查 1 个") {
		t.Fatalf("missing health check events: %+v", events)
	}

	// The renewed session is valid, so a later pass does not log in again.
	prober.set(nil, auth.Profile{Name: "User", UID: "42", Level: 7})
	manager.checkIdleAccounts(context.Background())
	if calls, _, _, _ := renewer.snapshot(); calls != 1 {
		t.Fatalf("renewer calls after healthy probe = %d, want 1", calls)
	}
	if status := manager.Accounts()[0]; status.Name != "User" || status.Level != 7 {
		t.Fatalf("profile not refreshed by health check: %+v", status)
	}
}

func TestHealthCheckMarksSessionExpiredWithoutSavedPassword(t *testing.T) {
	manager := newTestManager(t)
	prober := &fakeProber{}
	credErr := fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"})
	prober.set(credErr, auth.Profile{})
	manager.deps.Prober = prober
	if _, err := manager.AddAccount("old-token", AccountMeta{
		Email: "user@example.com", Name: "User", AuthMethod: "interop",
		ExpiresAt: "2099-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	renewer := &fakeRenewer{token: "new-token", expiresAt: "2099-01-02T00:00:00Z"}
	manager.deps.Renewer = renewer

	manager.checkIdleAccounts(context.Background())
	status := manager.Accounts()[0]
	if status.SessionError != "登录已过期，请更新登录" || status.SessionCheckedAt == "" {
		t.Fatalf("status after failed health check = %+v", status)
	}
	if calls, _, _, _ := renewer.snapshot(); calls != 0 {
		t.Fatalf("renewer called %d times without a saved password", calls)
	}
	if !hasEvent(manager.Snapshot().Events, "登录凭据已过期") {
		t.Fatalf("missing expired event: %+v", manager.Snapshot().Events)
	}

	// A later successful probe clears the error and refreshes the profile.
	prober.set(nil, auth.Profile{Name: "Recovered", UID: "42", Level: 3})
	manager.checkIdleAccounts(context.Background())
	status = manager.Accounts()[0]
	if status.SessionError != "" || status.Name != "Recovered" || status.Level != 3 {
		t.Fatalf("status after recovery = %+v", status)
	}
	if !hasEvent(manager.Snapshot().Events, "登录凭据已验证有效") {
		t.Fatalf("missing recovery event: %+v", manager.Snapshot().Events)
	}
}

func TestHealthCheckRenewsWhenTimestampExpiredButLiveValid(t *testing.T) {
	manager := newTestManager(t)
	prober := &fakeProber{profile: auth.Profile{Name: "Fresh", UID: "42", Level: 5, AvatarURL: "https://avatar"}}
	manager.deps.Prober = prober
	if _, err := manager.AddAccount("old-token", AccountMeta{
		Email: "user@example.com", Name: "User", AuthMethod: "interop",
		ExpiresAt: "2020-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.SaveAccountPassword(0, "saved-password"); err != nil {
		t.Fatal(err)
	}
	renewer := &fakeRenewer{token: "new-token", expiresAt: "2099-01-01T00:00:00Z"}
	manager.deps.Renewer = renewer

	manager.checkIdleAccounts(context.Background())
	if calls, _, _, _ := renewer.snapshot(); calls != 1 {
		t.Fatalf("renewer calls = %d, want 1", calls)
	}
	if token, _ := manager.Token(0); token != "new-token" {
		t.Fatalf("stored token = %q", token)
	}
	status := manager.Accounts()[0]
	if status.Name != "Fresh" || status.Level != 5 || status.AvatarURL != "https://avatar" ||
		status.ExpiresAt != "2099-01-01T00:00:00Z" || status.SessionError != "" {
		t.Fatalf("status after timestamp-based renewal = %+v", status)
	}
}

func TestKeepAliveRenewsExpiredSavedPassword(t *testing.T) {
	manager := newTestManager(t)
	cfg := manager.Config()
	cfg.KeepAlive = true
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	prober := &fakeProber{}
	prober.set(fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"}), auth.Profile{})
	manager.deps.Prober = prober
	if _, err := manager.AddAccount("old-token", AccountMeta{
		Email: "expired@example.com", Name: "Expired", AuthMethod: "interop",
		ExpiresAt: "2099-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.SaveAccountPassword(0, "saved-password"); err != nil {
		t.Fatal(err)
	}
	renewer := &fakeRenewer{token: "new-token", expiresAt: "2099-01-02T00:00:00Z"}
	manager.deps.Renewer = renewer

	manager.keepAliveIdleAccounts()
	if calls, _, _, _ := renewer.snapshot(); calls != 1 {
		t.Fatalf("renewer calls = %d, want 1", calls)
	}
	if token, err := manager.Token(0); err != nil || token != "new-token" {
		t.Fatalf("stored token = %q, %v", token, err)
	}
}

func TestSetAccountProfileErrorKeepsIdentity(t *testing.T) {
	manager := newTestManager(t)
	addTestAccounts(t, manager, 1)
	token, err := manager.Token(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.UpdateAccountProfile(0, "Alice", "1001", 12, "https://avatar", ""); err != nil {
		t.Fatal(err)
	}
	before := manager.Accounts()[0]

	if err := manager.SetAccountProfileError(0, "stale-token", "网络超时"); err == nil {
		t.Fatal("SetAccountProfileError accepted a stale token")
	}
	if got := manager.Accounts()[0]; got.ProfileError != "" {
		t.Fatalf("stale token write changed the account: %+v", got)
	}

	if err := manager.SetAccountProfileError(0, token, "网络超时"); err != nil {
		t.Fatal(err)
	}
	after := manager.Accounts()[0]
	if after.ProfileError != "网络超时" {
		t.Fatalf("profile error = %q, want 网络超时", after.ProfileError)
	}
	if after.Name != "Alice" || after.UID != "1001" || after.Level != 12 ||
		after.AvatarURL != "https://avatar" || after.VerifiedAt != before.VerifiedAt {
		t.Fatalf("identity changed on failure: before=%+v after=%+v", before, after)
	}
}

func hasEvent(events []Event, text string) bool {
	for _, event := range events {
		if strings.Contains(event.Message, text) {
			return true
		}
	}
	return false
}
