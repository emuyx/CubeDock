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

func TestSocialAdminReads(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user-online-status":
			var payload map[string]any
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &payload)
			if _, ok := payload["uids"]; !ok {
				t.Errorf("online payload = %s", raw)
			}
			_, _ = io.WriteString(w, `{"code":0,"entities":[{"uid":"12","online_pcpe":1},{"uid":42,"online_pcpe":0}]}`)
		case "/user-search-friend/":
			_, _ = io.WriteString(w, `{"code":0,"entity":[{"uid":7,"nickname":"Alice","headImage":"https://example/a.png"}]}`)
		case "/friend-group/get_group":
			_, _ = io.WriteString(w, `{"code":0,"entity":[{"_id":3,"group_name":"好友"},{"id":4,"name":"同学"}]}`)
		default:
			t.Errorf("path = %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token"}

	status, err := client.OnlineStatus(context.Background(), []uint64{12, 42})
	if err != nil {
		t.Fatal(err)
	}
	if !status[12] || status[42] {
		t.Fatalf("online status = %+v", status)
	}
	friends, err := client.SearchFriends(context.Background(), "Alice", "")
	if err != nil || len(friends) != 1 || friends[0].UID != 7 || friends[0].Name != "Alice" {
		t.Fatalf("search = %+v, %v", friends, err)
	}
	groups, err := client.FriendGroups(context.Background())
	if err != nil || len(groups) != 2 || groups[0].ID != 3 || groups[1].Name != "同学" {
		t.Fatalf("groups = %+v, %v", groups, err)
	}
}

func TestSocialAdminWritePayloads(t *testing.T) {
	payloads := map[string]map[string]any{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &payload)
		payloads[r.URL.Path] = payload
		if r.URL.Path == "/friend-group/add_group" {
			_, _ = io.WriteString(w, `{"code":0,"entity":7}`)
			return
		}
		_, _ = io.WriteString(w, `{"code":0}`)
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token"}

	if err := client.DeleteFriend(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if err := client.MarkFriend(context.Background(), 7, "Alice"); err != nil {
		t.Fatal(err)
	}
	if err := client.EditFriendGroup(context.Background(), 3, "好友", []uint64{7}, []uint64{8}); err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteFriendGroup(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if err := client.SetSignature(context.Background(), "hello"); err != nil {
		t.Fatal(err)
	}
	if err := client.SetAvatar(context.Background(), "https://example/head.png"); err != nil {
		t.Fatal(err)
	}
	if err := client.SetHeadFrame(context.Background(), "12"); err != nil {
		t.Fatal(err)
	}
	if err := client.SetDataVisible(context.Background(), 10, false); err != nil {
		t.Fatal(err)
	}
	groupID, err := client.AddFriendGroup(context.Background(), "同学")
	if err != nil || groupID != 7 {
		t.Fatalf("group id = %d, %v", groupID, err)
	}

	if payloads["/user-del-friend/"]["fid"].(float64) != 7 {
		t.Fatalf("delete payload = %+v", payloads["/user-del-friend/"])
	}
	if payloads["/user-change-friend-mark"]["uid"].(float64) != 7 || payloads["/user-change-friend-mark"]["mark"] != "Alice" {
		t.Fatalf("mark payload = %+v", payloads["/user-change-friend-mark"])
	}
	edit := payloads["/friend-group/edit_group"]
	if edit["id"].(float64) != 3 || edit["name"] != "好友" {
		t.Fatalf("edit payload = %+v", edit)
	}
	if len(edit["add_fids"].([]any)) != 1 || len(edit["remove_fids"].([]any)) != 1 {
		t.Fatalf("edit fids = %+v", edit)
	}
	if payloads["/friend-group/del_group"]["group_id"].(float64) != 3 {
		t.Fatalf("delete group payload = %+v", payloads["/friend-group/del_group"])
	}
	if payloads["/personal-info/update-info"]["signature"] != "hello" {
		t.Fatalf("signature payload = %+v", payloads["/personal-info/update-info"])
	}
	if payloads["/set-user-head/"]["head_image"] != "https://example/head.png" {
		t.Fatalf("avatar payload = %+v", payloads["/set-user-head/"])
	}
	if payloads["/user-head-frame"]["frame_id"] != "12" {
		t.Fatalf("head frame payload = %+v", payloads["/user-head-frame"])
	}
	if payloads["/user-stat/set-data-visible"]["data_type"].(float64) != 10 ||
		payloads["/user-stat/set-data-visible"]["visible"].(float64) != 0 {
		t.Fatalf("visible payload = %+v", payloads["/user-stat/set-data-visible"])
	}
	if payloads["/friend-group/add_group"]["name"] != "同学" {
		t.Fatalf("add group payload = %+v", payloads["/friend-group/add_group"])
	}
}

func TestFriendsDetailedCarriesMarkAndGroup(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user-allfriends-with-detail" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"code":0,"entity":[4,"uid","nickname","mark","group_id",12,"Alice","Ali",3]}`)
	}))
	defer server.Close()
	client := NewClient(server.Client())
	client.g79 = ReleaseInfo{APIGatewayURL: server.URL}
	client.creds = Credentials{UserID: "42", Token: "token"}
	friends, err := client.FriendsDetailed(context.Background())
	if err != nil || len(friends) != 1 {
		t.Fatalf("friends = %+v, %v", friends, err)
	}
	if friends[0].UID != 12 || friends[0].Mark != "Ali" || friends[0].GroupID != 3 {
		t.Fatalf("friend = %+v", friends[0])
	}
}
