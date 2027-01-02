package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/interoplogin"
	"github.com/emuyx/cubedock/internal/m4399login"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/redact"
)

// saveSession stores one verified session and its account metadata. index
// selects an existing room to replace; nil adds a new account. profileErr is
// set when the account exists but has no game name yet.
func (h *consoleHandler) saveSession(token, platform, authMethod, expiresAt, email, label, profileID, profileErr string, profile auth.Profile, index *int) (int, error) {
	meta := core.AccountMeta{
		Email: strings.TrimSpace(email), Label: strings.TrimSpace(label),
		Name: profile.Name, UID: profile.UID, Level: profile.Level, AvatarURL: profile.AvatarURL,
		Platform: platform, AuthMethod: authMethod, ExpiresAt: expiresAt,
		ProfileError: profileErr,
		ProfileID:    strings.TrimSpace(profileID),
	}
	methodLabel := netease.AuthMethodLabel(netease.AuthMethod(authMethod))
	displayName := profile.Name
	if displayName == "" {
		displayName = "未命名账号"
	}
	if index != nil {
		existing := h.accounts.Accounts()
		if *index < 0 || *index >= len(existing) {
			return -1, fmt.Errorf("账号序号无效")
		}
		if meta.Email == "" {
			meta.Email = existing[*index].Email
		}
		if meta.Label == "" {
			meta.Label = existing[*index].Label
		}
	}
	if meta.Email == "" {
		meta.Email = meta.Label
	}
	if meta.Email == "" {
		meta.Email = profile.Name
	}
	if meta.Label == "" {
		meta.Label = methodLabel + "会话"
	}
	if meta.Email == "" {
		meta.Email = methodLabel + "会话"
	}

	if index != nil {
		if err := h.accounts.ReplaceAccount(*index, token, meta); err != nil {
			return -1, err
		}
		if profileErr != "" {
			h.state.Record("账号", fmt.Sprintf("已更新房间 %d 的%s会话，但账号还没有游戏名，需要先设置游戏名", *index+1, methodLabel))
		} else {
			h.state.Record("账号", fmt.Sprintf("已更新房间 %d 的%s会话：%s", *index+1, methodLabel, displayName))
		}
		return *index, nil
	}
	created, err := h.accounts.AddAccount(token, meta)
	if err != nil {
		return -1, err
	}
	if profileErr != "" {
		h.state.Record("账号", fmt.Sprintf("已导入%s会话：%s（UID %s）→ 房间 %d；需要先设置游戏名",
			methodLabel, displayName, profile.UID, created+1))
	} else {
		h.state.Record("账号", fmt.Sprintf("已导入%s会话：%s（UID %s）→ 房间 %d", methodLabel, displayName, profile.UID, created+1))
	}
	return created, nil
}

// lookupSessionProfile resolves the account identity. A new account without a
// game name is not a fatal error: it is returned with a profileErr so the
// session can be saved and the naming flow offered.
func (h *consoleHandler) lookupSessionProfile(ctx context.Context, method netease.AuthMethod, token, email string) (auth.Profile, string, string) {
	profile, err := lookupProfileFor(ctx, method, token)
	if err == nil {
		return profile, "", ""
	}
	if errors.Is(err, netease.ErrProfileNameMissing) {
		return profile, netease.ErrProfileNameMissing.Error(), ""
	}
	message := redact.Sanitize(err.Error(), token)
	if email != "" {
		message = redact.Sanitize(message, email)
	}
	h.state.RecordLevel("账号", core.EventLevelWarn, netease.AuthMethodLabel(method)+"会话验证失败："+message)
	return profile, "", message
}

// respondSession saves a verified session (possibly without a game name) and
// returns the console response shape shared by all login methods.
func (h *consoleHandler) respondSession(w http.ResponseWriter, token, platform, authMethod, expiresAt, email, label, profileID string, profile auth.Profile, profileErr string, index *int) {
	savedIndex, err := h.saveSession(token, platform, authMethod, expiresAt, email, label, profileID, profileErr, profile, index)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result := map[string]any{
		"ok": true, "index": savedIndex, "name": profile.Name, "uid": profile.UID,
		"level": profile.Level, "avatar_url": profile.AvatarURL,
		"platform": platform, "auth_method": authMethod,
		"expires_at": expiresAt, "profile_id": h.accountProfileID(savedIndex),
	}
	if expiresAt == "" {
		delete(result, "expires_at")
	}
	if profileErr != "" {
		result["status"] = "need_name"
		result["message"] = "该网易账号还没有设置游戏名，请先设置游戏名"
		result["profile_error"] = profileErr
	}
	respond(w, result)
}

func (h *consoleHandler) importSession(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		http.Error(w, "为避免会话经网络明文传输，网易账号登录仅允许本机访问控制台", http.StatusForbidden)
		return
	}
	if h.state.Snapshot().Running {
		// Authenticate only after the room is stopped: a second NetEase login
		// can invalidate the session that is keeping the running room alive.
		http.Error(w, "请先停止房间，再添加或更新账号", http.StatusBadRequest)
		return
	}
	var body struct {
		Sauth      string `json:"sauth"`
		AuthMethod string `json:"auth_method"`
		Email      string `json:"email"`
		Label      string `json:"label"`
		Index      *int   `json:"index"`
		ProfileID  string `json:"profile_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	token, method, expiresAt, err := core.NormalizeSession(body.Sauth, body.AuthMethod)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	authMethod := netease.AuthMethod(method)
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	profile, profileErr, lookupErr := h.lookupSessionProfile(ctx, authMethod, token, body.Email)
	if lookupErr != "" {
		http.Error(w, lookupErr, http.StatusBadRequest)
		return
	}
	h.respondSession(w, token, method, method, expiresAt, body.Email, body.Label, body.ProfileID, profile, profileErr, body.Index)
}

func (h *consoleHandler) interopLogin(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		http.Error(w, "为避免密码经网络明文传输，网易账号登录仅允许本机访问控制台", http.StatusForbidden)
		return
	}
	if h.state.Snapshot().Running {
		http.Error(w, "请先停止房间，再添加或更新账号", http.StatusBadRequest)
		return
	}
	var body struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		Label     string `json:"label"`
		Index     *int   `json:"index"`
		ProfileID string `json:"profile_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	email := strings.TrimSpace(body.Email)
	password, err := h.loginPassword(body.Index, body.Password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if email == "" || password == "" {
		http.Error(w, "请填写网易邮箱和密码", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	sauth, err := h.interop.Login(ctx, email, password)
	if err != nil {
		var verify *interoplogin.VerifyRequired
		if errors.As(err, &verify) {
			h.state.Record("账号", "互通版直登需要安全验证："+verify.Message)
			respond(w, map[string]any{
				"status": "need_verify", "message": verify.Message, "verify_url": verify.URL,
			})
			return
		}
		message := redact.Sanitize(err.Error(), password)
		h.state.RecordLevel("账号", core.EventLevelWarn, "互通版直登失败："+message)
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	inner, err := json.Marshal(sauth)
	if err != nil {
		http.Error(w, "序列化会话失败", http.StatusInternalServerError)
		return
	}
	token, method, expiresAt, err := core.NormalizeSession(string(inner), string(netease.AuthInterop))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	profile, profileErr, lookupErr := h.lookupSessionProfile(ctx, netease.AuthInterop, token, email)
	if lookupErr != "" {
		http.Error(w, lookupErr, http.StatusBadRequest)
		return
	}
	h.respondSession(w, token, method, method, expiresAt, email, body.Label, body.ProfileID, profile, profileErr, body.Index)
}

func (h *consoleHandler) mobileLogin(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		http.Error(w, "为避免密码经网络明文传输，网易账号登录仅允许本机访问控制台", http.StatusForbidden)
		return
	}
	if h.state.Snapshot().Running {
		http.Error(w, "请先停止房间，再添加或更新账号", http.StatusBadRequest)
		return
	}
	var body struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		Label     string `json:"label"`
		Index     *int   `json:"index"`
		ProfileID string `json:"profile_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	email := strings.TrimSpace(body.Email)
	password, err := h.loginPassword(body.Index, body.Password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if email == "" || password == "" {
		http.Error(w, "请填写网易邮箱和密码", http.StatusBadRequest)
		return
	}
	if h.mobile == nil {
		http.Error(w, "手游登录服务不可用", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	sauth, err := h.mobile.Login(ctx, email, password)
	if err != nil {
		var verify *netease.MobileVerifyRequired
		if errors.As(err, &verify) {
			h.state.Record("账号", "手游直登需要安全验证："+verify.Message)
			respond(w, map[string]any{
				"status": "need_verify", "message": verify.Message, "verify_url": verify.URL,
			})
			return
		}
		message := redact.Sanitize(err.Error(), password)
		message = redact.Sanitize(message, email)
		h.state.RecordLevel("账号", core.EventLevelWarn, "手游直登失败："+message)
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	inner, err := json.Marshal(sauth)
	if err != nil {
		http.Error(w, "序列化会话失败", http.StatusInternalServerError)
		return
	}
	token, method, expiresAt, err := core.NormalizeSession(string(inner), string(netease.AuthMobileNetEase))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	profile, profileErr, lookupErr := h.lookupSessionProfile(ctx, netease.AuthMobileNetEase, token, email)
	if lookupErr != "" {
		http.Error(w, lookupErr, http.StatusBadRequest)
		return
	}
	h.respondSession(w, token, method, method, expiresAt, email, body.Label, body.ProfileID, profile, profileErr, body.Index)
}

func (h *consoleHandler) login4399(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		http.Error(w, "为避免密码经网络明文传输，网易账号登录仅允许本机访问控制台", http.StatusForbidden)
		return
	}
	if h.state.Snapshot().Running {
		http.Error(w, "请先停止房间，再添加或更新账号", http.StatusBadRequest)
		return
	}
	var body struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		CaptchaID string `json:"captcha_id"`
		Captcha   string `json:"captcha"`
		Label     string `json:"label"`
		Index     *int   `json:"index"`
		ProfileID string `json:"profile_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	username := strings.TrimSpace(body.Username)
	password, err := h.loginPassword(body.Index, body.Password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if username == "" || password == "" {
		http.Error(w, "请填写 4399 账号和密码", http.StatusBadRequest)
		return
	}
	if h.m4399 == nil {
		http.Error(w, "4399 登录服务不可用", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	sauth, err := h.m4399.Login(ctx, username, password,
		strings.TrimSpace(body.CaptchaID), strings.TrimSpace(body.Captcha))
	if err != nil {
		var captcha *m4399login.CaptchaRequired
		if errors.As(err, &captcha) {
			message := captcha.Message
			if message == "" {
				message = "请输入图形验证码"
			}
			imageType := captcha.ImageType
			if imageType == "" {
				imageType = "image/png"
			}
			h.state.Record("账号", "4399 登录需要图形验证码")
			respond(w, map[string]any{
				"status":             "need_captcha",
				"captcha_id":         captcha.CaptchaID,
				"captcha_image":      base64.StdEncoding.EncodeToString(captcha.Image),
				"captcha_image_type": imageType,
				"message":            message,
			})
			return
		}
		message := redact.Sanitize(err.Error(), password)
		message = redact.Sanitize(message, username)
		var captchaFailure *m4399login.CaptchaFailure
		if errors.As(err, &captchaFailure) {
			// Structured marker so the console keeps the captcha panel visible
			// without matching Chinese message text.
			w.Header().Set("X-Error-Code", "captcha")
		}
		h.state.RecordLevel("账号", core.EventLevelWarn, "4399 直登失败："+message)
		http.Error(w, message, http.StatusBadRequest)
		return
	}
	inner, err := json.Marshal(sauth)
	if err != nil {
		http.Error(w, "序列化会话失败", http.StatusInternalServerError)
		return
	}
	token, method, expiresAt, err := core.NormalizeSession(string(inner), string(netease.AuthMobile4399))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	verifyCtx, verifyCancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer verifyCancel()
	profile, profileErr, lookupErr := h.lookupSessionProfile(verifyCtx, netease.AuthMobile4399, token, username)
	if lookupErr != "" {
		http.Error(w, lookupErr, http.StatusBadRequest)
		return
	}
	h.respondSession(w, token, method, method, expiresAt, username, body.Label, body.ProfileID, profile, profileErr, body.Index)
}
