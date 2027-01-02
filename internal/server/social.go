package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/netease"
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
		// The players panel polls this endpoint while a room is still starting.
		// A not-yet-ready social session is a transient state, not a failed
		// request: answer 200 with an empty list so the console does not log a
		// red HTTP error on every start.
		if errors.Is(err, core.ErrRoomSocialUnavailable) {
			respond(w, map[string]any{"friends": []netease.Friend{}, "available": false})
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"friends": friends, "available": true})
}

// uidList accepts friend UIDs as JSON numbers or strings. The WebUI renders
// Friend.UID as a string (uint64 JSON), so sending string entries must work.
type uidList []uint64

func (l *uidList) UnmarshalJSON(data []byte) error {
	var numbers []uint64
	if err := json.Unmarshal(data, &numbers); err == nil {
		*l = numbers
		return nil
	}
	var texts []string
	if err := json.Unmarshal(data, &texts); err != nil {
		return err
	}
	parsed := make([]uint64, 0, len(texts))
	for _, text := range texts {
		value, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return err
		}
		parsed = append(parsed, value)
	}
	*l = parsed
	return nil
}

type roomSocialBody struct {
	Index int     `json:"index"`
	UID   string  `json:"uid"`
	Email string  `json:"email"`
	UIDs  uidList `json:"uids"`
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
	result, err := h.socialAPI.InviteFriends(ctx, body.Index, []uint64(body.UIDs))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, result)
}

func (h *consoleHandler) addFriendFromRoom(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index  int    `json:"index"`
		Target string `json:"target"`
		UID    string `json:"uid"`
		Email  string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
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
	player, err := h.socialAPI.AddFriendFromRoom(ctx, body.Index, body.Target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"ok": true, "player": player})
}

func (h *consoleHandler) addFriendToRoomMember(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index        int    `json:"index"`
		RoomPlayerID uint32 `json:"room_player_id"`
		UID          string `json:"uid"`
		Email        string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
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
	if err := h.socialAPI.AddFriendToRoomMember(ctx, body.Index, body.RoomPlayerID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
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
	if err := h.socialAPI.RemoveRoomWhitelist(ctx, body.Index, []uint64(body.UIDs)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}
