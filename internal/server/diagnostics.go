package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/redact"
	"github.com/emuyx/cubedock/internal/webui"
)

// RuntimeInfo identifies the running binary in diagnostics and backups.
type RuntimeInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	GoVersion string `json:"go"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

func (r RuntimeInfo) withDefaults() RuntimeInfo {
	if r.Version == "" {
		r.Version = "dev"
	}
	if r.Commit == "" {
		r.Commit = "unknown"
	}
	if r.GoVersion == "" {
		r.GoVersion = runtime.Version()
	}
	if r.OS == "" {
		r.OS = runtime.GOOS
	}
	if r.Arch == "" {
		r.Arch = runtime.GOARCH
	}
	return r
}

type runtimeView struct {
	RuntimeInfo
	DataDir string `json:"data_dir"`
	WebPort int    `json:"web_port"`
}

func (h *consoleHandler) diagnostics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	checks := h.diagnosticsAPI.Diagnose(ctx, r.URL.Query().Get("profile_id"))
	checks = append(checks, h.consoleChecks()...)
	summary := map[string]int{}
	for _, check := range checks {
		summary[check.Status]++
	}
	snapshot := h.state.Snapshot()
	respond(w, map[string]any{
		"generated_at": time.Now().Format(time.RFC3339),
		"runtime": runtimeView{
			RuntimeInfo: h.runtime.withDefaults(),
			DataDir:     h.system.Dir(),
			WebPort:     snapshot.Config.WebPort,
		},
		"summary": summary,
		"checks":  checks,
	})
}

const diagnosticsLogTailBytes int64 = 2 << 20

// diagnosticsBundle returns a redacted zip with the information needed to
// diagnose a user report: runtime/version, config, status, diagnostic checks
// and a recent log tail. It never includes tokens, passwords, account emails
// or full UIDs.
func (h *consoleHandler) diagnosticsBundle(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	snapshot := h.state.Snapshot()
	snapshot.Config = snapshot.Config.WithoutRoomPasswords()
	for index := range snapshot.Rooms {
		if snapshot.Rooms[index].Settings == nil {
			continue
		}
		settings := *snapshot.Rooms[index].Settings
		settings.RoomPassword = ""
		snapshot.Rooms[index].Settings = &settings
	}
	for index := range snapshot.Accounts {
		account := &snapshot.Accounts[index]
		account.Email = "***@***"
		account.Label = ""
		account.UID = maskBundleID(account.UID)
		account.AvatarURL = ""
	}
	checks := h.diagnosticsAPI.Diagnose(ctx, "")
	checks = append(checks, h.consoleChecks()...)
	summary := map[string]int{}
	for _, check := range checks {
		summary[check.Status]++
	}

	logTail := "未找到日志文件\n"
	if path := h.system.LogPath(); path != "" {
		tail, err := readRecentLog(path, diagnosticsLogTailBytes)
		if err != nil {
			logTail = "无法读取日志文件：" + err.Error() + "\n"
		} else {
			logTail = redact.SanitizeText(tail)
		}
	}

	var buffer bytes.Buffer
	zipWriter := zip.NewWriter(&buffer)
	add := func(name string, data []byte) error {
		entry, err := zipWriter.Create(name)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	files := []struct {
		name  string
		value any
	}{
		{"summary.json", map[string]any{
			"generated_at": time.Now().Format(time.RFC3339),
			"runtime": runtimeView{
				RuntimeInfo: h.runtime.withDefaults(),
				DataDir:     h.system.Dir(),
				WebPort:     snapshot.Config.WebPort,
			},
			"config_revision": snapshot.ConfigRevision,
			"running":         snapshot.Running,
			"accounts":        len(snapshot.Accounts),
			"rooms":           len(snapshot.Rooms),
			"diagnostics":     summary,
		}},
		{"config.json", snapshot.Config},
		{"status.json", snapshot},
		{"diagnostics.json", map[string]any{"checks": checks, "summary": summary}},
	}
	for _, file := range files {
		raw, err := json.MarshalIndent(file.value, "", "  ")
		if err != nil {
			http.Error(w, "生成诊断包失败："+err.Error(), http.StatusInternalServerError)
			return
		}
		if err := add(file.name, []byte(redact.SanitizeText(string(raw)))); err != nil {
			http.Error(w, "生成诊断包失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	readme := `CubeDock 诊断包
- summary.json：版本/平台/数据目录/配置版本/账号与房间数量/诊断摘要
- config.json：配置方案（已移除房间密码）
- status.json：状态快照（账号邮箱/UID/头像已脱敏，事件已脱敏）
- diagnostics.json：诊断检查项
- cubedock.log.tail：最近约 2 MiB 日志（已脱敏）

本包不包含：网易登录令牌、房间密码、管理员密码、账号密码。
分享前请自行检查内容。
`
	if err := add("README.txt", []byte(readme)); err != nil {
		http.Error(w, "生成诊断包失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := add("cubedock.log.tail", []byte(logTail)); err != nil {
		http.Error(w, "生成诊断包失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := zipWriter.Close(); err != nil {
		http.Error(w, "生成诊断包失败："+err.Error(), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("cubedock-diagnostics-%s.zip", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(buffer.Len()))
	_, _ = w.Write(buffer.Bytes())
}

func maskBundleID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) <= 2 {
		return "***"
	}
	return "***" + value[len(value)-2:]
}

// readRecentLog collects the tail of the current log and, if there is room,
// the numbered rotation backups so a recently rotated incident is still
// included in the bundle.
func readRecentLog(path string, limit int64) (string, error) {
	parts := make([]string, 0, 4)
	remaining := limit
	for index := 0; index <= 3 && remaining > 0; index++ {
		name := path
		if index > 0 {
			name = path + "." + strconv.Itoa(index)
		}
		tail, err := readLogTail(name, remaining)
		if err != nil {
			if index == 0 {
				return "", err
			}
			break
		}
		parts = append([]string{tail}, parts...)
		remaining -= int64(len(tail))
	}
	return strings.Join(parts, ""), nil
}

func readLogTail(path string, limit int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	offset := info.Size() - limit
	if offset < 0 {
		offset = 0
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil {
		return "", err
	}
	if offset > 0 {
		if index := bytes.IndexByte(data, '\n'); index >= 0 {
			data = data[index+1:]
		}
	}
	return string(data), nil
}

// consoleChecks covers the parts of the deployment only the HTTP layer knows
// about. It never reads credentials.
func (h *consoleHandler) consoleChecks() []core.DiagnosticCheck {
	checks := []core.DiagnosticCheck{}
	if _, err := fs.Stat(webui.Root(), "index.html"); err != nil {
		checks = append(checks, core.DiagnosticCheck{
			ID: "webui", Category: "控制台", Label: "WebUI 资源",
			Status: core.DiagnosticFail, Detail: err.Error(), Hint: "重新安装或重新构建程序",
		})
	} else {
		checks = append(checks, core.DiagnosticCheck{
			ID: "webui", Category: "控制台", Label: "WebUI 资源",
			Status: core.DiagnosticOK, Detail: "控制台页面可用",
		})
	}
	if h.admin != nil {
		check := core.DiagnosticCheck{ID: "admin", Category: "控制台", Label: "管理员密码"}
		if h.admin.HostManaged() {
			check.Status = core.DiagnosticOK
			check.Detail = "管理员认证由应用宿主管理（无需密码登录）"
		} else if info, err := os.Stat(h.admin.filePath); err != nil || info.Size() == 0 {
			check.Status = core.DiagnosticFail
			check.Detail = "管理员密码文件缺失或为空"
			check.Hint = "本机停止程序后备份并删除 admin.json，重启后在控制台重新初始化；没有远程或命令行重置"
		} else {
			check.Status = core.DiagnosticOK
			check.Detail = "管理员密码文件可用"
		}
		checks = append(checks, check)
	}
	logDir := filepath.Join(h.system.Dir(), "logs")
	if logPath := h.system.LogPath(); logPath != "" {
		logDir = filepath.Dir(logPath)
	}
	check := core.DiagnosticCheck{ID: "logs", Category: "控制台", Label: "日志目录"}
	if info, err := os.Stat(logDir); err != nil || !info.IsDir() {
		check.Status = core.DiagnosticWarn
		check.Detail = "日志目录尚不可用"
		check.Hint = "确认数据目录可写"
	} else {
		check.Status = core.DiagnosticOK
		check.Detail = logDir
	}
	return append(checks, check)
}

type backupFile struct {
	Format     int                  `json:"format"`
	App        string               `json:"app"`
	Version    string               `json:"version"`
	ExportedAt string               `json:"exported_at"`
	Config     config.Config        `json:"config"`
	Accounts   []core.AccountStatus `json:"accounts"`
	Note       string               `json:"note"`
}

func (h *consoleHandler) backup(w http.ResponseWriter, r *http.Request) {
	snapshot := h.state.Snapshot()
	cfg := snapshot.Config
	includePassword := r.URL.Query().Get("include_password") == "true"
	if !includePassword {
		cfg = cfg.WithoutRoomPasswords()
	}
	includePII := r.URL.Query().Get("include_pii") == "true"
	accounts := snapshot.Accounts
	if !includePII {
		accounts = redactBackupAccounts(accounts)
	}
	note := "备份包含配置方案、全局设置和账号信息（默认隐去账号邮箱、UID、头像与备注）；不包含网易登录凭证或账号的方案分配；恢复后需要重新登录或导入账号。"
	if includePassword && includePII {
		note = "备份包含配置方案、全局设置、完整账号信息（邮箱/UID/头像）和房间密码；不包含网易登录凭证或账号的方案分配；恢复后需要重新登录或导入账号。"
	} else if includePassword {
		note = "备份包含配置方案、全局设置、房间密码和账号信息（默认隐去账号邮箱、UID、头像与备注）；不包含网易登录凭证或账号的方案分配；恢复后需要重新登录或导入账号。"
	} else if includePII {
		note = "备份包含配置方案、全局设置和完整账号信息（邮箱/UID/头像）；不包含房间密码、网易登录凭证或账号的方案分配；恢复后需要重新登录或导入账号。"
	}
	payload := backupFile{
		Format: 2, App: "CubeDock", Version: h.runtime.withDefaults().Version,
		ExportedAt: time.Now().Format(time.RFC3339),
		Config:     cfg, Accounts: accounts,
		Note: note,
	}
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="cubedock-backup-%s.json"`, time.Now().Format("20060102-150405")))
	respond(w, payload)
}

// redactBackupAccounts masks account PII the same way the diagnostics bundle
// does. ?include_pii=true exports the full values instead.
func redactBackupAccounts(accounts []core.AccountStatus) []core.AccountStatus {
	out := make([]core.AccountStatus, len(accounts))
	for index, account := range accounts {
		account.Email = "***@***"
		account.Label = ""
		account.UID = maskBundleID(account.UID)
		account.AvatarURL = ""
		out[index] = account
	}
	return out
}

func (h *consoleHandler) restore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Config   json.RawMessage `json:"config"`
		Revision *uint64         `json:"revision"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || len(body.Config) == 0 {
		http.Error(w, "备份 JSON 无效", http.StatusBadRequest)
		return
	}
	snapshot := h.state.Snapshot()
	if snapshot.Running {
		http.Error(w, "请先停止房间，再恢复配置", http.StatusBadRequest)
		return
	}
	next, legacy, err := config.Decode(body.Config)
	if err != nil {
		http.Error(w, "备份配置格式无效", http.StatusBadRequest)
		return
	}
	var warnings []string
	if legacy {
		warnings = append(warnings, "这是旧版单配置备份，已迁移为「默认配置」")
	}
	switch {
	case next.WebPort == 0:
		warnings = append(warnings, "备份未包含控制台端口，已保留当前端口")
		next.WebPort = snapshot.Config.WebPort
	case next.WebPort != snapshot.Config.WebPort:
		warnings = append(warnings, fmt.Sprintf(
			"控制台端口未恢复，当前仍为 %d；如需修改端口，请关闭程序后修改配置文件",
			snapshot.Config.WebPort))
		next.WebPort = snapshot.Config.WebPort
	}
	var restoreWarnings []string
	if body.Revision != nil {
		restoreWarnings, err = h.config.ConfigureForRestoreIfRevision(next, *body.Revision)
	} else {
		restoreWarnings, err = h.config.ConfigureForRestore(next)
	}
	if errors.Is(err, core.ErrConfigChanged) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	warnings = append(warnings, restoreWarnings...)
	h.state.Record("设置", "已从备份恢复配置")
	respond(w, map[string]any{"ok": true, "warnings": warnings, "config_revision": h.state.Snapshot().ConfigRevision})
}
