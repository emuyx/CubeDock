package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/emuyx/cubedock/internal/core"
)

// roomDiscover runs one read-only room discovery request (local multiplayer
// list, local recommendation, or single-room info). Results may contain other
// players' room data: they are returned to the console caller only and are
// never logged, recorded as events, or stored.
func (h *consoleHandler) roomDiscover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index       int    `json:"index"`
		UID         string `json:"uid"`
		Email       string `json:"email"`
		Kind        string `json:"kind"`
		Limit       int    `json:"limit"`
		FilterLabel *int   `json:"filter_label"`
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
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	result, err := h.discoveryAPI.DiscoverRooms(ctx, body.Index, core.RoomDiscoveryRequest{
		Kind: body.Kind, Limit: body.Limit, FilterLabel: body.FilterLabel,
	})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, core.ErrRoomDiscoveryRequest) {
			status = http.StatusBadRequest
		}
		http.Error(w, err.Error(), status)
		return
	}
	respond(w, result)
}
