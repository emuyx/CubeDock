package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanSetRoomDisplayModListRequest replaces the component/mod list shown on the
// lobby room card. The length prefix is uint8 and each mod ID is uint64.
type TanSetRoomDisplayModListRequest struct {
	ModList []uint64
}

func (*TanSetRoomDisplayModListRequest) ID() uint16 {
	return IDTanSetRoomDisplayModListRequest
}

func (*TanSetRoomDisplayModListRequest) BoundType() uint8 {
	return BoundTypeServer
}

func (t *TanSetRoomDisplayModListRequest) Marshal(io encoding.IO) {
	encoding.FuncSliceUint8Length(io, &t.ModList, io.Uint64)
}
