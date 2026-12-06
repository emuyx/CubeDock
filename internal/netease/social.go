package netease

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Friend is one entry from the account's friend list.
type Friend struct {
	UID  uint64 `json:"uid,string"`
	Name string `json:"name"`
}

// Social is the account-level social surface used by the room console.
type Social interface {
	Friends(ctx context.Context) ([]Friend, error)
	SendLobbyInvite(ctx context.Context, inviteUIDs []uint64, roomID uint32) error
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
		uid := asUint64(record["uid"])
		if uid == 0 {
			uid = asUint64(record["fid"])
		}
		uid &= 0x7fffffff
		if uid == 0 || seen[uid] {
			continue
		}
		name := firstNonEmpty(
			socialText(record["nickname"]),
			socialText(record["name"]),
			socialText(record["remark"]),
		)
		seen[uid] = true
		friends = append(friends, Friend{UID: uid, Name: strings.TrimSpace(name)})
	}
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
		uid := asUint64(record["uid"])
		if uid == 0 {
			uid = asUint64(record["fid"])
		}
		uid &= 0x7fffffff
		if uid == 0 || seen[uid] {
			continue
		}
		name := firstNonEmpty(
			socialText(record["nickname"]),
			socialText(record["name"]),
			socialText(record["remark"]),
		)
		seen[uid] = true
		friends = append(friends, Friend{UID: uid, Name: strings.TrimSpace(name)})
	}
	return friends, nil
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
	}
	return 0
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
