package core

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Happy2018new/nemc-tan-lobby-solver/core/nethernet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/core/webrtc"

	"github.com/emuyx/cubedock/internal/bridge"
)

// S2: the history directory records nicknames (with former names), best-effort
// IPs, and device digests, persists them, and searches by name/UID/IP prefix.
func TestPlayerDirectoryRecordsHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "player-history.json")
	dir := loadPlayerDirectory(path)
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	if !dir.record("123", "Alice", "Android", "Pixel 8", "1.21.130", "abcdef123456", net.ParseIP("203.0.113.5"), now) {
		t.Fatal("record rejected")
	}
	// A relayed connection has no player IP: the address list stays unchanged.
	dir.record("123", "Alice", "Android", "Pixel 8", "1.21.130", "abcdef123456", nil, now.Add(time.Minute))
	// A new nickname moves the old one into the former names.
	dir.record("123", "Alice2", "Android", "Pixel 8", "1.21.130", "abcdef123456", nil, now.Add(time.Hour))

	entries := dir.search("", 0)
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	entry := entries[0]
	if entry.Name != "Alice2" || len(entry.FormerNames) != 1 || entry.FormerNames[0] != "Alice" {
		t.Fatalf("entry name/former names = %+v", entry)
	}
	if len(entry.Addresses) != 1 || entry.Addresses[0] != "203.0.113.5" {
		t.Fatalf("addresses = %v", entry.Addresses)
	}
	if entry.DeviceHash != "abcdef123456" || entry.DeviceOS != "Android" ||
		entry.DeviceModel != "Pixel 8" || entry.ClientVersion != "1.21.130" {
		t.Fatalf("device digest = %+v", entry)
	}
	if entry.SeenCount != 3 || entry.FirstSeen == "" || entry.LastSeen == "" {
		t.Fatalf("presence fields = %+v", entry)
	}
	// Searches: nickname/former-name substring and IP prefix.
	for query, want := range map[string]int{"alice": 1, "ALICE2": 1, "123": 1, "203.0.113": 1, "999": 0} {
		if got := dir.search(query, 0); len(got) != want {
			t.Errorf("search(%q) = %d entries, want %d", query, len(got), want)
		}
	}

	// The file round-trips and keeps a private permission on Unix.
	reloaded := loadPlayerDirectory(path)
	if got := reloaded.search("123", 0); len(got) != 1 || got[0].Name != "Alice2" ||
		len(got[0].FormerNames) != 1 || got[0].Addresses[0] != "203.0.113.5" {
		t.Fatalf("reloaded = %+v", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("player-history.json mode = %o, want 600", perm)
		}
	}
}

// S2: former names and addresses are capped, keeping the newest entries.
func TestPlayerDirectoryCapsLists(t *testing.T) {
	dir := loadPlayerDirectory(filepath.Join(t.TempDir(), "player-history.json"))
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	for index := 0; index < 10; index++ {
		name := "Name" + string(rune('A'+index))
		dir.record("7", name, "", "", "", "", net.IPv4(203, 0, 113, byte(1+index)), now.Add(time.Duration(index)*time.Minute))
	}
	entries := dir.search("", 0)
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	entry := entries[0]
	if len(entry.FormerNames) != maxPlayerFormerNames {
		t.Fatalf("former names = %d, want capped at %d: %v", len(entry.FormerNames), maxPlayerFormerNames, entry.FormerNames)
	}
	if entry.FormerNames[len(entry.FormerNames)-1] != "NameI" {
		t.Fatalf("former names lost the newest entries: %v", entry.FormerNames)
	}
	if len(entry.Addresses) != maxPlayerAddresses {
		t.Fatalf("addresses = %d, want capped at %d", len(entry.Addresses), maxPlayerAddresses)
	}
	if entry.Addresses[len(entry.Addresses)-1] != "203.0.113.10" {
		t.Fatalf("addresses kept the wrong entries: %v", entry.Addresses)
	}
}

// S2: new UIDs beyond the cap evict the least recently seen entry.
func TestPlayerDirectoryEvictsLeastRecentlySeen(t *testing.T) {
	old := maxPlayerHistoryEntries
	maxPlayerHistoryEntries = 3
	t.Cleanup(func() { maxPlayerHistoryEntries = old })

	dir := loadPlayerDirectory(filepath.Join(t.TempDir(), "player-history.json"))
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	dir.record("1", "One", "", "", "", "", nil, now)
	dir.record("2", "Two", "", "", "", "", nil, now.Add(time.Minute))
	dir.record("3", "Three", "", "", "", "", nil, now.Add(2*time.Minute))
	dir.record("4", "Four", "", "", "", "", nil, now.Add(3*time.Minute))
	if got := dir.search("1", 0); len(got) != 0 {
		t.Fatalf("oldest entry was not evicted: %+v", got)
	}
	if got := dir.search("", 0); len(got) != 3 {
		t.Fatalf("entries after eviction = %d, want 3", len(got))
	}
	// Touching UID 2 makes UID 3 the oldest; the next insert evicts it.
	dir.record("2", "Two", "", "", "", "", nil, now.Add(4*time.Minute))
	dir.record("5", "Five", "", "", "", "", nil, now.Add(5*time.Minute))
	if got := dir.search("3", 0); len(got) != 0 {
		t.Fatalf("least recently seen entry was not evicted: %+v", got)
	}
	if got := dir.search("2", 0); len(got) != 1 {
		t.Fatalf("recently seen entry was evicted: %+v", got)
	}
}

// S2: the member-directory backfill only fills a missing name.
func TestPlayerDirectoryBackfillKeepsLoginName(t *testing.T) {
	dir := loadPlayerDirectory(filepath.Join(t.TempDir(), "player-history.json"))
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	dir.record("42", "LoginName", "", "", "", "", nil, now)
	if dir.observeName("42", "PublicNick", now.Add(time.Minute)) {
		t.Fatal("backfill overwrote an existing login name")
	}
	if got := dir.search("42", 0); got[0].Name != "LoginName" {
		t.Fatalf("name = %q", got[0].Name)
	}
	// A player only known from the member directory gets a minimal entry.
	dir.record("43", "", "", "", "", "", nil, now)
	dir.observeName("43", "PublicNick", now.Add(time.Minute))
	if got := dir.search("43", 0); len(got) != 1 || got[0].Name != "PublicNick" {
		t.Fatalf("backfilled entry = %+v", got)
	}
}

// S2: Manager wiring respects the player_history switch and can clear.
func TestManagerPlayerDirectoryToggleAndClear(t *testing.T) {
	manager := newTestManager(t)
	info := bridge.PlayerInfo{Name: "Bob", DeviceOS: "Android", DeviceModel: "Pixel", ClientVersion: "1.21.130", DeviceHash: "hash12345678"}
	manager.recordPlayerHistory("55", info, net.ParseIP("198.51.100.7"))
	entries := manager.PlayerDirectory("")
	if len(entries) != 1 || entries[0].UID != "55" || entries[0].Name != "Bob" ||
		len(entries[0].Addresses) != 1 || entries[0].Addresses[0] != "198.51.100.7" {
		t.Fatalf("entries = %+v", entries)
	}
	if _, err := os.Stat(filepath.Join(manager.dir, playerHistoryFile)); err != nil {
		t.Fatalf("player-history.json was not written: %v", err)
	}

	cfg := manager.Config()
	off := false
	cfg.PlayerHistory = &off
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	manager.recordPlayerHistory("66", bridge.PlayerInfo{Name: "Carol"}, nil)
	if got := manager.PlayerDirectory("66"); len(got) != 0 {
		t.Fatalf("recording continued while disabled: %+v", got)
	}

	if err := manager.ClearPlayerDirectory(); err != nil {
		t.Fatal(err)
	}
	if got := manager.PlayerDirectory(""); len(got) != 0 {
		t.Fatalf("directory not cleared: %+v", got)
	}
	reloaded := loadPlayerDirectory(filepath.Join(manager.dir, playerHistoryFile))
	if got := reloaded.search("", 0); len(got) != 0 {
		t.Fatalf("cleared file still has entries: %+v", got)
	}
}

// S1: the player snapshot carries device fields, endpoint kind and idle time.
func TestPlayerStatusObservationFields(t *testing.T) {
	registry := &playerRegistry{}
	player := registry.register(0, 900, "acct", func() {}, 99)
	registry.noteLogin(player, "Alice")
	registry.noteLoginMeta(player, bridge.PlayerInfo{
		DeviceOS: "Android", DeviceModel: "Pixel 8", ClientVersion: "1.21.130", DeviceHash: "abc123def456",
	})
	registry.noteEndpointKind(player, "srflx")
	up := &atomic.Int64{}
	up.Store(time.Now().Add(-30 * time.Second).UnixNano())
	registry.attachActivity(player, up, nil)

	status := registry.list()
	if len(status) != 1 {
		t.Fatalf("status = %+v", status)
	}
	got := status[0]
	if got.DeviceOS != "Android" || got.DeviceModel != "Pixel 8" ||
		got.ClientVersion != "1.21.130" || got.DeviceHash != "abc123def456" {
		t.Fatalf("device fields = %+v", got)
	}
	if got.EndpointKind != "srflx" {
		t.Fatalf("endpoint kind = %q", got.EndpointKind)
	}
	if got.IdleSeconds < 29 || got.IdleSeconds > 35 {
		t.Fatalf("idle seconds = %d, want ~30", got.IdleSeconds)
	}
	if uid := registry.canonicalUID(player, "login-uid"); uid != "99" {
		t.Fatalf("canonical uid = %q, want the room player id", uid)
	}
	// Without a room player ID the login uid claim is the canonical key.
	other := registry.register(0, 901, "acct", func() {})
	if uid := registry.canonicalUID(other, "login-uid"); uid != "login-uid" {
		t.Fatalf("canonical uid fallback = %q", uid)
	}
}

// S1/S2: playerEndpointInfo reports the direct candidate kind and IP, and
// treats a TURN relay selection as an unknown source (no IP).
func TestPlayerEndpointInfo(t *testing.T) {
	direct := &nethernet.Addr{
		SelectedCandidate: &webrtc.ICECandidate{Typ: webrtc.ICECandidateTypeSrflx, Address: "203.0.113.7", Port: 5000},
		Candidates:        []webrtc.ICECandidate{{Typ: webrtc.ICECandidateTypeHost, Address: "192.168.1.9", Port: 5001}},
	}
	kind, ip := playerEndpointInfo(direct)
	if kind != "srflx" || !ip.Equal(net.ParseIP("203.0.113.7")) {
		t.Fatalf("direct = %q, %v", kind, ip)
	}

	relay := &nethernet.Addr{
		SelectedCandidate: &webrtc.ICECandidate{Typ: webrtc.ICECandidateTypeRelay, Address: "198.51.100.10", Port: 6000},
		Candidates:        []webrtc.ICECandidate{{Typ: webrtc.ICECandidateTypeSrflx, Address: "203.0.113.8", Port: 5002}},
	}
	kind, ip = playerEndpointInfo(relay)
	if kind != "relay" || ip != nil {
		t.Fatalf("relay = %q, %v; want relay with no IP", kind, ip)
	}

	fallback := &nethernet.Addr{
		Candidates: []webrtc.ICECandidate{{Typ: webrtc.ICECandidateTypeHost, Address: "192.168.1.9", Port: 5001}},
	}
	kind, ip = playerEndpointInfo(fallback)
	if kind != "host-fallback" || !ip.Equal(net.ParseIP("192.168.1.9")) {
		t.Fatalf("fallback = %q, %v", kind, ip)
	}

	if kind, ip := playerEndpointInfo(&net.UDPAddr{}); kind != "" || ip != nil {
		t.Fatalf("non-netherNet addr = %q, %v", kind, ip)
	}
}
