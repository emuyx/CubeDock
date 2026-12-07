package core

import (
	"testing"

	"github.com/Happy2018new/nemc-tan-lobby-solver/core/nethernet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/core/webrtc"
)

func TestPlayerPPv2EndpointPreferredCandidate(t *testing.T) {
	addr := &nethernet.Addr{
		SelectedCandidate: &webrtc.ICECandidate{
			Typ: webrtc.ICECandidateTypeSrflx, Address: "203.0.113.7", Port: 5000,
		},
		Candidates: []webrtc.ICECandidate{
			{Typ: webrtc.ICECandidateTypeHost, Address: "192.168.1.9", Port: 5001},
		},
	}
	endpoint, note, ok := playerPPv2Endpoint(addr)
	if !ok || note != "" {
		t.Fatalf("ok=%v note=%q", ok, note)
	}
	if endpoint.Kind != "srflx" || endpoint.Port != 5000 || !endpoint.IP.Equal([]byte{203, 0, 113, 7}) {
		t.Fatalf("unexpected endpoint: %+v", endpoint)
	}
}

func TestPlayerPPv2EndpointRelayFallsBackToSrflx(t *testing.T) {
	addr := &nethernet.Addr{
		SelectedCandidate: &webrtc.ICECandidate{
			Typ: webrtc.ICECandidateTypeRelay, Address: "198.51.100.10", Port: 6000,
		},
		Candidates: []webrtc.ICECandidate{
			{Typ: webrtc.ICECandidateTypeHost, Address: "192.168.1.9", Port: 5001},
			{Typ: webrtc.ICECandidateTypeSrflx, Address: "203.0.113.8", Port: 5002},
		},
	}
	endpoint, note, ok := playerPPv2Endpoint(addr)
	if !ok {
		t.Fatalf("expected fallback, note=%q", note)
	}
	if endpoint.Kind != "srflx-fallback" || endpoint.Port != 5002 {
		t.Fatalf("unexpected endpoint: %+v", endpoint)
	}
	if note == "" {
		t.Fatal("expected a fallback note")
	}
}

func TestPlayerPPv2EndpointRelayOnlyIsUnavailable(t *testing.T) {
	addr := &nethernet.Addr{
		SelectedCandidate: &webrtc.ICECandidate{
			Typ: webrtc.ICECandidateTypeRelay, Address: "198.51.100.10", Port: 6000,
		},
		Candidates: []webrtc.ICECandidate{
			{Typ: webrtc.ICECandidateTypeRelay, Address: "198.51.100.11", Port: 6001},
		},
	}
	if _, _, ok := playerPPv2Endpoint(addr); ok {
		t.Fatal("relay-only connection must not produce an endpoint")
	}
}

func TestPlayerPPv2EndpointSkipsInvalidCandidates(t *testing.T) {
	addr := &nethernet.Addr{
		SelectedCandidate: &webrtc.ICECandidate{
			Typ: webrtc.ICECandidateTypeRelay, Address: "198.51.100.10", Port: 6000,
		},
		Candidates: []webrtc.ICECandidate{
			{Typ: webrtc.ICECandidateTypeSrflx, Address: "not-an-ip", Port: 5002},
			{Typ: webrtc.ICECandidateTypeHost, Address: "192.168.1.9", Port: 5001},
		},
	}
	endpoint, _, ok := playerPPv2Endpoint(addr)
	if !ok || endpoint.Kind != "host-fallback" {
		t.Fatalf("ok=%v endpoint=%+v", ok, endpoint)
	}
}
