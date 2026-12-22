package netease

import (
	"bytes"
	"context"
	"crypto/aes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatLogAggregatorSummarizesFailures(t *testing.T) {
	start := time.Unix(1000, 0)
	agg := newChatLogAggregator(5*time.Minute, start)
	if line := agg.recordDialFailure(start.Add(3*time.Second), errors.New("dial tcp: refused")); line != "" {
		t.Fatalf("first failure within interval should be buffered, got %q", line)
	}
	agg.recordDialFailure(start.Add(6*time.Second), errors.New("dial tcp: refused"))
	if line := agg.due(start.Add(4 * time.Minute)); line != "" {
		t.Fatalf("due before the interval returned %q", line)
	}
	line := agg.due(start.Add(5*time.Minute + time.Second))
	if !strings.Contains(line, "重连失败 2 次") || !strings.Contains(line, "refused") {
		t.Fatalf("summary = %q", line)
	}
	if line := agg.due(start.Add(10 * time.Minute)); line != "" {
		t.Fatalf("empty window logged %q", line)
	}
	// A single disconnect after a quiet window is reported immediately.
	line = agg.recordDisconnect(start.Add(20*time.Minute), errors.New("EOF"))
	if !strings.Contains(line, "断开 1 次") || !strings.Contains(line, "EOF") {
		t.Fatalf("disconnect line = %q", line)
	}
	// Rapid disconnects accumulate instead of logging each one.
	if line := agg.recordDisconnect(start.Add(20*time.Minute+time.Second), errors.New("EOF")); line != "" {
		t.Fatalf("rapid disconnect logged %q", line)
	}
	line = agg.due(start.Add(26 * time.Minute))
	if !strings.Contains(line, "断开 1 次") {
		t.Fatalf("accumulated summary = %q", line)
	}
}

type chatHandshake struct {
	randBytes []byte
	aesRand   []byte
}

func startFakeChatServer(t *testing.T) (int, <-chan chatHandshake) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	handshakes := make(chan chatHandshake, 16)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				var lenBuf [2]byte
				if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
					return
				}
				size := int(binary.LittleEndian.Uint16(lenBuf[:]))
				if size < 4 || size > 1<<20 {
					return
				}
				payload := make([]byte, size)
				if _, err := io.ReadFull(conn, payload); err != nil {
					return
				}
				if binary.LittleEndian.Uint16(payload[2:4]) != chatLoginCommand || len(payload) < 4+36 {
					return
				}
				body := payload[4:]
				handshakes <- chatHandshake{
					randBytes: append([]byte(nil), body[:16]...),
					aesRand:   append([]byte(nil), body[16:32]...),
				}
				// Success response: 5-byte frame with response[4] == 0.
				if _, err := conn.Write([]byte{5, 0, 0, 0, 0, 0, 0}); err != nil {
					return
				}
				buf := make([]byte, 64)
				for {
					if _, err := conn.Read(buf); err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, handshakes
}

func chatHandshakeMatches(handshake chatHandshake, token string) bool {
	block, err := aes.NewCipher([]byte(token))
	if err != nil {
		return false
	}
	out := make([]byte, 16)
	block.Decrypt(out, handshake.aesRand)
	return bytes.Equal(out, handshake.randBytes)
}

func TestChatClientRefreshesConnectionWithLatestToken(t *testing.T) {
	port, handshakes := startFakeChatServer(t)
	list := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, _ := json.Marshal([]map[string]any{{"IP": "127.0.0.1", "Port": port}})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	defer list.Close()

	const tokenA = "aaaaaaaaaaaaaaaa"
	const tokenB = "bbbbbbbbbbbbbbbb"
	client := NewClient(&http.Client{Timeout: 5 * time.Second})
	client.mu.Lock()
	client.g79 = ReleaseInfo{ChatServerURL: list.URL}
	client.creds = Credentials{UserID: "10001", Token: tokenA}
	client.mu.Unlock()

	old := chatRefreshInterval
	chatRefreshInterval = 150 * time.Millisecond
	defer func() { chatRefreshInterval = old }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	chat, err := client.StartChat(ctx, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer chat.Close()

	waitHandshake := func() chatHandshake {
		t.Helper()
		select {
		case hs := <-handshakes:
			return hs
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for a chat handshake")
			return chatHandshake{}
		}
	}
	first := waitHandshake()
	if !chatHandshakeMatches(first, tokenA) {
		t.Fatal("first chat handshake did not use token A")
	}

	// Simulate a PE session refresh, then let the periodic refresh reconnect.
	client.mu.Lock()
	client.creds.Token = tokenB
	client.mu.Unlock()
	second := waitHandshake()
	if !chatHandshakeMatches(second, tokenB) {
		t.Fatal("refreshed chat handshake did not use the latest token")
	}

	cancel()
	_ = chat.Close()
	// Let the reconnect goroutine exit before restoring the interval variable.
	time.Sleep(50 * time.Millisecond)
}
