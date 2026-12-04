package engine_test

import (
	"github.com/emuyx/cubedock/internal/engine"
	"github.com/emuyx/cubedock/internal/server"
)

var _ server.Manager = (*engine.Engine)(nil)
