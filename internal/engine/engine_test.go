package engine

import (
	"reflect"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/platform"
)

func TestLoadTokensBootstrapAndReload(t *testing.T) {
	dir := t.TempDir()
	store := platform.DesktopSecret{}
	bootstrap := core.FormatTokens([]string{"token-a", "token-b"})

	tokens, err := LoadTokens(dir, store, bootstrap)
	if err != nil {
		t.Fatalf("LoadTokens bootstrap: %v", err)
	}
	if want := []string{"token-a", "token-b"}; !reflect.DeepEqual(tokens, want) {
		t.Fatalf("LoadTokens = %v, want %v", tokens, want)
	}

	reloaded, err := LoadTokens(dir, store, "")
	if err != nil {
		t.Fatalf("LoadTokens reload: %v", err)
	}
	if !reflect.DeepEqual(reloaded, tokens) {
		t.Fatalf("reloaded tokens = %v, want %v", reloaded, tokens)
	}
}

func TestNewStartsAndStops(t *testing.T) {
	dir := t.TempDir()
	eng, err := New(Options{DataDir: dir, Config: config.Defaults()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if eng.Snapshot().Phase == "" {
		t.Fatal("Snapshot phase is empty")
	}
	if eng.Dir() != dir {
		t.Fatalf("Dir = %q, want %q", eng.Dir(), dir)
	}
	eng.Shutdown(2 * time.Second)
	if err := eng.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
