package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanReportEnterGameRequest tells the transfer node that the room owner really
// opened a lobby game. It has no fields and the server sends no response; one
// report per room is enough.
type TanReportEnterGameRequest struct{}

func (*TanReportEnterGameRequest) ID() uint16 {
	return IDTanReportEnterGame
}

func (*TanReportEnterGameRequest) BoundType() uint8 {
	return BoundTypeServer
}

func (*TanReportEnterGameRequest) Marshal(encoding.IO) {}
