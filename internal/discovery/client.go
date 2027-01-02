// Package discovery implements a read-only client for NetEase's room
// discovery HTTP endpoints (local multiplayer room cards, recommendation and
// single-room info).
//
// The endpoints are public JSON interfaces on the transfer HTTP host named by
// the public G79 release document (TransferServerNewHttpUrl, falling back to
// TransferServerHttpUrl): requests carry only the account's own uid and never
// a user-id or user-token header. Responses may contain other players' room
// data (owner uid, room id, room name, member lists, component ids), so
// callers must keep results in memory only: never log, persist or include
// them in diagnostics bundles or backups.
//
// See docs/rewrite/ROOM_DISCOVERY_DESIGN_2027-01-02.md for the endpoint
// survey and the real-account verification record.
package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultReleaseURL is the public G79 service document that names the
	// transfer HTTP hosts.
	DefaultReleaseURL = "https://g79.update.netease.com/serverlist/adr_release.0.17.json"
	// DefaultProtocolVersion is the verified TanLobby protocol ID (43) sent as
	// the `version` parameter when no profile protocol ID is available.
	DefaultProtocolVersion = 43
	// MaxTotal is the upper bound of the `total` list parameter.
	MaxTotal = 60
	// defaultTimeout bounds one HTTP request.
	defaultTimeout = 10 * time.Second
	// maxResponseBytes limits how much of a response body is read.
	maxResponseBytes = 4 << 20
)

// Endpoint paths on the transfer HTTP host.
const (
	PathVersionMap     = "/cpp-version-map"
	PathRelatedRooms   = "/room-related"
	PathRecommend      = "/room-recommend"
	PathSingleRoomInfo = "/single-room-info"
)

var defaultHTTPClient = &http.Client{Timeout: defaultTimeout}

// APIError is a structured non-zero `code` response from a discovery
// endpoint. The server still answers HTTP 200 for these.
type APIError struct {
	Endpoint string
	Code     int
	Message  string
}

func (e *APIError) Error() string {
	if message := strings.TrimSpace(e.Message); message != "" {
		return fmt.Sprintf("房间发现接口 %s 返回错误 %d：%s", e.Endpoint, e.Code, message)
	}
	return fmt.Sprintf("房间发现接口 %s 返回错误 %d", e.Endpoint, e.Code)
}

// HTTPError reports a non-200 HTTP response from a discovery endpoint.
type HTTPError struct {
	Endpoint   string
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("房间发现接口 %s 返回 HTTP %d", e.Endpoint, e.StatusCode)
}

// VersionMap is the /cpp-version-map response: the TanLobby protocol ID for
// the PC client and for each PE engine version.
type VersionMap struct {
	PC int              `json:"pc"`
	PE []PEVersionEntry `json:"pe"`
}

// PEVersionEntry maps one PE engine version string (for example "3.10") to
// its TanLobby protocol ID.
type PEVersionEntry struct {
	Version string `json:"version"`
	Value   int    `json:"value"`
}

// HighestPE returns the entry with the greatest engine version, comparing
// dotted numeric components ("3.10" is newer than "3.9").
func (v VersionMap) HighestPE() (PEVersionEntry, bool) {
	var best PEVersionEntry
	found := false
	for _, entry := range v.PE {
		if strings.TrimSpace(entry.Version) == "" {
			continue
		}
		if !found || compareEngineVersions(entry.Version, best.Version) > 0 {
			best, found = entry, true
		}
	}
	return best, found
}

func compareEngineVersions(left, right string) int {
	leftParts := strings.Split(left, ".")
	rightParts := strings.Split(right, ".")
	for index := 0; index < len(leftParts) || index < len(rightParts); index++ {
		var leftValue, rightValue int
		if index < len(leftParts) {
			leftValue, _ = strconv.Atoi(strings.TrimSpace(leftParts[index]))
		}
		if index < len(rightParts) {
			rightValue, _ = strconv.Atoi(strings.TrimSpace(rightParts[index]))
		}
		if leftValue != rightValue {
			if leftValue < rightValue {
				return -1
			}
			return 1
		}
	}
	return 0
}

// RecommendRequest is the POST /room-recommend body. FilterLabel must be -1
// (all labels) or 0–7; the server rejects a string value with code 7, so the
// client always sends a JSON number.
type RecommendRequest struct {
	UID          uint64
	Version      int
	IsNewSession bool
	FilterLabel  int
	// LastExposed lists already shown entry ids for de-duplication within one
	// recommendation session; a new session sends an empty list.
	LastExposed []string
}

// Client is a read-only room discovery client bound to one transfer HTTP host.
type Client struct {
	// BaseURL is the transfer HTTP host, for example
	// https://g79mcltransfer.minecraft.cn (adr_release TransferServerNewHttpUrl).
	BaseURL string
	// HTTP is the client used for requests; nil uses a 10 second timeout client.
	HTTP *http.Client
}

func (c *Client) baseURL() (string, error) {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if base == "" {
		return "", errors.New("房间发现服务地址为空")
	}
	return base, nil
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return defaultHTTPClient
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, out any) error {
	base, err := c.baseURL()
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.httpClient().Do(request)
	if err != nil {
		return fmt.Errorf("房间发现请求 %s 失败: %w", path, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("读取房间发现响应 %s 失败: %w", path, err)
	}
	if response.StatusCode != http.StatusOK {
		return &HTTPError{Endpoint: path, StatusCode: response.StatusCode}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析房间发现响应 %s 失败: %w", path, err)
	}
	return nil
}

// VersionMap reads GET /cpp-version-map: the TanLobby protocol ID per client
// engine version. No account data is sent.
func (c *Client) VersionMap(ctx context.Context) (VersionMap, error) {
	var response VersionMap
	if err := c.doJSON(ctx, http.MethodGet, PathVersionMap, nil, &response); err != nil {
		return VersionMap{}, err
	}
	return response, nil
}

type listResponse struct {
	Code    int        `json:"code"`
	Message string     `json:"message"`
	List    []RoomCard `json:"list"`
}

func checkCode(endpoint string, code int, message string) error {
	if code != 0 {
		return &APIError{Endpoint: endpoint, Code: code, Message: message}
	}
	return nil
}

// RelatedRooms lists local multiplayer room cards (POST /room-related).
// total is clamped to [1, MaxTotal].
func (c *Client) RelatedRooms(ctx context.Context, uid uint64, version, total int) ([]RoomCard, error) {
	if total <= 0 || total > MaxTotal {
		total = MaxTotal
	}
	body := struct {
		Version int    `json:"version"`
		UID     uint64 `json:"uid"`
		Total   int    `json:"total"`
	}{Version: version, UID: uid, Total: total}
	var response listResponse
	if err := c.doJSON(ctx, http.MethodPost, PathRelatedRooms, body, &response); err != nil {
		return nil, err
	}
	if err := checkCode(PathRelatedRooms, response.Code, response.Message); err != nil {
		return nil, err
	}
	return response.List, nil
}

// Recommend requests one local recommendation page (POST /room-recommend).
func (c *Client) Recommend(ctx context.Context, request RecommendRequest) ([]RoomCard, error) {
	if request.FilterLabel < -1 || request.FilterLabel > 7 {
		return nil, fmt.Errorf("filter_label 需为 -1 或 0–7，得到 %d", request.FilterLabel)
	}
	lastExposed := request.LastExposed
	if lastExposed == nil {
		lastExposed = []string{}
	}
	newSession := 0
	if request.IsNewSession {
		newSession = 1
	}
	body := struct {
		UID          uint64   `json:"uid"`
		Version      int      `json:"version"`
		IsNewSession int      `json:"is_new_session"`
		FilterLabel  int      `json:"filter_label"`
		LastExposed  []string `json:"last_exposed"`
	}{
		UID: request.UID, Version: request.Version, IsNewSession: newSession,
		FilterLabel: request.FilterLabel, LastExposed: lastExposed,
	}
	var response listResponse
	if err := c.doJSON(ctx, http.MethodPost, PathRecommend, body, &response); err != nil {
		return nil, err
	}
	if err := checkCode(PathRecommend, response.Code, response.Message); err != nil {
		return nil, err
	}
	return response.List, nil
}

type infoResponse struct {
	Code    int       `json:"code"`
	Message string    `json:"message"`
	Info    *RoomCard `json:"info"`
}

// RoomInfo reads one room card (POST /single-room-info). hid is the owner uid
// and rid the room id; a CubeDock room can be read back with its own uid and
// current room id. The server omits hid/rid inside info, so the requested
// values are filled in when missing.
func (c *Client) RoomInfo(ctx context.Context, hid, rid uint64) (*RoomCard, error) {
	body := struct {
		HID uint64 `json:"hid"`
		RID uint64 `json:"rid"`
	}{HID: hid, RID: rid}
	var response infoResponse
	if err := c.doJSON(ctx, http.MethodPost, PathSingleRoomInfo, body, &response); err != nil {
		return nil, err
	}
	if err := checkCode(PathSingleRoomInfo, response.Code, response.Message); err != nil {
		return nil, err
	}
	if response.Info == nil {
		return nil, fmt.Errorf("房间发现接口 %s 未返回房间信息", PathSingleRoomInfo)
	}
	card := *response.Info
	if card.HID == 0 {
		card.HID = hid
	}
	if card.RID == 0 {
		card.RID = rid
	}
	return &card, nil
}

// RoomCard is one room card from a discovery list or /single-room-info.
// Field meanings follow the official local-multiplayer card; see
// docs/rewrite/ROOM_DISCOVERY_DESIGN_2027-01-02.md §2.3.
type RoomCard struct {
	HID          uint64   `json:"hid"`           // 房主 UID
	RID          uint64   `json:"rid"`           // 房间 id
	Name         string   `json:"name"`          // 房间号
	Type         int      `json:"type"`          // 房间类型
	Count        int      `json:"cnt"`           // 当前人数
	TagIDs       []int    `json:"tag_ids"`       // 世界标签
	NeedPassword bool     `json:"need_password"` // 有密码
	Slogan       string   `json:"slogan"`        // 房间名
	Members      []uint64 `json:"members"`       // 成员 uid
	RecommendV2  bool     `json:"recommend_v2"`  // 推荐卡样式
	ModIDList    []int    `json:"mod_id_list"`   // 展示模组
	OwnerPing    int      `json:"owner_ping"`    // 房主网络标记
	PerfLv       int      `json:"perf_lv"`       // 性能等级
	RoomUniqueID string   `json:"room_unique_id"`
	Cap          int      `json:"cap"`      // 人数上限
	Srv          int      `json:"srv"`      // 服务节点标识
	Tips         string   `json:"tips"`     // 二进制混合串（含 level_id/协议/版本）
	Version      int      `json:"version"`  // 卡片版本标记（语义未明）
	Platform     int      `json:"platform"` // 平台标记（语义待核对）
	ItemIDs      []string `json:"item_ids"` // 房间组件
	DeveloperID  uint64   `json:"developer_id"`
	Level        int      `json:"level"` // 准入等级
	PVP          int      `json:"pvp"`
	Permission   int      `json:"permission"`
	CreatedAt    int64    `json:"created_at"`
	IsLatest     bool     `json:"is_latest,omitempty"`
	IsFriend     bool     `json:"is_friend,omitempty"`
	// Extra keeps fields this client does not know yet so protocol additions
	// survive a decode/encode round trip.
	Extra map[string]json.RawMessage `json:"-"`
}

// HasMods reports whether the card lists any room components or mods.
func (c RoomCard) HasMods() bool {
	return len(c.ItemIDs) > 0 || len(c.ModIDList) > 0
}

var roomCardKnownFields = sync.OnceValue(func() map[string]struct{} {
	fields := make(map[string]struct{})
	kind := reflect.TypeOf(RoomCard{})
	for index := 0; index < kind.NumField(); index++ {
		tag, _, _ := strings.Cut(kind.Field(index).Tag.Get("json"), ",")
		if tag == "" || tag == "-" {
			continue
		}
		fields[tag] = struct{}{}
	}
	return fields
})

// UnmarshalJSON decodes the known card fields and keeps unknown fields in
// Extra.
func (c *RoomCard) UnmarshalJSON(data []byte) error {
	type card RoomCard
	var decoded card
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*c = RoomCard(decoded)
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		c.Extra = nil
		return nil
	}
	known := roomCardKnownFields()
	for key := range known {
		delete(all, key)
	}
	if len(all) == 0 {
		c.Extra = nil
	} else {
		c.Extra = all
	}
	return nil
}

// MarshalJSON writes the known fields plus any preserved Extra fields.
func (c RoomCard) MarshalJSON() ([]byte, error) {
	type card RoomCard
	base, err := json.Marshal(card(c))
	if err != nil {
		return nil, err
	}
	if len(c.Extra) == 0 {
		return base, nil
	}
	var merged map[string]json.RawMessage
	if err := json.Unmarshal(base, &merged); err != nil {
		return nil, err
	}
	for key, value := range c.Extra {
		if _, exists := merged[key]; !exists {
			merged[key] = value
		}
	}
	return json.Marshal(merged)
}

// ResolveBaseURL reads the public G79 service document (releaseURL; empty
// uses DefaultReleaseURL) and returns the transfer HTTP host used for room
// discovery requests: TransferServerNewHttpUrl when present, otherwise
// TransferServerHttpUrl. The host is validated as an https URL without
// credentials.
func ResolveBaseURL(ctx context.Context, httpClient *http.Client, releaseURL string) (string, error) {
	if strings.TrimSpace(releaseURL) == "" {
		releaseURL = DefaultReleaseURL
	}
	if httpClient == nil {
		httpClient = defaultHTTPClient
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return "", err
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("读取网易服务配置失败: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("读取网易服务配置失败: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("读取网易服务配置返回 HTTP %d", response.StatusCode)
	}
	var document struct {
		NewHTTPURL string `json:"TransferServerNewHttpUrl"`
		HTTPURL    string `json:"TransferServerHttpUrl"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return "", fmt.Errorf("解析网易服务配置失败: %w", err)
	}
	for _, candidate := range []string{document.NewHTTPURL, document.HTTPURL} {
		candidate = strings.TrimRight(strings.TrimSpace(candidate), "/")
		if candidate == "" {
			continue
		}
		if err := validateBaseURL(candidate); err != nil {
			return "", fmt.Errorf("网易房间发现服务地址无效: %w", err)
		}
		return candidate, nil
	}
	return "", errors.New("网易服务配置缺少房间发现服务地址")
}

func validateBaseURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return errors.New("不是有效的 HTTPS 服务地址")
	}
	return nil
}
