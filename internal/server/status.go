package server

import "net/http"

func (h *consoleHandler) status(w http.ResponseWriter, _ *http.Request) {
	respond(w, h.state.Snapshot())
}
