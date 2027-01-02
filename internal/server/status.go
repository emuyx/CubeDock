package server

import (
	"net/http"
	"strconv"
)

// status returns the console status snapshot. With ?events_since=<seq> only
// the events newer than that sequence cursor are included and events_since
// echoes the latest sequence number, so a polling console can merge events
// incrementally instead of re-reading the whole ring every time.
func (h *consoleHandler) status(w http.ResponseWriter, r *http.Request) {
	snapshot := h.state.Snapshot()
	if raw := r.URL.Query().Get("events_since"); raw != "" {
		if since, err := strconv.ParseUint(raw, 10, 64); err == nil {
			snapshot.Events, snapshot.EventsSince = h.state.EventsSince(since)
		}
	}
	respond(w, snapshot)
}
