package netease

import (
	"bytes"
	"context"
	"encoding/json"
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
	AvatarURL string `json:"avatar_url,omitempty"`
	Online    bool   `json:"online"`
}

// Social is the account-level social surface used by the room console.
type Social interface {
	Friends(ctx context.Context) ([]Friend, error)
	SendLobbyInvite(ctx context.Context, inviteUIDs []uint64, roomID uint32) error
	AddFriend(ctx context.Context, uid uint64, comment string) error
}

type socialEnvelope struct {
	Code     int             `json:"code"`
	Message  string          `json:"message"`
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

// socialRequest posts a signed JSON request and refreshes the session once on
// code 10/22.
func (c *Client) socialRequest(ctx context.Context, gateway, path string, body []byte) (socialEnvelope, error) {
	var envelope socialEnvelope
	for attempt := 0; attempt < 2; attempt++ {
		c.mu.RLock()
		creds := c.creds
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
			if err := c.Reconnect(ctx); err != nil {
				return envelope, err
			}
			continue
		}
		break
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
