// Package platform defines the host-dependent operations CubeDock needs.
//
// The engine and desktop entry point depend on these interfaces instead of
// calling OS-specific code directly. Desktop implementations live in this
// package; a future Android host can provide Keystore, Intent and foreground
// service implementations without changing the engine.
package platform

// Paths describes the host-specific directories used by an engine instance.
type Paths struct {
	DataDir  string // config.json, accounts.json, tokens and device identity
	LogDir   string
	PackRoot string
}

// SecretStore protects small credential files (tokens, device keys, passwords).
type SecretStore interface {
	Save(path, value string) error
	Load(path string) (string, error)
	Description() string
}

// Lease is an exclusive claim on one account token.
type Lease interface {
	Release()
}

// Locker prevents two CubeDock instances from running the same account.
type Locker interface {
	Claim(token string) (Lease, error)
}

// Opener opens a URL in the host UI (browser on desktop, Intent on Android).
type Opener interface {
	OpenURL(url string) error
}
