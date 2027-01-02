package core

import (
	"context"
	"log"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/discovery"
	"github.com/emuyx/cubedock/internal/limboruntime"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/platform"
	"github.com/emuyx/cubedock/internal/room"
)

// RoomHost is the part of room.Host the manager supervises. Tests substitute a
// fake so many-room startup, retry and shutdown run without NetEase.
type RoomHost = roomHost

// leaseHandle is the lease returned by a platform.Locker.
type leaseHandle = platform.Lease

// RoomAuthenticator prepares NetEase room credentials for one account.
// statusFilter enables the opt-in status==3 transfer-node filter.
type RoomAuthenticator interface {
	PrepareRoom(ctx context.Context, method netease.AuthMethod, protocolID uint8, token string, statusFilter bool) (auth.RoomInfo, error)
}

// AccountRenewer logs in again with a locally saved account password to obtain
// a fresh session token when the stored credentials have expired.
type AccountRenewer interface {
	Renew(ctx context.Context, method netease.AuthMethod, account, password string) (token, expiresAt string, err error)
}

// AccountProber verifies a stored session's credentials against NetEase and
// returns the account profile. netease.IsCredentialError reports sessions that
// are no longer accepted.
type AccountProber interface {
	ProbeAccount(ctx context.Context, method netease.AuthMethod, token string) (auth.Profile, error)
}

type accountProberFunc func(context.Context, netease.AuthMethod, string) (auth.Profile, error)

func (f accountProberFunc) ProbeAccount(ctx context.Context, method netease.AuthMethod, token string) (auth.Profile, error) {
	return f(ctx, method, token)
}

// RoomOpener opens a TanLobby room and returns the host the manager supervises.
type RoomOpener interface {
	OpenRoom(ctx context.Context, profile config.Profile, info auth.RoomInfo, trace func(string)) (RoomHost, error)
}

// LimboHandle is one running in-process limbo helper.
type LimboHandle interface {
	Done() <-chan struct{}
	Stop()
}

// LimboRunner starts an in-process limbo helper for a transfer profile.
type LimboRunner interface {
	StartLimbo(dataDir string, profile config.Profile, logger *log.Logger, onLine func(string)) (LimboHandle, error)
}

// PackPuller downloads and deduplicates a transfer profile's resource packs.
type PackPuller interface {
	PullPacks(ctx context.Context, profile config.Profile, name, uid string) (string, error)
}

// PackProber probes a transfer profile's backend server for its advertised
// resource packs without downloading them. The result reports whether the
// list is complete so callers never compare against a partial probe (T3).
type PackProber interface {
	ProbePacks(ctx context.Context, profile config.Profile, name, uid string) (limboruntime.PackList, error)
}

// Pinger checks whether a profile's upstream server is reachable.
type Pinger interface {
	PingUpstream(ctx context.Context, profile config.Profile) (string, error)
}

// RoomDiscoveryProvider resolves the read-only room discovery client used for
// one request. A nil Dependencies.Discovery uses the production resolver: the
// host comes from the public G79 release document (TransferServerNewHttpUrl,
// falling back to TransferServerHttpUrl) and is cached briefly.
type RoomDiscoveryProvider interface {
	DiscoveryClient(ctx context.Context) (*discovery.Client, error)
}

// Dependencies are the host-provided services used by the manager. Nil fields
// fall back to the production implementations; Secrets and Locker come from the
// host platform (DPAPI/0600 and the process file lock on desktop).
type Dependencies struct {
	Secrets platform.SecretStore
	Locker  platform.Locker

	Auth       RoomAuthenticator
	Rooms      RoomOpener
	Limbo      LimboRunner
	Packs      PackPuller
	PackProber PackProber
	Pinger     Pinger
	Renewer    AccountRenewer
	Prober     AccountProber
	// Discovery supplies the read-only room discovery client; nil uses the
	// production resolver.
	Discovery RoomDiscoveryProvider
}

func (d Dependencies) withDefaults() Dependencies {
	if d.Secrets == nil {
		d.Secrets = platform.DesktopSecret{}
	}
	if d.Locker == nil {
		d.Locker = platform.DesktopLocker{}
	}
	if d.Auth == nil {
		d.Auth = roomAuthenticatorFunc(auth.PrepareRoomForOptions)
	}
	if d.Rooms == nil {
		d.Rooms = roomOpenerFunc(defaultOpenRoom)
	}
	if d.Limbo == nil {
		d.Limbo = limboRunnerFunc(startLimboEmbedded)
	}
	if d.Pinger == nil {
		d.Pinger = pingerFunc(pingUpstream)
	}
	if d.Prober == nil {
		d.Prober = accountProberFunc(auth.LookupProfileFor)
	}
	if d.PackProber == nil {
		d.PackProber = packProberFunc(defaultProbePacks)
	}
	return d
}

// defaultProbePacks probes the profile's upstream through the NetEase v8
// transport with the profile's management PPv2 dialer.
func defaultProbePacks(ctx context.Context, profile config.Profile, name, uid string) (limboruntime.PackList, error) {
	return limboruntime.ProbePacksWithDialer(ctx, profile.Upstream, name, uid, "netease-v8", managementPPv2Dialer(profile))
}

type packProberFunc func(context.Context, config.Profile, string, string) (limboruntime.PackList, error)

func (f packProberFunc) ProbePacks(ctx context.Context, profile config.Profile, name, uid string) (limboruntime.PackList, error) {
	return f(ctx, profile, name, uid)
}

// probePacks probes a profile's backend through the injected prober.
func (m *Manager) probePacks(ctx context.Context, profile config.Profile, name, uid string) (limboruntime.PackList, error) {
	if m.deps.PackProber == nil {
		return defaultProbePacks(ctx, profile, name, uid)
	}
	return m.deps.PackProber.ProbePacks(ctx, profile, name, uid)
}

type roomAuthenticatorFunc func(context.Context, netease.AuthMethod, uint8, string, bool) (auth.RoomInfo, error)

func (f roomAuthenticatorFunc) PrepareRoom(ctx context.Context, method netease.AuthMethod, protocolID uint8, token string, statusFilter bool) (auth.RoomInfo, error) {
	return f(ctx, method, protocolID, token, statusFilter)
}

type roomOpenerFunc func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error)

func (f roomOpenerFunc) OpenRoom(ctx context.Context, profile config.Profile, info auth.RoomInfo, trace func(string)) (RoomHost, error) {
	return f(ctx, profile, info, trace)
}

func defaultOpenRoom(ctx context.Context, profile config.Profile, info auth.RoomInfo, trace func(string)) (RoomHost, error) {
	return room.Open(ctx, profile, info, trace)
}

type limboRunnerFunc func(string, config.Profile, *log.Logger, func(string)) (LimboHandle, error)

func (f limboRunnerFunc) StartLimbo(dataDir string, profile config.Profile, logger *log.Logger, onLine func(string)) (LimboHandle, error) {
	return f(dataDir, profile, logger, onLine)
}

type packPullerFunc func(context.Context, config.Profile, string, string) (string, error)

func (f packPullerFunc) PullPacks(ctx context.Context, profile config.Profile, name, uid string) (string, error) {
	return f(ctx, profile, name, uid)
}

type pingerFunc func(context.Context, config.Profile) (string, error)

func (f pingerFunc) PingUpstream(ctx context.Context, profile config.Profile) (string, error) {
	return f(ctx, profile)
}
