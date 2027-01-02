package core

import (
	"reflect"
	"testing"

	"github.com/emuyx/cubedock/internal/room"
)

type readyCapabilityHost struct {
	*fakeRoomHost
}

func (h *readyCapabilityHost) BroadcastReadyInfo() (room.ReadyInfo, error) {
	return room.ReadyInfo{}, nil
}

// E4: the optional capability list is derived from one central place and
// reflects exactly which optional interfaces a host implements.
func TestRoomCapabilitiesReflectOptionalInterfaces(t *testing.T) {
	base := newFakeRoomHost(1)
	if got := roomCapabilities(base); !reflect.DeepEqual(got, []string{"statsReporter"}) {
		t.Fatalf("fake host capabilities = %v, want [statsReporter]", got)
	}
	settings := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(2)}
	if got := roomCapabilities(settings); !reflect.DeepEqual(got, []string{"settingsHost", "statsReporter"}) {
		t.Fatalf("settings host capabilities = %v", got)
	}
	ready := &readyCapabilityHost{fakeRoomHost: newFakeRoomHost(3)}
	if got := roomCapabilities(ready); !reflect.DeepEqual(got, []string{"readyBroadcaster", "statsReporter"}) {
		t.Fatalf("ready host capabilities = %v", got)
	}
	if summary := capabilitySummary(base); summary != "statsReporter" {
		t.Fatalf("summary = %q", summary)
	}
}
