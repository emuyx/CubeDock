package core

import (
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/netease"
)

func TestSessionExpiredRule(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		account AccountStatus
		expired bool
		state   string
	}{
		{"check error wins", AccountStatus{SessionError: "x", ExpiresAt: "2099-01-01T00:00:00Z"}, true, SessionStateExpired},
		{"no expiry unchecked", AccountStatus{}, false, SessionStateUnchecked},
		{"future expiry ok", AccountStatus{ExpiresAt: "2027-01-02T13:00:00Z"}, false, SessionStateOK},
		{"past expiry expired", AccountStatus{ExpiresAt: "2027-01-02T11:00:00Z"}, true, SessionStateExpired},
		{"check after expiry ok", AccountStatus{ExpiresAt: "2027-01-02T11:00:00Z", SessionCheckedAt: "2027-01-02T11:30:00Z"}, false, SessionStateOK},
		{"check before expiry expired", AccountStatus{ExpiresAt: "2027-01-02T11:00:00Z", SessionCheckedAt: "2027-01-02T10:30:00Z"}, true, SessionStateExpired},
		{"no expiry but checked ok", AccountStatus{SessionCheckedAt: "2027-01-02T11:30:00Z"}, false, SessionStateOK},
	}
	for _, tc := range cases {
		if got := SessionExpired(tc.account, now); got != tc.expired {
			t.Errorf("%s: SessionExpired = %v, want %v", tc.name, got, tc.expired)
		}
		if got := accountSessionState(tc.account, now); got != tc.state {
			t.Errorf("%s: state = %q, want %q", tc.name, got, tc.state)
		}
	}
}

func TestAccountStatusStructuredFlags(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{
		Email: "a@example.com", ProfileError: netease.ErrProfileNameMissing.Error(),
	}); err != nil {
		t.Fatal(err)
	}
	status := manager.Accounts()[0]
	if !status.NeedName {
		t.Fatalf("NeedName = false for account without game name: %+v", status)
	}
	if status.SessionState != SessionStateUnchecked {
		t.Fatalf("SessionState = %q, want unchecked", status.SessionState)
	}
	if err := manager.UpdateAccountHealthForToken(0, "token", "Alice", "1001", 1, "", ""); err != nil {
		t.Fatal(err)
	}
	status = manager.Accounts()[0]
	if status.NeedName || status.SessionState != SessionStateOK {
		t.Fatalf("status after health check = %+v", status)
	}
	if err := manager.SetAccountSessionError(0, "token", "登录已过期，请更新登录"); err != nil {
		t.Fatal(err)
	}
	status = manager.Accounts()[0]
	if status.SessionState != SessionStateExpired {
		t.Fatalf("SessionState after error = %q, want expired", status.SessionState)
	}
}
