package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/limboruntime"
)

// pullResourcePacks logs into the backend server as a bot and downloads
// unencrypted resource packs in-process. It is shared by automatic pulls and
// the console refresh action.
func (m *Manager) pullResourcePacks(ctx context.Context, profile config.Profile, name, uid string) (string, error) {
	packsDir, err := EnsureLimboPacksDir(m.dir, profile)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(name) == "" {
		name = "CubeDockPackBot"
	}
	if strings.TrimSpace(uid) == "" {
		uid = "1000000000"
	}
	result, err := limboruntime.PullWithDialer(ctx, profile.Upstream, packsDir, name, uid, "netease-v8", managementPPv2Dialer(profile))
	if err != nil {
		return "", fmt.Errorf("拉取资源包失败: %w", err)
	}
	summary, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	return string(summary), nil
}
