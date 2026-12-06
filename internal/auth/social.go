package auth

import (
	"context"
	"fmt"

	"github.com/emuyx/cubedock/internal/netease"
)

// OpenSocial authenticates the stored session and returns a client that can
// call the account-level social APIs without creating a room. The returned
// client supports /authentication/reconnect through its CredentialSource.
func OpenSocial(ctx context.Context, method netease.AuthMethod, token string) (*netease.Client, error) {
	session, err := unwrapToken(token)
	if err != nil {
		return nil, err
	}
	client, err := netease.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("初始化网易社交客户端失败: %w", err)
	}
	if err := client.AuthenticateFor(ctx, method, session); err != nil {
		return nil, fmt.Errorf("网易账号验证失败: %w", err)
	}
	return client, nil
}
