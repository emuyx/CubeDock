package packet

import (
	"bytes"
	"testing"

	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"
)

// These layouts come from the official client's TanLobby packet definitions
// (lobby/tan_lobby_packet.py): UPDATE_PERFORMANCE is `u8 owner_ping, u8 perf_lv`,
// REPORT_ENTER_GAME has no fields, and UPDATE_DISPLAY_MOD_LIST is
// `u8 count, u64 mods[]`.

func marshalPacket(t *testing.T, p Packet) []byte {
	t.Helper()
	var buf bytes.Buffer
	p.Marshal(encoding.NewWriter(&buf, 0))
	return buf.Bytes()
}

func TestUpdateRoomPerformanceLayout(t *testing.T) {
	p := &TanUpdateRoomPerformance{OwnerPing: 3, PerfLv: 4}
	if p.ID() != IDTanUpdateRoomPerformance || p.ID() != 21 {
		t.Fatalf("id = %d, want 21", p.ID())
	}
	if p.BoundType() != BoundTypeServer {
		t.Fatalf("bound type = %d, want server", p.BoundType())
	}
	if got := marshalPacket(t, p); !bytes.Equal(got, []byte{3, 4}) {
		t.Fatalf("payload = %v, want [3 4]", got)
	}
}

func TestReportEnterGameLayout(t *testing.T) {
	p := &TanReportEnterGameRequest{}
	if p.ID() != IDTanReportEnterGame || p.ID() != 22 {
		t.Fatalf("id = %d, want 22", p.ID())
	}
	if p.BoundType() != BoundTypeServer {
		t.Fatalf("bound type = %d, want server", p.BoundType())
	}
	if got := marshalPacket(t, p); len(got) != 0 {
		t.Fatalf("payload = %v, want empty", got)
	}
}

func TestDisplayModListLayout(t *testing.T) {
	p := &TanSetRoomDisplayModListRequest{ModList: []uint64{1, 0x0102030405060708}}
	if p.ID() != IDTanSetRoomDisplayModListRequest || p.ID() != 20 {
		t.Fatalf("id = %d, want 20", p.ID())
	}
	want := []byte{
		2,
		0, 0, 0, 0, 0, 0, 0, 1,
		1, 2, 3, 4, 5, 6, 7, 8,
	}
	if got := marshalPacket(t, p); !bytes.Equal(got, want) {
		t.Fatalf("payload = %v, want %v", got, want)
	}

	response := marshalPacket(t, &TanSetRoomDisplayModListResponse{ErrorCode: 0})
	if len(response) != 1 || response[0] != 0 {
		t.Fatalf("response = %v, want [0]", response)
	}
	if IDTanSetRoomDisplayModListResponse != 20 {
		t.Fatalf("response id = %d, want 20", IDTanSetRoomDisplayModListResponse)
	}
}

func TestRoomStatsPoolRegistration(t *testing.T) {
	client := NewClientPool()
	for _, id := range []uint16{IDTanSetRoomDisplayModListRequest, IDTanUpdateRoomPerformance, IDTanReportEnterGame} {
		if client[id] == nil {
			t.Fatalf("client pool missing packet %d", id)
		}
	}
	if NewServerPool()[IDTanSetRoomDisplayModListResponse] == nil {
		t.Fatal("server pool missing display mod list response")
	}
}
