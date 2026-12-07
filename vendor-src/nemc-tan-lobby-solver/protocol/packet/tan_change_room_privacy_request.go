package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// TanChangeRoomPrivacyRequest updates the room privacy and, unlike
// CHANGE_ROOMINFO, can also carry the platform bit. The official client uses it
// for the in-room "allow PC/PE" switch; the captured PC client sent it when the
// flag changed without recreating the room.
type TanChangeRoomPrivacyRequest struct {
	Privacy uint8
}

func (*TanChangeRoomPrivacyRequest) ID() uint16 {
	return IDTanChangeRoomPrivacyRequest
}

func (*TanChangeRoomPrivacyRequest) BoundType() uint8 {
	return BoundTypeServer
}

func (t *TanChangeRoomPrivacyRequest) Marshal(io encoding.IO) {
	io.Uint8(&t.Privacy)
}
