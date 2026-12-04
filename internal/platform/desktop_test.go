package platform

import (
	"path/filepath"
	"testing"
)

func TestDesktopSecretRoundTrip(t *testing.T) {
	store := DesktopSecret{}
	path := filepath.Join(t.TempDir(), "secret.dat")
	if err := store.Save(path, "token-value"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != "token-value" {
		t.Fatalf("Load = %q, want token-value", got)
	}
	if store.Description() == "" {
		t.Fatal("Description is empty")
	}
}

func TestDesktopLockerClaimsAndReleases(t *testing.T) {
	locker := DesktopLocker{Dir: t.TempDir()}
	first, err := locker.Claim("account-token")
	if err != nil {
		t.Fatalf("first Claim: %v", err)
	}
	if _, err := locker.Claim("account-token"); err == nil {
		t.Fatal("second Claim succeeded while first lease was held")
	}
	first.Release()
	second, err := locker.Claim("account-token")
	if err != nil {
		t.Fatalf("Claim after Release: %v", err)
	}
	second.Release()
}
