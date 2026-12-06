package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

func (h *consoleHandler) friendList(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil {
		http.Error(w, "请指定账号序号", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	friends, err := h.socialAPI.RoomFriends(ctx, index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"friends": friends})
}

type roomSocialBody struct {
	Index int      `json:"index"`
	UID   string   `json:"uid"`
	Email string   `json:"email"`
	UIDs  []uint64 `json:"uids"`
}

func (h *consoleHandler) inviteRoomFriends(w http.ResponseWriter, r *http.Request) {
	var body roomSocialBody
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := h.socialAPI.InviteFriends(ctx, body.Index, body.UIDs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, result)
}

func (h *consoleHandler) removeRoomWhitelist(w http.ResponseWriter, r *http.Request) {
	var body roomSocialBody
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := h.socialAPI.RemoveRoomWhitelist(ctx, body.Index, body.UIDs); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}
