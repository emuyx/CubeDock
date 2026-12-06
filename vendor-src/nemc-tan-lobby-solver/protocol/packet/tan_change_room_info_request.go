package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanChangeRoomInfoRequest updates the online room settings that the official
// client exposes in its room edit panel. Name and game type are not part of
// this packet.
type TanChangeRoomInfoRequest struct {
	Privacy        uint8
	MaxCount       uint8
	ChangePassword bool
	NewPassword    string
	Slogan         string
	MinLevel       uint32
	PlayerAuth     uint32
}

func (*TanChangeRoomInfoRequest) ID() uint16 {
	return IDChangeRoomInfoRequest
}

func (*TanChangeRoomInfoRequest) BoundType() uint8 {
	return BoundTypeServer
}

func (t *TanChangeRoomInfoRequest) Marshal(io encoding.IO) {
	io.Uint8(&t.Privacy)
	io.Uint8(&t.MaxCount)
	io.Bool(&t.ChangePassword)
	io.StringUTF(&t.NewPassword)
	io.StringUTF(&t.Slogan)
	io.Uint32(&t.MinLevel)
	io.Uint32(&t.PlayerAuth)
}
