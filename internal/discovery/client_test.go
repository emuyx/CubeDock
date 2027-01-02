package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVersionMapAndHighestPE(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != PathVersionMap {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"pc":43,"pe":[{"version":"3.9","value":42},{"version":"1.6","value":1},{"version":"3.10","value":43}]}`)
	}))
	defer server.Close()

	versions, err := (&Client{BaseURL: server.URL}).VersionMap(context.Background())
	if err != nil {
		t.Fatalf("VersionMap: %v", err)
	}
	if versions.PC != 43 || len(versions.PE) != 3 {
		t.Fatalf("versions = %+v", versions)
	}
	// "3.10" must win over "3.9" (numeric, not string order).
	highest, ok := versions.HighestPE()
	if !ok || highest.Version != "3.10" || highest.Value != 43 {
		t.Fatalf("HighestPE = %+v, %v", highest, ok)
	}
	if _, ok := (VersionMap{}).HighestPE(); ok {
		t.Fatal("empty version map reported a highest PE entry")
	}
}

func TestResolveBaseURL(t *testing.T) {
	serve := func(t *testing.T, body string, status int) (*httptest.Server, *http.Client) {
		t.Helper()
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}))
		t.Cleanup(server.Close)
		return server, server.Client()
	}

	server, client := serve(t, `{"TransferServerHttpUrl":"https://old.example","TransferServerNewHttpUrl":"https://new.example/"}`, http.StatusOK)
	got, err := ResolveBaseURL(context.Background(), client, server.URL)
	if err != nil || got != "https://new.example" {
		t.Fatalf("ResolveBaseURL new host = %q, %v", got, err)
	}

	server, client = serve(t, `{"TransferServerHttpUrl":"https://old.example"}`, http.StatusOK)
	got, err = ResolveBaseURL(context.Background(), client, server.URL)
	if err != nil || got != "https://old.example" {
		t.Fatalf("ResolveBaseURL fallback = %q, %v", got, err)
	}

	server, client = serve(t, `{"TransferServerNewHttpUrl":"http://insecure.example"}`, http.StatusOK)
	if _, err := ResolveBaseURL(context.Background(), client, server.URL); err == nil {
		t.Fatal("ResolveBaseURL accepted a non-https host")
	}

	server, client = serve(t, `{"Status":"ok"}`, http.StatusOK)
	if _, err := ResolveBaseURL(context.Background(), client, server.URL); err == nil {
		t.Fatal("ResolveBaseURL accepted a document without transfer hosts")
	}

	server, client = serve(t, `unavailable`, http.StatusServiceUnavailable)
	if _, err := ResolveBaseURL(context.Background(), client, server.URL); err == nil {
		t.Fatal("ResolveBaseURL accepted a non-200 release document")
	}
}

func TestRelatedRoomsSendsJSONWithoutTokens(t *testing.T) {
	var gotBody map[string]json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != PathRelatedRooms {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if contentType := r.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
			t.Errorf("Content-Type = %q", contentType)
		}
		if r.Header.Get("user-id") != "" || r.Header.Get("user-token") != "" {
			t.Errorf("discovery request carried account token headers")
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":0,"list":[{
			"hid":111,"rid":222,"name":"207030","type":0,"cnt":1,"tag_ids":[1,3],
			"need_password":true,"slogan":"自由创造","members":[111],"recommend_v2":true,
			"mod_id_list":[7],"owner_ping":3,"perf_lv":1,"room_unique_id":"9001","cap":4,
			"srv":9420,"tips":"x","version":43,"platform":1,"item_ids":["a","b"],
			"developer_id":0,"level":10,"pvp":0,"permission":1,"created_at":0,
			"is_latest":true,"is_friend":false,"friend_head_images":null,
			"future_field":{"k":1}}],"pc_cpp_version":43,"pc_rtx_version":0}`)
	}))
	defer server.Close()

	cards, err := (&Client{BaseURL: server.URL}).RelatedRooms(context.Background(), 123456789, 43, 999)
	if err != nil {
		t.Fatalf("RelatedRooms: %v", err)
	}
	// total is clamped to MaxTotal; version and uid stay JSON numbers.
	if string(gotBody["total"]) != "60" || string(gotBody["version"]) != "43" ||
		string(gotBody["uid"]) != "123456789" {
		t.Fatalf("request body = %v", gotBody)
	}
	if len(cards) != 1 {
		t.Fatalf("cards = %d", len(cards))
	}
	card := cards[0]
	if card.HID != 111 || card.RID != 222 || card.Name != "207030" || card.Slogan != "自由创造" ||
		card.Count != 1 || card.Cap != 4 || card.Level != 10 || !card.NeedPassword ||
		len(card.TagIDs) != 2 || len(card.ItemIDs) != 2 || len(card.ModIDList) != 1 ||
		!card.HasMods() || !card.IsLatest || card.Platform != 1 || card.Version != 43 {
		t.Fatalf("card = %+v", card)
	}
	if _, ok := card.Extra["friend_head_images"]; !ok {
		t.Fatalf("Extra lost friend_head_images: %v", card.Extra)
	}
	if string(card.Extra["future_field"]) != `{"k":1}` {
		t.Fatalf("Extra lost future_field: %v", card.Extra)
	}
	if _, ok := card.Extra["hid"]; ok {
		t.Fatalf("Extra contains a known field: %v", card.Extra)
	}
	// Unknown fields survive a re-encode; known fields are not duplicated.
	raw, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip map[string]json.RawMessage
	if err := json.Unmarshal(raw, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if string(roundTrip["future_field"]) != `{"k":1}` || string(roundTrip["hid"]) != "111" {
		t.Fatalf("round trip = %s", raw)
	}
}

func TestRelatedRoomsCodeError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":7,"message":"参数错误！"}`)
	}))
	defer server.Close()

	_, err := (&Client{BaseURL: server.URL}).RelatedRooms(context.Background(), 1, 43, 10)
	var apiError *APIError
	if !errors.As(err, &apiError) {
		t.Fatalf("err = %v, want *APIError", err)
	}
	if apiError.Code != 7 || apiError.Message != "参数错误！" || apiError.Endpoint != PathRelatedRooms {
		t.Fatalf("apiError = %+v", apiError)
	}
}

func TestRecommendSendsIntegerParameters(t *testing.T) {
	var body map[string]json.RawMessage
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != PathRecommend {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":0,"list":[]}`)
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL}
	if _, err := client.Recommend(context.Background(), RecommendRequest{
		UID: 1234567890123, Version: 43, IsNewSession: true, FilterLabel: -1,
	}); err != nil {
		t.Fatalf("Recommend: %v", err)
	}
	if string(body["uid"]) != "1234567890123" || string(body["version"]) != "43" ||
		string(body["is_new_session"]) != "1" || string(body["filter_label"]) != "-1" ||
		string(body["last_exposed"]) != "[]" {
		t.Fatalf("request body = %v", body)
	}

	// A later request in the same session sends is_new_session 0 and its
	// already-exposed ids.
	if _, err := client.Recommend(context.Background(), RecommendRequest{
		UID: 1, Version: 43, FilterLabel: 3, LastExposed: []string{"a", "b"},
	}); err != nil {
		t.Fatalf("Recommend: %v", err)
	}
	if string(body["is_new_session"]) != "0" || string(body["filter_label"]) != "3" ||
		string(body["last_exposed"]) != `["a","b"]` {
		t.Fatalf("second request body = %v", body)
	}

	if _, err := client.Recommend(context.Background(), RecommendRequest{UID: 1, Version: 43, FilterLabel: 8}); err == nil {
		t.Fatal("Recommend accepted filter_label 8")
	}
	if calls != 2 {
		t.Fatalf("invalid filter_label still sent a request (calls = %d)", calls)
	}
}

func TestRoomInfoFillsRequestedIDs(t *testing.T) {
	var body map[string]json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != PathSingleRoomInfo {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		// The real response omits hid/rid inside info and may send null members.
		_, _ = io.WriteString(w, `{"code":0,"info":{"name":"207030","cap":10,"cnt":1,"members":null,"item_ids":[],"tag_ids":[]}}`)
	}))
	defer server.Close()

	card, err := (&Client{BaseURL: server.URL}).RoomInfo(context.Background(), 555, 777)
	if err != nil {
		t.Fatalf("RoomInfo: %v", err)
	}
	if string(body["hid"]) != "555" || string(body["rid"]) != "777" {
		t.Fatalf("request body = %v", body)
	}
	if card.HID != 555 || card.RID != 777 || card.Name != "207030" || card.Cap != 10 || card.Members != nil {
		t.Fatalf("card = %+v", card)
	}
}

func TestRoomInfoMissingInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":0}`)
	}))
	defer server.Close()
	if _, err := (&Client{BaseURL: server.URL}).RoomInfo(context.Background(), 1, 2); err == nil {
		t.Fatal("RoomInfo accepted a response without info")
	}
}

func TestClientHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}))
	defer server.Close()
	_, err := (&Client{BaseURL: server.URL}).VersionMap(context.Background())
	var httpError *HTTPError
	if !errors.As(err, &httpError) || httpError.StatusCode != http.StatusBadGateway {
		t.Fatalf("err = %v, want *HTTPError 502", err)
	}
}

func TestClientTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	client := &Client{BaseURL: server.URL, HTTP: &http.Client{Timeout: 20 * time.Millisecond}}
	if _, err := client.VersionMap(context.Background()); err == nil {
		t.Fatal("VersionMap did not time out")
	}
}

func TestClientRejectsEmptyBaseURL(t *testing.T) {
	if _, err := (&Client{}).RelatedRooms(context.Background(), 1, 43, 10); err == nil {
		t.Fatal("empty BaseURL was accepted")
	}
}
