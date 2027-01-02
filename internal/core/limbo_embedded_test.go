package core

import (
	"archive/zip"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
)

const embeddedTestPackManifest = `{
  "format_version": 2,
  "header": {
    "description": "CubeDock embedded limbo test pack",
    "name": "CubeDock embedded limbo test pack",
    "uuid": "11111111-2222-3333-4444-555555555555",
    "version": [1, 0, 0],
    "min_engine_version": [1, 21, 0]
  },
  "modules": [
    {
      "type": "resources",
      "uuid": "66666666-7777-8888-9999-000000000000",
      "version": [1, 0, 0]
    }
  ]
}`

func writeEmbeddedTestPack(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("manifest.json")
	if err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte(embeddedTestPackManifest)); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func freeLimboAddress(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := conn.LocalAddr().String()
	_ = conn.Close()
	return address
}

func TestStartLimboEmbedded(t *testing.T) {
	dir := t.TempDir()
	packs := filepath.Join(dir, "packs")
	if err := os.MkdirAll(packs, 0700); err != nil {
		t.Fatal(err)
	}
	writeEmbeddedTestPack(t, filepath.Join(packs, "test.mcpack"))

	profile := config.Defaults().Profiles[0]
	profile.ConnectionMode = config.ConnectionTransfer
	profile.LimboUpstream = freeLimboAddress(t)
	profile.LimboPacksDir = packs
	profile.Upstream = "127.0.0.1:19132"

	process, err := startLimboEmbedded(dir, profile, nil, nil)
	if err != nil {
		t.Fatalf("startLimboEmbedded: %v", err)
	}
	reloader, ok := process.(interface {
		ReloadPacks(dir string) (int, error)
	})
	if !ok {
		t.Fatal("embedded limbo does not support ReloadPacks")
	}
	if count, reloadErr := reloader.ReloadPacks(packs); reloadErr != nil || count != 1 {
		t.Fatalf("ReloadPacks = %d, %v", count, reloadErr)
	}
	process.Stop()
	select {
	case <-process.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("embedded limbo did not stop")
	}
}

// S3: the profile's transfer targets are mapped into the limbo form targets.
func TestLimboFormTargetsMapping(t *testing.T) {
	profile := config.DefaultProfile()
	profile.TransferTargets = []config.TransferTarget{
		{Name: "生存服", Address: "203.0.113.5:19140", Note: "主推"},
		{Name: "创造服", Address: "203.0.113.6:19141"},
	}
	targets := limboFormTargets(profile)
	if len(targets) != 2 || targets[0].Name != "生存服" || targets[0].Address != "203.0.113.5:19140" ||
		targets[1].Name != "创造服" || targets[1].Address != "203.0.113.6:19141" {
		t.Fatalf("targets = %+v", targets)
	}
	if got := limboFormTargets(config.DefaultProfile()); len(got) != 0 {
		t.Fatalf("default targets = %+v", got)
	}
}
