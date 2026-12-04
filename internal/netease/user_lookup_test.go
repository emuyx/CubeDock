package netease

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLookupUsers(t *testing.T) {
	type requestBody struct {
		Need int    `json:"is_need_recharge_benefit"`
		UIDs string `json:"uids"`
	}
	requests := make(chan struct {
		path    string
		headers http.Header
		body    requestBody
	}, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body requestBody
		_ = json.NewDecoder(r.Body).Decode(&body)
		requests <- struct {
			path    string
			headers http.Header
			body    requestBody
		}{path: r.URL.Path, headers: r.Header.Clone(), body: body}
		_, _ = w.Write([]byte(`{"code":0,"entities":[{"id":123,"nickname":"Alice","headImage":"https://img/alice","pe_growth":{"lv":9}},{"id":"456","nickname":"Bob"}]}`))
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token-value"}
	profiles, err := client.LookupUsers(context.Background(), []string{"123", "456", "123"})
	if err != nil {
		t.Fatal(err)
	}
	request := <-requests
	if request.path != "/user-else-detail-many/" {
		t.Errorf("path = %q", request.path)
	}
	if request.headers.Get("user-id") != "42" || request.headers.Get("user-token") == "" {
		t.Errorf("missing auth headers: %v", request.headers)
	}
	if request.body.Need != 1 || request.body.UIDs != "123;456" {
		t.Errorf("body = %+v", request.body)
	}
	if got := profiles["123"]; got.Name != "Alice" || got.Level != 9 || got.AvatarURL != "https://img/alice" {
		t.Errorf("profile 123 = %+v", got)
	}
	if got := profiles["456"]; got.Name != "Bob" {
		t.Errorf("profile 456 = %+v", got)
	}
}

func TestLookupUsersErrorCode(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":1001,"message":"非法请求"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token-value"}
	_, err := client.LookupUsers(context.Background(), []string{"123"})
	if err == nil || !strings.Contains(err.Error(), "非法请求") {
		t.Fatalf("error = %v", err)
	}
}
