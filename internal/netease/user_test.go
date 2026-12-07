package netease

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProfileNameMissingReturnsPartialIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"entity":{"entity_id":"42","name":"","level":1,"avatar_image_url":"https://example.invalid/avatar.png"}}`))
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token-value"}
	profile, err := client.Profile(context.Background())
	if !errors.Is(err, ErrProfileNameMissing) {
		t.Fatalf("error = %v, want ErrProfileNameMissing", err)
	}
	if profile.UID != "42" || profile.Level != 1 {
		t.Fatalf("partial profile = %+v", profile)
	}
	if profile.AvatarURL != "https://example.invalid/avatar.png" {
		t.Fatalf("avatar = %q", profile.AvatarURL)
	}
}

func TestPEAuthRateLimitDetection(t *testing.T) {
	if !IsPEAuthRateLimited(&PEAuthError{Code: 2100, Message: "busy"}) {
		t.Fatal("code 2100 should be rate limited")
	}
	if IsPEAuthRateLimited(&PEAuthError{Code: 32, Message: "maintenance"}) {
		t.Fatal("code 32 should not be rate limited")
	}
}

func TestProfileUsesDedicatedGrowthLevel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pe-user-detail/get":
			_, _ = w.Write([]byte(`{"code":0,"entity":{"entity_id":"42","name":"Tester","level":1}}`))
		case "/pe-get-grow-lv-exp":
			if r.Header.Get("user-id") != "42" || r.Header.Get("user-token") == "" {
				t.Errorf("growth request headers missing: %v", r.Header)
			}
			_, _ = w.Write([]byte(`{"code":0,"entity":{"lv":23,"exp":10,"need_exp":100}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL, APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token-value"}
	profile, err := client.Profile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if profile.Name != "Tester" || profile.Level != 23 {
		t.Fatalf("profile = %+v", profile)
	}
}
