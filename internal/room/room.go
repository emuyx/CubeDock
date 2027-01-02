// Package room hosts one NetEase TanLobby room. It speaks the room control
// protocol on a RakNet transfer node and exposes joining players as NetherNet
// connections through a WebRTC signaling session.
package room

import (
	"sync"
	"time"

	"github.com/Happy2018new/nemc-tan-lobby-solver/core/nethernet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/service/signaling"
)

// levelID is the map identifier advertised by the room. Guests only use it to
// pick a loading screen; the Bedrock world comes from the upstream server.
const levelID = "CubeDock"

// RoomID returns the NetEase room number assigned by the transfer node.
func (h *Host) RoomID() uint32 { return h.ID }

// Host is one live TanLobby room owned by the bot account.
type Host struct {
	ID        uint32
	control   *raknet.Conn
	encoder   *packet.Encoder
	decoder   *packet.Decoder
	listener  *nethernet.Listener
	signaling *signaling.Conn
	networkID uint64
	trace     func(string)
	options   Options
	ready     *readyQueue
	done      chan struct{}
	closeOnce sync.Once
	writeMu   sync.Mutex
	errMu     sync.Mutex
	err       error

	pendingMu sync.Mutex
	pending   map[uint16]chan packet.Packet

	guestMu      sync.Mutex
	guestPlayers map[uint64]uint32 // NetherNet ID -> TanLobby player ID

	membersMu sync.Mutex
	members   map[uint32]*RoomMember
}

// RoomMember is one NetEase room member. Connected means the guest has opened
// a NetherNet connection; it may still be downloading packs or waiting before
// entering the upstream world.
type RoomMember struct {
	PlayerID    uint32
	NetherNetID string
	Connected   bool
	JoinedAt    time.Time
}
