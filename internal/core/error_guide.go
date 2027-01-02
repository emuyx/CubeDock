package core

import (
	"errors"
	"strings"

	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/stageerr"
)

// Room failure stages exposed on status and in the console. They group the
// failure by where in the pipeline it happened so the UI can show next steps.
const (
	ErrorStageLogin     = "login"
	ErrorStagePE        = "pe"
	ErrorStageDiscovery = "discovery"
	ErrorStageNode      = "node"
	ErrorStageRakNet    = "raknet"
	ErrorStageCrypto    = "crypto"
	ErrorStageRoom      = "room"
	ErrorStageSignaling = "signaling"
	ErrorStageWebRTC    = "webrtc"
	ErrorStageUpstream  = "upstream"
	ErrorStagePacks     = "packs"
)

var roomErrorHints = map[string]string{
	ErrorStageLogin:     "到「房间」工作台的「概览」更新登录；保存了密码时启动和开房会自动尝试更新登录",
	ErrorStagePE:        "检查网易服务状态与房间/协议版本配置；稍后会自动重试",
	ErrorStageDiscovery: "检查本机网络、DNS 或代理能否访问网易服务；稍后会自动重试",
	ErrorStageNode:      "暂无可用的网易转发节点：稍后会自动重试；可尝试关闭「优先使用在线转发节点」",
	ErrorStageRakNet:    "检查 UDP 端口与防火墙；后端服务器需要支持网易 RakNet v8",
	ErrorStageCrypto:    "确认客户端/服务端版本与协议配置一致，并查看详细日志中的握手错误",
	ErrorStageRoom:      "检查房间设置（人数、版本、协议、标签等）与网易服务状态；稍后会自动重试",
	ErrorStageSignaling: "检查 UDP/防火墙能否连通网易信令与转发节点；稍后会自动重试",
	ErrorStageWebRTC:    "检查 UDP/防火墙与网络类型（NAT/代理）；稍后会自动重试",
	ErrorStageUpstream:  "请先启动后端服务器并确认地址、端口正确且已放行 UDP；稍后会自动重试",
	ErrorStagePacks:     "到配置方案「资源包」页重新拉取或确认与服务器资源包一致；加密/动态资源包暂不支持",
}

const peRateLimitHint = "网易 PE 认证被限流（2100）：稍等几十秒后会自动重试；避免短时间内反复开房或多账号同时操作"

// guideRoomError classifies a room failure into a pipeline stage and returns a
// short next-step hint for the console and logs. Typed stage tags and typed
// error checks come first; the legacy wording-based fallback below stays for
// errors that carry no stage tag (for example errors from limbo or third-party
// code).
func guideRoomError(err error, message, phase string) (string, string) {
	text := message
	if text == "" && err != nil {
		text = err.Error()
	}
	lower := strings.ToLower(text)
	switch {
	case netease.IsPEAuthRateLimited(err):
		return ErrorStagePE, peRateLimitHint
	case errors.Is(err, netease.ErrSessionExpired) || errors.Is(err, netease.ErrProfileNameMissing) ||
		netease.IsCredentialError(err):
		return ErrorStageLogin, roomErrorHints[ErrorStageLogin]
	}
	if stage, ok := stageerr.Stage(err); ok {
		if hint, exists := roomErrorHints[stage]; exists {
			return stage, hint
		}
	}
	switch {
	case strings.Contains(text, "不可达") &&
		(strings.Contains(text, "本地服务器") || strings.Contains(text, "中转房间")):
		return ErrorStageUpstream, roomErrorHints[ErrorStageUpstream]
	case strings.Contains(text, "2100") || strings.Contains(text, "操作过于频繁"):
		return ErrorStagePE, peRateLimitHint
	case strings.Contains(text, "网易账号验证失败") || strings.Contains(text, "登录已过期") ||
		strings.Contains(text, "安全验证") || strings.Contains(text, "1351") ||
		strings.Contains(text, "缺少游戏名") || strings.Contains(text, "游戏名"):
		return ErrorStageLogin, roomErrorHints[ErrorStageLogin]
	case strings.Contains(lower, "g79") || strings.Contains(lower, "x19") ||
		strings.Contains(text, "服务配置") || strings.Contains(text, "初始化网易认证客户端失败") ||
		strings.Contains(text, "服务地址无效"):
		return ErrorStageDiscovery, roomErrorHints[ErrorStageDiscovery]
	case strings.Contains(text, "转发节点") || strings.Contains(text, "转发地址") ||
		strings.Contains(text, "没有可用的网易房间"):
		return ErrorStageNode, roomErrorHints[ErrorStageNode]
	case strings.Contains(text, "资源包"):
		return ErrorStagePacks, roomErrorHints[ErrorStagePacks]
	case strings.Contains(text, "信令"):
		return ErrorStageSignaling, roomErrorHints[ErrorStageSignaling]
	case strings.Contains(lower, "webrtc") || strings.Contains(text, "ICE") ||
		strings.Contains(lower, "ice ") || strings.Contains(lower, "ice-") ||
		strings.Contains(lower, "ice_") || strings.Contains(lower, "dtls") ||
		strings.Contains(lower, "sctp") || strings.Contains(text, "数据通道"):
		return ErrorStageWebRTC, roomErrorHints[ErrorStageWebRTC]
	case strings.Contains(lower, "raknet"):
		return ErrorStageRakNet, roomErrorHints[ErrorStageRakNet]
	case strings.Contains(text, "加密") || strings.Contains(text, "解密") ||
		strings.Contains(text, "密钥") || strings.Contains(lower, "crypto"):
		return ErrorStageCrypto, roomErrorHints[ErrorStageCrypto]
	case strings.Contains(text, "开房") || strings.Contains(text, "房间信息") ||
		strings.Contains(text, "tanlobby") || strings.Contains(lower, "tanlobby") ||
		strings.Contains(text, "创建房间") || strings.Contains(text, "房间号") ||
		strings.Contains(text, "控制节点") || strings.Contains(text, "房间节点"):
		return ErrorStageRoom, roomErrorHints[ErrorStageRoom]
	case phase == "checking_upstream" || strings.Contains(text, "上游"):
		return ErrorStageUpstream, roomErrorHints[ErrorStageUpstream]
	default:
		return ErrorStageRoom, roomErrorHints[ErrorStageRoom]
	}
}
