package core

import (
	"encoding/json"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/bridge"
	"github.com/emuyx/cubedock/internal/fileutil"
)

const (
	// playerHistoryFile lives in the data directory. It holds player IPs and
	// device digests, so it is written 0600 and is never included in backups or
	// diagnostic bundles.
	playerHistoryFile    = "player-history.json"
	playerHistoryVersion = 1
	maxPlayerFormerNames = 8
	maxPlayerAddresses   = 8
	// playerHistorySearchLimit caps one search response.
	playerHistorySearchLimit = 100
)

// maxPlayerHistoryEntries bounds the directory; new UIDs beyond the cap evict
// the least recently seen entry. It is a variable so tests can lower it.
var maxPlayerHistoryEntries = 2000

// PlayerHistoryEntry is one player in the local player history directory (S2).
// It is keyed by the immutable NetEase UID and keeps the nickname history,
// best-effort source addresses (never a TURN relay address) and a device
// digest — never the raw device id.
type PlayerHistoryEntry struct {
	UID           string   `json:"uid"`
	Name          string   `json:"name,omitempty"`
	FormerNames   []string `json:"former_names,omitempty"`
	Addresses     []string `json:"addresses,omitempty"`
	DeviceHash    string   `json:"device_hash,omitempty"`
	DeviceOS      string   `json:"device_os,omitempty"`
	DeviceModel   string   `json:"device_model,omitempty"`
	ClientVersion string   `json:"client_version,omitempty"`
	FirstSeen     string   `json:"first_seen"`
	LastSeen      string   `json:"last_seen"`
	SeenCount     int      `json:"seen_count,omitempty"`
}

type playerHistoryDocument struct {
	Version int                  `json:"version"`
	Players []PlayerHistoryEntry `json:"players"`
}

// playerDirectory is the in-memory player history directory backed by
// player-history.json. It is independent from the Manager's state lock.
type playerDirectory struct {
	mu      sync.Mutex
	path    string
	entries map[string]*PlayerHistoryEntry
}

// loadPlayerDirectory reads an existing player-history.json. A missing or
// unreadable file starts an empty directory; recording never depends on the
// previous file being valid.
func loadPlayerDirectory(path string) *playerDirectory {
	dir := &playerDirectory{path: path, entries: make(map[string]*PlayerHistoryEntry)}
	raw, err := os.ReadFile(path)
	if err != nil {
		return dir
	}
	var file playerHistoryDocument
	if err := json.Unmarshal(raw, &file); err != nil {
		return dir
	}
	for _, entry := range file.Players {
		entry.UID = strings.TrimSpace(entry.UID)
		if entry.UID == "" {
			continue
		}
		entry.FormerNames = append([]string(nil), entry.FormerNames...)
		entry.Addresses = append([]string(nil), entry.Addresses...)
		stored := entry
		dir.entries[entry.UID] = &stored
	}
	return dir
}

// record merges one login sighting into the directory and persists when
// anything changed. New UIDs beyond the cap evict the least recently seen
// entry.
func (d *playerDirectory) record(uid, name, deviceOS, deviceModel, clientVersion, deviceHash string, ip net.IP, now time.Time) bool {
	uid = strings.TrimSpace(uid)
	if uid == "" {
		return false
	}
	address := ""
	if len(ip) > 0 {
		if text := ip.String(); text != "" && text != "<nil>" {
			address = text
		}
	}
	stamp := now.Format(time.RFC3339)

	d.mu.Lock()
	defer d.mu.Unlock()
	entry := d.entries[uid]
	if entry == nil {
		if len(d.entries) >= maxPlayerHistoryEntries {
			d.evictOldestLocked()
		}
		entry = &PlayerHistoryEntry{UID: uid, FirstSeen: stamp}
		d.entries[uid] = entry
	}
	entry.rename(strings.TrimSpace(name))
	if deviceOS != "" {
		entry.DeviceOS = deviceOS
	}
	if deviceModel != "" {
		entry.DeviceModel = deviceModel
	}
	if clientVersion != "" {
		entry.ClientVersion = clientVersion
	}
	if deviceHash != "" {
		entry.DeviceHash = deviceHash
	}
	if address != "" && !containsString(entry.Addresses, address) {
		entry.Addresses = appendCapped(entry.Addresses, address, maxPlayerAddresses)
	}
	entry.LastSeen = stamp
	entry.SeenCount++
	d.saveLocked()
	return true
}

// observeName backfills a nickname learned from the member-directory lookup.
// It only fills a missing name (or creates a minimal entry) so the login
// display name and the public nickname never toggle as former names.
func (d *playerDirectory) observeName(uid, name string, now time.Time) bool {
	uid = strings.TrimSpace(uid)
	name = strings.TrimSpace(name)
	if uid == "" || name == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	entry := d.entries[uid]
	if entry != nil && entry.Name != "" {
		return false
	}
	if entry == nil {
		if len(d.entries) >= maxPlayerHistoryEntries {
			d.evictOldestLocked()
		}
		stamp := now.Format(time.RFC3339)
		entry = &PlayerHistoryEntry{UID: uid, FirstSeen: stamp}
		d.entries[uid] = entry
	}
	entry.Name = name
	if entry.LastSeen == "" {
		entry.LastSeen = now.Format(time.RFC3339)
	}
	entry.SeenCount++
	d.saveLocked()
	return true
}

// rename updates the entry's name through the former-name history.
func (e *PlayerHistoryEntry) rename(name string) {
	if name == "" || name == e.Name {
		return
	}
	if e.Name != "" && !containsString(e.FormerNames, e.Name) {
		e.FormerNames = appendCapped(e.FormerNames, e.Name, maxPlayerFormerNames)
	}
	e.Name = name
	e.FormerNames = removeString(e.FormerNames, name)
}

// search returns entries matching query: UID, nickname or former name
// substring (case-insensitive), or an IP prefix. Results are newest first.
func (d *playerDirectory) search(query string, limit int) []PlayerHistoryEntry {
	query = strings.ToLower(strings.TrimSpace(query))
	d.mu.Lock()
	matched := make([]PlayerHistoryEntry, 0, len(d.entries))
	for _, entry := range d.entries {
		if query != "" && !playerHistoryMatches(*entry, query) {
			continue
		}
		copied := *entry
		copied.FormerNames = append([]string(nil), entry.FormerNames...)
		copied.Addresses = append([]string(nil), entry.Addresses...)
		matched = append(matched, copied)
	}
	d.mu.Unlock()
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].LastSeen != matched[j].LastSeen {
			return matched[i].LastSeen > matched[j].LastSeen
		}
		return matched[i].UID < matched[j].UID
	})
	if limit > 0 && len(matched) > limit {
		matched = matched[:limit]
	}
	return matched
}

// clear empties the directory and rewrites the file.
func (d *playerDirectory) clear() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.entries = make(map[string]*PlayerHistoryEntry)
	return d.saveLocked()
}

// evictOldestLocked drops the least recently seen entry.
func (d *playerDirectory) evictOldestLocked() {
	var oldestUID string
	var oldest time.Time
	for uid, entry := range d.entries {
		seen, err := time.Parse(time.RFC3339, entry.LastSeen)
		if err != nil {
			seen = time.Time{}
		}
		if oldestUID == "" || seen.Before(oldest) {
			oldestUID, oldest = uid, seen
		}
	}
	if oldestUID != "" {
		delete(d.entries, oldestUID)
	}
}

func (d *playerDirectory) saveLocked() error {
	file := playerHistoryDocument{Version: playerHistoryVersion, Players: make([]PlayerHistoryEntry, 0, len(d.entries))}
	for _, entry := range d.entries {
		file.Players = append(file.Players, *entry)
	}
	sort.Slice(file.Players, func(i, j int) bool { return file.Players[i].UID < file.Players[j].UID })
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return fileutil.Replace(d.path, raw, 0o600)
}

func playerHistoryMatches(entry PlayerHistoryEntry, lowerQuery string) bool {
	if strings.Contains(strings.ToLower(entry.UID), lowerQuery) ||
		strings.Contains(strings.ToLower(entry.Name), lowerQuery) {
		return true
	}
	for _, name := range entry.FormerNames {
		if strings.Contains(strings.ToLower(name), lowerQuery) {
			return true
		}
	}
	for _, address := range entry.Addresses {
		if strings.HasPrefix(address, lowerQuery) {
			return true
		}
	}
	return false
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func removeString(list []string, drop string) []string {
	out := list[:0]
	for _, item := range list {
		if item != drop {
			out = append(out, item)
		}
	}
	return out
}

// appendCapped appends want and keeps the newest limit items.
func appendCapped(list []string, want string, limit int) []string {
	list = append(list, want)
	if len(list) > limit {
		list = append([]string(nil), list[len(list)-limit:]...)
	}
	return list
}

// recordPlayerHistory records one login sighting into the local history
// directory when the player_history setting is enabled (S2).
func (m *Manager) recordPlayerHistory(uid string, info bridge.PlayerInfo, ip net.IP) {
	if m.history == nil || !m.Config().PlayerHistoryEnabled() {
		return
	}
	m.history.record(uid, info.Name, info.DeviceOS, info.DeviceModel, info.ClientVersion, info.DeviceHash, ip, time.Now())
}

// recordPlayerHistoryName backfills a nickname learned from the member
// directory lookup. It never touches the presence timestamps.
func (m *Manager) recordPlayerHistoryName(uid, name string) {
	if m.history == nil || !m.Config().PlayerHistoryEnabled() {
		return
	}
	m.history.observeName(uid, name, time.Now())
}

// PlayerDirectory returns the local player history entries matching query
// (UID/nickname/former-name substring or IP prefix), newest first.
func (m *Manager) PlayerDirectory(query string) []PlayerHistoryEntry {
	if m.history == nil {
		return []PlayerHistoryEntry{}
	}
	entries := m.history.search(query, playerHistorySearchLimit)
	if entries == nil {
		return []PlayerHistoryEntry{}
	}
	return entries
}

// ClearPlayerDirectory empties the local player history directory and file.
func (m *Manager) ClearPlayerDirectory() error {
	if m.history == nil {
		return nil
	}
	if err := m.history.clear(); err != nil {
		return err
	}
	m.emit("设置", "已清空玩家档案历史")
	return nil
}
