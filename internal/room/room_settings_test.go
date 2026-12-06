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
