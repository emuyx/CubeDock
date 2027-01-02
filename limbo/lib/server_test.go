package lib

import (
	"archive/zip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

const testPackManifest = `{
  "format_version": 2,
  "header": {
    "description": "CubeDock limbo test pack",
    "name": "CubeDock limbo test pack",
    "uuid": "11111111-2222-3333-4444-555555555555",
    "version": [1, 0, 0],
    "min_engine_version": [1, 21, 0]
  },
  "modules": [
    {
      "type": "resources",
      "uuid": "66666666-7777-8888-9999-000000000000",
      "version": [1, 0, 0]
    }
  ]
}`

func TestStartAndClose(t *testing.T) {
	dir := t.TempDir()
	if err := writePackZip(filepath.Join(dir, "test.mcpack"), testPackManifest); err != nil {
		t.Fatal(err)
	}
	server, err := Start(context.Background(), Options{
		Listen:   "127.0.0.1:0",
		PacksDir: dir,
		Logger:   slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Logf:     t.Logf,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := server.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-server.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestLoadResourcePacksExplicit(t *testing.T) {
	dir := t.TempDir()
	if err := writePackZip(filepath.Join(dir, "test.mcpack"), testPackManifest); err != nil {
		t.Fatal(err)
	}
	packDir := filepath.Join(dir, "folder-pack")
	if err := os.Mkdir(packDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "manifest.json"), []byte(testPackManifest), 0600); err != nil {
		t.Fatal(err)
	}

	packs, resolved, err := loadResourcePacks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != dir {
		t.Fatalf("resolved = %q, want %q", resolved, dir)
	}
	if len(packs) != 2 {
		t.Fatalf("packs = %d, want 2", len(packs))
	}
	for _, pack := range packs {
		if pack.UUID().String() != "11111111-2222-3333-4444-555555555555" {
			t.Fatalf("uuid = %s", pack.UUID())
		}
		if pack.Version() != "1.0.0" {
			t.Fatalf("version = %s", pack.Version())
		}
	}
}

func TestLoadResourcePacksMissingDir(t *testing.T) {
	if _, _, err := loadResourcePacks(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing pack directory accepted")
	}
}

// A backend server may have no resource packs at all: an empty configured
// directory must not block limbo from starting (it serves the form with no
// packs instead).
func TestLoadResourcePacksEmptyDir(t *testing.T) {
	dir := t.TempDir()
	packs, resolved, err := loadResourcePacks(dir)
	if err != nil {
		t.Fatalf("empty pack directory rejected: %v", err)
	}
	if len(packs) != 0 {
		t.Fatalf("packs = %d, want 0", len(packs))
	}
	if resolved != dir {
		t.Fatalf("resolved = %q, want %q", resolved, dir)
	}
}

func TestPullResourcePacksFromStandardServer(t *testing.T) {
	src := t.TempDir()
	if err := writePackZip(filepath.Join(src, "test.mcpack"), testPackManifest); err != nil {
		t.Fatal(err)
	}
	packs, _, err := loadResourcePacks(src)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := (&minecraft.ListenConfig{
		AuthenticationDisabled: true,
		AllowUnknownPackets:    true,
		AllowInvalidPackets:    true,
		ResourcePacks:          packs,
		TexturePacksRequired:   true,
		ErrorLog:               slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})),
		PacketFunc: func(h packet.Header, payload []byte, src, dst net.Addr) {
			t.Logf("pkt %d len=%d src=%v dst=%v", h.PacketID, len(payload), src, dst)
		},
	}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	form, err := buildSimpleForm("test", "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		accepted, err := listener.Accept()
		if err != nil {
			return
		}
		serve(accepted.(*minecraft.Conn), "", 0, true, 0, false, form, []formTarget{{}}, t.Logf)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dst := t.TempDir()
	if _, err := pullResourcePacksContext(ctx, &pullOp{}, listener.Addr().String(), dst, "CubeDockTestBot", "1000000001", "raknet", nil); err != nil {
		t.Fatal(err)
	}
	pulled, _, err := loadResourcePacks(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(pulled) != 1 || pulled[0].UUID().String() != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("pulled packs = %d", len(pulled))
	}
}

func TestParseLenientIgnoresInvalidClientData(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	identity := login.IdentityData{
		Identity:    uuid.NewString(),
		DisplayName: "张哥乏足球梦想",
	}
	client := login.ClientData{
		DeviceOS:          7,
		GameVersion:       "1.21.130",
		LanguageCode:      "zh_CN",
		SelfSignedID:      uuid.NewString(),
		ServerAddress:     "127.0.0.1:19132",
		SkinID:            "test",
		SkinImageWidth:    1,
		SkinImageHeight:   1,
		SkinData:          "AAAA", // 3 bytes, invalid for 1x1 RGBA
		SkinResourcePatch: "e30=",
	}
	request := login.EncodeOffline(identity, client, key, "", false)
	if _, _, _, err := login.Parse(request, nil); err == nil {
		t.Fatal("strict parse accepted invalid skin data")
	}
	_, _, result, err := login.ParseLenient(request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.PublicKey == nil || !result.PublicKey.Equal(&key.PublicKey) {
		t.Fatal("lenient parse did not return the client public key")
	}
}

func TestLocalPackKeysAcceptsJSONC(t *testing.T) {
	dir := t.TempDir()
	if err := writePackZip(filepath.Join(dir, "commented.mcpack"), "// comment\n"+testPackManifest); err != nil {
		t.Fatal(err)
	}
	keys := localPackKeys(dir)
	key := packKey("11111111-2222-3333-4444-555555555555", "1.0.0")
	if _, ok := keys[key]; !ok {
		t.Fatalf("local keys = %v", keys)
	}
}

func TestBuildSimpleForm(t *testing.T) {
	data, err := buildSimpleForm(" 测试标题 ", "第一行\n第二行", "")
	if err != nil {
		t.Fatal(err)
	}
	var form struct {
		Type    string `json:"type"`
		Title   string `json:"title"`
		Content string `json:"content"`
		Buttons []struct {
			Text string `json:"text"`
		} `json:"buttons"`
	}
	if err := json.Unmarshal(data, &form); err != nil {
		t.Fatal(err)
	}
	if form.Type != "form" || form.Title != "测试标题" ||
		form.Content != "第一行\n第二行" ||
		len(form.Buttons) != 2 || form.Buttons[0].Text != "进入服务器" ||
		form.Buttons[1].Text != "断开连接" {
		t.Fatalf("form = %+v", form)
	}
}

func writePackZip(path, manifest string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("manifest.json")
	if err != nil {
		_ = file.Close()
		return err
	}
	if _, err = entry.Write([]byte(manifest)); err != nil {
		_ = file.Close()
		return err
	}
	if err = writer.Close(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func TestAutoTransferSkipsForm(t *testing.T) {
	listener, err := (&minecraft.ListenConfig{
		AuthenticationDisabled: true,
		AllowUnknownPackets:    true,
		AllowInvalidPackets:    true,
		TexturePacksRequired:   false,
		ErrorLog:               slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	form, err := buildSimpleForm("test", "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		accepted, err := listener.Accept()
		if err != nil {
			return
		}
		serve(accepted.(*minecraft.Conn), "127.0.0.1", 19132, false, 0, true, form, []formTarget{{host: "127.0.0.1", port: 19132}}, func(string, ...any) {})
	}()

	dialer := minecraft.Dialer{
		IdentityData: login.IdentityData{Identity: uuid.NewString(), DisplayName: "AutoTransfer"},
	}
	conn, err := dialer.Dial("raknet", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	transferred := make(chan *packet.Transfer, 1)
	go func() {
		for {
			pk, err := conn.ReadPacket()
			if err != nil {
				return
			}
			if transfer, ok := pk.(*packet.Transfer); ok {
				transferred <- transfer
				return
			}
		}
	}()

	select {
	case transfer := <-transferred:
		if transfer.Address != "127.0.0.1" || transfer.Port != 19132 || transfer.ReloadWorld {
			t.Fatalf("transfer = %+v", transfer)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("no automatic Transfer packet")
	}
}

// T5: formReadTimeout clamps the idle wait to the remaining form-stage budget.
func TestFormReadTimeout(t *testing.T) {
	now := time.Unix(1000, 0)
	if wait, ok := formReadTimeout(now, now.Add(10*time.Second), 30*time.Second); !ok || wait != 10*time.Second {
		t.Fatalf("clamped wait = %s, %v; want 10s, true", wait, ok)
	}
	if wait, ok := formReadTimeout(now, now.Add(time.Minute), 30*time.Second); !ok || wait != 30*time.Second {
		t.Fatalf("idle wait = %s, %v; want 30s, true", wait, ok)
	}
	if _, ok := formReadTimeout(now, now, time.Second); ok {
		t.Fatal("expired stage deadline still reported ok")
	}
	if _, ok := formReadTimeout(now, now.Add(-time.Second), time.Second); ok {
		t.Fatal("negative stage deadline still reported ok")
	}
}

// T5: a client that never answers the limbo form is disconnected after the
// idle timeout instead of holding a connection slot forever.
func TestFormIdleTimeoutClosesConnection(t *testing.T) {
	oldIdle := formIdleTimeout
	formIdleTimeout = 300 * time.Millisecond
	t.Cleanup(func() { formIdleTimeout = oldIdle })

	listener, err := (&minecraft.ListenConfig{
		AuthenticationDisabled: true,
		AllowUnknownPackets:    true,
		AllowInvalidPackets:    true,
		TexturePacksRequired:   false,
		ErrorLog:               slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	form, err := buildSimpleForm("test", "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() {
		defer close(served)
		accepted, err := listener.Accept()
		if err != nil {
			return
		}
		serve(accepted.(*minecraft.Conn), "127.0.0.1", 19132, false, 0, false, form, []formTarget{{host: "127.0.0.1", port: 19132}}, func(string, ...any) {})
	}()

	dialer := minecraft.Dialer{
		IdentityData: login.IdentityData{Identity: uuid.NewString(), DisplayName: "IdleForm"},
	}
	conn, err := dialer.Dial("raknet", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Read until the form arrives, then stay silent.
	gotForm := make(chan struct{})
	go func() {
		for {
			pk, err := conn.ReadPacket()
			if err != nil {
				return
			}
			if _, ok := pk.(*packet.ModalFormRequest); ok {
				select {
				case <-gotForm:
				default:
					close(gotForm)
				}
				return
			}
		}
	}()
	select {
	case <-gotForm:
	case <-time.After(15 * time.Second):
		t.Fatal("form was not received")
	}
	select {
	case <-served:
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not return after the form idle timeout")
	}
}

// T5: repeatedly closing the form is capped; after the limit the connection is
// closed instead of re-opening the form forever.
func TestFormReopenLimitClosesConnection(t *testing.T) {
	oldLimit := formMaxReopens
	formMaxReopens = 1
	t.Cleanup(func() { formMaxReopens = oldLimit })

	listener, err := (&minecraft.ListenConfig{
		AuthenticationDisabled: true,
		AllowUnknownPackets:    true,
		AllowInvalidPackets:    true,
		TexturePacksRequired:   false,
		ErrorLog:               slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	form, err := buildSimpleForm("test", "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() {
		defer close(served)
		accepted, err := listener.Accept()
		if err != nil {
			return
		}
		serve(accepted.(*minecraft.Conn), "127.0.0.1", 19132, false, 0, false, form, []formTarget{{host: "127.0.0.1", port: 19132}}, func(string, ...any) {})
	}()

	dialer := minecraft.Dialer{
		IdentityData: login.IdentityData{Identity: uuid.NewString(), DisplayName: "ReopenForm"},
	}
	conn, err := dialer.Dial("raknet", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	forms := 0
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			pk, err := conn.ReadPacket()
			if err != nil {
				return
			}
			request, ok := pk.(*packet.ModalFormRequest)
			if !ok {
				continue
			}
			forms++
			// Closing the form sends a response without ResponseData.
			_ = conn.WritePacket(&packet.ModalFormResponse{FormID: request.FormID})
			_ = conn.Flush()
		}
	}()
	select {
	case <-closed:
	case <-time.After(20 * time.Second):
		t.Fatal("connection stayed open after the form reopen limit")
	}
	select {
	case <-served:
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the reopen limit")
	}
	if forms != 2 {
		t.Fatalf("received %d forms, want 2 (initial + one reopen with limit 1)", forms)
	}
}

// S3: with no targets the default form is byte-identical to the verified
// single-button form and transfers to the primary target; a single target
// uses the same form but transfers to that target; two or more targets become
// a menu with the disconnect button last.
func TestBuildFormPlanTargets(t *testing.T) {
	baseForm, err := buildSimpleForm("T", "C", "进入")
	if err != nil {
		t.Fatal(err)
	}

	form, targets, err := buildFormPlan("T", "C", "进入", "127.0.0.1", 19132, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(form) != string(baseForm) {
		t.Fatalf("default form changed bytes:\n got %s\nwant %s", form, baseForm)
	}
	if len(targets) != 1 || targets[0].host != "127.0.0.1" || targets[0].port != 19132 {
		t.Fatalf("default targets = %+v", targets)
	}

	single, singleTargets, err := buildFormPlan("T", "C", "进入", "127.0.0.1", 19132, []FormTarget{
		{Name: "备用服", Address: "203.0.113.5:19140"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(single) != string(baseForm) {
		t.Fatalf("single-target form changed bytes:\n got %s\nwant %s", single, baseForm)
	}
	if len(singleTargets) != 1 || singleTargets[0].host != "203.0.113.5" ||
		singleTargets[0].port != 19140 || singleTargets[0].name != "备用服" {
		t.Fatalf("single target = %+v", singleTargets)
	}

	menu, menuTargets, err := buildFormPlan("T", "C", "进入", "127.0.0.1", 19132, []FormTarget{
		{Name: "生存服", Address: "203.0.113.5:19140"},
		{Name: "创造服", Address: "203.0.113.6:19141"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Buttons []struct {
			Text string `json:"text"`
		} `json:"buttons"`
	}
	if err := json.Unmarshal(menu, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Buttons) != 3 || parsed.Buttons[0].Text != "生存服" ||
		parsed.Buttons[1].Text != "创造服" || parsed.Buttons[2].Text != "断开连接" {
		t.Fatalf("menu buttons = %+v", parsed.Buttons)
	}
	if len(menuTargets) != 2 || menuTargets[0].host != "203.0.113.5" || menuTargets[0].port != 19140 ||
		menuTargets[1].host != "203.0.113.6" || menuTargets[1].port != 19141 {
		t.Fatalf("menu targets = %+v", menuTargets)
	}

	if _, _, err := buildFormPlan("T", "C", "进入", "127.0.0.1", 19132, []FormTarget{{Name: "坏", Address: "bad"}}); err == nil {
		t.Fatal("invalid target address accepted")
	}
}

// S3: byte-level golden for the verified default form.
func TestDefaultSimpleFormGolden(t *testing.T) {
	form, err := buildSimpleForm("test", "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	const golden = `{"buttons":[{"text":"test"},{"text":"断开连接"}],"content":"test","title":"test","type":"form"}`
	if got := string(form); got != golden {
		t.Fatalf("default form bytes changed:\n got %s\nwant %s", got, golden)
	}
}

// S3: choosing a menu button transfers to that button's target with the
// verified ReloadWorld=false.
func TestFormMenuTransfersToSelectedTarget(t *testing.T) {
	oldIdle := formIdleTimeout
	formIdleTimeout = 10 * time.Second
	t.Cleanup(func() { formIdleTimeout = oldIdle })

	listener, err := (&minecraft.ListenConfig{
		AuthenticationDisabled: true,
		AllowUnknownPackets:    true,
		AllowInvalidPackets:    true,
		TexturePacksRequired:   false,
		ErrorLog:               slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}).Listen("raknet", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	form, targets, err := buildFormPlan("选服", "选一个", "进入", "127.0.0.1", 19132, []FormTarget{
		{Name: "生存服", Address: "203.0.113.5:19140"},
		{Name: "创造服", Address: "203.0.113.6:19141"},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		accepted, err := listener.Accept()
		if err != nil {
			return
		}
		serve(accepted.(*minecraft.Conn), "127.0.0.1", 19132, false, 0, false, form, targets, func(string, ...any) {})
	}()

	dialer := minecraft.Dialer{
		IdentityData: login.IdentityData{Identity: uuid.NewString(), DisplayName: "MenuPlayer"},
	}
	conn, err := dialer.Dial("raknet", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	transferred := make(chan *packet.Transfer, 1)
	go func() {
		for {
			pk, err := conn.ReadPacket()
			if err != nil {
				return
			}
			switch p := pk.(type) {
			case *packet.ModalFormRequest:
				// Pick the second button (创造服).
				_ = conn.WritePacket(&packet.ModalFormResponse{
					FormID:       p.FormID,
					ResponseData: protocol.Option([]byte("1")),
				})
				_ = conn.Flush()
			case *packet.Transfer:
				transferred <- p
				return
			}
		}
	}()

	select {
	case transfer := <-transferred:
		if transfer.Address != "203.0.113.6" || transfer.Port != 19141 || transfer.ReloadWorld {
			t.Fatalf("transfer = %+v", transfer)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("no Transfer packet for the selected menu button")
	}
}
