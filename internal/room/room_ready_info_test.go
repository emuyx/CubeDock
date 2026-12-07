package room

import "testing"

func TestReadyInfoFields(t *testing.T) {
	host := &Host{networkID: 42}
	info := host.readyInfo()
	if info.ServerAddress != "127.0.0.1|19132" {
		t.Fatalf("server address = %q", info.ServerAddress)
	}
	if info.ServerRaknetGUID != "" || info.RTCRoomID != "" {
		t.Fatalf("expected empty raknet guid / rtc room, got %q / %q", info.ServerRaknetGUID, info.RTCRoomID)
	}
	if info.NetherNetID != "42" {
		t.Fatalf("nethernet id = %q", info.NetherNetID)
	}
	if !info.WebRTCCompressEnabled {
		t.Fatal("webrtc compress should be enabled")
	}
	if info.String() == "" {
		t.Fatal("empty debug string")
	}
}
