package netease

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
	if len(components) != 1 {
		t.Fatalf("components = %d", len(components))
	}
	got := components[0]
	if got.ItemID != "4632802189343756763" || got.Name != "经典材质" || got.Developer != "开花组搬运工" || got.Diamond != 0 {
		t.Fatalf("component = %+v", got)
	}
}
