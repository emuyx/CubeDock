package netease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// apiAuthError marks a social API response that needs a session refresh.
type apiAuthError struct {
	Code int
}

func (e apiAuthError) Error() string {
	return fmt.Sprintf("网易社交接口要求刷新会话 (code %d)", e.Code)
}

// PublicProfile is the social profile shown for another NetEase player.
type PublicProfile struct {
	UID       string
	Name      string
	Level     int
	AvatarURL string
}

const userElseDetailPath = "/user-else-detail-many/"

type userElseDetailResponse struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	Entities []struct {
		ID        flexibleInt `json:"id"`
		Nickname  string      `json:"nickname"`
		HeadImage string      `json:"headImage"`
		PEGrowth  struct {
			Level flexibleInt `json:"lv"`
		} `json:"pe_growth"`
	} `json:"entities"`
}

// LookupUsers resolves public profiles for a batch of NetEase UIDs. The
// account must already be PE-authenticated. TanLobby room player IDs are
// NetEase UIDs, so callers format the uint32 ID as a decimal string.
func (c *Client) LookupUsers(ctx context.Context, uids []string) (map[string]PublicProfile, error) {
	c.mu.RLock()
	creds := c.creds
	gateway := strings.TrimSpace(c.g79.APIGatewayURL)
	if gateway == "" {
		gateway = strings.TrimSpace(c.x19.APIGatewayGrayURL)
	}
	c.mu.RUnlock()
	if creds.Token == "" || creds.UserID == "" {
		return nil, fmt.Errorf("账号尚未完成 PE 认证")
	}
	if gateway == "" {
		return nil, fmt.Errorf("网易服务配置缺少 API 网关地址")
	}
	unique := make([]string, 0, len(uids))
	seen := make(map[string]bool, len(uids))
	for _, uid := range uids {
		uid = strings.TrimSpace(uid)
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		unique = append(unique, uid)
	}
	result := make(map[string]PublicProfile, len(unique))
	const batchSize = 50
	for start := 0; start < len(unique); start += batchSize {
		end := start + batchSize
		if end > len(unique) {
			end = len(unique)
		}
		if err := c.lookupUserBatchWithRefresh(ctx, gateway, unique[start:end], result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// lookupUserBatchWithRefresh retries one batch once after refreshing the
// session on code 10/22. Those codes mean the social token expired even though
// the room connection is still alive.
func (c *Client) lookupUserBatchWithRefresh(ctx context.Context, gateway string, uids []string, out map[string]PublicProfile) error {
	refreshed := false
	for {
		c.mu.RLock()
		creds := c.creds
		version := c.version
		c.mu.RUnlock()
		err := c.lookupUserBatch(ctx, gateway, creds, uids, out)
		if err == nil {
			return nil
		}
		var authErr apiAuthError
		if refreshed || !errors.As(err, &authErr) || (authErr.Code != 10 && authErr.Code != 22) {
			return err
		}
		if refreshErr := c.refreshIfVersion(ctx, version); refreshErr != nil {
			return refreshErr
		}
		refreshed = true
	}
}

func (c *Client) lookupUserBatch(ctx context.Context, gateway string, creds Credentials, uids []string, out map[string]PublicProfile) error {
	body, err := json.Marshal(struct {
		IsNeedRechargeBenefit int    `json:"is_need_recharge_benefit"`
		UIDs                  string `json:"uids"`
	}{
		IsNeedRechargeBenefit: 1,
		UIDs:                  strings.Join(uids, ";"),
	})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(gateway, "/")+userElseDetailPath, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("User-Agent", "libhttpclient/1.0.0.0")
	request.Header.Set("Accept-Encoding", "gzip")
	request.Header.Set("user-id", creds.UserID)
	request.Header.Set("user-token", DynamicToken(creds.Token, userElseDetailPath, body, false))
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("查询玩家资料失败: %w", err)
	}
	defer response.Body.Close()
	raw, err := readHTTPBody(response)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("查询玩家资料返回 HTTP %d", response.StatusCode)
	}
	var result userElseDetailResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("解析玩家资料失败: %w", err)
	}
	if result.Code == 10 || result.Code == 22 {
		return apiAuthError{Code: result.Code}
	}
	if result.Code != 0 {
		return fmt.Errorf("查询玩家资料失败 (code %d): %s", result.Code, result.Message)
	}
	for _, entity := range result.Entities {
		uid := fmt.Sprintf("%d", int(entity.ID))
		if uid == "0" || strings.TrimSpace(entity.Nickname) == "" {
			continue
		}
		avatar := strings.TrimSpace(entity.HeadImage)
		out[uid] = PublicProfile{
			UID:       uid,
			Name:      strings.TrimSpace(entity.Nickname),
			Level:     int(entity.PEGrowth.Level),
			AvatarURL: avatar,
		}
	}
	return nil
}
