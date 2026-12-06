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
		switch r.URL.Path {
		case "/user-allfriends":
			_, _ = io.WriteString(w, `{"code":0,"entities":[{"uid":"12","nickname":"Alice","online_pcpe":1,"online_type":0,"headImage":"https://example/avatar.png"},{"uid":42,"nickname":"Bob","online_pcpe":0},{"uid":2147483655,"nickname":"Carl","online_pcpe":"1","online_type":"2"}]}`)
		case "/user-allfriends-with-detail":
			_, _ = io.WriteString(w, `{"code":0,"entity":[3,"uid","nickname","online",12,"Alice",1,42,"Bob",0,2147483655,"Carl",1]}`)
		default:
			t.Errorf("path = %s", r.URL.Path)
		}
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
	if friends[0].UID != 12 || friends[0].Name != "Alice" || !friends[0].Online ||
		friends[0].AvatarURL != "https://example/avatar.png" {
		t.Fatalf("first = %+v", friends[0])
	}
	if friends[1].UID != 42 || friends[1].Name != "Bob" || friends[1].Online {
		t.Fatalf("second = %+v", friends[1])
	}
	if friends[2].UID != 2147483655 || friends[2].PEUID != 7 || friends[2].Name != "Carl" || friends[2].Online {
		t.Fatalf("friend bit not mapped / offline: %+v", friends[2])
	}
}

func TestFriendsFallsBackToDetailEncoding(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user-allfriends":
			_, _ = io.WriteString(w, `{"code":0,"entities":[]}`)
		case "/user-allfriends-with-detail":
			_, _ = io.WriteString(w, `{"code":0,"entity":[2,"uid","nickname",12,"Alice"]}`)
		default:
			t.Errorf("path = %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token"}
	friends, err := client.Friends(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(friends) != 1 || friends[0].UID != 12 || friends[0].Name != "Alice" {
		t.Fatalf("friends = %+v", friends)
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

func TestAddFriendPayload(t *testing.T) {
	var payload map[string]any
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user-apply-friend/" {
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
	if err := client.AddFriend(context.Background(), 7, "Alice"); err != nil {
		t.Fatal(err)
	}
	if payload["fid"].(float64) != 7 || payload["comment"] != "Alice" || payload["add_type"].(float64) != 5 {
		t.Fatalf("payload = %+v", payload)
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
