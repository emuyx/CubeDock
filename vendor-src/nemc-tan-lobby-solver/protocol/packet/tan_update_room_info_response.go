package packet

import "github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"

// IDTanUpdateRoomInfoResponse is the server notification used when the lobby
// room information changed. The official client handles it without reading any
// fields (tan_lobby_client_processor._handle_update_roominfo_response).
const IDTanUpdateRoomInfoResponse uint16 = 15

// TanUpdateRoomInfoResponse carries no payload.
type TanUpdateRoomInfoResponse struct{}

func (*TanUpdateRoomInfoResponse) ID() uint16 {
	return IDTanUpdateRoomInfoResponse
}

func (*TanUpdateRoomInfoResponse) BoundType() uint8 {
	return BoundTypeClient
}

func (*TanUpdateRoomInfoResponse) Marshal(encoding.IO) {}
