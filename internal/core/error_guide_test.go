package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/stageerr"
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

// E1: staged errors are classified by their stage tag, even when the message
// wording changes or has no keywords at all.
func TestGuideRoomErrorUsesTypedStages(t *testing.T) {
	stages := []string{
		ErrorStageLogin, ErrorStagePE, ErrorStageDiscovery, ErrorStageNode, ErrorStageRakNet,
		ErrorStageCrypto, ErrorStageRoom, ErrorStageSignaling, ErrorStageWebRTC,
		ErrorStageUpstream, ErrorStagePacks,
	}
	for _, stage := range stages {
		err := stageerr.Wrap(stage, errors.New("opaque failure"))
		got, hint := guideRoomError(err, err.Error(), "creating")
		if got != stage || hint == "" {
			t.Errorf("stage %q: guide = %q (hint %q)", stage, got, hint)
		}
	}
	// A staged non-credential PE failure must no longer be misread as login
	// just because the wrapped message says 网易账号验证失败.
	pe := stageerr.Wrapf(stageerr.PE, "网易账号验证失败: %w", errors.New("PE 请求超时: i/o timeout"))
	if stage, _ := guideRoomError(pe, pe.Error(), "authenticating"); stage != ErrorStagePE {
		t.Fatalf("staged PE failure = %q, want pe", stage)
	}
	// Credential errors and the 2100 rate limit take priority over the tag.
	cred := stageerr.Wrapf(stageerr.PE, "网易账号验证失败: %w", &netease.PEAuthError{Code: 2001, Message: "会话已过期"})
	if stage, _ := guideRoomError(cred, cred.Error(), "authenticating"); stage != ErrorStageLogin {
		t.Fatalf("staged credential failure = %q, want login", stage)
	}
	limited := stageerr.Wrapf(stageerr.PE, "网易账号验证失败: %w", &netease.PEAuthError{Code: 2100, Message: "操作过于频繁"})
	if stage, hint := guideRoomError(limited, limited.Error(), "authenticating"); stage != ErrorStagePE || !strings.Contains(hint, "2100") {
		t.Fatalf("staged rate limit = %q, %q", stage, hint)
	}
	// A stage tag wins over misleading text in the legacy fallback.
	discovery := stageerr.Wrap(stageerr.Discovery, errors.New("校验信令配置失败"))
	if stage, _ := guideRoomError(discovery, discovery.Error(), ""); stage != ErrorStageDiscovery {
		t.Fatalf("staged discovery failure = %q, want discovery", stage)
	}
}
