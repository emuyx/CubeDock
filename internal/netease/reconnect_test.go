package netease

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func encryptedResponse(t *testing.T, body string) []byte {
	t.Helper()
	encrypted, err := encryptEnvelopeRaw([]byte(body), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return encrypted
}

func TestReconnectUpdatesCredentials(t *testing.T) {
	sawEmptyBody := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/authentication/reconnect" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("user-id") != "42" || r.Header.Get("user-sead") != "old-seed" {
			t.Errorf("headers = %q %q", r.Header.Get("user-id"), r.Header.Get("user-sead"))
		}
		if r.Header.Get("Content-Type") != "application/octet-stream" {
			t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
		}
		wantToken := DynamicToken("old-token", "/authentication/reconnect", nil, false)
		if r.Header.Get("user-token") != wantToken {
			t.Errorf("user-token = %q, want %q", r.Header.Get("user-token"), wantToken)
		}
		raw, _ := io.ReadAll(r.Body)
		// The request must be the hex envelope (real-account verified), not the
		// raw binary form used by some other Core endpoints.
		plain, err := decryptEnvelope(strings.TrimSpace(string(raw)))
		if err != nil {
			t.Errorf("request body decrypt: %v", err)
		}
		if len(plain) == 0 {
			sawEmptyBody = true
		}
		_, _ = w.Write(encryptedResponse(t, `{"code":0,"entity":{"token":"new-token","sead":"new-seed"}}`))
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "old-token", Seed: "old-seed"}
	client.version = 7

	if err := client.Reconnect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !sawEmptyBody {
		t.Fatal("request body was not an encrypted empty string")
	}
	if client.Token() != "new-token" || client.Seed() != "new-seed" || client.Version() != 8 || client.UserID() != 42 {
		t.Fatalf("credentials = %q %q v%d uid%d", client.Token(), client.Seed(), client.Version(), client.UserID())
	}
}

func TestReconnectSessionExpired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(encryptedResponse(t, `{"code":1100,"message":"login expired"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "old", Seed: "seed"}
	if err := client.Reconnect(context.Background()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("err = %v", err)
	}
}

func TestReconnectRejectsBusinessErrorWithoutLeakingToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(encryptedResponse(t, `{"code":123,"message":"denied"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "private-token", Seed: "seed"}
	err := client.Reconnect(context.Background())
	if err == nil || strings.Contains(err.Error(), "private-token") || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("err = %v", err)
	}
}

func TestReconnectRequiresSeed(t *testing.T) {
	client := NewClient(nil)
	client.g79 = ReleaseInfo{CoreServerURL: "https://core.example"}
	client.creds = Credentials{UserID: "42", Token: "token"}
	if err := client.Reconnect(context.Background()); err == nil {
		t.Fatal("missing seed accepted")
	}
}
