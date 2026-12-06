package core

import (
	"context"
	"time"
)

// TanLobby lobby-card levels, copied from the official client's UI constants.
// Owner ping and map performance are independent markers: the first is the
// host's network quality, the second is the hosted map's performance.
const (
	ownerPingRed    uint8 = 1
	ownerPingYellow uint8 = 2
	ownerPingGreen  uint8 = 3
	ownerPingNoData uint8 = 4

	mapPerfNoData uint8 = 4
)

// performanceReportInterval bounds how often a running room refreshes the
// lobby-card markers. The upstream ping check itself runs every 15 seconds.
const performanceReportInterval = time.Minute

// roomStatsHost is the optional room-host surface used to keep the official
// lobby card up to date. Fake hosts used in tests may not implement it.
type roomStatsHost interface {
	ReportEnterGame() error
	UpdatePerformance(ownerPing, perfLv uint8) error
	SetDisplayModList(ctx context.Context, mods []uint64) error
}

// ownerPingLevel maps the measured upstream RTT to DelayPerformanceLevel. The
// exact thresholds are a CubeDock heuristic because the official client
// computes its level natively; the level values themselves are from the UI.
func ownerPingLevel(err error, rtt time.Duration) uint8 {
	if err != nil {
		return ownerPingNoData
	}
	switch {
	case rtt <= 100*time.Millisecond:
		return ownerPingGreen
	case rtt <= 250*time.Millisecond:
		return ownerPingYellow
	default:
		return ownerPingRed
	}
}
