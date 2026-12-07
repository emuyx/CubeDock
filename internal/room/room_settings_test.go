package room

import (
	"bytes"
	"testing"

	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"
)

func TestChangeRoomInfoRequestRoundTrip(t *testing.T) {
	request := &packet.TanChangeRoomInfoRequest{
		Privacy:        1,
		MaxCount:       8,
		ChangePassword: true,
		NewPassword:    "123456",
		Slogan:         "一起玩",
		MinLevel:       15,
		PlayerAuth:     2,
	}
	var buffer bytes.Buffer
	request.Marshal(encoding.NewWriter(&buffer, 0))

	var decoded packet.TanChangeRoomInfoRequest
	decoded.Marshal(encoding.NewReader(&buffer))
	if decoded.Privacy != request.Privacy ||
		decoded.MaxCount != request.MaxCount ||
		decoded.ChangePassword != request.ChangePassword ||
		decoded.NewPassword != request.NewPassword ||
		decoded.Slogan != request.Slogan ||
		decoded.MinLevel != request.MinLevel ||
		decoded.PlayerAuth != request.PlayerAuth {
		t.Fatalf("decoded = %+v, want %+v", decoded, request)
	}
}

func TestWhitelistRequestRoundTrip(t *testing.T) {
	request := &packet.TanExtendWhitelistRequest{UserIDs: []uint32{7, 0x80000008}}
	var buffer bytes.Buffer
	request.Marshal(encoding.NewWriter(&buffer, 0))
	var decoded packet.TanExtendWhitelistRequest
	decoded.Marshal(encoding.NewReader(&buffer))
	if len(decoded.UserIDs) != 2 || decoded.UserIDs[0] != 7 || decoded.UserIDs[1] != 0x80000008 {
		t.Fatalf("decoded = %+v", decoded.UserIDs)
	}

	shrink := &packet.TanShrinkWhitelistRequest{UserIDs: []uint32{9}}
	buffer.Reset()
	shrink.Marshal(encoding.NewWriter(&buffer, 0))
	var shrinkDecoded packet.TanShrinkWhitelistRequest
	shrinkDecoded.Marshal(encoding.NewReader(&buffer))
	if len(shrinkDecoded.UserIDs) != 1 || shrinkDecoded.UserIDs[0] != 9 {
		t.Fatalf("shrink = %+v", shrinkDecoded.UserIDs)
	}
}

func TestChangeRoomInfoResponseLayout(t *testing.T) {
	response := &packet.TanChangeRoomInfoResponse{ErrorCode: 7}
	var buffer bytes.Buffer
	response.Marshal(encoding.NewWriter(&buffer, 0))
	var decoded packet.TanChangeRoomInfoResponse
	decoded.Marshal(encoding.NewReader(&buffer))
	if decoded.ErrorCode != 7 {
		t.Fatalf("error code = %d", decoded.ErrorCode)
	}
}

func TestChangeRoomPrivacyRequestRoundTrip(t *testing.T) {
	request := &packet.TanChangeRoomPrivacyRequest{Privacy: 0x12}
	var buffer bytes.Buffer
	request.Marshal(encoding.NewWriter(&buffer, 0))
	var decoded packet.TanChangeRoomPrivacyRequest
	decoded.Marshal(encoding.NewReader(&buffer))
	if decoded.Privacy != 0x12 {
		t.Fatalf("decoded privacy = %#x", decoded.Privacy)
	}
	if request.ID() != packet.IDTanChangeRoomPrivacyRequest {
		t.Fatalf("packet id = %d", request.ID())
	}
}

func TestTanLoginRequestOptionalPlatformByte(t *testing.T) {
	request := &packet.TanLoginRequest{
		PlayerID: 42, Rand: make([]byte, 16), AESRand: make([]byte, 16), PlayerName: "x",
	}
	var buffer bytes.Buffer
	request.Marshal(encoding.NewWriter(&buffer, 0))
	baseLength := buffer.Len()

	platform := uint8(2)
	request.Platform = &platform
	buffer.Reset()
	request.Marshal(encoding.NewWriter(&buffer, 0))
	if buffer.Len() != baseLength+1 {
		t.Fatalf("length = %d, want %d", buffer.Len(), baseLength+1)
	}
	if data := buffer.Bytes(); data[len(data)-1] != 2 {
		t.Fatalf("platform byte = %d, want 2", data[len(data)-1])
	}
}
