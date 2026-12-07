package server

import (
	"encoding/json"
	"net/http"

	"github.com/emuyx/cubedock/internal/core"
)

func (h *consoleHandler) start(w http.ResponseWriter, _ *http.Request) {
	if err := h.rooms.Start(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) stop(w http.ResponseWriter, _ *http.Request) {
	h.rooms.Stop()
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) startRoom(w http.ResponseWriter, r *http.Request) {
	h.roomAction(w, r, h.rooms.StartAccount)
}

func (h *consoleHandler) setAutoFriend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index   int    `json:"index"`
		UID     string `json:"uid"`
		Email   string `json:"email"`
		Enabled bool   `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	if err := h.rooms.SetAutoFriendMembers(body.Index, body.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"ok": true, "enabled": body.Enabled})
}

func (h *consoleHandler) stopRoom(w http.ResponseWriter, r *http.Request) {
	h.roomAction(w, r, h.rooms.StopAccount)
}

func (h *consoleHandler) restartRoom(w http.ResponseWriter, r *http.Request) {
	h.roomAction(w, r, h.rooms.RestartAccount)
}

func (h *consoleHandler) roomAction(w http.ResponseWriter, r *http.Request, action func(int) error) {
	var body struct {
		Index int    `json:"index"`
		UID   string `json:"uid"`
		Email string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	if err := action(body.Index); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) updateRoomSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index    int               `json:"index"`
		UID      string            `json:"uid"`
		Email    string            `json:"email"`
		Settings core.RoomSettings `json:"settings"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	revision, err := h.rooms.UpdateRoomSettings(r.Context(), body.Index, body.Settings)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"ok": true, "config_revision": revision})
}

func (h *consoleHandler) setDebug(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || body.Enabled == nil {
		http.Error(w, "请指定 enabled 为 true 或 false", http.StatusBadRequest)
		return
	}
	if err := h.config.SetDebug(*body.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) runConsole(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Command string `json:"command"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	result, err := h.rooms.RunCommand(body.Command)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, result)
}

func (h *consoleHandler) exit(w http.ResponseWriter, _ *http.Request) {
	respond(w, map[string]bool{"ok": true})
	h.rooms.RequestExit()
}
