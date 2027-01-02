package room

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/stageerr"
)

// E6: the signaling dial cause is kept for diagnostics while the signaling
// URL (which embeds the seed/ticket) and the raw ticket are stripped.
func TestSanitizeSignalingCauseStripsURLAndTicket(t *testing.T) {
	err := errors.New("dial tcp: lookup h: no such host while dialing ws://42.186.199.97:8899/1/2/c2VlZA==/dGlja2V0LXRpY2tldA==")
	got := sanitizeSignalingCause(err, []byte("raw-ticket-value"))
	if strings.Contains(got, "42.186.199.97") || strings.Contains(got, "dGlja2V0") {
		t.Fatalf("signaling URL leaked: %q", got)
	}
	if !strings.Contains(got, "[已隐藏地址]") || !strings.Contains(got, "dial tcp") {
		t.Fatalf("cause lost: %q", got)
	}
	// websocket dial errors report the same URL as an http:// address.
	httpURL := errors.New(`Get "http://127.0.0.1:1/7/1/c2VlZA==/dGlja2V0": connection refused`)
	if got := sanitizeSignalingCause(httpURL, nil); strings.Contains(got, "127.0.0.1:1/7/1") || !strings.Contains(got, "[已隐藏地址]") {
		t.Fatalf("http-form URL leaked: %q", got)
	}
	raw := errors.New("bad ticket raw-ticket-value rejected")
	if got := sanitizeSignalingCause(raw, []byte("raw-ticket-value")); strings.Contains(got, "raw-ticket-value") {
		t.Fatalf("raw ticket leaked: %q", got)
	}
}

// E6: a signaling dial failure keeps the underlying cause and is tagged with
// the signaling stage.
func TestOpenSignalingWrapsRedactedCause(t *testing.T) {
	host := &Host{networkID: 7}
	err := host.openSignaling(context.Background(), auth.RoomInfo{
		SignalingAddress: "127.0.0.1:1",
		UserID:           1,
		SignalingSeed:    []byte("0123456789abcdef"),
		SignalingTicket:  []byte("fedcba9876543210"),
	})
	if err == nil {
		t.Fatal("dialing a closed port unexpectedly succeeded")
	}
	msg := err.Error()
	const prefix = "WebRTC 信令连接失败（连接超时、节点拒绝或信令格式不兼容）: "
	if !strings.HasPrefix(msg, prefix) || strings.TrimSpace(strings.TrimPrefix(msg, prefix)) == "" {
		t.Fatalf("message = %q", msg)
	}
	if stage, ok := stageerr.Stage(err); !ok || stage != stageerr.Signaling {
		t.Fatalf("stage = %q, %v; want signaling", stage, ok)
	}
	if strings.Contains(msg, base64.URLEncoding.EncodeToString([]byte("fedcba9876543210"))) ||
		strings.Contains(msg, "fedcba9876543210") {
		t.Fatalf("ticket leaked in %q", msg)
	}
}
