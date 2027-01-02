package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/emuyx/cubedock/internal/core"
)

func TestStatusEventsSinceCursor(t *testing.T) {
	handler := newConsoleTestHandler(t)
	handler.state.Record("系统", "第一条")
	handler.state.Record("系统", "第二条")

	fetch := func(query string) core.Status {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.status(recorder, httptest.NewRequest(http.MethodGet, "/api/status"+query, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		var status core.Status
		if err := json.Unmarshal(recorder.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		return status
	}

	// Without the cursor the full ring is returned and events_since stays unset.
	full := fetch("")
	if len(full.Events) < 2 || full.EventsSince != 0 {
		t.Fatalf("full status events = %d, events_since = %d", len(full.Events), full.EventsSince)
	}
	last := full.Events[len(full.Events)-1].Seq

	// With the cursor only newer events come back, plus the latest sequence.
	handler.state.Record("系统", "第三条")
	incremental := fetch("?events_since=" + strconv.FormatUint(last, 10))
	if incremental.EventsSince != last+1 || len(incremental.Events) != 1 || incremental.Events[0].Message != "第三条" {
		t.Fatalf("incremental = %+v, events_since = %d", incremental.Events, incremental.EventsSince)
	}
	empty := fetch("?events_since=" + strconv.FormatUint(incremental.EventsSince, 10))
	if len(empty.Events) != 0 || empty.EventsSince != incremental.EventsSince {
		t.Fatalf("empty = %+v, events_since = %d", empty.Events, empty.EventsSince)
	}
}
