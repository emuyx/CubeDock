package core

import (
	"errors"
	"fmt"
	"testing"

	"github.com/emuyx/cubedock/internal/netease"
)

func TestGuideRoomErrorStages(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		text  string
		phase string
		want  string
	}{
		{"upstream local", nil, "本地服务器 127.0.0.1:19132 不可达，请先启动 Bedrock 服务器（配置方案「默认」）：timeout", "", ErrorStageUpstream},
		{"upstream transfer", nil, "中转房间 127.0.0.1:19133 不可达（配置方案「默认」）：timeout", "", ErrorStageUpstream},
		{"pe rate limit", fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2100, Message: "操作过于频繁"}), "", "", ErrorStagePE},
		{"login credential", fmt.Errorf("网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"}), "", "", ErrorStageLogin},
		{"login message", nil, "网易账号验证失败: 普通手游会话", "", ErrorStageLogin},
		{"login verify", nil, "需要安全验证（1351） https://example.test", "", ErrorStageLogin},
		{"discovery", nil, "初始化网易认证客户端失败: 读取网易 G79 服务配置失败", "", ErrorStageDiscovery},
		{"node", nil, "获取网易房间信息失败: 没有可用的网易房间转发节点", "", ErrorStageNode},
		{"packs", nil, "资源包拉取失败: timeout", "", ErrorStagePacks},
		{"signaling", nil, "WebRTC 信令连接失败（连接超时、节点拒绝或信令格式不兼容）", "", ErrorStageSignaling},
		{"webrtc", nil, "WebRTC DTLS handshake failed", "", ErrorStageWebRTC},
		{"raknet", nil, "RakNet open connection failed", "", ErrorStageRakNet},
		{"crypto", nil, "生成后端连接密钥失败", "", ErrorStageCrypto},
		{"room info", nil, "获取网易房间信息失败: 读取网易用户资料失败 (code 22)", "", ErrorStageRoom},
		{"fallback", errors.New("something else"), "something else", "creating", ErrorStageRoom},
	}
	for _, tc := range cases {
		stage, hint := guideRoomError(tc.err, tc.text, tc.phase)
		if stage != tc.want {
			t.Fatalf("%s: stage = %q, want %q", tc.name, stage, tc.want)
		}
		if hint == "" {
			t.Fatalf("%s: empty hint", tc.name)
		}
	}
}
