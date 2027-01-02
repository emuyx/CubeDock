// Package server adapts the CubeDock core to the browser console.
package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"github.com/emuyx/cubedock/internal/console"
	"github.com/emuyx/cubedock/internal/interoplogin"
	"github.com/emuyx/cubedock/internal/m4399login"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/webui"
)

type mobileLoginService interface {
	Login(ctx context.Context, email, password string) (map[string]any, error)
}

type m4399LoginService interface {
	Login(ctx context.Context, username, password, captchaID, captcha string) (map[string]any, error)
}

// consoleHandler stores one narrow interface per domain so handlers cannot
// reach into unrelated manager methods.
type consoleHandler struct {
	state          StateAPI
	accounts       AccountAPI
	rooms          RoomAPI
	packs          PackAPI
	playersAPI     PlayerAPI
	config         ConfigAPI
	socialAPI      SocialAPI
	diagnosticsAPI DiagnosticsAPI
	discoveryAPI   DiscoverAPI
	system         SystemAPI

	admin   *Admin
	interop *interoplogin.Service
	mobile  mobileLoginService
	m4399   m4399LoginService
	runtime RuntimeInfo
}

func newConsoleHandler(manager Manager, admin *Admin, runtime RuntimeInfo) *consoleHandler {
	return &consoleHandler{
		state:          manager,
		accounts:       manager,
		rooms:          manager,
		packs:          manager,
		playersAPI:     manager,
		config:         manager,
		socialAPI:      manager,
		diagnosticsAPI: manager,
		discoveryAPI:   manager,
		system:         manager,

		admin:   admin,
		interop: interoplogin.NewWithSecrets(manager.Dir(), manager.SecretStore()),
		mobile:  netease.NewMobileLoginServiceWithSecrets(manager.Dir(), manager.SecretStore()),
		m4399:   m4399login.New(),
		runtime: runtime.withDefaults(),
	}
}

// NewHandler returns the complete console, including static assets and the
// admin session middleware.
func NewHandler(manager Manager, admin *Admin, runtime RuntimeInfo) http.Handler {
	if admin == nil {
		panic("console authentication is required")
	}
	h := newConsoleHandler(manager, admin, runtime)
	mux := http.NewServeMux()

	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /api/login", admin.login)
	mux.HandleFunc("POST /api/logout", admin.logout)
	mux.HandleFunc("GET /api/setup/status", h.setupStatus)
	mux.HandleFunc("POST /api/setup", h.completeSetup)
	mux.HandleFunc("POST /api/admin/password", h.changePassword)
	mux.HandleFunc("GET /api/status", h.status)
	mux.HandleFunc("GET /api/players", h.players)
	mux.HandleFunc("GET /api/player-directory", h.playerDirectory)
	mux.HandleFunc("POST /api/player-directory/clear", h.clearPlayerDirectory)
	mux.HandleFunc("GET /api/room/members", h.roomMembers)
	mux.HandleFunc("POST /api/room/kick-member", h.kickRoomMember)
	mux.HandleFunc("POST /api/player/kick", h.kickPlayer)
	mux.HandleFunc("POST /api/player/room-kick", h.roomKickPlayer)
	mux.HandleFunc("POST /api/player/add-friend", h.addFriendFromRoom)
	mux.HandleFunc("POST /api/player/transfer", h.transferPlayer)
	mux.HandleFunc("GET /api/friends", h.friendRequests)
	mux.HandleFunc("GET /api/friends/list", h.friendList)
	mux.HandleFunc("POST /api/friend/accept", h.acceptFriendRequest)
	mux.HandleFunc("POST /api/room/invite", h.inviteRoomFriends)
	mux.HandleFunc("POST /api/room/member/add-friend", h.addFriendToRoomMember)
	mux.HandleFunc("POST /api/room/whitelist/remove", h.removeRoomWhitelist)
	mux.HandleFunc("GET /api/social/profile", h.socialProfile)
	mux.HandleFunc("GET /api/social/friends", h.socialFriends)
	mux.HandleFunc("GET /api/social/friend/search", h.socialSearchFriends)
	mux.HandleFunc("POST /api/social/friend/add", h.socialAddFriend)
	mux.HandleFunc("POST /api/social/friend/delete", h.socialDeleteFriend)
	mux.HandleFunc("POST /api/social/friend/mark", h.socialMarkFriend)
	mux.HandleFunc("GET /api/social/groups", h.socialGroups)
	mux.HandleFunc("POST /api/social/group/add", h.socialAddGroup)
	mux.HandleFunc("POST /api/social/group/edit", h.socialEditGroup)
	mux.HandleFunc("POST /api/social/group/delete", h.socialDeleteGroup)
	mux.HandleFunc("POST /api/social/profile/signature", h.socialSetSignature)
	mux.HandleFunc("POST /api/social/profile/avatar", h.socialSetAvatar)
	mux.HandleFunc("POST /api/social/profile/head-frame", h.socialSetHeadFrame)
	mux.HandleFunc("POST /api/social/profile/visible", h.socialSetVisible)
	mux.HandleFunc("GET /api/diagnostics", h.diagnostics)
	mux.HandleFunc("GET /api/diagnostics/bundle", h.diagnosticsBundle)
	mux.HandleFunc("GET /api/backup", h.backup)
	mux.HandleFunc("POST /api/restore", h.restore)
	mux.HandleFunc("GET /api/packs", h.resourcePacks)
	mux.HandleFunc("GET /api/packs/check", h.checkResourcePacks)
	mux.HandleFunc("POST /api/packs/refresh", h.refreshResourcePacks)
	mux.HandleFunc("POST /api/start", h.start)
	mux.HandleFunc("POST /api/stop", h.stop)
	mux.HandleFunc("POST /api/room/start", h.startRoom)
	mux.HandleFunc("POST /api/room/stop", h.stopRoom)
	mux.HandleFunc("POST /api/room/restart", h.restartRoom)
	mux.HandleFunc("POST /api/room/auto-friend", h.setAutoFriend)
	mux.HandleFunc("POST /api/room/settings", h.updateRoomSettings)
	mux.HandleFunc("POST /api/room/discover", h.roomDiscover)
	mux.HandleFunc("POST /api/debug", h.setDebug)
	mux.HandleFunc("POST /api/console", h.runConsole)
	mux.HandleFunc("POST /api/exit", h.exit)
	mux.HandleFunc("POST /api/config", h.saveConfig)
	mux.HandleFunc("GET /api/config/schema", h.configSchema)
	mux.HandleFunc("POST /api/session/import", h.importSession)
	mux.HandleFunc("POST /api/session/interop-login", h.interopLogin)
	mux.HandleFunc("POST /api/session/mobile-login", h.mobileLogin)
	mux.HandleFunc("POST /api/session/4399-login", h.login4399)
	mux.HandleFunc("POST /api/account/remove", h.removeAccount)
	mux.HandleFunc("POST /api/account/profile", h.refreshProfile)
	mux.HandleFunc("POST /api/account/set-name", h.setAccountName)
	mux.HandleFunc("POST /api/account/assign-profile", h.assignProfile)
	mux.HandleFunc("POST /api/account/keep-online", h.setAccountKeepOnline)
	mux.HandleFunc("GET /api/account/components/owned", h.accountComponents)
	mux.HandleFunc("POST /api/account/components/claim", h.claimComponent)
	mux.HandleFunc("GET /api/components/search", h.componentSearch)
	mux.HandleFunc("GET /api/components/developers", h.componentDevelopers)
	mux.HandleFunc("GET /api/components/developer-items", h.developerComponents)
	mux.HandleFunc("GET /api/components/detail", h.componentDetails)
	mux.HandleFunc("GET /api/account/password", h.accountPassword)
	mux.HandleFunc("POST /api/account/password", h.saveAccountPassword)
	mux.Handle("GET /", http.FileServer(http.FS(webui.Root())))

	snapshot := h.state.Snapshot()
	port := snapshot.Config.WebPort
	hosts := console.NewHostValidator(port, snapshot.Config.LanAccess)
	protected := admin.Protect(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts.Allowed(r.Host) {
			if snapshot.Config.LanAccess {
				http.Error(w, "控制台访问地址无效，请使用本机或本机当前的局域网 IP 地址访问", http.StatusForbidden)
			} else {
				http.Error(w, "控制台访问地址无效：请使用 http://127.0.0.1 访问；如需局域网访问，请在 config.json 设置 lan_access: true 并重启程序", http.StatusForbidden)
			}
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; base-uri 'none'; form-action 'self'; object-src 'none'; "+
				"style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; "+
				"img-src 'self' data: https:; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("Origin") != "http://"+r.Host ||
				!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "请求来源校验失败", http.StatusForbidden)
				return
			}
		}
		protected.ServeHTTP(w, r)
	})
}

func (h *consoleHandler) loginPage(w http.ResponseWriter, _ *http.Request) {
	page, err := fs.ReadFile(webui.Root(), "index.html")
	if err != nil {
		http.Error(w, "登录页面不可用", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(data)
}

func (h *consoleHandler) changePassword(w http.ResponseWriter, r *http.Request) {
	if !h.admin.allowAttempt(r) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "尝试过于频繁，请一分钟后再试", http.StatusTooManyRequests)
		return
	}
	var body struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil {
		http.Error(w, "请求数据无效", http.StatusBadRequest)
		return
	}
	if err := h.admin.ChangePassword(body.Current, body.Next); err != nil {
		h.admin.recordFailure(r)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.admin.clearAttempts(r)
	h.state.Record("管理员", "管理密码已修改，所有控制台会话已失效")
	respond(w, map[string]bool{"ok": true})
}

func loopbackRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
