package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanUpdateRoomPerformance refreshes the network and map-performance markers
// shown on the official lobby room card. OwnerPing uses DelayPerformanceLevel
// (1 red, 2 yellow, 3 green, 4 no data) and PerfLv uses MapPerformanceLevel
// (1 overload, 2 normal, 3 fluent, 4 no data).
type TanUpdateRoomPerformance struct {
	OwnerPing uint8
	PerfLv    uint8
}

func (*TanUpdateRoomPerformance) ID() uint16 {
	return IDTanUpdateRoomPerformance
}

func (*TanUpdateRoomPerformance) BoundType() uint8 {
	return BoundTypeServer
}

func (t *TanUpdateRoomPerformance) Marshal(io encoding.IO) {
	io.Uint8(&t.OwnerPing)
	io.Uint8(&t.PerfLv)
}
