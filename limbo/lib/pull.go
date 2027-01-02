package lib

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	nemcraknet "github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"
	"github.com/df-mc/jsonc"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/resource"
)

var errPacksPulled = errors.New("resource packs pulled")

// safeLog strips control characters from remote-provided values before they
// are written to the log, so a pack version cannot forge extra log lines.
func safeLog(value string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
}

// PullResult summarizes one resource pack pull.
type PullResult struct {
	Dir          string `json:"dir"`
	Pulled       int    `json:"pulled"`
	Skipped      int    `json:"skipped"`
	SkippedLocal int    `json:"skipped_local"`
	Total        int    `json:"total"`
}

// Pull logs into the backend server as a bot and downloads all unencrypted
// resource packs into dir. The caller controls cancellation through ctx.
func Pull(ctx context.Context, upstream, dir, name, uid, network string) (PullResult, error) {
	return PullWithDialer(ctx, upstream, dir, name, uid, network, nil)
}

// PullWithDialer is Pull with a custom UDP dialer for the NetEase v8
// transport. CubeDock uses it to prepend a PROXY protocol header so a
// whitelisting upstream accepts the puller connection.
func PullWithDialer(ctx context.Context, upstream, dir, name, uid, network string, upstreamDialer nemcraknet.UpstreamDialer) (PullResult, error) {
	return pullResourcePacksContext(ctx, &pullOp{}, upstream, dir, name, uid, network, upstreamDialer)
}

func pullResourcePacksContext(ctx context.Context, op *pullOp, upstream, dir, name, uid, network string, upstreamDialer nemcraknet.UpstreamDialer) (PullResult, error) {
	var result PullResult
	upstream = strings.TrimSpace(upstream)
	if upstream == "" {
		return result, errors.New("拉取资源包需要 -target 后端服地址")
	}
	if network == "" {
		network = "netease-v8"
	}
	dir, err := ensurePullPacksDir(dir)
	if err != nil {
		return result, err
	}
	result.Dir = dir
	name = uniqueBotName(botDisplayName(name))
	uid = strings.TrimSpace(uid)
	if uid == "" {
		uid = "1000000000"
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	local := localPackKeys(dir)
	skippedLocal := 0
	saved, skipped := 0, 0
	var saveErr error
	dialer := minecraft.Dialer{
		IdentityData: login.IdentityData{
			Identity:    uuid.NewString(),
			DisplayName: name,
			NetEaseUID:  uid,
			NetEaseUUID: uuid.NewString(),
		},
		DownloadResourcePack: func(id uuid.UUID, version string, current, total int) bool {
			if _, ok := local[packKey(id.String(), version)]; ok {
				log.Printf("[packs] 本地已有 %s v%s（%d/%d），跳过下载", id, safeLog(version), current+1, total)
				skippedLocal++
				return false
			}
			log.Printf("[packs] 下载后端资源包 %s v%s（%d/%d）", id, safeLog(version), current+1, total)
			return true
		},
		OnResourcePacksComplete: func(conn *minecraft.Conn) error {
			// Packs are downloaded and the server sent the stack. Disconnect
			// before sending Completed/entering the world.
			log.Printf("[packs] 资源包下载完成，中止进入服务器")
			op.sendDisconnect()
			saved, skipped, saveErr = savePulledPacks(conn.ResourcePacks(), dir, skippedLocal)
			if saveErr != nil {
				return saveErr
			}
			return errPacksPulled
		},
		DisconnectOnUnknownPackets: false,
		DisconnectOnInvalidPackets: false,
		ErrorLog:                   logger,
	}
	if upstreamDialer != nil || network == "netease-v8" {
		dialer.Network = neteaseV8{logger: logger, upstream: upstreamDialer, op: op}
	}
	log.Printf("[packs] 以 %s（UID %s）通过 %s 登录后端服 %s 拉取资源包", name, uid, network, upstream)
	conn, err := dialer.DialContext(ctx, network, upstream)
	if err != nil && !errors.Is(err, errPacksPulled) {
		return result, fmt.Errorf("登录后端服失败: %w", err)
	}
	if conn != nil {
		// Fallback when the server never sent a stack; the hook did not run.
		op.sendDisconnect()
		saved, skipped, saveErr = savePulledPacks(conn.ResourcePacks(), dir, skippedLocal)
		_ = conn.Close()
	}
	if saveErr != nil {
		return result, saveErr
	}
	switch {
	case saved == 0 && skippedLocal > 0:
		log.Printf("[packs] %d 个后端资源包本地均已存在，未触发下载", skippedLocal)
	case saved == 0 && skipped == 0:
		log.Printf("[packs] 后端服没有资源包")
	}
	result.Pulled = saved
	result.Skipped = skipped
	result.SkippedLocal = skippedLocal
	result.Total = saved + skipped
	return result, nil
}

const (
	// maxPulledPackSize bounds one pack and maxPulledPackTotal bounds a single
	// pull. Both come from a remote server; without a cap they can fill the
	// disk or exhaust memory.
	maxPulledPackSize  = 512 << 20
	maxPulledPackTotal = 2 << 30
)

// savePulledPacks writes downloaded packs to dir. skipped is the number of
// packs already present locally; it is incremented for encrypted or unreadable
// packs.
func savePulledPacks(packs []*resource.Pack, dir string, skipped int) (saved, skippedTotal int, err error) {
	total := int64(0)
	for _, pack := range packs {
		if pack.Encrypted() {
			log.Printf("[packs] 跳过加密资源包 %s v%s（当前 limbo 不支持 ContentKey）", pack.UUID(), safeLog(pack.Version()))
			skipped++
			continue
		}
		size := pack.Len()
		if size < 0 || size > maxPulledPackSize {
			log.Printf("[packs] 跳过超过上限的资源包 %s v%s（%d 字节）", pack.UUID(), safeLog(pack.Version()), size)
			skipped++
			continue
		}
		if total+int64(size) > maxPulledPackTotal {
			return saved, skipped, fmt.Errorf("资源包总量超过上限 %d 字节", maxPulledPackTotal)
		}
		// Count the advertised size before allocating so a server that
		// repeatedly fails reads cannot trigger unbounded 512 MiB allocations.
		total += int64(size)
		data, readErr := readPackBytes(pack, size)
		if readErr != nil {
			log.Printf("[packs] 读取资源包 %s v%s 失败: %v", pack.UUID(), safeLog(pack.Version()), readErr)
			skipped++
			continue
		}
		target, err := packTargetPath(dir, pack.UUID().String(), pack.Version())
		if err != nil {
			log.Printf("[packs] 跳过资源包 %s：%v", pack.UUID(), err)
			skipped++
			continue
		}
		if fileMatchesData(target, data) {
			log.Printf("[packs] 已存在同名资源包 %s，跳过写入", filepath.Base(target))
			continue
		}
		tmp, err := os.CreateTemp(dir, ".pack-*.tmp")
		if err != nil {
			return 0, skipped, fmt.Errorf("创建资源包临时文件失败: %w", err)
		}
		tmpName := tmp.Name()
		if _, err = tmp.Write(data); err == nil {
			err = tmp.Close()
		} else {
			_ = tmp.Close()
		}
		if err != nil {
			_ = os.Remove(tmpName)
			return 0, skipped, fmt.Errorf("写入资源包失败: %w", err)
		}
		// Rename directly over the target: os.Rename replaces an existing
		// destination on both Unix and Windows (MOVEFILE_REPLACE_EXISTING), so
		// there is no remove-then-rename window in which the old pack is gone
		// while the new one is not yet in place (T4).
		if err := os.Rename(tmpName, target); err != nil {
			_ = os.Remove(tmpName)
			return 0, skipped, fmt.Errorf("保存资源包失败: %w", err)
		}
		log.Printf("[packs] 已保存 %s（%d 字节）", filepath.Base(target), len(data))
		saved++
	}
	return saved, skipped, nil
}

// readPackBytes reads exactly size bytes from the start of a pack. A short
// read (fewer bytes than advertised, e.g. io.EOF before the declared size) is
// rejected so a truncated download is never saved as a valid pack (T6).
func readPackBytes(reader io.ReaderAt, size int) ([]byte, error) {
	data := make([]byte, size)
	n, err := reader.ReadAt(data, 0)
	if n != size {
		if err != nil {
			return nil, fmt.Errorf("短读（%d/%d 字节）: %w", n, size, err)
		}
		return nil, fmt.Errorf("短读（%d/%d 字节）", n, size)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return data, nil
}

// safePackFileName builds a pack file name from a remote UUID and version.
// The version string comes from the backend server and may contain path
// separators, so anything outside a small safe set is replaced and the result
// is confirmed to stay inside dir. Kept in sync with the local skip key
// (<uuid>_<version>.mcpack) only for ordinary version strings.
func safePackFileName(uuid, version string) string {
	var b strings.Builder
	for _, r := range version {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	clean := strings.Trim(b.String(), ".")
	if clean == "" {
		clean = "0"
	}
	if len(clean) > 64 {
		clean = clean[:64]
	}
	return uuid + "_" + clean + ".mcpack"
}

func packTargetPath(dir, uuid, version string) (string, error) {
	cleanDir := filepath.Clean(dir)
	target := filepath.Join(cleanDir, safePackFileName(uuid, version))
	if filepath.Dir(target) != cleanDir {
		return "", fmt.Errorf("资源包文件名无效: %s", safeLog(version))
	}
	return target, nil
}

// fileMatchesData reports whether path contains exactly data, streaming the
// existing file instead of loading it into memory.
func fileMatchesData(path string, data []byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() != int64(len(data)) {
		return false
	}
	buf := make([]byte, 64<<10)
	offset := 0
	for offset < len(data) {
		n := len(data) - offset
		if n > len(buf) {
			n = len(buf)
		}
		read, err := io.ReadFull(f, buf[:n])
		if read > 0 && !bytes.Equal(buf[:read], data[offset:offset+read]) {
			return false
		}
		if err != nil {
			return offset+read == len(data)
		}
		offset += read
	}
	return true
}

func ensurePullPacksDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", fmt.Errorf("解析资源包目录失败: %w", err)
		}
		if err := os.MkdirAll(abs, 0755); err != nil {
			return "", fmt.Errorf("创建资源包目录失败: %w", err)
		}
		return abs, nil
	}
	if resolved, ok := findPacksDir(); ok {
		return resolved, nil
	}
	return "", errors.New("无法确定资源包目录")
}

type pullManifest struct {
	Header struct {
		UUID    string `json:"uuid"`
		Version []int  `json:"version"`
	} `json:"header"`
}

// localPackKeys indexes existing packs by lower-case UUID and manifest version.
// A server pack with the same UUID+version is not downloaded again.
func localPackKeys(dir string) map[string]struct{} {
	keys := make(map[string]struct{})
	entries, err := os.ReadDir(dir)
	if err != nil {
		return keys
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		var key string
		var ok bool
		if entry.IsDir() {
			key, ok = directoryPackKey(path)
		} else {
			key, ok = zipPackKey(path)
		}
		if ok {
			keys[key] = struct{}{}
		}
	}
	return keys
}

func packKey(id, version string) string {
	return strings.ToLower(strings.TrimSpace(id)) + "_" + strings.TrimSpace(version)
}

func manifestPackKey(data []byte) (string, bool) {
	var manifest pullManifest
	if jsonc.Unmarshal(data, &manifest) != nil || manifest.Header.UUID == "" || len(manifest.Header.Version) < 3 {
		return "", false
	}
	version := fmt.Sprintf("%d.%d.%d",
		manifest.Header.Version[0], manifest.Header.Version[1], manifest.Header.Version[2])
	return packKey(manifest.Header.UUID, version), true
}

func zipPackKey(path string) (string, bool) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return "", false
	}
	defer reader.Close()
	for _, file := range reader.File {
		if !strings.EqualFold(filepath.Base(file.Name), "manifest.json") {
			continue
		}
		read, err := file.Open()
		if err != nil {
			return "", false
		}
		data, err := io.ReadAll(io.LimitReader(read, 1<<20))
		_ = read.Close()
		if err != nil {
			return "", false
		}
		return manifestPackKey(data)
	}
	return "", false
}

func directoryPackKey(path string) (string, bool) {
	var manifest []byte
	found := false
	_ = filepath.WalkDir(path, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() && !found && strings.EqualFold(entry.Name(), "manifest.json") {
			if data, readErr := os.ReadFile(current); readErr == nil {
				manifest = data
				found = true
			}
		}
		return nil
	})
	if !found {
		return "", false
	}
	return manifestPackKey(manifest)
}

// uniqueBotName keeps repeated pulls from colliding with the server's
// single-session-per-name check. The suffix is short but unique per pull.
func uniqueBotName(name string) string {
	suffix := "-" + strings.ToUpper(uuid.NewString()[:4])
	runes := []rune(name)
	limit := 32 - len(suffix)
	if limit < 1 {
		limit = 1
	}
	if len(runes) > limit {
		name = string(runes[:limit])
	}
	return name + suffix
}

func botDisplayName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	runes := []rune(name)
	if len(runes) > 32 {
		name = string(runes[:32])
	}
	if name == "" {
		name = "CubeDockPackBot"
	}
	return name
}
