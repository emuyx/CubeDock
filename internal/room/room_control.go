package room

import (
	"bytes"
	"fmt"
	"strconv"

	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"
)

func (h *Host) send(message packet.Packet) error {
	h.writeMu.Lock()
	defer h.writeMu.Unlock()

	frame := bytes.NewBuffer(nil)
	header := packet.Header{PacketID: message.ID()}
	if err := header.Write(frame); err != nil {
		return err
	}
	message.Marshal(encoding.NewWriter(frame, 0))
	return h.encoder.Encode(frame.Bytes())
}

func (h *Host) receive() (message packet.Packet, err error) {
	defer func() {
		if recover() != nil {
			message, err = nil, fmt.Errorf("房间协议数据格式错误")
		}
	}()

	raw, err := h.decoder.Decode()
	if err != nil {
		return nil, err
	}
	frame := bytes.NewBuffer(raw)
	header := packet.Header{}
	if err = header.Read(frame); err != nil {
		return nil, err
	}
	message = packet.NewServerPool()[header.PacketID]
	if message == nil {
		if h.trace != nil {
			h.trace(fmt.Sprintf("收到未实现的房间控制包：ID=%d，长度=%d", header.PacketID, len(raw)))
		}
		return nil, nil
	}
	message.Marshal(encoding.NewReader(frame))
	return message, nil
}

func (h *Host) controlLoop() {
	for {
		message, err := h.receive()
		if err != nil {
			h.fail(fmt.Errorf("房间连接断开: %w", err))
			return
		}
		if h.dispatchPending(message) {
			continue
		}
		switch event := message.(type) {
		case *packet.TanNewGuestResponse:
			if h.trace != nil {
				h.trace("收到玩家加入请求，发送服务器就绪信息")
			}
			h.upsertMember(event.PlayerID, event.NetherNetID)
			if networkID, parseErr := strconv.ParseUint(event.NetherNetID, 10, 64); parseErr == nil {
				h.guestMu.Lock()
				h.guestPlayers[networkID] = event.PlayerID
				h.guestMu.Unlock()
				if h.trace != nil {
					h.trace(fmt.Sprintf("玩家加入映射：TanLobby PlayerID=%d NetherNetID=%d", event.PlayerID, networkID))
				}
			}
			if err = h.notifyReady(); err != nil {
				h.fail(err)
				return
			}
			h.ready.start(event.PlayerID, event.NetherNetID)
		case *packet.TanLeaveRoomResponse:
			if h.trace != nil {
				h.trace(fmt.Sprintf("玩家离开房间：TanLobby PlayerID=%d", event.PlayerID))
			}
			h.removeGuest(event.PlayerID)
			h.ready.stopPlayer(event.PlayerID)
		case *packet.TanSetTagListResponse:
			if event.ErrorCode != packet.TanSetTagListSuccess && h.trace != nil {
				h.trace(fmt.Sprintf("设置房间标签失败，错误码 %d", event.ErrorCode))
			}
		case *packet.TanKickOutResponse:
			if h.trace != nil {
				h.trace("房间控制节点已确认踢出请求")
			}
		case *packet.TanSetRoomDisplayModListResponse:
			// Normally consumed by dispatchPending; this case only catches a
			// response that arrived after its caller timed out.
			if event.ErrorCode != 0 && h.trace != nil {
				h.trace(fmt.Sprintf("设置房间展示组件失败，错误码 %d", event.ErrorCode))
			}
		case *packet.TanUpdateRoomInfoResponse:
			if h.trace != nil {
				h.trace("房间信息已更新（服务端通知）")
			}
		case *packet.TanUpdateRoomPerformanceResponse:
			if h.trace != nil {
				h.trace("房间性能通知（服务端）")
			}
		case nil:
		default:
			if h.trace != nil {
				h.trace(fmt.Sprintf("收到房间控制包：%T", event))
			}
		}
	}
}

func (h *Host) fail(err error) {
	h.errMu.Lock()
	if h.err == nil {
		h.err = err
	}
	h.errMu.Unlock()
	h.Close()
}

// ReadyInfo is the payload CubeDock announces in SAY_READY. It is exposed so
// supervisors can write the exact fields into debug logs; the wire fields
// themselves are unchanged.
type ReadyInfo struct {
	ServerAddress         string
	ServerRaknetGUID      string
	RTCRoomID             string
	NetherNetID           string
	WebRTCCompressEnabled bool
}

func (i ReadyInfo) String() string {
	return fmt.Sprintf("address=%q raknet_guid=%q rtc_room=%q nethernet=%s webrtc_compress=%t",
		i.ServerAddress, i.ServerRaknetGUID, i.RTCRoomID, i.NetherNetID, i.WebRTCCompressEnabled)
}

// defaultReadyServerAddress is the verified SAY_READY server address.
const defaultReadyServerAddress = "127.0.0.1|19132"

func (h *Host) readyInfo() ReadyInfo {
	info := ReadyInfo{
		ServerAddress:         defaultReadyServerAddress,
		NetherNetID:           strconv.FormatUint(h.networkID, 10),
		WebRTCCompressEnabled: true,
	}
	if h.options.ReadyInfo != nil {
		info = h.options.ReadyInfo(info)
	}
	return info
}

func (h *Host) sendReady(info ReadyInfo) error {
	// Periodic SAY_READY happens every couple of seconds; the supervisor logs
	// an aggregated count for the interval instead of one line per broadcast.
	return h.send(&packet.TanNotifyServerReady{
		ServerAddress:         info.ServerAddress,
		ServerRaknetGuid:      info.ServerRaknetGUID,
		RTCRoomID:             info.RTCRoomID,
		NetherNetID:           info.NetherNetID,
		WebRTCCompressEnabled: info.WebRTCCompressEnabled,
	})
}

func (h *Host) notifyReady() error {
	return h.sendReady(h.readyInfo())
}

// BroadcastReady re-announces server readiness. Some transfer nodes do not
// deliver NEW_GUEST to the owner reliably, so a periodic broadcast is the
// reliable way to let guests inside the room leave the "waiting for host"
// state.
func (h *Host) BroadcastReady() error {
	return h.notifyReady()
}

// BroadcastReadyInfo re-announces server readiness and returns the announced
// payload so callers can include it in debug logs.
func (h *Host) BroadcastReadyInfo() (ReadyInfo, error) {
	info := h.readyInfo()
	return info, h.sendReady(info)
}
