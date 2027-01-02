package server

import (
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"strings"
	"time"
)

func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (a *Admin) authenticated(r *http.Request) bool {
	cookie, err := r.Cookie(adminCookieName)
	if err != nil || len(cookie.Value) != 43 {
		return false
	}
	key := sessionKey(cookie.Value)
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	expiry, ok := a.sessions[key]
	if !ok {
		return false
	}
	if !time.Now().Before(expiry) {
		delete(a.sessions, key)
		return false
	}
	return true
}

// Protect enforces the console session cookie. Login, static assets and the
// favicon stay public; an already-authenticated /login request is redirected.
func (a *Admin) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/api/login" || path == "/api/setup/status" || path == "/api/setup" ||
			path == "/favicon.svg" || path == "/icon.svg" || strings.HasPrefix(path, "/assets/") {
			// Static assets are public, but the embedded file server would
			// otherwise list the directory for a trailing slash.
			if strings.HasSuffix(path, "/") {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if path == "/login" {
			if a.authenticated(r) {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if a.authenticated(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(path, "/api/") {
			// Stable error code so clients can react to an expired console
			// session without matching the localized message text.
			w.Header().Set("X-Error-Code", "unauthorized")
			http.Error(w, "请先登录管理页面", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// allowAttempt reports whether the caller still has attempts left in the
// current window without consuming one. Failed attempts are counted by
// recordFailure and a successful login clears the window, so legitimate CLI
// polling and successful logins never exhaust the limit.
func (a *Admin) allowAttempt(r *http.Request) bool {
	ip := remoteIP(r)
	now := time.Now()
	a.attemptMu.Lock()
	defer a.attemptMu.Unlock()
	a.pruneAttemptsLocked(now)
	window := a.attempts[ip]
	if window == nil {
		return true
	}
	return window.count < adminMaxTries
}

func (a *Admin) recordFailure(r *http.Request) {
	ip := remoteIP(r)
	now := time.Now()
	a.attemptMu.Lock()
	defer a.attemptMu.Unlock()
	a.pruneAttemptsLocked(now)
	window := a.attempts[ip]
	if window == nil {
		if len(a.attempts) >= 1024 {
			var oldestIP string
			var oldestStart time.Time
			for address, w := range a.attempts {
				if oldestIP == "" || w.start.Before(oldestStart) {
					oldestIP, oldestStart = address, w.start
				}
			}
			delete(a.attempts, oldestIP)
		}
		window = &attemptWindow{start: now}
		a.attempts[ip] = window
	}
	window.count++
}

func (a *Admin) clearAttempts(r *http.Request) {
	ip := remoteIP(r)
	a.attemptMu.Lock()
	delete(a.attempts, ip)
	a.attemptMu.Unlock()
}

func (a *Admin) pruneAttemptsLocked(now time.Time) {
	for address, window := range a.attempts {
		if now.Sub(window.start) >= time.Minute {
			delete(a.attempts, address)
		}
	}
}

func (a *Admin) currentHash() []byte {
	a.passwordMu.RLock()
	defer a.passwordMu.RUnlock()
	return append([]byte(nil), a.password...)
}
