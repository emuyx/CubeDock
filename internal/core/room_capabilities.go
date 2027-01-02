package core

import (
	"context"
	"sort"
	"strings"

	"github.com/emuyx/cubedock/internal/room"
)

// Optional room-host capabilities. The real room.Host and the test fakes may
// implement any subset of them; the supervisor probes them through this single
// list (roomCapabilities) so a missing capability is visible in the debug log
// rather than failing silently somewhere else (E4).
//
//	readyBroadcaster — periodic SAY_READY re-announcement
//	settingsHost     — online room settings (tags, CHANGE_ROOMINFO, platform)
//	statsReporter    — lobby-card markers (enter-game, performance, mod list)
type readyBroadcaster interface {
	BroadcastReadyInfo() (room.ReadyInfo, error)
}

type settingsHost interface {
	ChangeRoomInfo(ctx context.Context, settings room.RoomSettings) error
	ChangePrivacy(ctx context.Context, privacy uint8) error
	SetTags(ctx context.Context, tags []uint8) error
}

type statsReporter interface {
	ReportEnterGame() error
	UpdatePerformance(ownerPing, perfLv uint8) error
	SetDisplayModList(ctx context.Context, mods []uint64) error
}

// roomCapabilities returns the sorted names of the optional capabilities a
// room host implements. The names match the interface names above.
func roomCapabilities(host roomHost) []string {
	capabilities := make([]string, 0, 3)
	if _, ok := host.(readyBroadcaster); ok {
		capabilities = append(capabilities, "readyBroadcaster")
	}
	if _, ok := host.(settingsHost); ok {
		capabilities = append(capabilities, "settingsHost")
	}
	if _, ok := host.(statsReporter); ok {
		capabilities = append(capabilities, "statsReporter")
	}
	sort.Strings(capabilities)
	return capabilities
}

// capabilitySummary is the debug-log rendering of roomCapabilities.
func capabilitySummary(host roomHost) string {
	capabilities := roomCapabilities(host)
	if len(capabilities) == 0 {
		return "无"
	}
	return strings.Join(capabilities, ", ")
}
