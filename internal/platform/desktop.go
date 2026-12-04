package platform

import (
	"errors"
	"os/exec"
	"runtime"

	"github.com/emuyx/cubedock/internal/secret"
	"github.com/emuyx/cubedock/internal/session"
)

// DesktopSecret uses the OS-provided secret store: DPAPI on Windows and an
// owner-only file on other desktop platforms.
type DesktopSecret struct{}

// Save seals value into path.
func (DesktopSecret) Save(path, value string) error { return secret.Save(path, value) }

// Load reads a value written by Save.
func (DesktopSecret) Load(path string) (string, error) { return secret.Load(path) }

// Description explains where the secret is kept.
func (DesktopSecret) Description() string { return secret.Description() }

// DesktopLocker uses the process-scoped file lock shared with other CubeDock
// instances. Dir is optional and mainly useful for tests; empty means the
// per-user session directory.
type DesktopLocker struct {
	Dir string
}

// Claim takes the lease for token.
func (l DesktopLocker) Claim(token string) (Lease, error) {
	var (
		lease *session.Lease
		err   error
	)
	if l.Dir != "" {
		lease, err = session.ClaimIn(l.Dir, token)
	} else {
		lease, err = session.Claim(token)
	}
	if err != nil {
		return nil, err
	}
	return lease, nil
}

// DesktopOpener opens URLs with the platform's default handler.
type DesktopOpener struct{}

// OpenURL opens address in the default browser.
func (DesktopOpener) OpenURL(address string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address).Start()
	case "darwin":
		return exec.Command("open", address).Start()
	case "android":
		return errors.New("Android 宿主应注入 Intent opener")
	default:
		return exec.Command("xdg-open", address).Start()
	}
}
