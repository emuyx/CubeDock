package core

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/session"
)

func TestAccountDisplayModsPersistAndNormalize(t *testing.T) {
	manager := newTestManager(t)
	addTestAccounts(t, manager, 1)
	if err := manager.SetAccountDisplayMods(0, []string{" 4632802189343756763 ", "4632802189343756763", "0", "bad"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"4632802189343756763"}
	if got := manager.AccountDisplayMods(0); !reflect.DeepEqual(got, want) {
		t.Fatalf("display mods = %v, want %v", got, want)
	}
	if got := manager.Accounts()[0].DisplayModIDs; !reflect.DeepEqual(got, want) {
		t.Fatalf("account status display mods = %v, want %v", got, want)
	}
}

func TestAccountDisplayModsReachRoomCard(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].AutoAcceptFriends = false
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	addTestAccounts(t, manager, 1)
	if err := manager.SetAccountDisplayMods(0, []string{"4632802189343756763", "4652730413455927007"}); err != nil {
		t.Fatal(err)
	}
	manager.deps.Locker = lockerFunc(func(token string) (leaseHandle, error) {
		return session.ClaimIn(t.TempDir(), token)
	})
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	manager.deps.Auth = roomAuthenticatorFunc(func(_ context.Context, _ netease.AuthMethod, _ uint8, token string, _ bool) (auth.RoomInfo, error) {
		return auth.RoomInfo{UserID: 1, PlayerName: "bot-" + token, ProtocolID: 43}, nil
	})
	var host *fakeRoomHost
	manager.deps.Rooms = roomOpenerFunc(func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error) {
		host = newFakeRoomHost(900001)
		return host, nil
	})
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		return host != nil && len(host.DisplayMods()) == 2
	}, "room card display list was not sent")
	want := []uint64{4632802189343756763, 4652730413455927007}
	if got := host.DisplayMods(); !reflect.DeepEqual(got, want) {
		t.Fatalf("room card display mods = %v, want %v", got, want)
	}
	manager.Stop()
	waitForStop(t, manager)
}
