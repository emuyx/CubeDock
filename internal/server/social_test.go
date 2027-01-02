package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoomSocialBodyAcceptsNumericAndStringUIDs(t *testing.T) {
	for _, raw := range []string{
		`{"index":0,"uids":[5,6]}`,
		`{"index":0,"uids":["5","6"]}`,
	} {
		var body roomSocialBody
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if len(body.UIDs) != 2 || body.UIDs[0] != 5 || body.UIDs[1] != 6 {
			t.Fatalf("%s: uids = %v", raw, body.UIDs)
		}
	}
}

// While a room is not running (or still authenticating) the friend list is
// simply unavailable: the console gets 200 with an empty list and
// available=false instead of a 400 that shows up as a red console error on
// every room start.
func TestFriendListReportsUnavailableSocialSessionAsEmptyList(t *testing.T) {
	handler := newConsoleTestHandler(t)
	recorder := httptest.NewRecorder()
	handler.friendList(recorder, httptest.NewRequest(http.MethodGet, "/api/friends/list?index=0", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Friends   []json.RawMessage `json:"friends"`
		Available *bool             `json:"available"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Available == nil || *body.Available {
		t.Fatalf("available = %v, want false", body.Available)
	}
	if len(body.Friends) != 0 {
		t.Fatalf("friends = %v, want empty", body.Friends)
	}
}
