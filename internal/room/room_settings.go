package room

import (
	"context"
	"errors"
	"fmt"

	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"
)

// RoomSettings are the online-editable TanLobby room fields. Name and game
// type are fixed at creation and intentionally absent.
type RoomSettings struct {
	Privacy        uint8
	MaxCount       uint8
	ChangePassword bool
	NewPassword    string
	Slogan         string
	MinLevel       uint32
	PlayerAuth     uint32
	Tags           []uint8
}

// ChangeRoomInfo updates privacy, capacity, password, slogan, minimum level
// and the default member permission without recreating the room.
func (h *Host) ChangeRoomInfo(ctx context.Context, settings RoomSettings) error {
	reply, err := h.request(ctx, &packet.TanChangeRoomInfoRequest{
		Privacy:        settings.Privacy,
		MaxCount:       settings.MaxCount,
		ChangePassword: settings.ChangePassword,
		NewPassword:    settings.NewPassword,
		Slogan:         settings.Slogan,
		MinLevel:       settings.MinLevel,
		PlayerAuth:     settings.PlayerAuth,
	}, packet.IDChangeRoomInfoResponse)
	if err != nil {
		return err
	}
	response, ok := reply.(*packet.TanChangeRoomInfoResponse)
	if !ok {
		return fmt.Errorf("房间节点返回了非预期的修改响应")
	}
	if response.ErrorCode != 0 {
		return fmt.Errorf("修改房间信息失败，错误码 %d", response.ErrorCode)
	}
	return nil
}

// ChangePrivacy updates the room privacy byte, including the platform bit
// (PLATFORM_ONLY_PE / PLATFORM_ONLY_PC). The server does not send a dedicated
// response; the room change is reflected by UPDATE_ROOMINFO. The official
// client uses this packet for the in-room "allow PC/PE" switch.
func (h *Host) ChangePrivacy(ctx context.Context, privacy uint8) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if h.trace != nil {
		h.trace(fmt.Sprintf("请求在线修改房间公开性/平台位：0x%02x", privacy))
	}
	return h.send(&packet.TanChangeRoomPrivacyRequest{Privacy: privacy})
}

// SetTags replaces the room tag list. An empty list clears it.
func (h *Host) SetTags(ctx context.Context, tags []uint8) error {
	reply, err := h.request(ctx, &packet.TanSetTagListRequest{TagList: tags}, packet.IDTanSetTagListResponse)
	if err != nil {
		return err
	}
	response, ok := reply.(*packet.TanSetTagListResponse)
	if !ok {
		return fmt.Errorf("房间节点返回了非预期的标签响应")
	}
	if response.ErrorCode != packet.TanSetTagListSuccess {
		return fmt.Errorf("设置房间标签失败，错误码 %d", response.ErrorCode)
	}
	return nil
}

// ExtendWhitelist adds friend UIDs to the room whitelist. The server does not
// acknowledge this packet, so the call succeeds once it is written.
func (h *Host) ExtendWhitelist(ctx context.Context, uids []uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return h.send(&packet.TanExtendWhitelistRequest{UserIDs: uids})
}

// ShrinkWhitelist removes friend UIDs from the room whitelist.
func (h *Host) ShrinkWhitelist(ctx context.Context, uids []uint32) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return h.send(&packet.TanShrinkWhitelistRequest{UserIDs: uids})
}

// request sends one control packet and waits for its response. Only one
// request per response ID may be in flight; the control loop routes responses
// back to the waiter.
func (h *Host) request(ctx context.Context, message packet.Packet, responseID uint16) (packet.Packet, error) {
	reply := make(chan packet.Packet, 1)
	h.pendingMu.Lock()
	if h.pending == nil {
		h.pending = make(map[uint16]chan packet.Packet)
	}
	if _, exists := h.pending[responseID]; exists {
		h.pendingMu.Unlock()
		return nil, fmt.Errorf("房间已有同类请求在处理")
	}
	h.pending[responseID] = reply
	h.pendingMu.Unlock()
	defer func() {
		h.pendingMu.Lock()
		if h.pending[responseID] == reply {
			delete(h.pending, responseID)
		}
		h.pendingMu.Unlock()
	}()

	if err := h.send(message); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-h.done:
		return nil, errors.New("房间已关闭")
	case response := <-reply:
		return response, nil
	}
}

// dispatchPending routes a response packet to its waiter. It returns true when
// the packet was consumed.
func (h *Host) dispatchPending(message packet.Packet) bool {
	if message == nil {
		return false
	}
	h.pendingMu.Lock()
	reply := h.pending[message.ID()]
	if reply != nil {
		delete(h.pending, message.ID())
	}
	h.pendingMu.Unlock()
	if reply == nil {
		return false
	}
	select {
	case reply <- message:
	default:
	}
	return true
}
