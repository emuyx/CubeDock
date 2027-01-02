package core

import (
	"context"
	"fmt"
	"strings"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/netease"
)

type socialAccountClient struct {
	token  string
	client *netease.Client
}

// dropSocialClient invalidates the cached account social client. Room
// authentication can replace the account token/seed, so a cached client from
// before the room must not be reused after the room stops.
func (m *Manager) dropSocialClient(index int) {
	m.socialMu.Lock()
	m.socialGen++
	delete(m.socialClients, index)
	m.socialMu.Unlock()
}

// socialAdminFor returns the account-level social client. A running room's
// authenticated session is reused; otherwise the stored token is PE
// authenticated once and cached until the token changes.
func (m *Manager) socialAdminFor(ctx context.Context, index int) (netease.SocialAdmin, error) {
	m.mu.Lock()
	if session, ok := m.rooms.friendSessions[index]; ok && session.social != nil {
		if admin, ok := session.social.(netease.SocialAdmin); ok {
			m.mu.Unlock()
			return admin, nil
		}
	}
	if index < 0 || index >= len(m.tokens) {
		m.mu.Unlock()
		return nil, fmt.Errorf("账号序号无效")
	}
	token := strings.TrimSpace(m.tokens[index])
	method := netease.AuthInterop
	if record := m.accounts[index]; record.AuthMethod != "" {
		parsed, err := netease.ParseAuthMethod(record.AuthMethod)
		if err != nil {
			m.mu.Unlock()
			return nil, err
		}
		method = parsed
	}
	m.mu.Unlock()
	if token == "" {
		return nil, fmt.Errorf("账号没有可用会话，请重新登录")
	}

	m.socialMu.Lock()
	gen := m.socialGen
	if cached, ok := m.socialClients[index]; ok && cached.token == token {
		client := cached.client
		m.socialMu.Unlock()
		return client, nil
	}
	m.socialMu.Unlock()

	// OpenSocial performs network authentication; keep socialMu free so room
	// shutdown (dropSocialClient) is never blocked behind it.
	client, err := auth.OpenSocial(ctx, method, token)
	if err != nil {
		return nil, err
	}

	m.socialMu.Lock()
	if m.socialGen == gen {
		if m.socialClients == nil {
			m.socialClients = make(map[int]socialAccountClient)
		}
		m.socialClients[index] = socialAccountClient{token: token, client: client}
	}
	m.socialMu.Unlock()
	return client, nil
}

// SocialFriends lists the account friends and refreshes their online flags.
func (m *Manager) SocialFriends(ctx context.Context, index int) ([]netease.Friend, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return nil, err
	}
	friends, err := admin.FriendsDetailed(ctx)
	if err != nil {
		m.warn("社交", fmt.Sprintf("账号 %d 读取好友列表失败：%s", index+1, err.Error()))
		return nil, err
	}
	uids := make([]uint64, 0, len(friends))
	for _, friend := range friends {
		if friend.UID != 0 {
			uids = append(uids, friend.UID)
		}
	}
	if len(uids) == 0 {
		return friends, nil
	}
	status, err := admin.OnlineStatus(ctx, uids)
	if err != nil {
		return friends, nil
	}
	for i := range friends {
		if online, ok := status[friends[i].UID]; ok {
			friends[i].Online = online
		} else if online, ok := status[friends[i].PEUID]; ok {
			friends[i].Online = online
		}
	}
	return friends, nil
}

// SocialSearchFriends searches players that can be added as friends.
func (m *Manager) SocialSearchFriends(ctx context.Context, index int, text, roleID string) ([]netease.Friend, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return nil, err
	}
	return admin.SearchFriends(ctx, text, roleID)
}

// SocialAddFriend sends a friend request from the account.
func (m *Manager) SocialAddFriend(ctx context.Context, index int, uid uint64, comment string) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	if strings.TrimSpace(comment) == "" {
		comment = "CubeDock"
	}
	if err := admin.AddFriend(ctx, uid, comment); err != nil {
		m.warn("社交", fmt.Sprintf("账号 %d 发送好友申请失败：%s", index+1, err.Error()))
		return err
	}
	m.emit("社交", fmt.Sprintf("账号 %d 已发送好友申请（UID %d）", index+1, uid))
	return nil
}

// SocialDeleteFriend removes one friend.
func (m *Manager) SocialDeleteFriend(ctx context.Context, index int, uid uint64) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	if err := admin.DeleteFriend(ctx, uid); err != nil {
		m.warn("社交", fmt.Sprintf("账号 %d 删除好友失败：%s", index+1, err.Error()))
		return err
	}
	m.emit("社交", fmt.Sprintf("账号 %d 已删除好友（UID %d）", index+1, uid))
	return nil
}

// SocialMarkFriend updates a friend remark.
func (m *Manager) SocialMarkFriend(ctx context.Context, index int, uid uint64, mark string) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	if err := admin.MarkFriend(ctx, uid, mark); err != nil {
		m.warn("社交", fmt.Sprintf("账号 %d 设置好友备注失败：%s", index+1, err.Error()))
		return err
	}
	return nil
}

// SocialFriendGroups lists the account's friend groups.
func (m *Manager) SocialFriendGroups(ctx context.Context, index int) ([]netease.FriendGroup, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return nil, err
	}
	return admin.FriendGroups(ctx)
}

// SocialAddFriendGroup creates a friend group.
func (m *Manager) SocialAddFriendGroup(ctx context.Context, index int, name string) (uint64, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return 0, err
	}
	return admin.AddFriendGroup(ctx, name)
}

// SocialEditFriendGroup renames a group and moves friends in/out.
func (m *Manager) SocialEditFriendGroup(ctx context.Context, index int, groupID uint64, name string, addUIDs, removeUIDs []uint64) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	return admin.EditFriendGroup(ctx, groupID, name, addUIDs, removeUIDs)
}

// SocialDeleteFriendGroup removes a friend group.
func (m *Manager) SocialDeleteFriendGroup(ctx context.Context, index int, groupID uint64) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	return admin.DeleteFriendGroup(ctx, groupID)
}

// SocialSetSignature updates the account signature.
func (m *Manager) SocialSetSignature(ctx context.Context, index int, signature string) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	if err := admin.SetSignature(ctx, signature); err != nil {
		m.warn("社交", fmt.Sprintf("账号 %d 更新签名失败：%s", index+1, err.Error()))
		return err
	}
	return nil
}

// SocialSetAvatar updates the account head image.
func (m *Manager) SocialSetAvatar(ctx context.Context, index int, headImage string) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	if err := admin.SetAvatar(ctx, headImage); err != nil {
		m.warn("社交", fmt.Sprintf("账号 %d 更新头像失败：%s", index+1, err.Error()))
		return err
	}
	return nil
}

// SocialSetHeadFrame updates the account head-frame ID.
func (m *Manager) SocialSetHeadFrame(ctx context.Context, index int, frameID string) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	if err := admin.SetHeadFrame(ctx, frameID); err != nil {
		m.warn("社交", fmt.Sprintf("账号 %d 更新头像框失败：%s", index+1, err.Error()))
		return err
	}
	return nil
}

// SocialSetDataVisible toggles one profile visibility field.
func (m *Manager) SocialSetDataVisible(ctx context.Context, index, dataType int, visible bool) error {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return err
	}
	return admin.SetDataVisible(ctx, dataType, visible)
}

// SocialProfile reads the account's own profile.
func (m *Manager) SocialProfile(ctx context.Context, index int) (netease.SocialProfile, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return netease.SocialProfile{}, err
	}
	profile, err := admin.SocialProfile(ctx)
	if err == nil && strings.TrimSpace(profile.Name) != "" {
		// Keep the dashboard account level/avatar in sync with the live profile.
		_ = m.UpdateAccountProfile(index, profile.Name, profile.UID, profile.Level, profile.AvatarURL, "")
	}
	return profile, err
}
