package core

import "testing"

func TestEventLogDebugAndCap(t *testing.T) {
	log := newEventLog(nil, false)
	log.Record("系统", "info", false, 0, "", nil)
	log.Record("系统", "hidden", true, 0, "", nil)
	if events := log.Snapshot(); len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}

	log.SetDebug(true)
	log.Record("系统", "visible", true, 0, "", nil)
	events := log.Snapshot()
	if len(events) != 2 || events[1].Level != "debug" || events[1].Seq != 2 {
		t.Fatalf("events = %+v", events)
	}

	for i := 0; i < maxEvents; i++ {
		log.Record("系统", "spam", false, 0, "", nil)
	}
	events = log.Snapshot()
	if len(events) != maxEvents {
		t.Fatalf("events = %d, want %d", len(events), maxEvents)
	}
	if events[len(events)-1].Seq != uint64(maxEvents+2) {
		t.Fatalf("last seq = %d", events[len(events)-1].Seq)
	}
}

func TestEventLogRedactsTokens(t *testing.T) {
	log := newEventLog(nil, false)
	log.Record("系统", "token secret", false, 0, "", []string{"secret"})
	events := log.Snapshot()
	if len(events) != 1 || events[0].Message == "token secret" {
		t.Fatalf("message was not redacted: %+v", events)
	}
}
