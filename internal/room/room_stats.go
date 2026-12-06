package room

import (
	"context"
	"fmt"

	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"
)

// ReportEnterGame tells the transfer node that the room really opened. The
// official client reports once after entering the hosted game; the packet has
// no fields and no response.
func (h *Host) ReportEnterGame() error {
	return h.send(&packet.TanReportEnterGameRequest{})
}

// UpdatePerformance refreshes the lobby card's owner ping and map performance
// levels. It is fire-and-forget; the transfer node sends no response.
func (h *Host) UpdatePerformance(ownerPing, perfLv uint8) error {
	return h.send(&packet.TanUpdateRoomPerformance{OwnerPing: ownerPing, PerfLv: perfLv})
}

// SetDisplayModList replaces the components shown on the lobby room card. An
// empty list clears it; CubeDock rooms load no addons, so nil is the normal
// value. The server acknowledges the request with an error code.
func (h *Host) SetDisplayModList(ctx context.Context, mods []uint64) error {
	reply, err := h.request(ctx, &packet.TanSetRoomDisplayModListRequest{ModList: mods},
		packet.IDTanSetRoomDisplayModListResponse)
	if err != nil {
		return err
	}
	response, ok := reply.(*packet.TanSetRoomDisplayModListResponse)
	if !ok {
		return fmt.Errorf("房间节点返回了非预期的组件列表响应")
	}
	if response.ErrorCode != 0 {
		return fmt.Errorf("设置房间展示组件失败，错误码 %d", response.ErrorCode)
	}
	return nil
}
