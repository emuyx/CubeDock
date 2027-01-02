package room

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
)

// encodeRoomPacket serializes one control packet the same way Host.send does.
func encodeRoomPacket(t *testing.T, message packet.Packet) []byte {
	t.Helper()
	frame := bytes.NewBuffer(nil)
	header := packet.Header{PacketID: message.ID()}
	if err := header.Write(frame); err != nil {
		t.Fatal(err)
	}
	message.Marshal(encoding.NewWriter(frame, 0))
	return frame.Bytes()
}

// E3: golden bytes of the default TanCreateRoomRequest. The values locked here
// are the verified defaults (PerfLv=1, OwnerPing=3, EnableWebRTC=true, …); a
// B-class experiment must go through room.Options instead of changing this
// baseline.
func TestDefaultCreateRoomRequestGolden(t *testing.T) {
	profile := config.DefaultProfile()
	info := auth.RoomInfo{ProtocolID: 43}
	got := hex.EncodeToString(encodeRoomPacket(t, createRoomRequest(profile, info)))
	const golden = "00010a0000000020000843756265446f636b0000047465737400002b000a312e32312e3133302e3000000000000100000000000000000000000100000018e69da5e5928ce68891e4b880e8b5b7e78ea9e590a7efbc810000000000000000010301"
	if got != golden {
		t.Fatalf("default create-room bytes changed:\n got %s\nwant %s", got, golden)
	}
	// OptionsFromProfile currently yields the same verified defaults.
	withProfile := createRoomRequestWithOptions(profile, info, OptionsFromProfile(profile))
	if same := hex.EncodeToString(encodeRoomPacket(t, withProfile)); same != golden {
		t.Fatalf("OptionsFromProfile changed the default bytes:\n got %s", same)
	}
}

// E3: the Options.CreateRoom hook can adjust B-class fields without touching
// the defaults.
func TestCreateRoomOptionsHookAdjustsWithoutChangingDefaults(t *testing.T) {
	profile := config.DefaultProfile()
	info := auth.RoomInfo{ProtocolID: 43}
	options := Options{CreateRoom: func(request *packet.TanCreateRoomRequest) {
		request.PerfLv = 3
		request.OwnerPing = 2
	}}
	request := createRoomRequestWithOptions(profile, info, options)
	if request.PerfLv != 3 || request.OwnerPing != 2 || !request.EnableWebRTC {
		t.Fatalf("override not applied: %+v", request)
	}
	// The default builder is unaffected.
	if def := createRoomRequest(profile, info); def.PerfLv != 1 || def.OwnerPing != 3 {
		t.Fatalf("default request changed: %+v", def)
	}
}

func readyMessage(info ReadyInfo) *packet.TanNotifyServerReady {
	return &packet.TanNotifyServerReady{
		ServerAddress:         info.ServerAddress,
		ServerRaknetGuid:      info.ServerRaknetGUID,
		RTCRoomID:             info.RTCRoomID,
		NetherNetID:           info.NetherNetID,
		WebRTCCompressEnabled: info.WebRTCCompressEnabled,
	}
}

// E3: golden bytes of the default SAY_READY packet.
func TestDefaultReadyInfoGolden(t *testing.T) {
	host := &Host{networkID: 42}
	got := hex.EncodeToString(encodeRoomPacket(t, readyMessage(host.readyInfo())))
	const golden = "0007000f3132372e302e302e317c3139313332000000000002343201"
	if got != golden {
		t.Fatalf("default SAY_READY bytes changed:\n got %s\nwant %s", got, golden)
	}
}

// E3: the Options.ReadyInfo hook adjusts the payload while the default stays.
func TestReadyInfoOptionsHook(t *testing.T) {
	host := &Host{networkID: 42, options: Options{ReadyInfo: func(info ReadyInfo) ReadyInfo {
		info.RTCRoomID = "rtc-1"
		return info
	}}}
	info := host.readyInfo()
	if info.RTCRoomID != "rtc-1" || info.ServerAddress != defaultReadyServerAddress || !info.WebRTCCompressEnabled {
		t.Fatalf("override = %+v", info)
	}
	def := (&Host{networkID: 42}).readyInfo()
	if def.RTCRoomID != "" || def.ServerRaknetGUID != "" {
		t.Fatalf("default ready info changed: %+v", def)
	}
}
