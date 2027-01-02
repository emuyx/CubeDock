package room

import (
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"

	"github.com/emuyx/cubedock/internal/config"
)

// Options are optional overrides for room protocol fields that are only
// observed as B-class candidates (rtc_room_id, server_rakguid, PerfLv,
// OwnerPing…). The zero value reproduces the verified defaults byte-for-byte
// (see the golden tests in room_golden_test.go); no profile field is wired to
// them yet.
type Options struct {
	// ReadyInfo optionally adjusts the SAY_READY payload. Nil keeps the
	// verified default: ServerAddress "127.0.0.1|19132", empty
	// ServerRaknetGUID/RTCRoomID, WebRTCCompressEnabled true.
	ReadyInfo func(ReadyInfo) ReadyInfo
	// CreateRoom optionally adjusts the TanCreateRoomRequest right before it
	// is sent (for example PerfLv, OwnerPing or EnableWebRTC). Nil keeps the
	// verified default.
	CreateRoom func(*packet.TanCreateRoomRequest)
}

// OptionsFromProfile derives room options from a profile. No B-class field is
// configurable yet, so this returns the zero Options (verified defaults);
// future opt-in profile fields plug in here.
func OptionsFromProfile(config.Profile) Options {
	return Options{}
}
