package core

import (
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
)

func TestDebugContextOmitsSecrets(t *testing.T) {
	cfg := config.Defaults()
	cfg.Profiles[0].RoomPassword = "secret-room-pass"
	manager, err := New(t.TempDir(), cfg, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)

	message := manager.debugContext()
	if strings.Contains(message, "secret-room-pass") {
		t.Fatalf("debug context leaked the room password: %s", message)
	}
	if !strings.Contains(message, "就绪广播=2") {
		t.Fatalf("debug context is missing the ready interval: %s", message)
	}
	if !strings.Contains(message, "方案「默认配置」") {
		t.Fatalf("debug context is missing the profile: %s", message)
	}
}
