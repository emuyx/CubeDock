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
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/redact"
)

// errAccountChanged protects index-based account actions when another UI
// removed or reordered accounts between the snapshot and the click.
var errAccountChanged = errors.New("账号列表已变化，请刷新页面后重试")

// Seams over the auth package so handler tests can simulate NetEase
// responses without network access.
var (
	lookupProfileFor = auth.LookupProfileFor
	setPlayerName    = auth.SetPlayerName
)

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
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	profile, fetchErr := lookupProfileFor(ctx, method, token)
	if fetchErr != nil && netease.IsCredentialError(fetchErr) {
		// A saved password lets an expired session be renewed automatically;
		// retry the profile lookup with the fresh token.
		if h.accounts.AutoRenewAccount(ctx, body.Index, func(level, message string) {
			h.state.RecordLevel("账号", level, message)
		}) {
			if renewed, tokenErr := h.accounts.Token(body.Index); tokenErr == nil && renewed != "" {
				token = renewed
				profile, fetchErr = lookupProfileFor(ctx, method, token)
			}
		}
	}
	if fetchErr != nil {
		message := redact.Sanitize(fetchErr.Error(), token)
		_ = h.accounts.SetAccountProfileError(body.Index, token, message)
		if netease.IsCredentialError(fetchErr) {
			_ = h.accounts.SetAccountSessionError(body.Index, token, "登录已过期，请更新登录")
		}
		h.state.RecordLevel("账号", core.EventLevelWarn, fmt.Sprintf("房间 %d 游戏名解析失败：%s", body.Index+1, message))
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	if err := h.accounts.UpdateAccountHealthForToken(body.Index, token, profile.Name, profile.UID, profile.Level, profile.AvatarURL, ""); err != nil {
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
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	profile, err := setPlayerName(ctx, method, token, name)
	if err != nil && netease.IsCredentialError(err) {
		// Same recovery as refreshProfile: a saved password lets an expired
		// session be renewed automatically, then retry once with the fresh token.
		if h.accounts.AutoRenewAccount(ctx, body.Index, func(level, message string) {
			h.state.RecordLevel("账号", level, message)
		}) {
			if renewed, tokenErr := h.accounts.Token(body.Index); tokenErr == nil && renewed != "" {
				token = renewed
				profile, err = setPlayerName(ctx, method, token, name)
			}
		}
	}
	if err != nil {
		message := redact.Sanitize(err.Error(), token)
		if netease.IsCredentialError(err) {
			_ = h.accounts.SetAccountSessionError(body.Index, token, "登录已过期，请更新登录")
		}
		h.state.RecordLevel("账号", core.EventLevelWarn, fmt.Sprintf("房间 %d 设置游戏名失败：%s", body.Index+1, message))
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
	// Never send the stored password back to the browser: the console only
	// needs to know whether one is saved. Update-login requests with an empty
	// password use the saved value server-side (loginPassword).
	_, saved, err := h.accounts.AccountPassword(index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"saved": saved})
}

// loginPassword resolves the password for a login request. An explicit
// password wins; an empty password on an update-login request (index set)
// falls back to the locally saved password, so the stored plaintext never has
// to be sent back to the browser first.
func (h *consoleHandler) loginPassword(index *int, supplied string) (string, error) {
	if supplied != "" || index == nil {
		return supplied, nil
	}
	password, saved, err := h.accounts.AccountPassword(*index)
	if err != nil {
		return "", err
	}
	if !saved {
		return "", nil
	}
	return password, nil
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

// accountComponents lists the account's owned component-center items. It is a
// read-only "favorites" source for the room component picker; a room does not
// require those items to be owned.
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

// componentSearch performs a read-only component-center search. The account
// index selects the signed session used for the request; the metadata itself is
// public.
func (h *consoleHandler) componentSearch(w http.ResponseWriter, r *http.Request) {
	queryArgs := r.URL.Query()
	index, err := strconv.Atoi(queryArgs.Get("index"))
	if err != nil || index < 0 {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	query := netease.ComponentQuery{
		Keyword: strings.TrimSpace(queryArgs.Get("keyword")),
	}
	if query.FirstType, err = strconv.Atoi(queryArgs.Get("first_type")); err != nil && queryArgs.Get("first_type") != "" {
		http.Error(w, "组件分类无效", http.StatusBadRequest)
		return
	}
	if query.SecondType, err = strconv.Atoi(queryArgs.Get("second_type")); err != nil && queryArgs.Get("second_type") != "" {
		http.Error(w, "组件子分类无效", http.StatusBadRequest)
		return
	}
	if query.Offset, err = strconv.Atoi(queryArgs.Get("offset")); err != nil && queryArgs.Get("offset") != "" {
		http.Error(w, "分页偏移无效", http.StatusBadRequest)
		return
	}
	if query.Length, err = strconv.Atoi(queryArgs.Get("length")); err != nil && queryArgs.Get("length") != "" {
		http.Error(w, "分页大小无效", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := h.accounts.ComponentSearch(ctx, index, query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"index": index, "components": result.Components, "total": result.Total, "exact": result.Exact})
}

// componentDevelopers searches component-center developers by keyword.
func (h *consoleHandler) componentDevelopers(w http.ResponseWriter, r *http.Request) {
	queryArgs := r.URL.Query()
	index, err := strconv.Atoi(queryArgs.Get("index"))
	if err != nil || index < 0 {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	keyword := strings.TrimSpace(queryArgs.Get("keyword"))
	offset, _ := strconv.Atoi(queryArgs.Get("offset"))
	length, _ := strconv.Atoi(queryArgs.Get("length"))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := h.accounts.ComponentDevelopers(ctx, index, keyword, offset, length)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"index": index, "developers": result.Developers, "total": result.Total})
}

// developerComponents lists one developer's components.
func (h *consoleHandler) developerComponents(w http.ResponseWriter, r *http.Request) {
	queryArgs := r.URL.Query()
	index, err := strconv.Atoi(queryArgs.Get("index"))
	if err != nil || index < 0 {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	developerID := strings.TrimSpace(queryArgs.Get("developer_id"))
	var query netease.ComponentQuery
	query.FirstType, _ = strconv.Atoi(queryArgs.Get("first_type"))
	query.SecondType, _ = strconv.Atoi(queryArgs.Get("second_type"))
	query.Offset, _ = strconv.Atoi(queryArgs.Get("offset"))
	query.Length, _ = strconv.Atoi(queryArgs.Get("length"))
	if developerID == "" {
		http.Error(w, "缺少开发者 ID", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := h.accounts.DeveloperComponents(ctx, index, developerID, query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"index": index, "components": result.Components, "total": result.Total})
}

// componentDetails resolves names for item ids configured on a room profile.
func (h *consoleHandler) componentDetails(w http.ResponseWriter, r *http.Request) {
	queryArgs := r.URL.Query()
	index, err := strconv.Atoi(queryArgs.Get("index"))
	if err != nil || index < 0 {
		http.Error(w, "账号序号无效", http.StatusBadRequest)
		return
	}
	var ids []string
	for _, part := range strings.Split(queryArgs.Get("ids"), ",") {
		if id := strings.TrimSpace(part); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		respond(w, map[string]any{"index": index, "components": []netease.Component{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	components, err := h.accounts.ComponentDetails(ctx, index, ids)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respond(w, map[string]any{"index": index, "components": components})
}

// claimComponent claims a free (0-diamond) component for the account. Paid
// items are rejected by the backend before any purchase request is sent.
func (h *consoleHandler) claimComponent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Index  int    `json:"index"`
		ItemID string `json:"item_id"`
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
	claim, err := h.accounts.ClaimComponent(ctx, body.Index, body.ItemID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.state.Record("账号", fmt.Sprintf("账号 %d 免费领取组件 %s", body.Index+1, claim.ItemID))
	respond(w, map[string]any{"ok": true, "claim": claim})
}
