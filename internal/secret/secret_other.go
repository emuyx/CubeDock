//go:build !windows

// Package secret stores credentials protected by the operating system.
package secret

import (
	"errors"
	"fmt"
	"os"

	"github.com/emuyx/cubedock/internal/fileutil"
)

// Description explains where the secret is kept.
func Description() string { return "0600 文件（仅当前用户可读写）" }

// Save writes value with owner-only permissions.
func Save(path, value string) error {
	return fileutil.Replace(path, []byte(value), 0o600)
}

// Load returns a saved value; a missing file yields an empty string.
func Load(path string) (string, error) {
	raw, err := readOwnerFile(path)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func readOwnerFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Tighten permissions on load: a restored/older/planted file with group or
	// world access must not stay world-readable while in use.
	if info.Mode().Perm()&0o077 != 0 {
		if chmodErr := os.Chmod(path, 0o600); chmodErr != nil {
			return nil, fmt.Errorf("凭据文件权限过宽且无法收紧: %w", chmodErr)
		}
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}
