package auth

import (
	"context"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/stageerr"
)

// E1: token/session errors produced by PrepareRoomForOptions carry the login
// stage tag so the room error guide does not rely on message wording.
func TestPrepareRoomTokenErrorIsTaggedLogin(t *testing.T) {
	_, err := PrepareRoomForOptions(context.Background(), "", 43, "b64:!!!", false)
	if err == nil || !strings.Contains(err.Error(), "房间会话编码无效") {
		t.Fatalf("err = %v", err)
	}
	if stage, ok := stageerr.Stage(err); !ok || stage != stageerr.Login {
		t.Fatalf("stage = %q, %v; want login", stage, ok)
	}
}
