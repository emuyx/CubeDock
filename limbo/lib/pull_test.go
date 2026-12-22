package lib

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
