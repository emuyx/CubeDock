package netease

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"
	"github.com/database64128/chacha8-go/chacha8"
)

const (
	chatLoginCommand  = 257
	chatLogoutCommand = 258
	chatPrivateChat   = (5 << 8) + 1 // OP_GROUP_CHAT << 8 | OP_CHAT_PRIVATE
	chatShareTypeRoom = 2            // SHARE_TYPE_LANGAME
	chatHeartbeat     = 10 * time.Second
)

// chatRefreshInterval is how often a healthy chat connection is replaced with
// a fresh login. Long-lived connections can stay open while the server has
// already dropped the account's presence, so reconnecting periodically keeps
// the account visibly online for friends.
var chatRefreshInterval = 20 * time.Minute

// errChatRefresh marks a connection replaced by the periodic refresh; it is
// not a connection error and reconnects immediately without the retry delay.
var errChatRefresh = errors.New("聊天连接定时刷新")

// chatListClient bounds the chat server-list fetch; the long-lived chat loop
// context has no deadline, so a hung endpoint must not stall reconnect indefinitely.
var chatListClient = &http.Client{Timeout: 20 * time.Second}

type chatServer struct {
	IP   string      `json:"IP"`
	Port flexibleInt `json:"Port"`
}

// ChatClient keeps one NetEase chat connection alive. Besides private
// messages it acts as the account's presence channel, so friends see the
// account online while it is connected.
type ChatClient struct {
	conn  net.Conn
	enc   *chacha8.Cipher
	dec   *chacha8.Cipher
	uid   uint32
	token string
	// tokenSource returns the client's current PE token so every reconnect
	// uses the latest credentials after a session refresh.
	tokenSource func() string
	sn          uint16

	writeMu sync.Mutex
	stateMu sync.Mutex
	online  bool
	closed  bool
	done    chan struct{}
	once    sync.Once
	logf    func(string)
}

// StartChat connects to a chat server and keeps it alive until ctx ends or
// Close is called. The connection is retried in the background.
func (c *Client) StartChat(ctx context.Context, logf func(string)) (*ChatClient, error) {
	c.mu.RLock()
	creds := c.creds
	listURL := strings.TrimSpace(c.g79.ChatServerURL)
	c.mu.RUnlock()
	if strings.TrimSpace(creds.Token) == "" || strings.TrimSpace(creds.UserID) == "" {
		return nil, fmt.Errorf("账号尚未完成 PE 认证")
	}
	uid64, err := parseUint32(creds.UserID)
	if err != nil {
		return nil, fmt.Errorf("账号 UID 格式无效")
	}
	if listURL == "" {
		return nil, fmt.Errorf("网易服务配置缺少聊天服务器列表")
	}
	chat := &ChatClient{
		uid: uid64, token: strings.TrimSpace(creds.Token), done: make(chan struct{}), logf: logf,
		tokenSource: func() string {
			c.mu.RLock()
			defer c.mu.RUnlock()
			return strings.TrimSpace(c.creds.Token)
		},
	}
	conn, enc, dec, err := chat.dial(ctx, listURL)
	if err != nil {
		return nil, err
	}
	chat.conn, chat.enc, chat.dec = conn, enc, dec
	chat.setOnline(true)
	go chat.run(ctx, listURL)
	return chat, nil
}

func parseUint32(text string) (uint32, error) {
	var value uint64
	if _, err := fmt.Sscanf(strings.TrimSpace(text), "%d", &value); err != nil {
		return 0, err
	}
	return uint32(value), nil
}

func (c *ChatClient) setOnline(online bool) {
	c.stateMu.Lock()
	c.online = online
	c.stateMu.Unlock()
}

func (c *ChatClient) isOnline() bool {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return c.online && !c.closed
}

// Close stops the chat connection.
func (c *ChatClient) Close() error {
	if c == nil {
		return nil
	}
	c.once.Do(func() {
		c.stateMu.Lock()
		c.closed = true
		c.online = false
		conn := c.conn
		c.stateMu.Unlock()
		close(c.done)
		if conn != nil {
			_ = conn.Close()
		}
	})
	return nil
}

func (c *ChatClient) log(line string) {
	if c.logf != nil {
		c.logf(line)
	}
}

func (c *ChatClient) run(ctx context.Context, listURL string) {
	stats := newChatLogAggregator(chatLogInterval, time.Now())
	for {
		select {
		case <-ctx.Done():
			_ = c.Close()
			return
		case <-c.done:
			return
		default:
		}
		if line := stats.due(time.Now()); line != "" {
			c.log(line)
		}
		c.stateMu.Lock()
		online := c.online
		c.stateMu.Unlock()
		refreshNow := false
		if online && c.conn != nil {
			if err := c.readLoop(ctx); err != nil {
				if errors.Is(err, errChatRefresh) {
					refreshNow = true
				} else if line := stats.recordDisconnect(time.Now(), err); line != "" {
					c.log(line)
				}
			}
		}
		c.stateMu.Lock()
		conn := c.conn
		c.conn = nil
		c.online = false
		c.stateMu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
		if refreshNow {
			// Periodic refresh: reconnect right away to keep the offline gap
			// short, using the client's latest token.
			c.log("聊天连接定时刷新")
			select {
			case <-ctx.Done():
				_ = c.Close()
				return
			case <-c.done:
				return
			default:
			}
		} else {
			select {
			case <-ctx.Done():
				_ = c.Close()
				return
			case <-c.done:
				return
			case <-time.After(3 * time.Second):
			}
		}
		conn, enc, dec, err := c.dial(ctx, listURL)
		if err != nil {
			if line := stats.recordDialFailure(time.Now(), err); line != "" {
				c.log(line)
			}
			continue
		}
		c.stateMu.Lock()
		c.conn, c.enc, c.dec = conn, enc, dec
		c.online = true
		c.stateMu.Unlock()
		if line := stats.recordRecovered(time.Now()); line != "" {
			c.log(line)
		}
	}
}

// currentToken returns the token used for the next chat login. It prefers the
// client's latest PE token so a reconnect after /authentication/reconnect does
// not use a rotated-out token. Chat login requires a 16-byte AES key (the
// ChaCha8 key is the 16-byte token plus the 16-byte random nonce); anything
// else falls back to the original token and lets the dial report the error.
func (c *ChatClient) currentToken() string {
	if c.tokenSource != nil {
		if token := strings.TrimSpace(c.tokenSource()); len(token) == 16 {
			return token
		}
	}
	return strings.TrimSpace(c.token)
}

func (c *ChatClient) dial(ctx context.Context, listURL string) (net.Conn, *chacha8.Cipher, *chacha8.Cipher, error) {
	servers, err := c.chatServers(ctx, listURL)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(servers) == 0 {
		return nil, nil, nil, fmt.Errorf("聊天服务器列表为空")
	}
	server := servers[int(randomByte())%len(servers)]
	address := net.JoinHostPort(server.IP, fmt.Sprintf("%d", int(server.Port)))
	dialer := net.Dialer{Timeout: 8 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("连接聊天服务器失败: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	randBytes := make([]byte, 16)
	if _, err := rand.Read(randBytes); err != nil {
		_ = conn.Close()
		return nil, nil, nil, err
	}
	token := c.currentToken()
	block, err := aes.NewCipher([]byte(token))
	if err != nil {
		_ = conn.Close()
		return nil, nil, nil, fmt.Errorf("聊天登录 token 不是有效 AES 密钥: %w", err)
	}
	aesRand := make([]byte, 16)
	block.Encrypt(aesRand, randBytes)
	body := make([]byte, 0, 16+16+4)
	body = append(body, randBytes...)
	body = append(body, aesRand...)
	var uidBytes [4]byte
	binary.LittleEndian.PutUint32(uidBytes[:], c.uid)
	body = append(body, uidBytes[:]...)
	frame := make([]byte, 0, 6+len(body))
	var header [6]byte
	binary.LittleEndian.PutUint16(header[0:2], uint16(4+len(body)))
	binary.LittleEndian.PutUint16(header[2:4], 1) // first serial number
	binary.LittleEndian.PutUint16(header[4:6], chatLoginCommand)
	frame = append(frame, header[:]...)
	frame = append(frame, body...)
	if _, err := conn.Write(frame); err != nil {
		_ = conn.Close()
		return nil, nil, nil, fmt.Errorf("发送聊天登录失败: %w", err)
	}

	reader := bufio.NewReader(conn)
	response, err := readChatFrame(reader)
	if err != nil {
		_ = conn.Close()
		return nil, nil, nil, fmt.Errorf("读取聊天登录响应失败: %w", err)
	}
	if len(response) < 5 || response[4] != 0 {
		_ = conn.Close()
		return nil, nil, nil, fmt.Errorf("聊天登录被拒绝")
	}
	encKey := append(append([]byte(nil), token...), randBytes...)
	decKey := append(append([]byte(nil), randBytes...), token...)
	enc, err := chacha8.NewUnauthenticatedCipher(encKey, packet.WebRTCCipherNonce)
	if err != nil {
		_ = conn.Close()
		return nil, nil, nil, err
	}
	dec, err := chacha8.NewUnauthenticatedCipher(decKey, packet.WebRTCCipherNonce)
	if err != nil {
		_ = conn.Close()
		return nil, nil, nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	c.writeMu.Lock()
	c.sn = 2
	c.writeMu.Unlock()
	return conn, enc, dec, nil
}

func randomByte() byte {
	var value [1]byte
	if _, err := rand.Read(value[:]); err != nil {
		return 0
	}
	return value[0]
}

func (c *ChatClient) chatServers(ctx context.Context, listURL string) ([]chatServer, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "libhttpclient/1.0.0.0")
	response, err := chatListClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("读取聊天服务器列表失败: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("读取聊天服务器列表返回 HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var servers []chatServer
	if err := json.Unmarshal(raw, &servers); err != nil {
		return nil, fmt.Errorf("解析聊天服务器列表失败: %w", err)
	}
	valid := servers[:0]
	for _, server := range servers {
		if strings.TrimSpace(server.IP) != "" && server.Port > 0 && server.Port <= 65535 {
			server.Port = flexibleInt(int(server.Port))
			valid = append(valid, server)
		}
	}
	return valid, nil
}

func readChatFrame(reader *bufio.Reader) ([]byte, error) {
	var length [2]byte
	if _, err := io.ReadFull(reader, length[:]); err != nil {
		return nil, err
	}
	size := int(binary.LittleEndian.Uint16(length[:]))
	if size < 2 || size > 1<<20 {
		return nil, fmt.Errorf("聊天帧长度无效: %d", size)
	}
	frame := make([]byte, size)
	if _, err := io.ReadFull(reader, frame); err != nil {
		return nil, err
	}
	return frame, nil
}

func (c *ChatClient) readLoop(ctx context.Context) error {
	c.stateMu.Lock()
	conn := c.conn
	dec := c.dec
	c.stateMu.Unlock()
	if conn == nil || dec == nil {
		return fmt.Errorf("聊天连接尚未建立")
	}
	reader := bufio.NewReader(conn)
	heartbeat := time.NewTicker(chatHeartbeat)
	defer heartbeat.Stop()
	refresh := time.NewTicker(chatRefreshInterval)
	defer refresh.Stop()
	frames := make(chan error, 1)
	go func() {
		for {
			if _, err := readChatFrame(reader); err != nil {
				frames <- err
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-c.done:
			return nil
		case err := <-frames:
			return err
		case <-heartbeat.C:
			if err := c.writeRaw([]byte{0, 0}); err != nil {
				return err
			}
		case <-refresh.C:
			return errChatRefresh
		}
	}
}

func (c *ChatClient) writeRaw(data []byte) error {
	c.stateMu.Lock()
	conn := c.conn
	c.stateMu.Unlock()
	if conn == nil {
		return fmt.Errorf("聊天连接未建立")
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := conn.Write(data)
	return err
}

func (c *ChatClient) sendCommand(command uint16, args []byte) error {
	c.stateMu.Lock()
	conn := c.conn
	enc := c.enc
	c.stateMu.Unlock()
	if conn == nil || enc == nil {
		return fmt.Errorf("聊天连接未建立")
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	body := make([]byte, 2, 2+len(args))
	binary.LittleEndian.PutUint16(body, command)
	body = append(body, args...)
	enc.XORKeyStream(body, body)
	sn := c.sn
	c.sn++
	frame := make([]byte, 0, 4+len(body))
	var header [4]byte
	binary.LittleEndian.PutUint16(header[0:2], uint16(2+len(body)))
	binary.LittleEndian.PutUint16(header[2:4], sn)
	frame = append(frame, header[:]...)
	frame = append(frame, body...)
	_, err := conn.Write(frame)
	return err
}

// SendRoomInvite sends a private chat invite card, which is the piece the
// official client renders as a room invitation. /send-lobby-invite-notice
// alone is only a backend notification.
func (c *ChatClient) SendRoomInvite(ctx context.Context, inviteeUID uint64, card InviteCard) error {
	if !c.isOnline() {
		return fmt.Errorf("聊天连接不在线")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	share := map[string]any{
		"from":          "room",
		"name":          card.OwnerName,
		"content":       fmt.Sprintf("%s 邀请您进入房间号“%d”。", card.OwnerName, card.RoomID),
		"lobbyType":     1,
		"room_id":       fmt.Sprintf("%d", card.RoomID),
		"room_name":     card.RoomName,
		"sharing_place": "msg",
		"item_id":       "",
		"owner_id":      fmt.Sprintf("%d", card.OwnerID),
		"owner_lv":      card.OwnerLevel,
		"room_desc":     card.RoomDesc,
		"level_id":      card.LevelID,
		"game_type":     card.GameType,
		"privacy_type":  card.PrivacyType,
		"max_count":     card.MaxPlayers,
		"player_count":  card.PlayerCount,
		"server_id":     card.ServerID,
		"slogan":        card.Slogan,
		"referContent":  "",
	}
	words, err := json.Marshal(map[string]any{
		"uid": inviteeUID,
		"hint": map[string]any{
			"InviteType": chatShareTypeRoom,
			"InviteInfo": share,
		},
	})
	if err != nil {
		return err
	}
	payload, err := json.Marshal([]any{inviteeUID, string(words)})
	if err != nil {
		return err
	}
	return c.sendCommand(chatPrivateChat, payload)
}

// InviteCard carries the room metadata shown in a chat invite card.
type InviteCard struct {
	RoomID      uint32
	RoomName    string
	RoomDesc    string
	Slogan      string
	OwnerID     uint32
	OwnerName   string
	OwnerLevel  int
	MaxPlayers  int
	PlayerCount int
	LevelID     string
	GameType    int
	PrivacyType int
	ServerID    string
}
