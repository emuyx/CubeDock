package netease

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// Friend is one entry from the account's friend list.
type Friend struct {
	// UID is the raw friend-list UID. It may carry the PC high bit (bit 31).
	UID uint64 `json:"uid,string"`
	// PEUID is the low-31-bit PE/TanLobby UID used for player matching,
	// whitelists and chat targets.
	PEUID     uint64 `json:"pe_uid,string"`
	Name      string `json:"name"`
	Mark      string `json:"mark,omitempty"`
	GroupID   uint64 `json:"group_id,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Online    bool   `json:"online"`
}

// FriendGroup is one account friend group.
type FriendGroup struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// Social is the account-level social surface used by the room console.
type Social interface {
	Friends(ctx context.Context) ([]Friend, error)
	SendLobbyInvite(ctx context.Context, inviteUIDs []uint64, roomID uint32) error
	AddFriend(ctx context.Context, uid uint64, comment string) error
}

// SocialProfile is the editable/readable part of the account profile.
type SocialProfile struct {
	Name        string          `json:"name"`
	UID         string          `json:"uid"`
	Level       int             `json:"level"`
	Signature   string          `json:"signature"`
	AvatarURL   string          `json:"avatar_url,omitempty"`
	HeadImage   string          `json:"head_image,omitempty"`
	FrameID     string          `json:"frame_id,omitempty"`
	DataVisible map[string]bool `json:"data_visible,omitempty"`
}

// SocialAdmin is the fuller account-level friend/profile surface. *Client
// implements it; room sessions expose it through their Social value.
type SocialAdmin interface {
	Social
	SocialProfile(ctx context.Context) (SocialProfile, error)
	FriendsDetailed(ctx context.Context) ([]Friend, error)
	OnlineStatus(ctx context.Context, uids []uint64) (map[uint64]bool, error)
	DeleteFriend(ctx context.Context, uid uint64) error
	MarkFriend(ctx context.Context, uid uint64, mark string) error
	SearchFriends(ctx context.Context, text, roleID string) ([]Friend, error)
	FriendGroups(ctx context.Context) ([]FriendGroup, error)
	AddFriendGroup(ctx context.Context, name string) (uint64, error)
	EditFriendGroup(ctx context.Context, groupID uint64, name string, addUIDs, removeUIDs []uint64) error
	DeleteFriendGroup(ctx context.Context, groupID uint64) error
	SetSignature(ctx context.Context, signature string) error
	SetAvatar(ctx context.Context, headImage string) error
	SetHeadFrame(ctx context.Context, frameID string) error
	SetDataVisible(ctx context.Context, dataType int, visible bool) error
}

type socialEnvelope struct {
	Code     int             `json:"code"`
	Message  string          `json:"message"`
	Total    flexibleInt     `json:"total"`
	Entity   json.RawMessage `json:"entity"`
	Entities json.RawMessage `json:"entities"`
}

func (c *Client) socialGateway() (string, error) {
	c.mu.RLock()
	gateway := strings.TrimSpace(c.g79.APIGatewayURL)
	c.mu.RUnlock()
	if gateway == "" {
		return "", fmt.Errorf("网易服务配置缺少 API 网关地址")
	}
	if err := validateServiceURL(gateway); err != nil {
		return "", fmt.Errorf("网易 API 网关无效: %w", err)
	}
	return strings.TrimRight(gateway, "/"), nil
}

// socialCall posts a signed JSON request and refreshes the session once on
// code 10/22. It returns the decoded envelope even for non-zero business codes;
// callers that want the usual error conversion use socialRequest.
func (c *Client) socialCall(ctx context.Context, gateway, path string, body []byte) (socialEnvelope, error) {
	var envelope socialEnvelope
	for attempt := 0; attempt < 2; attempt++ {
		c.mu.RLock()
		creds := c.creds
		version := c.version
		c.mu.RUnlock()
		if strings.TrimSpace(creds.Token) == "" || strings.TrimSpace(creds.UserID) == "" {
			return envelope, fmt.Errorf("账号尚未完成 PE 认证")
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, gateway+path, bytes.NewReader(body))
		if err != nil {
			return envelope, err
		}
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
		request.Header.Set("User-Agent", "libhttpclient/1.0.0.0")
		request.Header.Set("Accept-Encoding", "gzip")
		request.Header.Set("user-id", creds.UserID)
		request.Header.Set("user-token", DynamicToken(creds.Token, path, body, false))
		response, err := c.HTTP.Do(request)
		if err != nil {
			return envelope, fmt.Errorf("网易社交接口连接失败: %w", err)
		}
		raw, readErr := readHTTPBody(response)
		response.Body.Close()
		if readErr != nil {
			return envelope, readErr
		}
		if response.StatusCode != http.StatusOK {
			return envelope, fmt.Errorf("网易社交接口返回 HTTP %d", response.StatusCode)
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return envelope, fmt.Errorf("解析网易社交接口响应失败: %w", err)
		}
		if (envelope.Code == 10 || envelope.Code == 22) && attempt == 0 {
			if err := c.refreshIfVersion(ctx, version); err != nil {
				return envelope, fmt.Errorf("%w: %w", ErrSessionRefresh, err)
			}
			continue
		}
		break
	}
	return envelope, nil
}

// socialRequest wraps socialCall and turns a non-zero business code into an
// error.
func (c *Client) socialRequest(ctx context.Context, gateway, path string, body []byte) (socialEnvelope, error) {
	envelope, err := c.socialCall(ctx, gateway, path, body)
	if err != nil {
		return envelope, err
	}
	if envelope.Code != 0 {
		message := strings.TrimSpace(envelope.Message)
		if message == "" {
			message = fmt.Sprintf("code %d", envelope.Code)
		}
		return envelope, fmt.Errorf("网易社交接口失败: %s", message)
	}
	return envelope, nil
}

// Friends reads and normalizes the account's friend list. The chat path uses
// /user-allfriends ({"entities":[{...}]}); the lobby UI uses the cheaper
// /user-allfriends-with-detail flat encoding. Try both so one API shape change
// does not silently produce an empty list.
func (c *Client) Friends(ctx context.Context) ([]Friend, error) {
	gateway, err := c.socialGateway()
	if err != nil {
		return nil, err
	}
	body := []byte(`{"with_game_state":true,"with_dynamic_head_img":1}`)
	envelope, firstErr := c.socialRequest(ctx, gateway, "/user-allfriends", body)
	firstValidEmpty := false
	if firstErr == nil {
		if friends, ok, parseErr := parseFriendEntities(envelope.Entities); ok {
			if len(friends) > 0 {
				return friends, nil
			}
			firstValidEmpty = true
		} else if parseErr != nil {
			firstErr = parseErr
		}
	}

	if firstErr != nil && (errors.Is(firstErr, ErrSessionRefresh) || errors.Is(firstErr, ErrSessionExpired)) {
		return nil, fmt.Errorf("好友列表读取失败（%w）", firstErr)
	}

	detail, detailErr := c.socialRequest(ctx, gateway, "/user-allfriends-with-detail", []byte("{}"))
	if detailErr != nil {
		if firstValidEmpty {
			return []Friend{}, nil
		}
		return nil, fmt.Errorf("好友列表读取失败（%v；%v）", firstErr, detailErr)
	}
	friends, parseErr := parseFriendFlat(detail.Entity)
	if parseErr != nil {
		if firstValidEmpty {
			return []Friend{}, nil
		}
		return nil, fmt.Errorf("好友列表解析失败（%v；%v）", firstErr, parseErr)
	}
	return friends, nil
}

// FriendsDetailed prefers the full flat friend list used by the official
// console. It carries mark and group_id, which the chat-oriented entities
// encoding may omit.
func (c *Client) FriendsDetailed(ctx context.Context) ([]Friend, error) {
	gateway, err := c.socialGateway()
	if err != nil {
		return nil, err
	}
	detail, err := c.socialRequest(ctx, gateway, "/user-allfriends-with-detail", []byte("{}"))
	if err == nil {
		if friends, parseErr := parseFriendFlat(detail.Entity); parseErr == nil {
			return friends, nil
		}
	}
	return c.Friends(ctx)
}

func parseFriendEntities(raw json.RawMessage) ([]Friend, bool, error) {
	if len(raw) == 0 {
		return nil, false, fmt.Errorf("好友列表响应缺少 entities")
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, false, fmt.Errorf("好友列表 entities 不是对象数组: %w", err)
	}
	friends := make([]Friend, 0, len(rows))
	seen := make(map[uint64]bool)
	for _, record := range rows {
		friend, ok := friendFromRecord(record)
		if !ok || seen[friend.UID] {
			continue
		}
		seen[friend.UID] = true
		friends = append(friends, friend)
	}
	sortFriends(friends)
	return friends, true, nil
}

func parseFriendFlat(raw json.RawMessage) ([]Friend, error) {
	var flat []any
	if len(raw) == 0 || json.Unmarshal(raw, &flat) != nil || len(flat) < 2 {
		return nil, fmt.Errorf("好友列表 entity 不是扁平数组")
	}
	keyCount := int(asUint64(flat[0]))
	if keyCount <= 0 || keyCount+1 > len(flat) {
		return nil, fmt.Errorf("好友列表扁平数组 key 数量无效（%d/%d）", keyCount, len(flat))
	}
	keys := make([]string, keyCount)
	for index := 0; index < keyCount; index++ {
		keys[index] = fmt.Sprint(flat[index+1])
	}
	rows := flat[1+keyCount:]
	friends := make([]Friend, 0, len(rows)/keyCount)
	seen := make(map[uint64]bool)
	for start := 0; start+keyCount <= len(rows); start += keyCount {
		record := make(map[string]any, keyCount)
		for index := 0; index < keyCount; index++ {
			record[keys[index]] = rows[start+index]
		}
		friend, ok := friendFromRecord(record)
		if !ok || seen[friend.UID] {
			continue
		}
		seen[friend.UID] = true
		friends = append(friends, friend)
	}
	sortFriends(friends)
	return friends, nil
}

func friendFromRecord(record map[string]any) (Friend, bool) {
	uid := asUint64(record["uid"])
	if uid == 0 {
		uid = asUint64(record["fid"])
	}
	if uid == 0 {
		return Friend{}, false
	}
	peUID := neteasePEUID(uid)
	name := firstNonEmpty(
		socialText(record["nickname"]),
		socialText(record["name"]),
		socialText(record["remark"]),
	)
	avatar := firstNonEmpty(
		socialText(record["headImage"]),
		socialText(record["head_image"]),
		socialText(record["head_img"]),
		socialText(record["avatar"]),
		socialText(record["avatar_url"]),
	)
	online := asUint64(record["online_pcpe"]) != 0 && asUint64(record["online_type"]) != 2
	return Friend{
		UID:       uid,
		PEUID:     peUID,
		Name:      strings.TrimSpace(name),
		Mark:      strings.TrimSpace(socialText(record["mark"])),
		GroupID:   asUint64(record["group_id"]),
		AvatarURL: strings.TrimSpace(avatar),
		Online:    online,
	}, true
}

// neteasePEUID maps a friend-list UID to the PE/TanLobby namespace. The PC
// client sets bit 31 on some friend/chat UIDs; TanLobby player IDs and chat
// targets use the low 31 bits.
func neteasePEUID(uid uint64) uint64 {
	if uid <= 0xffffffff {
		return uid & 0x7fffffff
	}
	return uid
}

func sortFriends(friends []Friend) {
	sort.SliceStable(friends, func(i, j int) bool {
		if friends[i].Online != friends[j].Online {
			return friends[i].Online
		}
		return friends[i].Name < friends[j].Name
	})
}

func socialText(value any) string {
	if value == nil {
		return ""
	}
	text := fmt.Sprint(value)
	if text == "<nil>" {
		return ""
	}
	return strings.TrimSpace(text)
}

func asUint64(value any) uint64 {
	switch item := value.(type) {
	case json.Number:
		if parsed, err := strconv.ParseUint(strings.TrimSpace(item.String()), 10, 64); err == nil {
			return parsed
		}
	case float64:
		if item > 0 {
			return uint64(item)
		}
	case string:
		if parsed, err := strconv.ParseUint(strings.TrimSpace(item), 10, 64); err == nil {
			return parsed
		}
	case bool:
		if item {
			return 1
		}
	}
	return 0
}

// AddFriend sends a NetEase friend request from this account to uid.
func (c *Client) AddFriend(ctx context.Context, uid uint64, comment string) error {
	if uid == 0 {
		return fmt.Errorf("请指定好友 UID")
	}
	gateway, err := c.socialGateway()
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"fid":        uid,
		"comment":    comment,
		"message":    "",
		"add_ui":     "CubeDock",
		"add_type":   5,
		"verify_msg": "",
	})
	if err != nil {
		return err
	}
	_, err = c.socialRequest(ctx, gateway, "/user-apply-friend/", body)
	return err
}

// SendLobbyInvite sends the NetEase room invite notification to the given
// friends. It does not modify the TanLobby whitelist; callers do that through
// the room host when the room is friends-only.
func (c *Client) SendLobbyInvite(ctx context.Context, inviteUIDs []uint64, roomID uint32) error {
	if len(inviteUIDs) == 0 {
		return fmt.Errorf("请选择要邀请的好友")
	}
	gateway, err := c.socialGateway()
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"invite_uids": inviteUIDs,
		"invite_type": 0,
		"room_id":     strconv.FormatUint(uint64(roomID), 10),
		"item_id":     "",
	})
	if err != nil {
		return err
	}
	_, err = c.socialRequest(ctx, gateway, "/send-lobby-invite-notice", body)
	return err
}

// socialPost posts one JSON body to an API-gateway social endpoint. The
// existing socialRequest handles code 10/22 refresh and error messages.
func (c *Client) socialPost(ctx context.Context, path string, body any) (socialEnvelope, error) {
	gateway, err := c.socialGateway()
	if err != nil {
		return socialEnvelope{}, err
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return socialEnvelope{}, err
	}
	return c.socialRequest(ctx, gateway, path, encoded)
}

// OnlineStatus returns the current online flag for each UID.
func (c *Client) OnlineStatus(ctx context.Context, uids []uint64) (map[uint64]bool, error) {
	result := make(map[uint64]bool, len(uids))
	if len(uids) == 0 {
		return result, nil
	}
	envelope, err := c.socialPost(ctx, "/user-online-status", map[string]any{"uids": uids})
	if err != nil {
		return result, err
	}
	var rows []map[string]any
	if len(envelope.Entities) > 0 {
		if err := json.Unmarshal(envelope.Entities, &rows); err != nil {
			return result, fmt.Errorf("解析好友在线状态失败: %w", err)
		}
	}
	for _, row := range rows {
		uid := asUint64(row["uid"])
		if uid == 0 {
			continue
		}
		result[uid] = asUint64(row["online_pcpe"]) != 0
	}
	return result, nil
}

// DeleteFriend removes one friend by raw friend-list UID.
func (c *Client) DeleteFriend(ctx context.Context, uid uint64) error {
	if uid == 0 {
		return fmt.Errorf("请指定好友 UID")
	}
	_, err := c.socialPost(ctx, "/user-del-friend/", map[string]any{"fid": uid})
	return err
}

// MarkFriend sets the local remark for one friend.
func (c *Client) MarkFriend(ctx context.Context, uid uint64, mark string) error {
	if uid == 0 {
		return fmt.Errorf("请指定好友 UID")
	}
	_, err := c.socialPost(ctx, "/user-change-friend-mark", map[string]any{
		"uid": uid, "mark": strings.TrimSpace(mark),
	})
	return err
}

// SearchFriends searches players by name/email or role ID.
func (c *Client) SearchFriends(ctx context.Context, text, roleID string) ([]Friend, error) {
	body := map[string]any{}
	if text = strings.TrimSpace(text); text != "" {
		body["name_or_mail"] = text
	}
	if roleID = strings.TrimSpace(roleID); roleID != "" {
		body["role_id"] = roleID
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("请输入玩家名称或角色 ID")
	}
	envelope, err := c.socialPost(ctx, "/user-search-friend/", body)
	if err != nil {
		return nil, err
	}
	if len(envelope.Entity) == 0 || string(envelope.Entity) == "null" {
		return []Friend{}, nil
	}
	var rows []map[string]any
	if err := json.Unmarshal(envelope.Entity, &rows); err != nil {
		return nil, fmt.Errorf("解析好友搜索结果失败: %w", err)
	}
	friends := make([]Friend, 0, len(rows))
	for _, row := range rows {
		friend, ok := friendFromRecord(row)
		if ok {
			friends = append(friends, friend)
		}
	}
	sortFriends(friends)
	return friends, nil
}

// FriendGroups returns the account's friend groups.
func (c *Client) FriendGroups(ctx context.Context) ([]FriendGroup, error) {
	envelope, err := c.socialPost(ctx, "/friend-group/get_group", struct{}{})
	if err != nil {
		return nil, err
	}
	if len(envelope.Entity) == 0 || string(envelope.Entity) == "null" {
		return []FriendGroup{}, nil
	}
	var rows []map[string]any
	if err := json.Unmarshal(envelope.Entity, &rows); err != nil {
		return nil, fmt.Errorf("解析好友分组失败: %w", err)
	}
	groups := make([]FriendGroup, 0, len(rows))
	for _, row := range rows {
		id := asUint64(row["_id"])
		if id == 0 {
			id = asUint64(row["id"])
		}
		name := firstNonEmpty(socialText(row["group_name"]), socialText(row["name"]))
		// ID 0 is the implicit "ungrouped" bucket and cannot be edited.
		if id == 0 {
			continue
		}
		groups = append(groups, FriendGroup{ID: id, Name: name})
	}
	return groups, nil
}

// AddFriendGroup creates a group and returns its ID.
func (c *Client) AddFriendGroup(ctx context.Context, name string) (uint64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, fmt.Errorf("请输入分组名称")
	}
	envelope, err := c.socialPost(ctx, "/friend-group/add_group", map[string]any{"name": name})
	if err != nil {
		return 0, err
	}
	var value any
	if len(envelope.Entity) > 0 && json.Unmarshal(envelope.Entity, &value) == nil {
		if id := asUint64(value); id != 0 {
			return id, nil
		}
		if obj, ok := value.(map[string]any); ok {
			id := asUint64(obj["group_id"])
			if id == 0 {
				id = asUint64(obj["_id"])
			}
			if id == 0 {
				id = asUint64(obj["id"])
			}
			return id, nil
		}
	}
	return 0, nil
}

// EditFriendGroup renames a group and adds/removes friend UIDs.
func (c *Client) EditFriendGroup(ctx context.Context, groupID uint64, name string, addUIDs, removeUIDs []uint64) error {
	if groupID == 0 {
		return fmt.Errorf("请指定分组")
	}
	body := map[string]any{
		"id":          groupID,
		"name":        strings.TrimSpace(name),
		"add_fids":    addUIDs,
		"remove_fids": removeUIDs,
	}
	_, err := c.socialPost(ctx, "/friend-group/edit_group", body)
	return err
}

// DeleteFriendGroup removes one friend group.
func (c *Client) DeleteFriendGroup(ctx context.Context, groupID uint64) error {
	if groupID == 0 {
		return fmt.Errorf("请指定分组")
	}
	_, err := c.socialPost(ctx, "/friend-group/del_group", map[string]any{"group_id": groupID})
	return err
}

// SocialProfile reads the account's own profile, including fields the room
// profile cache does not keep (signature, head frame, visibility).
func (c *Client) SocialProfile(ctx context.Context) (SocialProfile, error) {
	c.mu.RLock()
	creds := c.creds
	c.mu.RUnlock()
	if creds.Token == "" || creds.UserID == "" {
		return SocialProfile{}, fmt.Errorf("账号尚未完成 PE 认证")
	}
	result, err := c.fetchUserDetail(ctx, creds, false)
	if err != nil {
		return SocialProfile{}, err
	}
	if result.Code == 22 {
		result, err = c.fetchUserDetail(ctx, creds, true)
		if err != nil {
			return SocialProfile{}, err
		}
	}
	if result.Code != 0 {
		return SocialProfile{}, fmt.Errorf("读取网易资料失败 (code %d): %s", result.Code, result.Message)
	}
	avatar := strings.TrimSpace(result.Entity.AvatarImageURL)
	if avatar == "" {
		avatar = strings.TrimSpace(result.Entity.HeadImage)
	}
	level := int(result.Entity.PEGrowth.Level)
	if growthLevel, growthErr := c.fetchGrowthLevel(ctx); growthErr == nil && growthLevel > 0 {
		level = growthLevel
	} else if level == 0 {
		level = result.Entity.Level
	}
	visible := make(map[string]bool, len(result.Entity.DataVisible))
	for key, value := range result.Entity.DataVisible {
		visible[key] = asUint64(value) != 0
	}
	return SocialProfile{
		Name:        strings.TrimSpace(result.Entity.Name),
		UID:         creds.UserID,
		Level:       level,
		Signature:   strings.TrimSpace(result.Entity.Signature),
		AvatarURL:   avatar,
		HeadImage:   strings.TrimSpace(result.Entity.HeadImage),
		FrameID:     strings.TrimSpace(result.Entity.FrameID),
		DataVisible: visible,
	}, nil
}

// SetSignature updates the account's personal signature.
func (c *Client) SetSignature(ctx context.Context, signature string) error {
	_, err := c.socialPost(ctx, "/personal-info/update-info", map[string]any{
		"signature": strings.TrimSpace(signature),
	})
	return err
}

// SetAvatar selects a head image (the official client normally passes an
// uploaded head_image ID; a URL is accepted by some older clients).
func (c *Client) SetAvatar(ctx context.Context, headImage string) error {
	headImage = strings.TrimSpace(headImage)
	if headImage == "" {
		return fmt.Errorf("请输入头像 ID 或图片地址")
	}
	_, err := c.socialPost(ctx, "/set-user-head/", map[string]any{"head_image": headImage})
	return err
}

// SetHeadFrame selects a head-frame ID for the account.
func (c *Client) SetHeadFrame(ctx context.Context, frameID string) error {
	frameID = strings.TrimSpace(frameID)
	if frameID == "" {
		return fmt.Errorf("请输入头像框 ID")
	}
	_, err := c.socialPost(ctx, "/user-head-frame", map[string]any{"frame_id": frameID})
	return err
}

// SetDataVisible toggles one profile visibility field (data_type is a
// NetEase-defined number, e.g. 10 for mod details).
func (c *Client) SetDataVisible(ctx context.Context, dataType int, visible bool) error {
	if dataType <= 0 {
		return fmt.Errorf("数据可见性类型无效")
	}
	value := 0
	if visible {
		value = 1
	}
	_, err := c.socialPost(ctx, "/user-stat/set-data-visible", map[string]any{
		"data_type": dataType, "visible": value,
	})
	return err
}
