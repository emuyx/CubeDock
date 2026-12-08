package netease

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Component is one item from the NetEase component center. Only metadata is
// exposed; tokens and account identifiers stay inside Client.
type Component struct {
	ItemID       string   `json:"item_id"`
	Name         string   `json:"name,omitempty"`
	Size         string   `json:"size,omitempty"`
	MD5          string   `json:"md5,omitempty"`
	ResVersion   string   `json:"res_version,omitempty"`
	Points       int      `json:"points"`
	Diamond      int      `json:"diamond"`
	Free         bool     `json:"free"`
	BuyState     int      `json:"buy_state,omitempty"`
	FirstType    int      `json:"first_type,omitempty"`
	SecondType   int      `json:"second_type,omitempty"`
	NormalNumber string   `json:"normal_number,omitempty"`
	VanityNumber string   `json:"vanity_number,omitempty"`
	Developer    string   `json:"developer,omitempty"`
	IconURL      string   `json:"icon_url,omitempty"`
	Images       []string `json:"images,omitempty"`
}

// ComponentQuery selects a read-only component-center page. Keyword search is
// used when Keyword is set; otherwise FirstType/SecondType browse the catalog.
type ComponentQuery struct {
	Keyword    string
	FirstType  int
	SecondType int
	Offset     int
	Length     int
}

// ComponentSearchResult is one page of component-center results.
type ComponentSearchResult struct {
	Components []Component `json:"components"`
	Total      int         `json:"total"`
	// Exact is true when a numeric keyword matched one item id or component
	// code exactly (or resolved via the detail endpoint).
	Exact bool `json:"exact,omitempty"`
}

// digitsOnly reports whether value is a non-empty decimal string.
func digitsOnly(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// trimCodeZeros normalises leading zeros so typing a component code without
// them still matches; component codes do not have a fixed length.
func trimCodeZeros(value string) string {
	trimmed := strings.TrimLeft(strings.TrimSpace(value), "0")
	if trimmed == "" {
		return "0"
	}
	return trimmed
}

func componentCodeEqual(component Component, code string) bool {
	query := trimCodeZeros(code)
	if component.NormalNumber != "" && trimCodeZeros(component.NormalNumber) == query {
		return true
	}
	return component.VanityNumber != "" && trimCodeZeros(component.VanityNumber) == query
}

// Developer is one component-center developer search result.
type Developer struct {
	ID        string `json:"developer_id"`
	Name      string `json:"name,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// ComponentDeveloperResult is one page of developer search results.
type ComponentDeveloperResult struct {
	Developers []Developer `json:"developers"`
	Total      int         `json:"total"`
}

// ComponentClaim is the result of a free (0 diamond / 0 points) claim.
// Confirmed is false when the purchase was accepted but the order had not
// settled within the polling window.
type ComponentClaim struct {
	ItemID    string `json:"item_id"`
	Name      string `json:"name,omitempty"`
	OrderID   string `json:"order_id,omitempty"`
	Confirmed bool   `json:"confirmed"`
}

func (c *Client) componentGateway() (string, error) {
	c.mu.RLock()
	gateway := strings.TrimSpace(c.g79.WebServerURL)
	if gateway == "" {
		gateway = strings.TrimSpace(c.x19.WebServerURL)
	}
	c.mu.RUnlock()
	if gateway == "" {
		return "", fmt.Errorf("网易服务配置缺少 WebServerUrl")
	}
	if err := validateServiceURL(gateway); err != nil {
		return "", fmt.Errorf("网易 WebServerUrl 无效: %w", err)
	}
	return strings.TrimRight(gateway, "/"), nil
}

func componentInt(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case string:
		parsed, _ := strconv.Atoi(strings.TrimSpace(typed))
		return parsed
	case json.Number:
		parsed, _ := typed.Int64()
		return int(parsed)
	default:
		return 0
	}
}

func componentString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatInt(int64(typed), 10)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

// componentImages collects the list thumbnail and the detail gallery. Developer
// item lists omit title_image_url, so the detail endpoint supplies pic_url_list.
func componentImages(item map[string]any) []string {
	images := make([]string, 0, 4)
	seen := make(map[string]bool)
	add := func(url string) {
		url = strings.TrimSpace(url)
		if url != "" && !seen[url] {
			seen[url] = true
			images = append(images, url)
		}
	}
	add(componentString(item["title_image_url"]))
	if list, ok := item["pic_url_list"].([]any); ok {
		for _, entry := range list {
			add(componentString(entry))
		}
	}
	return images
}

// decodeComponents maps the component-center "entities" array into metadata.
// Item ids stay strings so 19-digit ids keep their precision in JavaScript.
func decodeComponents(raw []map[string]any) []Component {
	components := make([]Component, 0, len(raw))
	for _, item := range raw {
		points := componentInt(item["points"])
		diamond := componentInt(item["diamond"])
		images := componentImages(item)
		iconURL := ""
		if len(images) > 0 {
			iconURL = images[0]
		}
		component := Component{
			ItemID:       componentString(item["item_id"]),
			Name:         componentString(item["res_name"]),
			Size:         componentString(item["res_size"]),
			MD5:          componentString(item["res_md5"]),
			ResVersion:   componentString(item["res_version"]),
			Points:       points,
			Diamond:      diamond,
			Free:         points == 0 && diamond == 0,
			BuyState:     componentInt(item["buy_state"]),
			FirstType:    componentInt(item["first_type"]),
			SecondType:   componentInt(item["second_type"]),
			NormalNumber: componentString(item["normal_number"]),
			VanityNumber: componentString(item["vanity_number"]),
			Developer:    componentString(item["developer_name"]),
			IconURL:      iconURL,
			Images:       images,
		}
		if component.ItemID != "" {
			components = append(components, component)
		}
	}
	return components
}

func componentEntities(envelope socialEnvelope) ([]Component, error) {
	var raw []map[string]any
	if len(envelope.Entities) > 0 {
		if err := json.Unmarshal(envelope.Entities, &raw); err != nil {
			return nil, fmt.Errorf("解析组件列表失败: %w", err)
		}
	}
	return decodeComponents(raw), nil
}

// OwnedComponents lists the components the account already owns. It is the
// "favorites" source for the room component picker; it never implies the room
// needs those items to be owned.
func (c *Client) OwnedComponents(ctx context.Context) ([]Component, error) {
	gateway, err := c.componentGateway()
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{
		"first_type_id": 0,
		"offset":        0,
		"length":        100,
		"channel_id":    5,
		"order_flag":    1,
		"asc_flag":      0,
		"filter_type":   0,
	})
	envelope, err := c.socialRequest(ctx, gateway, "/pe-user-item-purchase/", body)
	if err != nil {
		return nil, err
	}
	components, err := componentEntities(envelope)
	if err != nil {
		return nil, err
	}
	// The room component picker only exposes gameplay (2) and material (3)
	// items; maps and other catalog types are not usable as lobby card tags.
	filtered := make([]Component, 0, len(components))
	for _, component := range components {
		if component.FirstType == 2 || component.FirstType == 3 {
			filtered = append(filtered, component)
		}
	}
	return filtered, nil
}

func clampComponentLength(length int) int {
	if length <= 0 {
		return 20
	}
	if length > 50 {
		return 50
	}
	return length
}

// SearchComponents performs a read-only catalog query. Keyword search uses
// search-by-keyword; otherwise FirstType/SecondType browse search-by-type.
// Price filtering is left to the caller because filter_type is not a reliable
// "free only" switch.
func (c *Client) SearchComponents(ctx context.Context, query ComponentQuery) (ComponentSearchResult, error) {
	gateway, err := c.socialGateway()
	if err != nil {
		return ComponentSearchResult{}, err
	}
	length := clampComponentLength(query.Length)
	offset := query.Offset
	if offset < 0 {
		offset = 0
	}
	var path string
	var body []byte
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		path = "/pe-item/query/search-by-keyword/"
		params := map[string]any{
			"keyword":     keyword,
			"length":      length,
			"offset":      offset,
			"filter_type": 0,
			"channel_id":  5,
		}
		if query.FirstType > 0 {
			params["first_type"] = query.FirstType
		}
		if query.SecondType > 0 {
			params["second_type"] = query.SecondType
		}
		body, _ = json.Marshal(params)
	} else if query.FirstType > 0 {
		path = "/pe-item/query/search-by-type/"
		params := map[string]any{
			"first_type":  query.FirstType,
			"offset":      offset,
			"length":      length,
			"filter_type": 0,
			"channel_id":  5,
			"asc_flag":    false,
		}
		if query.SecondType > 0 {
			params["second_type"] = query.SecondType
		}
		body, _ = json.Marshal(params)
	} else {
		return ComponentSearchResult{}, fmt.Errorf("请输入关键词或选择组件分类")
	}
	envelope, err := c.socialRequest(ctx, gateway, path, body)
	if err != nil {
		return ComponentSearchResult{}, err
	}
	components, err := componentEntities(envelope)
	if err != nil {
		return ComponentSearchResult{}, err
	}
	keyword := strings.TrimSpace(query.Keyword)
	if keyword != "" && digitsOnly(keyword) {
		// Component ids and component codes are both numeric and codes have no
		// fixed length, so match the exact value before treating it as a tag
		// search. Leading zeros are ignored for code comparisons.
		exact := make([]Component, 0, 2)
		for _, component := range components {
			if component.ItemID == keyword || componentCodeEqual(component, keyword) {
				exact = append(exact, component)
			}
		}
		if len(exact) > 0 {
			return ComponentSearchResult{Components: exact, Total: len(exact), Exact: true}, nil
		}
		if details, detailErr := c.ComponentDetails(ctx, []string{keyword}); detailErr == nil && len(details) > 0 {
			return ComponentSearchResult{Components: details, Total: len(details), Exact: true}, nil
		}
		return ComponentSearchResult{Components: []Component{}, Total: 0, Exact: true}, nil
	}
	// Keyword search may ignore first_type; keep only the requested category so
	// the picker never surfaces maps or other non-lobby types.
	if query.FirstType > 0 {
		filtered := make([]Component, 0, len(components))
		for _, component := range components {
			if component.FirstType == query.FirstType {
				filtered = append(filtered, component)
			}
		}
		components = filtered
	}
	total := int(envelope.Total)
	if total == 0 {
		total = len(components)
	}
	return ComponentSearchResult{Components: components, Total: total}, nil
}

// ComponentDetails resolves metadata for specific item ids. It is used to show
// names for the room's configured item_ids and does not require ownership.
func (c *Client) ComponentDetails(ctx context.Context, itemIDs []string) ([]Component, error) {
	cleaned := make([]string, 0, len(itemIDs))
	seen := make(map[string]bool, len(itemIDs))
	for _, value := range itemIDs {
		id := strings.TrimSpace(value)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		cleaned = append(cleaned, id)
	}
	if len(cleaned) == 0 {
		return nil, nil
	}
	if len(cleaned) > 50 {
		cleaned = cleaned[:50]
	}
	gateway, err := c.socialGateway()
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{"item_id_list": cleaned})
	envelope, err := c.socialRequest(ctx, gateway, "/pe-item/query/search-by-id-list", body)
	if err != nil {
		return nil, err
	}
	return componentEntities(envelope)
}

func firstComponentString(item map[string]any, keys ...string) string {
	for _, key := range keys {
		if value := componentString(item[key]); strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func clampDeveloperLength(length int) int {
	if length <= 0 {
		return 30
	}
	if length > 50 {
		return 50
	}
	return length
}

// SearchDevelopers finds component-center developers by keyword. The developer
// page lives on the web gateway, like the owned list.
func (c *Client) SearchDevelopers(ctx context.Context, keyword string, offset, length int) (ComponentDeveloperResult, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return ComponentDeveloperResult{}, fmt.Errorf("请输入开发者关键词")
	}
	gateway, err := c.componentGateway()
	if err != nil {
		return ComponentDeveloperResult{}, err
	}
	if offset < 0 {
		offset = 0
	}
	body, _ := json.Marshal(map[string]any{
		"keyword": keyword,
		"offset":  offset,
		"length":  clampDeveloperLength(length),
	})
	envelope, err := c.socialRequest(ctx, gateway, "/pe-developer-homepage/search_developer_by_keyword", body)
	if err != nil {
		return ComponentDeveloperResult{}, err
	}
	var raw []map[string]any
	if len(envelope.Entities) > 0 {
		if err := json.Unmarshal(envelope.Entities, &raw); err != nil {
			return ComponentDeveloperResult{}, fmt.Errorf("解析开发者列表失败: %w", err)
		}
	}
	developers := make([]Developer, 0, len(raw))
	for _, item := range raw {
		developer := Developer{
			ID:        firstComponentString(item, "developer_info_id", "_id", "id", "developer_id"),
			Name:      firstComponentString(item, "developer_name", "name", "nickname"),
			AvatarURL: firstComponentString(item, "headimg", "developer_head_image", "head_image", "avatar_image_url", "avatar_url"),
		}
		if developer.ID != "" && developer.Name != "" {
			developers = append(developers, developer)
		}
	}
	total := int(envelope.Total)
	if total == 0 {
		total = len(developers)
	}
	return ComponentDeveloperResult{Developers: developers, Total: total}, nil
}

// DeveloperComponents lists one developer's components with optional type
// filters. It is the same catalog data as search-by-type, scoped to a developer.
func (c *Client) DeveloperComponents(ctx context.Context, developerID string, query ComponentQuery) (ComponentSearchResult, error) {
	developerID = strings.TrimSpace(developerID)
	if developerID == "" {
		return ComponentSearchResult{}, fmt.Errorf("缺少开发者 ID")
	}
	gateway, err := c.componentGateway()
	if err != nil {
		return ComponentSearchResult{}, err
	}
	offset := query.Offset
	if offset < 0 {
		offset = 0
	}
	params := map[string]any{
		"developer_info_id": developerID,
		"offset":            offset,
		"length":            clampComponentLength(query.Length),
	}
	if query.FirstType > 0 {
		params["first_type"] = query.FirstType
	}
	if query.SecondType > 0 {
		params["second_type"] = query.SecondType
	}
	body, _ := json.Marshal(params)
	envelope, err := c.socialRequest(ctx, gateway, "/pe-developer-homepage/load_items_by_developer_info_id", body)
	if err != nil {
		return ComponentSearchResult{}, err
	}
	components, err := componentEntities(envelope)
	if err != nil {
		return ComponentSearchResult{}, err
	}
	// Developer pages also list maps and other catalog types; the room picker
	// only uses gameplay (2) and material (3). Keep the server total so paging
	// can continue past filtered items.
	filtered := make([]Component, 0, len(components))
	for _, component := range components {
		if component.FirstType == 2 || component.FirstType == 3 {
			filtered = append(filtered, component)
		}
	}
	total := int(envelope.Total)
	if total < len(filtered) {
		total = len(filtered)
	}
	return ComponentSearchResult{Components: filtered, Total: total}, nil
}

// componentEntityString reads an id/order field without losing 64-bit precision.
func componentEntityString(raw json.RawMessage, keys ...string) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var entity map[string]any
	if decoder.Decode(&entity) != nil {
		return ""
	}
	for _, key := range keys {
		switch value := entity[key].(type) {
		case string:
			if text := strings.TrimSpace(value); text != "" && text != "0" {
				return text
			}
		case json.Number:
			if text := value.String(); text != "" && text != "0" {
				return text
			}
		case float64:
			if value != 0 {
				return strconv.FormatInt(int64(value), 10)
			}
		}
	}
	return ""
}

func componentEntityPresent(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) && !bytes.Equal(trimmed, []byte("{}"))
}

// ClaimFreeComponent performs the official 0-diamond claim for one item. It
// refuses paid items, never downloads the package, and only polls the order for
// a short window. The caller refreshes the owned list afterwards.
func (c *Client) ClaimFreeComponent(ctx context.Context, itemID string) (ComponentClaim, error) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return ComponentClaim{}, fmt.Errorf("缺少组件 item_id")
	}
	details, err := c.ComponentDetails(ctx, []string{itemID})
	if err != nil {
		return ComponentClaim{}, err
	}
	if len(details) == 0 {
		return ComponentClaim{}, fmt.Errorf("组件详情为空，无法领取")
	}
	component := details[0]
	if component.Diamond != 0 || component.Points != 0 {
		return ComponentClaim{}, fmt.Errorf(
			"只支持领取免费组件（当前需要 %d 钻石 / %d 积分）",
			component.Diamond, component.Points,
		)
	}
	gateway, err := c.componentGateway()
	if err != nil {
		return ComponentClaim{}, err
	}
	purchaseBody, _ := json.Marshal(map[string]any{
		"item_id":  itemID,
		"buy_path": "组件详情页",
		"expertcomment_info": map[string]any{
			"expertcomment_id": "0",
			"expert_id":        "0",
			"video_url":        "0",
		},
		"coupon_ids": []any{},
		"cdk_code":   "",
	})
	envelope, err := c.socialRequest(ctx, gateway, "/pe-purchase-item/", purchaseBody)
	if err != nil {
		return ComponentClaim{}, err
	}
	orderID := componentEntityString(envelope.Entity, "entity_id", "order_id", "orderid")
	if orderID == "" {
		return ComponentClaim{}, fmt.Errorf("领取响应缺少订单号")
	}
	claim := ComponentClaim{ItemID: itemID, Name: component.Name, OrderID: orderID}
	resultBody, _ := json.Marshal(map[string]any{"orderid": orderID, "buy_type": 0})
	for attempt := 0; attempt < 10; attempt++ {
		result, callErr := c.socialCall(ctx, gateway, "/buy-item-result", resultBody)
		if callErr == nil && result.Code == 0 && componentEntityPresent(result.Entity) {
			claim.Confirmed = true
			return claim, nil
		}
		select {
		case <-ctx.Done():
			return claim, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return claim, nil
}
