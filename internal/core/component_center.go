package core

import (
	"context"
	"fmt"

	"github.com/emuyx/cubedock/internal/netease"
)

// AccountComponents lists the components owned by one account. It reuses the
// account's PE/social session and never returns tokens or account identifiers.
func (m *Manager) AccountComponents(ctx context.Context, index int) ([]netease.Component, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return nil, err
	}
	client, ok := admin.(*netease.Client)
	if !ok {
		return nil, fmt.Errorf("当前账号客户端不支持组件中心")
	}
	return client.OwnedComponents(ctx)
}
