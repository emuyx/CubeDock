package packet

// Client -> Server
const (
	IDTanLoginRequest uint16 = iota
	IDTanCreateRoomRequest
	_
	IDTanEnterRoomRequest
	_
	IDTanLeaveRoomRequest
	IDTanKickOutRequest
	_
	_
	IDTanChangeRoomPrivacyRequest // TODO
	IDTanExtendWhiteListRequest
	IDTanShrinkWhiteListRequest
	IDTanSetTagListRequest
	IDChangeRoomInfoRequest
	_
	_
	_
	_
	_
	_
	IDTanSetRoomDisplayModListRequest
	IDTanUpdateRoomPerformance
	IDTanReportEnterGame
)

// Server -> Client
const (
	IDTanLoginResponse uint16 = iota
	IDTanCreateRoomResponse
	_
	IDTanEnterRoomResponse
	IDTanNewGuestResponse
	IDTanLeaveRoomResponse
	IDTanKickOutResponse
	_
	_
	_
	_
	_
	IDTanSetTagListResponse
	IDChangeRoomInfoResponse
	_
	_
	_
	_
	_
	_
	IDTanSetRoomDisplayModListResponse
)

// Client <-> Server
const IDTanNotifyServerReady uint16 = 7
