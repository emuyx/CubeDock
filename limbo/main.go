// Command limbo runs the standalone CubeDock limbo helper.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	limbolib "github.com/emuyx/cubedock/limbo/lib"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:19133", "Bedrock limbo listen address")
	target := flag.String("target", "", "transfer target host:port")
	watchParent := flag.Bool("watch-parent", true, "exit when stdin closes")
	packsDir := flag.String("packs", "", "resource pack directory; empty searches <limbo.exe>/packs then ./packs")
	packsRequired := flag.Bool("packs-required", false, "mark loaded resource packs as required in ResourcePacksInfo")
	packsMode := flag.String("packs-mode", "netease", "resource pack handshake mode: netease (force download) or standard")
	packsSettle := flag.Duration("packs-settle", 3*time.Second, "wait after spawn before showing the form when packs are loaded")
	formTitle := flag.String("form-title", "CubeDock Limbo", "SimpleForm title")
	formContent := flag.String("form-content", "点击下方按钮进入服务器。", "SimpleForm content")
	formButton := flag.String("form-button", "进入服务器", "SimpleForm button text")
	autoTransfer := flag.Bool("auto-transfer", true, "send Transfer automatically instead of showing the form (default true)")
	pull := flag.Bool("pull", false, "download resource packs from -target and exit")
	pullNetwork := flag.String("pull-network", "netease-v8", "pull transport: netease-v8 or raknet (local testing)")
	identityName := flag.String("identity-name", "CubeDockPackBot", "bot display name used for the pack pull login")
	identityUID := flag.String("identity-uid", "1000000000", "bot NetEase UID used for the pack pull login")
	flag.Parse()

	if *pull {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		result, err := limbolib.Pull(ctx, *target, *packsDir, *identityName, *identityUID, *pullNetwork)
		if err != nil {
			log.Fatal(err)
		}
		summary, _ := json.Marshal(result)
		fmt.Println(string(summary))
		return
	}

	if *watchParent {
		go func() {
			_, _ = os.Stdin.Read(make([]byte, 1))
			os.Exit(0)
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server, err := limbolib.Start(ctx, limbolib.Options{
		Listen:        *listen,
		Target:        *target,
		PacksDir:      *packsDir,
		PacksRequired: *packsRequired,
		PacksMode:     *packsMode,
		PacksSettle:   *packsSettle,
		FormTitle:     *formTitle,
		FormContent:   *formContent,
		FormButton:    *formButton,
		AutoTransfer:  *autoTransfer,
		Logger:        slog.New(slog.NewTextHandler(os.Stderr, nil)),
		Logf:          log.Printf,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer server.Close()
	<-server.Done()
}
