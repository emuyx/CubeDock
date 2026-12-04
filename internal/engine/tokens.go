package engine

import (
	"fmt"
	"path/filepath"

	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/platform"
)

// LoadTokens reads the protected token file. Bootstrap is only used when the
// file is empty; a bootstrap value is written to the protected file so account
// metadata and tokens stay in sync.
func LoadTokens(dir string, secrets platform.SecretStore, bootstrap string) ([]string, error) {
	if secrets == nil {
		return nil, fmt.Errorf("engine: secret store is required")
	}
	path := filepath.Join(dir, "room-tokens.dat")
	stored, err := secrets.Load(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取房间会话，请检查当前用户权限或重新登录: %w", err)
	}
	tokens := core.ParseTokens(stored)
	if len(tokens) == 0 {
		tokens = core.ParseTokens(bootstrap)
		if len(tokens) > 0 {
			if err := secrets.Save(path, core.FormatTokens(tokens)); err != nil {
				return nil, fmt.Errorf("保存引导会话失败: %w", err)
			}
		}
	}
	return tokens, nil
}
