package netease

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

func TestReconnectSuppressesDuplicateRefreshes(t *testing.T) {
	var count int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&count, 1)
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write(encryptedResponse(t, `{"code":0,"entity":{"token":"new-token","sead":"new-seed"}}`))
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "old-token", Seed: "old-seed"}

	if err := client.Reconnect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := client.Reconnect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&count); got != 1 {
		t.Fatalf("reconnect requests = %d, want 1", got)
	}
}

func TestConcurrentReconnectUsesOneRequest(t *testing.T) {
	var count int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&count, 1)
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write(encryptedResponse(t, `{"code":0,"entity":{"token":"new-token","sead":"new-seed"}}`))
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "old-token", Seed: "old-seed"}

	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			errs[index] = client.Reconnect(context.Background())
		}(i)
	}
	close(start)
	wg.Wait()
	for index, err := range errs {
		if err != nil {
			t.Fatalf("reconnect %d: %v", index, err)
		}
	}
	if got := atomic.LoadInt32(&count); got != 1 {
		t.Fatalf("reconnect requests = %d, want 1", got)
	}
}

func TestRefreshIfVersionSkipsAfterConcurrentRefresh(t *testing.T) {
	var count int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&count, 1)
		_, _ = w.Write(encryptedResponse(t, `{"code":0,"entity":{"token":"new-token","sead":"new-seed"}}`))
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "old-token", Seed: "old-seed"}
	client.version = 7

	if err := client.refreshIfVersion(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if err := client.refreshIfVersion(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&count); got != 1 {
		t.Fatalf("reconnect requests = %d, want 1", got)
	}
	if client.Version() != 8 {
		t.Fatalf("version = %d, want 8", client.Version())
	}
}

func TestReconnectAcceptsGzipWithoutContentEncoding(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var buffer bytes.Buffer
		inflater := gzip.NewWriter(&buffer)
		_, _ = inflater.Write(encryptedResponse(t, `{"code":0,"entity":{"token":"gz-token","sead":"gz-seed"}}`))
		_ = inflater.Close()
		_, _ = w.Write(buffer.Bytes())
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "old-token", Seed: "old-seed"}

	if err := client.Reconnect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if client.Token() != "gz-token" || client.Seed() != "gz-seed" {
		t.Fatalf("credentials = %q %q", client.Token(), client.Seed())
	}
}

func TestReconnectReportsUnparseableResponseShape(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("not an envelope"))
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "private-token", Seed: "seed"}

	err := client.Reconnect(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}
	message := err.Error()
	if !strings.Contains(message, "HTTP 200") || !strings.Contains(message, "marker=0x") {
		t.Fatalf("error lacks response metadata: %v", err)
	}
	if strings.Contains(message, "private-token") || strings.Contains(message, "old-seed") {
		t.Fatalf("error leaked credentials: %v", err)
	}
}

func TestReconnectRediscoveryAfterStaleCoreServer(t *testing.T) {
	var reconnectCount int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g79":
			_, _ = w.Write([]byte(`{"CoreServerUrl":"` + "https://" + r.Host + `/auth"}`))
		case "/x19":
			_, _ = w.Write([]byte(`{}`))
		case "/auth/authentication/reconnect":
			atomic.AddInt32(&reconnectCount, 1)
			_, _ = w.Write(encryptedResponse(t, `{"code":0,"entity":{"token":"retry-token","sead":"retry-seed"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.G79URL = server.URL + "/g79"
	client.X19URL = server.URL + "/x19"
	client.g79 = ReleaseInfo{CoreServerURL: server.URL + "/stale"}
	client.discovered = true
	client.creds = Credentials{UserID: "42", Token: "old-token", Seed: "old-seed"}

	if err := client.Reconnect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&reconnectCount); got != 1 {
		t.Fatalf("successful reconnects = %d, want 1", got)
	}
	if client.Token() != "retry-token" || client.Seed() != "retry-seed" {
		t.Fatalf("credentials = %q %q", client.Token(), client.Seed())
	}
}

func TestFriendsStopsAfterSessionRefreshFailure(t *testing.T) {
	var detailCalls, reconnectCalls int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user-allfriends":
			_, _ = w.Write([]byte(`{"code":10,"message":"expired"}`))
		case "/user-allfriends-with-detail":
			atomic.AddInt32(&detailCalls, 1)
			_, _ = w.Write([]byte(`{}`))
		case "/authentication/reconnect":
			atomic.AddInt32(&reconnectCalls, 1)
			_, _ = w.Write([]byte("not an envelope"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL, CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token", Seed: "seed"}

	_, err := client.Friends(context.Background())
	if err == nil {
		t.Fatal("expected a refresh failure")
	}
	if !errors.Is(err, ErrSessionRefresh) {
		t.Fatalf("err = %v, want ErrSessionRefresh", err)
	}
	if got := atomic.LoadInt32(&detailCalls); got != 0 {
		t.Fatalf("detail endpoint calls = %d, want 0", got)
	}
	if got := atomic.LoadInt32(&reconnectCalls); got != 1 {
		t.Fatalf("reconnect calls = %d, want 1", got)
	}
}
