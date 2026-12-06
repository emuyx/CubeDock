package server

import (
	"encoding/json"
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
