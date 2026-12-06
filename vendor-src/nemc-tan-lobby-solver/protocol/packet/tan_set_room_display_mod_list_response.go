package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanSetRoomDisplayModListResponse acknowledges a display mod list update.
type TanSetRoomDisplayModListResponse struct {
	ErrorCode int8
}

func (*TanSetRoomDisplayModListResponse) ID() uint16 {
	return IDTanSetRoomDisplayModListResponse
}

func (*TanSetRoomDisplayModListResponse) BoundType() uint8 {
	return BoundTypeClient
}

func (t *TanSetRoomDisplayModListResponse) Marshal(io encoding.IO) {
	io.Int8(&t.ErrorCode)
}
