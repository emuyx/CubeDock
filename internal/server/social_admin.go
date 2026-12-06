package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

func parseFriendUID(value string) (uint64, error) {
	return strconv.ParseUint(value, 10, 64)
}

func (h *consoleHandler) socialProfile(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil {
		http.Error(w, "请指定账号序号", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	profile, err := h.socialAPI.SocialProfile(ctx, index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"profile": profile})
}

func (h *consoleHandler) socialFriends(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil {
		http.Error(w, "请指定账号序号", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	friends, err := h.socialAPI.SocialFriends(ctx, index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"friends": friends})
}

func (h *consoleHandler) socialSearchFriends(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil {
		http.Error(w, "请指定账号序号", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	friends, err := h.socialAPI.SocialSearchFriends(ctx, index, r.URL.Query().Get("q"), r.URL.Query().Get("role_id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"friends": friends})
}

type socialFriendBody struct {
	Index     int    `json:"index"`
	FriendUID string `json:"friend_uid"`
	Comment   string `json:"comment"`
	Mark      string `json:"mark"`
	UID       string `json:"uid"`
	Email     string `json:"email"`
}

func (h *consoleHandler) socialAddFriend(w http.ResponseWriter, r *http.Request) {
	var body socialFriendBody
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
	uid, err := parseFriendUID(body.FriendUID)
	if err != nil || uid == 0 {
		http.Error(w, "好友 UID 无效", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := h.socialAPI.SocialAddFriend(ctx, body.Index, uid, body.Comment); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) socialDeleteFriend(w http.ResponseWriter, r *http.Request) {
	var body socialFriendBody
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
	uid, err := parseFriendUID(body.FriendUID)
	if err != nil || uid == 0 {
		http.Error(w, "好友 UID 无效", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := h.socialAPI.SocialDeleteFriend(ctx, body.Index, uid); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) socialMarkFriend(w http.ResponseWriter, r *http.Request) {
	var body socialFriendBody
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
	uid, err := parseFriendUID(body.FriendUID)
	if err != nil || uid == 0 {
		http.Error(w, "好友 UID 无效", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := h.socialAPI.SocialMarkFriend(ctx, body.Index, uid, body.Mark); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) socialGroups(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil {
		http.Error(w, "请指定账号序号", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	groups, err := h.socialAPI.SocialFriendGroups(ctx, index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"groups": groups})
}

type socialGroupBody struct {
	Index      int     `json:"index"`
	GroupID    uint64  `json:"group_id"`
	Name       string  `json:"name"`
	AddUIDs    uidList `json:"add_uids"`
	RemoveUIDs uidList `json:"remove_uids"`
	UID        string  `json:"uid"`
	Email      string  `json:"email"`
}

func (h *consoleHandler) socialAddGroup(w http.ResponseWriter, r *http.Request) {
	var body socialGroupBody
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
	groupID, err := h.socialAPI.SocialAddFriendGroup(ctx, body.Index, body.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"ok": true, "group_id": groupID})
}

func (h *consoleHandler) socialEditGroup(w http.ResponseWriter, r *http.Request) {
	var body socialGroupBody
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
	if err := h.socialAPI.SocialEditFriendGroup(ctx, body.Index, body.GroupID, body.Name,
		[]uint64(body.AddUIDs), []uint64(body.RemoveUIDs)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) socialDeleteGroup(w http.ResponseWriter, r *http.Request) {
	var body socialGroupBody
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
	if err := h.socialAPI.SocialDeleteFriendGroup(ctx, body.Index, body.GroupID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

type socialProfileBody struct {
	Index     int    `json:"index"`
	Signature string `json:"signature"`
	HeadImage string `json:"head_image"`
	FrameID   string `json:"frame_id"`
	DataType  int    `json:"data_type"`
	Visible   *bool  `json:"visible"`
	UID       string `json:"uid"`
	Email     string `json:"email"`
}

func (h *consoleHandler) socialSetSignature(w http.ResponseWriter, r *http.Request) {
	var body socialProfileBody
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
	if err := h.socialAPI.SocialSetSignature(ctx, body.Index, body.Signature); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) socialSetAvatar(w http.ResponseWriter, r *http.Request) {
	var body socialProfileBody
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
	if err := h.socialAPI.SocialSetAvatar(ctx, body.Index, body.HeadImage); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) socialSetHeadFrame(w http.ResponseWriter, r *http.Request) {
	var body socialProfileBody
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
	if err := h.socialAPI.SocialSetHeadFrame(ctx, body.Index, body.FrameID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) socialSetVisible(w http.ResponseWriter, r *http.Request) {
	var body socialProfileBody
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || body.Visible == nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := h.socialAPI.SocialSetDataVisible(ctx, body.Index, body.DataType, *body.Visible); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}
