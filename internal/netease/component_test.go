package netease

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newComponentTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	client := &Client{HTTP: server.Client()}
	client.g79.APIGatewayURL = server.URL
	client.g79.WebServerURL = server.URL
	client.creds = Credentials{UserID: "1", Token: "token"}
	return client
}

func TestSearchComponentsParsesKeywordResults(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pe-item/query/search-by-keyword/" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if r.Header.Get("user-id") == "" || r.Header.Get("user-token") == "" {
			t.Fatal("missing account headers")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["keyword"] != "材质" {
			t.Fatalf("keyword = %v", body["keyword"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":  0,
			"total": "199",
			"entities": []map[string]any{
				{
					"item_id":         "4692104640081306708",
					"res_name":        "三叉戟趋同原版",
					"diamond":         0,
					"points":          0,
					"first_type":      3,
					"second_type":     11,
					"normal_number":   "0682359",
					"vanity_number":   "",
					"title_image_url": "",
					"pic_url_list":    []string{"https://example.test/a.png", "https://example.test/b.png"},
				},
			},
		})
	}))
	result, err := client.SearchComponents(context.Background(), ComponentQuery{Keyword: "材质", Length: 10})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 199 || len(result.Components) != 1 || result.Exact {
		t.Fatalf("result = %+v", result)
	}
	got := result.Components[0]
	if got.ItemID != "4692104640081306708" || got.Name != "三叉戟趋同原版" || got.Diamond != 0 || !got.Free {
		t.Fatalf("component = %+v", got)
	}
	if got.NormalNumber != "0682359" || len(got.Images) != 2 || got.IconURL != "https://example.test/a.png" {
		t.Fatalf("component metadata = %+v", got)
	}
}

func TestSearchComponentsMatchesComponentCode(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pe-item/query/search-by-keyword/" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":  0,
			"total": "10",
			"entities": []map[string]any{
				{"item_id": "4692052136742230633", "res_name": "极简卡通", "normal_number": "0682359", "first_type": 3},
				{"item_id": "4692052136742230000", "res_name": "其他", "normal_number": "1234567", "first_type": 3},
			},
		})
	}))
	result, err := client.SearchComponents(context.Background(), ComponentQuery{Keyword: "682359", FirstType: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Exact || result.Total != 1 || len(result.Components) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if result.Components[0].Name != "极简卡通" {
		t.Fatalf("component = %+v", result.Components[0])
	}
}

func TestSearchComponentsNumericFallsBackToDetails(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pe-item/query/search-by-keyword/":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "total": "0", "entities": []map[string]any{}})
		case "/pe-item/query/search-by-id-list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"entities": []map[string]any{
					{"item_id": "4692052136742230633", "res_name": "极简卡通", "first_type": 3},
				},
			})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	result, err := client.SearchComponents(context.Background(), ComponentQuery{Keyword: "4692052136742230633"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Exact || len(result.Components) != 1 || result.Components[0].Name != "极简卡通" {
		t.Fatalf("result = %+v", result)
	}
}

func TestComponentDetailsSendsItemIDList(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pe-item/query/search-by-id-list" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		var body struct {
			IDs []string `json:"item_id_list"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.IDs) != 1 || body.IDs[0] != "4692104640081306708" {
			t.Fatalf("ids = %v", body.IDs)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"entities": []map[string]any{
				{"item_id": "4692104640081306708", "res_name": "三叉戟趋同原版", "diamond": 0},
			},
		})
	}))
	components, err := client.ComponentDetails(context.Background(), []string{"4692104640081306708"})
	if err != nil {
		t.Fatal(err)
	}
	if len(components) != 1 || components[0].Name != "三叉戟趋同原版" {
		t.Fatalf("components = %+v", components)
	}
}

func TestSearchDevelopersParsesResults(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pe-developer-homepage/search_developer_by_keyword" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["keyword"] != "像素" {
			t.Fatalf("keyword = %v", body["keyword"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":  0,
			"total": 1,
			"entities": []map[string]any{
				{"developer_info_id": "7001", "developer_name": "像素奇", "headimg": "https://example.test/a.png"},
			},
		})
	}))
	result, err := client.SearchDevelopers(context.Background(), "像素", 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Developers) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if got := result.Developers[0]; got.ID != "7001" || got.Name != "像素奇" || got.AvatarURL == "" {
		t.Fatalf("developer = %+v", got)
	}
}

func TestDeveloperComponentsFiltersByType(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pe-developer-homepage/load_items_by_developer_info_id" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["developer_info_id"] != "7001" || body["first_type"] != float64(3) {
			t.Fatalf("body = %v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":  0,
			"total": 1,
			"entities": []map[string]any{
				{"item_id": "4692052136742230633", "res_name": "极简卡通", "diamond": 0, "first_type": 3},
				{"item_id": "4000000000000000001", "res_name": "地图", "diamond": 0, "first_type": 1},
			},
		})
	}))
	result, err := client.DeveloperComponents(context.Background(), "7001", ComponentQuery{FirstType: 3, Length: 20})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Components) != 1 || result.Components[0].Name != "极简卡通" {
		t.Fatalf("result = %+v", result)
	}
}

func TestClaimFreeComponentRejectsPaidItem(t *testing.T) {
	purchased := false
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pe-item/query/search-by-id-list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"entities": []map[string]any{
					{"item_id": "1", "res_name": "付费材质", "diamond": 1000},
				},
			})
		case "/pe-purchase-item/":
			purchased = true
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	if _, err := client.ClaimFreeComponent(context.Background(), "1"); err == nil {
		t.Fatal("expected paid item to be rejected")
	}
	if purchased {
		t.Fatal("purchase request must not be sent for a paid item")
	}
}

func TestClaimFreeComponentPurchasesAndConfirms(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pe-item/query/search-by-id-list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"entities": []map[string]any{
					{"item_id": "4692104640081306708", "res_name": "三叉戟趋同原版", "diamond": 0},
				},
			})
		case "/pe-purchase-item/":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "entity": map[string]any{"entity_id": "70001"}})
		case "/buy-item-result":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "entity": map[string]any{"orderid": "70001"}})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	claim, err := client.ClaimFreeComponent(context.Background(), "4692104640081306708")
	if err != nil {
		t.Fatal(err)
	}
	if !claim.Confirmed || claim.OrderID != "70001" || claim.Name != "三叉戟趋同原版" {
		t.Fatalf("claim = %+v", claim)
	}
}

func TestOwnedComponentsParsesPurchasedItems(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pe-user-item-purchase/" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if r.Header.Get("user-id") == "" || r.Header.Get("user-token") == "" {
			t.Fatal("missing account headers")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"entities": []map[string]any{
				{
					"item_id":         "4632802189343756763",
					"res_name":        "经典材质",
					"res_size":        "1491569",
					"res_md5":         "c7e66fff31c088eb40716ac57774b8ac",
					"diamond":         0,
					"buy_state":       1,
					"first_type":      3,
					"second_type":     11,
					"developer_name":  "开花组搬运工",
					"title_image_url": "",
				},
				{
					"item_id":     "4652731824186110452",
					"res_name":    "新手教程玩法展示",
					"diamond":     0,
					"first_type":  2,
					"second_type": 6,
				},
				{
					"item_id":     "4000000000000000001",
					"res_name":    "某地图",
					"diamond":     0,
					"first_type":  1,
					"second_type": 1,
				},
			},
		})
	}))
	defer server.Close()

	client := &Client{HTTP: server.Client()}
	client.g79.WebServerURL = server.URL
	client.creds = Credentials{UserID: "1", Token: "token"}
	components, err := client.OwnedComponents(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Maps (first_type 1) are filtered; gameplay (2) and material (3) stay.
	if len(components) != 2 {
		t.Fatalf("components = %d", len(components))
	}
	got := components[0]
	if got.ItemID != "4632802189343756763" || got.Name != "经典材质" || got.Developer != "开花组搬运工" || got.Diamond != 0 {
		t.Fatalf("component = %+v", got)
	}
	for _, component := range components {
		if component.FirstType == 1 {
			t.Fatalf("map component was not filtered: %+v", component)
		}
	}
}

func TestClaimFreeComponentRejectsPointsItem(t *testing.T) {
	purchased := false
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pe-item/query/search-by-id-list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"entities": []map[string]any{
					{"item_id": "2", "res_name": "积分组件", "diamond": 0, "points": 500},
				},
			})
		case "/pe-purchase-item/":
			purchased = true
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	if _, err := client.ClaimFreeComponent(context.Background(), "2"); err == nil {
		t.Fatal("expected points item to be rejected")
	}
	if purchased {
		t.Fatal("purchase request must not be sent for a points item")
	}
}

func TestSearchComponentsSendsPagination(t *testing.T) {
	var keywordBody map[string]any
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		switch r.URL.Path {
		case "/pe-item/query/search-by-keyword/":
			keywordBody = body
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0, "total": "40",
				"entities": []map[string]any{
					{"item_id": "1", "res_name": "材质一", "diamond": 0, "points": 0, "first_type": 3},
					{"item_id": "2", "res_name": "玩法一", "diamond": 0, "points": 0, "first_type": 2},
				},
			})
		case "/pe-item/query/search-by-type/":
			keywordBody = body
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "total": "0", "entities": []map[string]any{}})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	result, err := client.SearchComponents(context.Background(), ComponentQuery{
		Keyword: "材质", FirstType: 3, SecondType: 11, Offset: 20, Length: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if keywordBody["offset"] != float64(20) || keywordBody["length"] != float64(10) ||
		keywordBody["first_type"] != float64(3) || keywordBody["second_type"] != float64(11) ||
		keywordBody["channel_id"] != float64(5) {
		t.Fatalf("keyword body = %v", keywordBody)
	}
	// Keyword search with first_type keeps only the requested category.
	if len(result.Components) != 1 || result.Components[0].ItemID != "1" || result.Total != 40 {
		t.Fatalf("result = %+v", result)
	}
	if _, err := client.SearchComponents(context.Background(), ComponentQuery{
		FirstType: 3, Offset: 50, Length: 99,
	}); err != nil {
		t.Fatal(err)
	}
	if keywordBody["first_type"] != float64(3) || keywordBody["offset"] != float64(50) || keywordBody["length"] != float64(50) {
		t.Fatalf("type body = %v", keywordBody)
	}
}

func TestClaimFreeComponentTimeoutReturnsUnconfirmed(t *testing.T) {
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pe-item/query/search-by-id-list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"entities": []map[string]any{
					{"item_id": "3", "res_name": "免费材质", "diamond": 0, "points": 0},
				},
			})
		case "/pe-purchase-item/":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "entity": map[string]any{"entity_id": "90001"}})
		case "/buy-item-result":
			// Purchase accepted but the order has not settled yet.
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "entity": map[string]any{}})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	claim, err := client.ClaimFreeComponent(ctx, "3")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if claim.OrderID != "90001" || claim.Confirmed {
		t.Fatalf("claim = %+v, want unconfirmed order", claim)
	}
}

func TestClaimFreeComponentPurchaseFailure(t *testing.T) {
	attempts := 0
	client := newComponentTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pe-item/query/search-by-id-list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"entities": []map[string]any{
					{"item_id": "4", "res_name": "免费材质", "diamond": 0, "points": 0},
				},
			})
		case "/pe-purchase-item/":
			attempts++
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 10002, "message": "领取失败"})
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
	}))
	if _, err := client.ClaimFreeComponent(context.Background(), "4"); err == nil {
		t.Fatal("expected purchase failure error")
	}
	if attempts != 1 {
		t.Fatalf("purchase attempts = %d, want 1", attempts)
	}
}
