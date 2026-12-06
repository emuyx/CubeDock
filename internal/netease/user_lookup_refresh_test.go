package netease

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLookupUsersRefreshesExpiredSocialSession(t *testing.T) {
	lookups := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/authentication/reconnect":
			if r.Header.Get("user-id") != "42" || r.Header.Get("user-sead") != "old-seed" {
				t.Errorf("reconnect headers = %q %q", r.Header.Get("user-id"), r.Header.Get("user-sead"))
			}
			_, _ = w.Write(encryptedResponse(t, `{"code":0,"entity":{"token":"new-token","sead":"new-seed"}}`))
		case "/user-else-detail-many/":
			lookups++
			_, _ = io.Copy(io.Discard, r.Body)
			if lookups == 1 {
				_, _ = io.WriteString(w, `{"code":10}`)
				return
			}
			_, _ = io.WriteString(w, `{"code":0,"entities":[{"id":7,"nickname":"Alice","headImage":"avatar","pe_growth":{"lv":3}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL, CoreServerURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "old-token", Seed: "old-seed"}

	profiles, err := client.LookupUsers(context.Background(), []string{"7"})
	if err != nil {
		t.Fatal(err)
	}
	if lookups != 2 {
		t.Fatalf("lookups = %d, want 2", lookups)
	}
	if profiles["7"].Name != "Alice" || profiles["7"].Level != 3 {
		t.Fatalf("profile = %+v", profiles["7"])
	}
	if client.Token() != "new-token" || client.Seed() != "new-seed" {
		t.Fatalf("credentials = %q %q", client.Token(), client.Seed())
	}
}
