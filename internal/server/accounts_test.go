package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/netease"
)

type fakeServerRenewer struct {
	mu        sync.Mutex
	calls     int
	token     string
	expiresAt string
	err       error
}

func (f *fakeServerRenewer) Renew(_ context.Context, _ netease.AuthMethod, _, _ string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.token, f.expiresAt, f.err
}

func expiredSessionError() error {
	return fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"})
}

// Setting a game name with an expired session and a saved password renews the
// session automatically and retries once, like the profile refresh action.
func TestSetAccountNameAutoRenewsExpiredSession(t *testing.T) {
	renewer := &fakeServerRenewer{token: "renewed-token", expiresAt: "2099-01-01T00:00:00Z"}
	manager, err := core.NewWithDependencies(t.TempDir(), config.Defaults(), nil, nil, core.Dependencies{Renewer: renewer})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	if _, err := handler.accounts.AddAccount("expired-token", core.AccountMeta{
		Email: "a@example.com", AuthMethod: "interop", Platform: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	if err := handler.accounts.SaveAccountPassword(0, "secret"); err != nil {
		t.Fatal(err)
	}

	oldSet := setPlayerName
	t.Cleanup(func() { setPlayerName = oldSet })
	calls := 0
	setPlayerName = func(_ context.Context, _ netease.AuthMethod, token, name string) (auth.Profile, error) {
		calls++
		if token != "renewed-token" {
			return auth.Profile{}, expiredSessionError()
		}
		return auth.Profile{Name: name, UID: "1001", Level: 2}, nil
	}

	request := httptest.NewRequest(http.MethodPost, "/api/account/set-name", strings.NewReader(`{"index":0,"name":"NewName"}`))
	recorder := httptest.NewRecorder()
	handler.setAccountName(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if calls != 2 {
		t.Fatalf("setPlayerName calls = %d, want 2", calls)
	}
	if renewer.calls != 1 {
		t.Fatalf("renewer calls = %d, want 1", renewer.calls)
	}
	account := handler.accounts.Accounts()[0]
	if account.Name != "NewName" || account.SessionError != "" || account.SessionState != core.SessionStateOK {
		t.Fatalf("account after renewal = %+v", account)
	}
}

// Without a saved password the credential failure is surfaced and the account
// is marked expired, matching the refresh-profile behaviour.
func TestSetAccountNameCredentialFailureMarksSessionExpired(t *testing.T) {
	handler := newConsoleTestHandler(t)
	if _, err := handler.accounts.AddAccount("expired-token", core.AccountMeta{
		Email: "a@example.com", AuthMethod: "interop", Platform: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	oldSet := setPlayerName
	t.Cleanup(func() { setPlayerName = oldSet })
	setPlayerName = func(context.Context, netease.AuthMethod, string, string) (auth.Profile, error) {
		return auth.Profile{}, expiredSessionError()
	}

	request := httptest.NewRequest(http.MethodPost, "/api/account/set-name", strings.NewReader(`{"index":0,"name":"NewName"}`))
	recorder := httptest.NewRecorder()
	handler.setAccountName(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	account := handler.accounts.Accounts()[0]
	if account.SessionError == "" || account.SessionState != core.SessionStateExpired {
		t.Fatalf("account after failed naming = %+v", account)
	}
}

// A failed profile refresh must only record ProfileError; the previously
// resolved identity (name/UID/level/avatar/VerifiedAt) stays intact.
func TestRefreshProfileFailureKeepsSavedProfile(t *testing.T) {
	handler := newConsoleTestHandler(t)
	// A malformed b64 session fails locally in unwrapToken without any network
	// call and is not a credential error, i.e. a plain lookup failure.
	if _, err := handler.accounts.AddAccount("b64:%%%", core.AccountMeta{
		Email: "a@example.com", Name: "Alice", UID: "1001", Level: 12,
		AvatarURL: "https://avatar", AuthMethod: "interop", Platform: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	before := handler.accounts.Accounts()[0]

	request := httptest.NewRequest(http.MethodPost, "/api/account/profile", strings.NewReader(`{"index":0}`))
	recorder := httptest.NewRecorder()
	handler.refreshProfile(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	after := handler.accounts.Accounts()[0]
	if after.ProfileError == "" {
		t.Fatalf("ProfileError was not recorded: %+v", after)
	}
	if after.Name != "Alice" || after.UID != "1001" || after.Level != 12 ||
		after.AvatarURL != "https://avatar" || after.VerifiedAt != before.VerifiedAt {
		t.Fatalf("identity changed on failure: before=%+v after=%+v", before, after)
	}
	if after.SessionError != "" {
		t.Fatalf("non-credential failure marked the session expired: %+v", after)
	}
}
