package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanShrinkWhitelistRequest removes friend UIDs from a room's whitelist.
type TanShrinkWhitelistRequest struct {
	UserIDs []uint32
}

func (*TanShrinkWhitelistRequest) ID() uint16 {
	return IDTanShrinkWhiteListRequest
}

func (*TanShrinkWhitelistRequest) BoundType() uint8 {
	return BoundTypeServer
}

func (t *TanShrinkWhitelistRequest) Marshal(io encoding.IO) {
	encoding.FuncSliceUint8Length(io, &t.UserIDs, io.Uint32)
}
