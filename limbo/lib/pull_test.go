package lib

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/resource"
)

func TestSafeLogStripsControlCharacters(t *testing.T) {
	got := safeLog("1.0.0\nFORGED\t\x00\r")
	if got != "1.0.0FORGED" {
		t.Fatalf("safeLog = %q", got)
	}
	if got := safeLog("1.21.130.0"); got != "1.21.130.0" {
		t.Fatalf("normal value changed: %q", got)
	}
}

func TestSafePackFileNameBlocksTraversal(t *testing.T) {
	const id = "00000000-0000-0000-0000-000000000001"
	cases := map[string]string{
		"1.21.130.0":             "1.21.130.0",
		"../../evil":             "_.._evil",
		`..\..\evil`:             "_.._evil",
		"/abs/path":              "_abs_path",
		"1.0\n2.0":               "1.0_2.0",
		"...":                    "0",
		strings.Repeat("a", 100): strings.Repeat("a", 64),
		"":                       "0",
	}
	for version, want := range cases {
		got := safePackFileName(id, version)
		if got != id+"_"+want+".mcpack" {
			t.Fatalf("safePackFileName(%q) = %q", version, got)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Fatalf("unsafe separator in %q", got)
		}
	}
	dir := t.TempDir()
	target, err := packTargetPath(dir, id, "../../evil")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(target) != filepath.Clean(dir) {
		t.Fatalf("target escaped dir: %q", target)
	}
}

func TestFileMatchesData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pack.mcpack")
	data := []byte("pack-content")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if !fileMatchesData(path, data) {
		t.Fatal("identical file did not match")
	}
	if fileMatchesData(path, []byte("pack-content-longer")) {
		t.Fatal("different-length file matched")
	}
	if fileMatchesData(path, []byte("pack-contend")) {
		t.Fatal("different-content file matched")
	}
	if fileMatchesData(filepath.Join(dir, "missing"), data) {
		t.Fatal("missing file matched")
	}
}

// testResourcePack builds a minimal valid .mcpack in memory and returns both
// the parsed pack and its raw zip bytes.
func testResourcePack(t *testing.T, id string) (*resource.Pack, []byte) {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entry, err := writer.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf(`{"format_version":2,"header":{"name":"Test Pack","description":"","uuid":"%s","version":[1,0,0],"min_engine_version":[1,21,130]},"modules":[{"uuid":"bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb","description":"","type":"resources","version":[1,0,0]}]}`, id)
	if _, err := entry.Write([]byte(manifest)); err != nil {
		t.Fatal(err)
	}
	payload, err := writer.Create("data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payload.Write([]byte("payload-" + id)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	pack, err := resource.Read(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return pack, raw
}

// T6: a reader that returns fewer bytes than advertised is a short read and
// must be rejected instead of yielding a zero-padded pack.
func TestReadPackBytesRejectsShortRead(t *testing.T) {
	full := []byte("0123456789")
	data, err := readPackBytes(bytes.NewReader(full), len(full))
	if err != nil || !bytes.Equal(data, full) {
		t.Fatalf("full read = %q, %v", data, err)
	}
	if _, err := readPackBytes(bytes.NewReader(full), len(full)+4); err == nil || !strings.Contains(err.Error(), "短读") {
		t.Fatalf("EOF short read accepted: %v", err)
	}
	if _, err := readPackBytes(shortReader{}, 8); err == nil || !strings.Contains(err.Error(), "短读") {
		t.Fatalf("silent short read accepted: %v", err)
	}
}

type shortReader struct{}

func (shortReader) ReadAt([]byte, int64) (int, error) { return 3, nil }

// T4: saving over an existing pack replaces it with the new content without
// going through a delete-then-rename window.
func TestSavePulledPacksReplacesExistingPack(t *testing.T) {
	dir := t.TempDir()
	const id = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	pack, raw := testResourcePack(t, id)
	target := filepath.Join(dir, id+"_1.0.0.mcpack")
	if err := os.WriteFile(target, []byte("old-pack-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved, skipped, err := savePulledPacks([]*resource.Pack{pack}, dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if saved != 1 || skipped != 0 {
		t.Fatalf("saved=%d skipped=%d, want 1/0", saved, skipped)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatal("existing pack was not replaced with the new content")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".pack-") {
			t.Fatalf("temporary pull file left behind: %s", entry.Name())
		}
	}
}

// barrierDialer blocks every dial until two operations are dialing at the
// same time, proving that pulls for different profiles are not serialized.
type barrierDialer struct {
	entered atomic.Int32
	both    chan struct{}
	once    sync.Once
}

func (d *barrierDialer) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	if d.entered.Add(1) == 2 {
		d.once.Do(func() { close(d.both) })
	}
	select {
	case <-d.both:
		return nil, errors.New("barrier dialer stop")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// T2: two pack pulls can be in flight at the same time; they must not be
// serialized behind a process-wide pull lock.
func TestPullOperationsRunConcurrently(t *testing.T) {
	dialer := &barrierDialer{both: make(chan struct{})}
	dirs := []string{t.TempDir(), t.TempDir()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	errs := make(chan error, 2)
	for i := range dirs {
		go func(dir string) {
			_, err := PullWithDialer(ctx, "127.0.0.1:19132", dir, "bot", "1000000000", "netease-v8", dialer)
			errs <- err
		}(dirs[i])
	}
	select {
	case <-dialer.both:
	case <-ctx.Done():
		t.Fatal("second pull did not reach the dialer while the first was in flight (serialized by a global lock)")
	}
	for i := 0; i < 2; i++ {
		select {
		case <-errs:
		case <-ctx.Done():
			t.Fatal("pull operation did not finish")
		}
	}
}
