package netease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// ErrSessionExpired reports that the NetEase login session must be renewed
// with a full login/import; /authentication/reconnect cannot extend it.
var ErrSessionExpired = errors.New("网易登录会话已过期，需要重新登录")

// CredentialSource exposes the live PE credentials for one authenticated
// account. *Client implements it. Callers must re-read the token before each
// request instead of caching it, because Reconnect replaces it.
type CredentialSource interface {
	UserID() uint32
	Token() string
	Seed() string
	Version() uint64
	Refresh(ctx context.Context) error
}

// UserID returns the authenticated NetEase UID, or 0 when unavailable.
func (c *Client) UserID() uint32 {
	c.mu.RLock()
	value := c.creds.UserID
	c.mu.RUnlock()
	id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
	if err != nil {
		return 0
	}
	return uint32(id)
}

// Token returns the current PE token.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.creds.Token
}

// Seed returns the current PE seed (sead).
func (c *Client) Seed() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.creds.Seed
}

// Version increases after every successful authentication or reconnect.
func (c *Client) Version() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.version
}

// Refresh renews the PE token through /authentication/reconnect. It keeps the
// same account identity and does not touch a live room control connection.
func (c *Client) Refresh(ctx context.Context) error {
	return c.Reconnect(ctx)
}

type reconnectResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Entity  struct {
		Token string `json:"token"`
		Seed  string `json:"seed"`
		Sead  string `json:"sead"`
	} `json:"entity"`
}

// Reconnect refreshes the PE token/seed without a full PE authentication.
//
// The official client posts an encrypted empty body to
// {CoreServerUrl}/authentication/reconnect with user-id and user-sead headers
// and expects an encrypted {code, entity:{token, sead}} response. The exact
// envelope is shared with PE authentication; this path is still marked
// UNVERIFIED until it is exercised against a real account.
func (c *Client) Reconnect(ctx context.Context) error {
	c.mu.RLock()
	creds := c.creds
	core := strings.TrimSpace(c.g79.CoreServerURL)
	c.mu.RUnlock()
	if core == "" {
		return fmt.Errorf("网易服务配置缺少 Core 服务器地址")
	}
	if strings.TrimSpace(creds.UserID) == "" || strings.TrimSpace(creds.Token) == "" || strings.TrimSpace(creds.Seed) == "" {
		return fmt.Errorf("账号鉴权材料不完整，无法刷新会话")
	}
	// The real account accepts the same hex envelope as PE authentication for
	// this endpoint; sending the raw binary envelope makes the server answer
	// with a body that is not an envelope ("信封版本不受支持"). Verified on a
	// real 4399 account on 2026-12-07.
	body, err := encryptEnvelope(nil, nil)
	if err != nil {
		return fmt.Errorf("生成会话刷新请求失败: %w", err)
	}
	address := strings.TrimRight(core, "/") + "/authentication/reconnect"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("User-Agent", "libhttpclient/1.0.0.0")
	request.Header.Set("Accept-Encoding", "gzip")
	request.Header.Set("user-id", creds.UserID)
	request.Header.Set("user-sead", creds.Seed)
	// CoreServer requests also carry the signed user-token header; keep it for
	// compatibility with the real-account-verified request shape.
	request.Header.Set("user-token", DynamicToken(creds.Token, "/authentication/reconnect", nil, false))
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("刷新网易会话请求失败: %w", err)
	}
	defer response.Body.Close()
	raw, err := readHTTPBody(response)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("刷新网易会话返回 HTTP %d", response.StatusCode)
	}
	plain, decryptErr := decryptHTTPResponse(raw)
	if decryptErr != nil {
		// Some Core error responses are plain JSON (for example when the
		// user-token header is rejected). Accept them so code 13/1100 can be
		// reported instead of a generic envelope-version error.
		if candidate := extractJSONObject(raw); json.Valid(candidate) {
			plain = candidate
		} else {
			return fmt.Errorf("解析网易会话刷新响应失败: %w", decryptErr)
		}
	}
	var result reconnectResponse
	if err := json.Unmarshal(extractJSONObject(plain), &result); err != nil {
		return fmt.Errorf("解析网易会话刷新响应失败: %w", err)
	}
	if result.Code == 1100 || result.Code == 13 {
		return ErrSessionExpired
	}
	if result.Code != 0 {
		message := strings.TrimSpace(result.Message)
		if message == "" {
			message = fmt.Sprintf("code %d", result.Code)
		}
		return fmt.Errorf("刷新网易会话失败: %s", message)
	}
	token := strings.TrimSpace(result.Entity.Token)
	if token == "" {
		return fmt.Errorf("网易会话刷新响应缺少 token")
	}
	seed := firstNonEmpty(result.Entity.Seed, result.Entity.Sead)
	c.mu.Lock()
	c.creds.Token = token
	if strings.TrimSpace(seed) != "" {
		c.creds.Seed = strings.TrimSpace(seed)
	}
	c.version++
	c.mu.Unlock()
	return nil
}
