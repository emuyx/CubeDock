package core

import (
	"context"
	"fmt"

	"github.com/emuyx/cubedock/internal/netease"
)

// componentClient resolves the account's PE/social session for component-center
// requests. Read-only metadata is public, but NetEase still requires a signed
// account request.
func (m *Manager) componentClient(ctx context.Context, index int) (*netease.Client, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return nil, err
	}
	client, ok := admin.(*netease.Client)
	if !ok {
		return nil, fmt.Errorf("当前账号客户端不支持组件中心")
	}
	return client, nil
}

// AccountComponents lists the components owned by one account. The list is a
// convenience/"favorites" source for the room component picker; room components
// do not require ownership.
func (m *Manager) AccountComponents(ctx context.Context, index int) ([]netease.Component, error) {
	client, err := m.componentClient(ctx, index)
	if err != nil {
		return nil, err
	}
	return client.OwnedComponents(ctx)
}

// ComponentSearch performs a read-only component-center search.
func (m *Manager) ComponentSearch(ctx context.Context, index int, query netease.ComponentQuery) (netease.ComponentSearchResult, error) {
	client, err := m.componentClient(ctx, index)
	if err != nil {
		return netease.ComponentSearchResult{}, err
	}
	return client.SearchComponents(ctx, query)
}

// ComponentDetails resolves names/metadata for item ids configured on a room
// profile. Ownership is not required.
func (m *Manager) ComponentDetails(ctx context.Context, index int, itemIDs []string) ([]netease.Component, error) {
	client, err := m.componentClient(ctx, index)
	if err != nil {
		return nil, err
	}
	return client.ComponentDetails(ctx, itemIDs)
}

// ComponentDevelopers searches component-center developers.
func (m *Manager) ComponentDevelopers(ctx context.Context, index int, keyword string, offset, length int) (netease.ComponentDeveloperResult, error) {
	client, err := m.componentClient(ctx, index)
	if err != nil {
		return netease.ComponentDeveloperResult{}, err
	}
	return client.SearchDevelopers(ctx, keyword, offset, length)
}

// DeveloperComponents lists one developer's components.
func (m *Manager) DeveloperComponents(ctx context.Context, index int, developerID string, query netease.ComponentQuery) (netease.ComponentSearchResult, error) {
	client, err := m.componentClient(ctx, index)
	if err != nil {
		return netease.ComponentSearchResult{}, err
	}
	return client.DeveloperComponents(ctx, developerID, query)
}

// ClaimComponent claims a free component for the account. Paid items are
// rejected by the client before any purchase request is sent.
func (m *Manager) ClaimComponent(ctx context.Context, index int, itemID string) (netease.ComponentClaim, error) {
	client, err := m.componentClient(ctx, index)
	if err != nil {
		return netease.ComponentClaim{}, err
	}
	return client.ClaimFreeComponent(ctx, itemID)
}
