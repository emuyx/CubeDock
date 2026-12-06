package netease

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFriendsParsesFlatEntityAndMasksFriendBit(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user-allfriends-with-detail" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"code":0,"entity":[3,"uid","nickname","online",12,"Alice",1,42,"Bob",0,2147483655,"Carl",1]}`)
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token"}
	friends, err := client.Friends(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(friends) != 3 {
		t.Fatalf("friends = %+v", friends)
	}
	if friends[0].UID != 12 || friends[0].Name != "Alice" {
		t.Fatalf("first = %+v", friends[0])
	}
	if friends[1].UID != 42 || friends[1].Name != "Bob" {
		t.Fatalf("second = %+v", friends[1])
	}
	if friends[2].UID != 7 || friends[2].Name != "Carl" {
		t.Fatalf("friend bit not masked: %+v", friends[2])
	}
}

func TestSendLobbyInvitePayload(t *testing.T) {
	var payload map[string]any
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/send-lobby-invite-notice" {
			t.Errorf("path = %s", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		if json.Unmarshal(raw, &payload) != nil {
			t.Errorf("body = %s", raw)
		}
		_, _ = io.WriteString(w, `{"code":0}`)
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token"}
	if err := client.SendLobbyInvite(context.Background(), []uint64{5, 6}, 123); err != nil {
		t.Fatal(err)
	}
	if payload["room_id"] != "123" || payload["invite_type"].(float64) != 0 {
		t.Fatalf("payload = %+v", payload)
	}
	uids, _ := payload["invite_uids"].([]any)
	if len(uids) != 2 || uids[0].(float64) != 5 || uids[1].(float64) != 6 {
		t.Fatalf("invite_uids = %+v", payload["invite_uids"])
	}
}

func TestFriendsRejectsBusinessError(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"code":3,"message":"forbidden"}`)
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token"}
	if _, err := client.Friends(context.Background()); err == nil {
		t.Fatal("business error accepted")
	}
}
