package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConfigSchemaEndpoint(t *testing.T) {
	handler := newConsoleTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/api/config/schema", nil)
	recorder := httptest.NewRecorder()
	handler.configSchema(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var schema struct {
		Version int `json:"version"`
		Groups  []struct {
			Key   string `json:"key"`
			Label string `json:"label"`
		} `json:"groups"`
		Fields []struct {
			Key   string `json:"key"`
			Label string `json:"label"`
			Group string `json:"group"`
			Type  string `json:"type"`
		} `json:"fields"`
		Templates []struct {
			Key    string         `json:"key"`
			Label  string         `json:"label"`
			Values map[string]any `json:"values"`
		} `json:"templates"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &schema); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	if schema.Version != 1 || len(schema.Groups) == 0 || len(schema.Fields) == 0 {
		t.Fatalf("unexpected schema: %+v", schema)
	}
	foundName := false
	for _, field := range schema.Fields {
		if field.Key == "name" && field.Type == "text" && field.Label != "" && field.Group != "" {
			foundName = true
		}
	}
	if !foundName {
		t.Fatal("schema has no name field")
	}
	foundTransfer := false
	for _, template := range schema.Templates {
		if template.Key == "local-transfer" && template.Values["connection_mode"] == "transfer" {
			foundTransfer = true
		}
	}
	if !foundTransfer {
		t.Fatalf("missing local-transfer template: %+v", schema.Templates)
	}
}
