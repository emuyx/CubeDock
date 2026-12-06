package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanExtendWhitelistRequest adds friend UIDs to a room's whitelist. The caller
// sets bit 31 (uid | 0x80000000) for friends, matching the official client.
type TanExtendWhitelistRequest struct {
	UserIDs []uint32
}

func (*TanExtendWhitelistRequest) ID() uint16 {
	return IDTanExtendWhiteListRequest
}

func (*TanExtendWhitelistRequest) BoundType() uint8 {
	return BoundTypeServer
}

func (t *TanExtendWhitelistRequest) Marshal(io encoding.IO) {
	encoding.FuncSliceUint8Length(io, &t.UserIDs, io.Uint32)
}
