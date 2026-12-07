package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanLoginRequest ..
type TanLoginRequest struct {
	PlayerID   uint32
	Rand       []byte
	AESRand    []byte
	PlayerName string

	// Platform optionally appends the official client's login platform byte
	// (1 = PC, 2 = PE) after the player name. Nil keeps the legacy CubeDock
	// packet shape, which is real-device verified without the byte.
	Platform *uint8
}

func (*TanLoginRequest) ID() uint16 {
	return IDTanLoginRequest
}

func (*TanLoginRequest) BoundType() uint8 {
	return BoundTypeServer
}

func (t *TanLoginRequest) Marshal(io encoding.IO) {
	io.Uint32(&t.PlayerID)
	encoding.FuncSliceOfLen(io, 16, &t.Rand, io.Uint8)
	encoding.FuncSliceOfLen(io, 16, &t.AESRand, io.Uint8)
	io.Uint8String(&t.PlayerName)
	if t.Platform != nil {
		io.Uint8(t.Platform)
	}
}
