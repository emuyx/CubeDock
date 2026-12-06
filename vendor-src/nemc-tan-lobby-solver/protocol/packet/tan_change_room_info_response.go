package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanChangeRoomInfoResponse acknowledges a TanChangeRoomInfoRequest.
type TanChangeRoomInfoResponse struct {
	ErrorCode int8
}

func (*TanChangeRoomInfoResponse) ID() uint16 {
	return IDChangeRoomInfoResponse
}

func (*TanChangeRoomInfoResponse) BoundType() uint8 {
	return BoundTypeClient
}

func (t *TanChangeRoomInfoResponse) Marshal(io encoding.IO) {
	io.Int8(&t.ErrorCode)
}
