// Package core owns CubeDock's room lifecycle, account list and event log. It
// has no HTTP dependencies so the console is only one possible front end.
package core

import (
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
)

// shouldAutoAcceptFriends reports whether pending friend requests may be
// accepted. Accepting them while the room is friends-only would let any
// stranger join the supposedly private room, so that combination is skipped.
func shouldAutoAcceptFriends(profile config.Profile) bool {
	return profile.AutoAcceptFriends && profile.EffectivePrivacy() == config.PrivacyEveryone
}

// friendCredentials let the console list and accept pending friend requests
// while the room is online.
type friendCredentials struct {
	uid    uint32
	key    []byte
	creds  netease.CredentialSource
	social netease.Social
	chat   *netease.ChatClient
}
