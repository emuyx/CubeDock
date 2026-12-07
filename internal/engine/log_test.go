package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingLogRotatesAndKeepsBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cubedock.log")
	writer, err := newRotatingLog(path, 200, 2)
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 8; index++ {
		if _, err := writer.Write([]byte(strings.Repeat("x", 120) + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{path, path + ".1", path + ".2"} {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("%s is empty", name)
		}
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Fatalf("unexpected extra backup: %v", err)
	}
}

func TestRotatingLogRotatesExistingOversizedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cubedock.log")
	if err := os.WriteFile(path, []byte(strings.Repeat("y", 300)), 0600); err != nil {
		t.Fatal(err)
	}
	writer, err := newRotatingLog(path, 200, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path + ".1")
	if err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if info.Size() != 300 {
		t.Fatalf("backup size = %d, want 300", info.Size())
	}
	current, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if current.Size() != 0 {
		t.Fatalf("current log size = %d, want 0", current.Size())
	}
}
