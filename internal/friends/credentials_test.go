package friends

import (
	"context"
	"crypto/md5"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeCredentials struct {
	uid       uint32
	token     string
	version   uint64
	refreshes int
	refresh   func(*fakeCredentials) error
}

func (f *fakeCredentials) UserID() uint32  { return f.uid }
func (f *fakeCredentials) Token() string   { return f.token }
func (f *fakeCredentials) Version() uint64 { return f.version }
func (f *fakeCredentials) Refresh(context.Context) error {
	f.refreshes++
	if f.refresh != nil {
		return f.refresh(f)
	}
	f.token = "new-token"
	f.version++
	return nil
}

func TestPendingRefreshesExpiredSessionAndRetries(t *testing.T) {
	creds := &fakeCredentials{uid: 42, token: "old-token", version: 1}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("user-id") != "42" {
			t.Errorf("user-id = %q", r.Header.Get("user-id"))
		}
		key := md5.Sum([]byte(creds.token))
		if r.Header.Get("user-token") != requestSignature(key[:], r.URL.Path, body, false) {
			t.Errorf("signature does not match current token %q", creds.token)
			_, _ = io.WriteString(w, `{"code":22}`)
			return
		}
		if creds.token == "old-token" {
			_, _ = io.WriteString(w, `{"code":10}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":0,"entities":[]}`)
	}))
	defer server.Close()

	client := &gatewayClient{http: server.Client(), gateway: server.URL, creds: creds}
	if _, err := client.pending(context.Background()); err != nil {
		t.Fatal(err)
	}
	if creds.refreshes != 1 || creds.token != "new-token" || creds.version != 2 {
		t.Fatalf("refresh = %d token=%q version=%d", creds.refreshes, creds.token, creds.version)
	}
}

func TestPendingReturnsSessionExpired(t *testing.T) {
	creds := &fakeCredentials{
		uid: 42, token: "old-token",
		refresh: func(*fakeCredentials) error { return errors.New("login expired") },
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"code":10}`)
	}))
	defer server.Close()

	client := &gatewayClient{http: server.Client(), gateway: server.URL, creds: creds}
	if _, err := client.pending(context.Background()); err == nil || err.Error() != "login expired" {
		t.Fatalf("err = %v", err)
	}
	if creds.refreshes != 1 {
		t.Fatalf("refresh = %d", creds.refreshes)
	}
}
