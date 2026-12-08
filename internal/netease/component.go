package netease

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Component is one item from the NetEase component center. Only metadata is
// exposed; tokens and account identifiers stay inside Client.
type Component struct {
	ItemID     string `json:"item_id"`
	Name       string `json:"name,omitempty"`
	Size       string `json:"size,omitempty"`
	MD5        string `json:"md5,omitempty"`
	Diamond    int    `json:"diamond"`
	BuyState   int    `json:"buy_state,omitempty"`
	FirstType  int    `json:"first_type,omitempty"`
	SecondType int    `json:"second_type,omitempty"`
	Developer  string `json:"developer,omitempty"`
	IconURL    string `json:"icon_url,omitempty"`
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

// OwnedComponents lists the components the account already owns. This is the
// source for the account-level lobby-card display list.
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
	var raw []map[string]any
	if len(envelope.Entities) > 0 {
		_ = json.Unmarshal(envelope.Entities, &raw)
	}
	components := make([]Component, 0, len(raw))
	for _, item := range raw {
		component := Component{
			ItemID:     componentString(item["item_id"]),
			Name:       componentString(item["res_name"]),
			Size:       componentString(item["res_size"]),
			MD5:        componentString(item["res_md5"]),
			Diamond:    componentInt(item["diamond"]),
			BuyState:   componentInt(item["buy_state"]),
			FirstType:  componentInt(item["first_type"]),
			SecondType: componentInt(item["second_type"]),
			Developer:  componentString(item["developer_name"]),
			IconURL:    componentString(item["title_image_url"]),
		}
		if component.ItemID != "" {
			components = append(components, component)
		}
	}
	return components, nil
}
