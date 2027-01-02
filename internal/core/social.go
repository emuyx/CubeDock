package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
)

// ErrRoomSocialUnavailable reports that a room's social session is not ready
// (the room is not running, or it has not finished authenticating yet). It is
// a transient state rather than a failed request, so the console treats it as
// an empty friend list instead of an error.
var ErrRoomSocialUnavailable = errors.New("房间未运行或社交会话不可用")

// InviteResult summarizes one room invite batch. Invited counts backend
// notices; Cards counts the private chat cards the official client renders.
type InviteResult struct {
	Invited     int      `json:"invited"`
	Whitelisted int      `json:"whitelisted"`
	Cards       int      `json:"cards"`
	Warnings    []string `json:"warnings,omitempty"`
}

type roomWhitelistHost interface {
	ExtendWhitelist(ctx context.Context, uids []uint32) error
	ShrinkWhitelist(ctx context.Context, uids []uint32) error
}

func (m *Manager) roomSocial(index int) (netease.Social, roomHost, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.rooms.friendSessions[index]
	if !ok || session.social == nil {
		return nil, nil, "", ErrRoomSocialUnavailable
	}
	host := m.rooms.hosts[index]
	runtime := m.rooms.runtimes[index]
	if host == nil || runtime == nil {
		return nil, nil, "", ErrRoomSocialUnavailable
	}
	return session.social, host, runtime.profile.ID, nil
}

// RoomFriends lists the account's friends for the room invite dialog.
func (m *Manager) RoomFriends(ctx context.Context, index int) ([]netease.Friend, error) {
	social, _, _, err := m.roomSocial(index)
	if err != nil {
		return nil, err
	}
	friends, err := social.Friends(ctx)
	if err != nil {
		m.warn("社交", fmt.Sprintf("房间 %d 读取好友列表失败：%s", index+1, err.Error()))
		return nil, err
	}
	return friends, nil
}

// InviteFriends sends the room invite notification. Friends-only rooms also
// add the invited UIDs (with the friend bit) to the TanLobby whitelist.
func (m *Manager) InviteFriends(ctx context.Context, index int, uids []uint64) (InviteResult, error) {
	var result InviteResult
	social, host, _, err := m.roomSocial(index)
	if err != nil {
		return result, err
	}
	cleaned := make([]uint64, 0, len(uids))
	seen := make(map[uint64]bool)
	for _, uid := range uids {
		uid &= 0x7fffffff
		if uid == 0 || seen[uid] {
			continue
		}
		seen[uid] = true
		cleaned = append(cleaned, uid)
	}
	if len(cleaned) == 0 {
		return result, fmt.Errorf("请选择要邀请的好友")
	}
	if len(cleaned) > 50 {
		return result, fmt.Errorf("一次最多邀请 50 位好友")
	}
	if err := social.SendLobbyInvite(ctx, cleaned, host.RoomID()); err != nil {
		m.warn("社交", fmt.Sprintf("房间 %d 邀请好友失败：%s", index+1, err.Error()))
		return result, err
	}
	result.Invited = len(cleaned)

	m.mu.Lock()
	runtime := m.rooms.runtimes[index]
	session := m.rooms.friendSessions[index]
	privacy := config.PrivacyEveryone
	profile := config.Profile{}
	if runtime != nil {
		profile = runtime.profile
		privacy = profile.EffectivePrivacy()
	}
	account := accountRecord{}
	if index >= 0 && index < len(m.accounts) {
		account = m.accounts[index]
	}
	players := 0
	if index >= 0 && index < len(m.status.Rooms) {
		players = m.status.Rooms[index].Players
	}
	m.mu.Unlock()

	ownerName := firstNonEmpty(account.Name, account.Label, account.Email, "CubeDock")
	card := netease.InviteCard{
		RoomID:      host.RoomID(),
		RoomName:    profile.RoomName,
		Slogan:      profile.RoomName,
		OwnerID:     session.uid,
		OwnerName:   ownerName,
		OwnerLevel:  account.Level,
		MaxPlayers:  profile.MaxPlayers,
		PlayerCount: players,
		LevelID:     "CubeDock",
		PrivacyType: int(privacy),
	}
	if session.chat == nil {
		result.Warnings = append(result.Warnings,
			"聊天连接未建立，已发送后端通知；官方客户端可能看不到邀请卡片")
	} else {
		var cardErrors int
		for _, uid := range cleaned {
			if err := session.chat.SendRoomInvite(ctx, uid, card); err != nil {
				cardErrors++
				continue
			}
			result.Cards++
			select {
			case <-ctx.Done():
			case <-time.After(60 * time.Millisecond):
			}
		}
		if cardErrors > 0 {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("%d 位好友的聊天邀请卡片发送失败", cardErrors))
		}
	}
	// The official client extends the whitelist only for invited-only rooms
	// (privacy 2). Friends-only rooms do not need explicit UIDs.
	if privacy != config.PrivacyInvited {
		return result, nil
	}
	whitelistHost, ok := host.(roomWhitelistHost)
	if !ok {
		return result, fmt.Errorf("邀请已发送，但当前房间不支持好友白名单")
	}
	whitelist := make([]uint32, 0, len(cleaned))
	for _, uid := range cleaned {
		whitelist = append(whitelist, uint32(uid)|0x80000000)
	}
	if err := whitelistHost.ExtendWhitelist(ctx, whitelist); err != nil {
		return result, fmt.Errorf("邀请已发送，但加入好友白名单失败: %w", err)
	}
	result.Whitelisted = len(whitelist)
	m.emit("房间", fmt.Sprintf("房间 %d 已邀请 %d 位好友，并加入白名单", index+1, result.Invited))
	return result, nil
}

// RemoveRoomWhitelist removes invited friend UIDs from the room whitelist.
func (m *Manager) RemoveRoomWhitelist(ctx context.Context, index int, uids []uint64) error {
	_, host, _, err := m.roomSocial(index)
	if err != nil {
		return err
	}
	whitelistHost, ok := host.(roomWhitelistHost)
	if !ok {
		return fmt.Errorf("当前房间不支持好友白名单")
	}
	whitelist := make([]uint32, 0, len(uids))
	for _, uid := range uids {
		uid &= 0x7fffffff
		if uid == 0 {
			continue
		}
		whitelist = append(whitelist, uint32(uid)|0x80000000)
	}
	if len(whitelist) == 0 {
		return fmt.Errorf("请选择要移出的好友")
	}
	return whitelistHost.ShrinkWhitelist(ctx, whitelist)
}
