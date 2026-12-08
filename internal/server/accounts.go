package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/redact"
)

// errAccountChanged protects index-based account actions when another UI
// removed or reordered accounts between the snapshot and the click.
var errAccountChanged = errors.New("账号列表已变化，请刷新页面后重试")

func (h *consoleHandler) validateAccount(index int, uid, email string) error {
	if uid == "" && email == "" {
		return nil
	}
	accounts := h.accounts.Accounts()
	if index < 0 || index >= len(accounts) {
		return errAccountChanged
	}
	account := accounts[index]
	// UID is stable across re-login; email is the fallback for accounts whose
	// profile has not been resolved yet.
	if uid != "" {
		if account.UID != uid {
			return errAccountChanged
		}
		return nil
	}
	if account.Email != email {
		return errAccountChanged
	}
	return nil
}

func (h *consoleHandler) setAccountKeepOnline(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index   int    `json:"index"`
		Enabled *bool  `json:"enabled"`
		UID     string `json:"uid"`
		Email   string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || body.Enabled == nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	if err := h.accounts.SetAccountKeepOnline(body.Index, *body.Enabled); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) accountError(w http.ResponseWriter, err error) {
	if errors.Is(err, errAccountChanged) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

func (h *consoleHandler) assignProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index     int    `json:"index"`
		ProfileID string `json:"profile_id"`
		UID       string `json:"uid"`
		Email     string `json:"email"`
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
	if err := h.accounts.AssignAccountProfile(body.Index, body.ProfileID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.state.Record("账号", fmt.Sprintf("房间 %d 已切换配置方案：%s", body.Index+1, body.ProfileID))
	respond(w, map[string]any{"ok": true, "index": body.Index, "profile_id": body.ProfileID})
}

func (h *consoleHandler) removeAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index int    `json:"index"`
		UID   string `json:"uid"`
		Email string `json:"email"`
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
	if err := h.accounts.RemoveAccount(body.Index); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.state.Record("账号", fmt.Sprintf("已移除房间 %d 的网易账号", body.Index+1))
	respond(w, map[string]bool{"ok": true})
}

func (h *consoleHandler) refreshProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index int    `json:"index"`
		UID   string `json:"uid"`
		Email string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if h.state.Snapshot().Running {
		http.Error(w, "请先停止房间，再验证账号", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	token, err := h.accounts.Token(body.Index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	accounts := h.accounts.Accounts()
	if body.Index < 0 || body.Index >= len(accounts) {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	method, err := netease.ParseAuthMethod(accounts[body.Index].AuthMethod)
	if err != nil {
		http.Error(w, "账号登录方式无效", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	profile, fetchErr := auth.LookupProfileFor(ctx, method, token)
	if fetchErr != nil {
		message := redact.Sanitize(fetchErr.Error(), token)
		_ = h.accounts.UpdateAccountProfile(body.Index, "", "", 0, "", message)
		h.state.Record("账号", fmt.Sprintf("房间 %d 游戏名解析失败：%s", body.Index+1, message))
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	if err := h.accounts.UpdateAccountProfile(body.Index, profile.Name, profile.UID, profile.Level, profile.AvatarURL, ""); err != nil {
		http.Error(w, "保存账号资料失败", http.StatusInternalServerError)
		return
	}
	h.state.Record("账号", fmt.Sprintf("房间 %d 游戏名解析成功：%s（UID %s）", body.Index+1, profile.Name, profile.UID))
	respond(w, map[string]any{"ok": true, "name": profile.Name, "uid": profile.UID, "level": profile.Level, "avatar_url": profile.AvatarURL})
}

// setAccountName sets the game name for a new account that has no name yet.
// The session was already saved by the login flow; this endpoint only needs
// the stored token and the operator-supplied name.
func (h *consoleHandler) setAccountName(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index int    `json:"index"`
		Name  string `json:"name"`
		UID   string `json:"uid"`
		Email string `json:"email"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if h.state.Snapshot().Running {
		http.Error(w, "请先停止房间，再设置游戏名", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(body.Name)
	if body.Index < 0 || name == "" {
		http.Error(w, "请指定账号序号和游戏名", http.StatusBadRequest)
		return
	}
	if err := h.validateAccount(body.Index, body.UID, body.Email); err != nil {
		h.accountError(w, err)
		return
	}
	accounts := h.accounts.Accounts()
	if body.Index >= len(accounts) {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	token, err := h.accounts.Token(body.Index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	method, err := netease.ParseAuthMethod(accounts[body.Index].AuthMethod)
	if err != nil {
		http.Error(w, "账号登录方式无效", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	profile, err := auth.SetPlayerName(ctx, method, token, name)
	if err != nil {
		message := redact.Sanitize(err.Error(), token)
		h.state.Record("账号", fmt.Sprintf("房间 %d 设置游戏名失败：%s", body.Index+1, message))
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	if err := h.accounts.UpdateAccountProfile(body.Index, profile.Name, profile.UID, profile.Level, profile.AvatarURL, ""); err != nil {
		http.Error(w, "保存账号资料失败", http.StatusInternalServerError)
		return
	}
	h.state.Record("账号", fmt.Sprintf("房间 %d 已设置游戏名：%s", body.Index+1, profile.Name))
	respond(w, map[string]any{
		"ok": true, "index": body.Index, "name": profile.Name,
		"uid": profile.UID, "level": profile.Level, "avatar_url": profile.AvatarURL,
	})
}

func (h *consoleHandler) accountPassword(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		http.Error(w, "本地保存的密码仅允许本机控制台读取", http.StatusForbidden)
		return
	}
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil || index < 0 {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	password, saved, err := h.accounts.AccountPassword(index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"saved": saved, "password": password})
}

func (h *consoleHandler) saveAccountPassword(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		http.Error(w, "本地保存的密码仅允许本机控制台写入", http.StatusForbidden)
		return
	}
	var body struct {
		Index    int    `json:"index"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || body.Index < 0 {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.accounts.SaveAccountPassword(body.Index, body.Password); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"ok": true, "saved": body.Password != ""})
}

func (h *consoleHandler) accountProfileID(index int) string {
	accounts := h.accounts.Accounts()
	if index < 0 || index >= len(accounts) {
		return ""
	}
	return accounts[index].ProfileID
}

// setAccountDisplayMods stores the account-level component list shown on the
// lobby room card. It only labels the card; it never sets ItemIDs, so clients
// do not download or apply components the backend cannot serve.
func (h *consoleHandler) setAccountDisplayMods(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index int      `json:"index"`
		IDs   []string `json:"ids"`
		UID   string   `json:"uid"`
		Email string   `json:"email"`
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
	if err := h.accounts.SetAccountDisplayMods(body.Index, body.IDs); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ids := h.accounts.AccountDisplayMods(body.Index)
	h.state.Record("账号", fmt.Sprintf("房间 %d 展示组件已更新（%d 个）", body.Index+1, len(ids)))
	respond(w, map[string]any{"ok": true, "display_mod_ids": ids})
}

// accountComponents lists the account's owned component-center items for the
// lobby-card display picker. It is read-only and never triggers a download.
func (h *consoleHandler) accountComponents(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil || index < 0 {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	components, err := h.accounts.AccountComponents(ctx, index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"index": index, "components": components})
}
