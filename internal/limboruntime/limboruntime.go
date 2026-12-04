// Package limboruntime exposes the embedded limbo server and resource pack
// puller to the rest of CubeDock. The standalone limbo command uses the same
// package, so desktop and future Android hosts share one implementation.
package limboruntime

import (
	"context"

	limbolib "github.com/emuyx/cubedock/limbo/lib"
)

// Options and Server are the limbo library types.
type (
	Options    = limbolib.Options
	Server     = limbolib.Server
	PullResult = limbolib.PullResult
)

// Start starts an in-process limbo listener.
func Start(ctx context.Context, opts Options) (*Server, error) {
	return limbolib.Start(ctx, opts)
}

// Pull downloads resource packs from a backend server.
func Pull(ctx context.Context, upstream, dir, name, uid, network string) (PullResult, error) {
	return limbolib.Pull(ctx, upstream, dir, name, uid, network)
}
