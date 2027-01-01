package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/core"
)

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
