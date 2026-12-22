package netease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrSessionExpired reports that the NetEase login session must be renewed
// with a full login/import; /authentication/reconnect cannot extend it.
var ErrSessionExpired = errors.New("网易登录会话已过期，需要重新登录")

// ErrSessionRefresh marks a failed /authentication/reconnect attempt. Callers
// can stop trying alternative social endpoints after one refresh failure.
var ErrSessionRefresh = errors.New("网易会话刷新失败")

// reconnectCooldown suppresses duplicate refreshes triggered by several social
// requests seeing code 10 at the same time. The endpoint rotates the seed, so
// a burst must result in one refresh, not one per caller.
const reconnectCooldown = 5 * time.Second

// errReconnectRetryable marks response/transport failures where refreshing the
// service-discovery documents and retrying once may help (for example when a
// long-running room outlives the CoreServer address from the initial login).
var errReconnectRetryable = errors.New("会话刷新响应异常")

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
// Calls are serialized and deduplicated for reconnectCooldown, because the
// endpoint rotates the seed and concurrent refreshes invalidate each other.
func (c *Client) Reconnect(ctx context.Context) error {
	c.reconnectMu.Lock()
	defer c.reconnectMu.Unlock()
	if !c.lastReconnect.IsZero() && time.Since(c.lastReconnect) < reconnectCooldown {
		return nil
	}
	if err := c.reconnectLocked(ctx); err != nil {
		return err
	}
	c.lastReconnect = time.Now()
	return nil
}

// refreshIfVersion refreshes only when the credentials are still at the
// version the caller observed. A concurrent caller that already refreshed makes
// this a no-op, so the caller can simply retry its request.
func (c *Client) refreshIfVersion(ctx context.Context, version uint64) error {
	c.reconnectMu.Lock()
	defer c.reconnectMu.Unlock()
	c.mu.RLock()
	current := c.version
	c.mu.RUnlock()
	if current != version {
		return nil
	}
	if !c.lastReconnect.IsZero() && time.Since(c.lastReconnect) < reconnectCooldown {
		return nil
	}
	if err := c.reconnectLocked(ctx); err != nil {
		return err
	}
	c.lastReconnect = time.Now()
	return nil
}

func (c *Client) reconnectLocked(ctx context.Context) error {
	err := c.reconnectOnce(ctx)
	if err == nil || !errors.Is(err, errReconnectRetryable) || ctx.Err() != nil {
		return err
	}
	c.mu.RLock()
	discovered := c.discovered
	c.mu.RUnlock()
	if !discovered {
		return err
	}
	// The CoreServer address is discovered once at login. A room that stays
	// open for hours can outlive it; refresh discovery and retry once before
	// reporting the failure.
	if discoverErr := c.Discover(ctx); discoverErr != nil {
		return err
	}
	return c.reconnectOnce(ctx)
}

func (c *Client) reconnectOnce(ctx context.Context) error {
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
		return fmt.Errorf("%w: 刷新网易会话请求失败: %v", errReconnectRetryable, err)
	}
	defer response.Body.Close()
	raw, err := readHTTPBody(response)
	if err != nil {
		return fmt.Errorf("%w: %v", errReconnectRetryable, err)
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: 刷新网易会话返回 HTTP %d", errReconnectRetryable, response.StatusCode)
	}
	plain, decryptErr := decryptHTTPResponse(raw)
	if decryptErr != nil {
		// Some Core error responses are plain JSON (for example when the
		// user-token header is rejected). Accept them so code 13/1100 can be
		// reported instead of a generic envelope-version error.
		if candidate := extractJSONObject(raw); json.Valid(candidate) {
			plain = candidate
		} else {
			// Include only response metadata: no body, token or seed. The last
			// byte is the envelope's version/key marker and is safe to log.
			marker := 0
			if len(raw) > 0 {
				marker = int(raw[len(raw)-1])
			}
			return fmt.Errorf("%w: 解析网易会话刷新响应失败: %v（HTTP %d, content-type=%q, len=%d, marker=0x%02x）",
				errReconnectRetryable, decryptErr, response.StatusCode, response.Header.Get("Content-Type"), len(raw), marker)
		}
	}
	var result reconnectResponse
	if err := json.Unmarshal(extractJSONObject(plain), &result); err != nil {
		return fmt.Errorf("%w: 解析网易会话刷新响应失败: %v", errReconnectRetryable, err)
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

// IsCredentialError reports whether err means the stored login session is no
// longer accepted by NetEase, so a full password login may renew it. Transient
// transport failures and the PE 2100 rate limit are deliberately excluded.
func IsCredentialError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrSessionExpired) {
		return true
	}
	var pe *PEAuthError
	if errors.As(err, &pe) {
		return !IsPEAuthRateLimited(err)
	}
	var profileErr *ProfileAPIError
	if errors.As(err, &profileErr) {
		return profileErr.Code != 2100
	}
	return false
}
