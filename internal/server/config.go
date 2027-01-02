package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
)

// configSchema exposes the profile editor schema: labels, help text, grouping,
// input types, bounds, defaults and templates for GET /api/config/schema.
func (h *consoleHandler) configSchema(w http.ResponseWriter, _ *http.Request) {
	respond(w, config.ProfileSchema())
}

func (h *consoleHandler) saveConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Config   config.Config `json:"config"`
		Revision *uint64       `json:"revision"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		http.Error(w, "配置 JSON 无效", http.StatusBadRequest)
		return
	}
	var err error
	if body.Revision != nil {
		err = h.config.ConfigureIfRevision(body.Config, *body.Revision)
	} else {
		err = h.config.Configure(body.Config)
	}
	if errors.Is(err, core.ErrConfigChanged) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"ok": true, "config_revision": h.state.Snapshot().ConfigRevision})
}
