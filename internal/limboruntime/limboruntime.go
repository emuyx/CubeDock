// Package limboruntime exposes the embedded limbo server and resource pack
// puller to the rest of CubeDock. The standalone limbo command uses the same
// package, so desktop and future Android hosts share one implementation.
package limboruntime

import (
	"context"

	nemcraknet "github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"

	limbolib "github.com/emuyx/cubedock/limbo/lib"
)

// Options and Server are the limbo library types.
type (
	Options    = limbolib.Options
	Server     = limbolib.Server
	PullResult = limbolib.PullResult
	PackInfo   = limbolib.PackInfo
	PackList   = limbolib.PackList
	FormTarget = limbolib.FormTarget
)

// Start starts an in-process limbo listener.
func Start(ctx context.Context, opts Options) (*Server, error) {
	return limbolib.Start(ctx, opts)
}

// Pull downloads resource packs from a backend server.
func Pull(ctx context.Context, upstream, dir, name, uid, network string) (PullResult, error) {
	return limbolib.Pull(ctx, upstream, dir, name, uid, network)
}

// PullWithDialer is Pull with a custom NetEase v8 upstream dialer.
func PullWithDialer(ctx context.Context, upstream, dir, name, uid, network string, dialer nemcraknet.UpstreamDialer) (PullResult, error) {
	return limbolib.PullWithDialer(ctx, upstream, dir, name, uid, network, dialer)
}

// ProbePacks returns the backend server's advertised pack UUID/version list
// without downloading anything. The result reports whether the list is
// complete (a timed-out probe may return a partial list).
func ProbePacks(ctx context.Context, upstream, name, uid, network string) (PackList, error) {
	return limbolib.ProbePacks(ctx, upstream, name, uid, network)
}

// ProbePacksWithDialer is ProbePacks with a custom NetEase v8 upstream dialer.
func ProbePacksWithDialer(ctx context.Context, upstream, name, uid, network string, dialer nemcraknet.UpstreamDialer) (PackList, error) {
	return limbolib.ProbePacksWithDialer(ctx, upstream, name, uid, network, dialer)
}
