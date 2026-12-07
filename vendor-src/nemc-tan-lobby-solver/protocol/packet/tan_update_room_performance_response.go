package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanUpdateRoomPerformanceResponse is the server-side UPDATE_PERFORMANCE
// notification. The official client treats it as opaque (tan_create_proto
// returns True without parsing fields), and the tested transfer node sends a
// payload that does not always match the client request layout. Ignore the
// payload instead of panicking on a short packet.
type TanUpdateRoomPerformanceResponse struct{}

func (*TanUpdateRoomPerformanceResponse) ID() uint16 {
	return IDTanUpdateRoomPerformance
}

func (*TanUpdateRoomPerformanceResponse) BoundType() uint8 {
	return BoundTypeClient
}

func (*TanUpdateRoomPerformanceResponse) Marshal(encoding.IO) {}
