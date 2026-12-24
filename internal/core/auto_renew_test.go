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

func TestAutoRenewExpiredAccountsAtStartup(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("old-token", AccountMeta{
		Email: "expired@example.com", Name: "Expired", AuthMethod: "interop",
		ExpiresAt: "2020-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.SaveAccountPassword(0, "saved-password"); err != nil {
		t.Fatal(err)
	}
	renewer := &fakeRenewer{token: "new-token", expiresAt: "2099-01-01T00:00:00Z"}
	manager.deps.Renewer = renewer

	if renewed := manager.autoRenewExpiredAccounts(context.Background()); renewed != 1 {
		t.Fatalf("renewed = %d, want 1", renewed)
	}
	calls, method, account, password := renewer.snapshot()
	if calls != 1 || method != string(netease.AuthInterop) || account != "expired@example.com" || password != "saved-password" {
		t.Fatalf("renewer calls=%d method=%q account=%q password=%q", calls, method, account, password)
	}
	if token, err := manager.Token(0); err != nil || token != "new-token" {
		t.Fatalf("stored token = %q, %v", token, err)
	}
	accounts := manager.Accounts()
	if len(accounts) != 1 || accounts[0].ExpiresAt != "2099-01-01T00:00:00Z" {
		t.Fatalf("accounts after startup renewal = %+v", accounts)
	}
	found := false
	for _, event := range manager.Snapshot().Events {
		if strings.Contains(event.Message, "自动更新登录凭据") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing startup renewal event: %+v", manager.Snapshot().Events)
	}
	// The renewed expiry is no longer expired, so a second pass is a no-op.
	if renewed := manager.autoRenewExpiredAccounts(context.Background()); renewed != 0 {
		t.Fatalf("second pass renewed = %d, want 0", renewed)
	}
}

func TestAutoRenewExpiredAccountsSkipsWithoutSavedPassword(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("old-token", AccountMeta{
		Email: "expired@example.com", Name: "Expired", AuthMethod: "interop",
		ExpiresAt: "2020-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	renewer := &fakeRenewer{token: "new-token", expiresAt: "2099-01-01T00:00:00Z"}
	manager.deps.Renewer = renewer

	if renewed := manager.autoRenewExpiredAccounts(context.Background()); renewed != 0 {
		t.Fatalf("renewed = %d without a saved password", renewed)
	}
	if calls, _, _, _ := renewer.snapshot(); calls != 0 {
		t.Fatalf("renewer calls = %d without a saved password", calls)
	}
}

func TestKeepAliveRenewsExpiredSavedPassword(t *testing.T) {
	manager := newTestManager(t)
	cfg := manager.Config()
	cfg.KeepAlive = true
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddAccount("old-token", AccountMeta{
		Email: "expired@example.com", Name: "Expired", AuthMethod: "interop",
		ExpiresAt: "2020-01-01T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.SaveAccountPassword(0, "saved-password"); err != nil {
		t.Fatal(err)
	}
	renewer := &fakeRenewer{token: "new-token", expiresAt: "2099-01-01T00:00:00Z"}
	manager.deps.Renewer = renewer

	manager.keepAliveIdleAccounts()
	if calls, _, _, _ := renewer.snapshot(); calls != 1 {
		t.Fatalf("renewer calls = %d, want 1", calls)
	}
	if token, err := manager.Token(0); err != nil || token != "new-token" {
		t.Fatalf("stored token = %q, %v", token, err)
	}
}
