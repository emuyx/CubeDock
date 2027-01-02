package core

import "testing"

func TestEventLogDebugAndCap(t *testing.T) {
	log := newEventLog(nil, false)
	log.Record("系统", EventLevelInfo, "info", 0, "", nil)
	log.Record("系统", EventLevelDebug, "hidden", 0, "", nil)
	if events := log.Snapshot(); len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}

	log.SetDebug(true)
	log.Record("系统", EventLevelDebug, "visible", 0, "", nil)
	events := log.Snapshot()
	if len(events) != 2 || events[1].Level != "debug" || events[1].Seq != 2 {
		t.Fatalf("events = %+v", events)
	}
	if events[1].Message != "[DEBUG] visible" {
		t.Fatalf("debug message = %q", events[1].Message)
	}

	for i := 0; i < maxEvents; i++ {
		log.Record("系统", EventLevelInfo, "spam", 0, "", nil)
	}
	events = log.Snapshot()
	if len(events) != maxEvents {
		t.Fatalf("events = %d, want %d", len(events), maxEvents)
	}
	if events[len(events)-1].Seq != uint64(maxEvents+2) {
		t.Fatalf("last seq = %d", events[len(events)-1].Seq)
	}
}

func TestEventLogLevels(t *testing.T) {
	log := newEventLog(nil, false)
	log.Record("系统", EventLevelWarn, "warn line", 0, "", nil)
	log.Record("系统", EventLevelError, "error line", 0, "", nil)
	log.Record("系统", "warning", "unknown level", 0, "", nil)
	log.Record("", EventLevelInfo, "no source", 0, "", nil)
	events := log.Snapshot()
	if len(events) != 4 {
		t.Fatalf("events = %d, want 4", len(events))
	}
	if events[0].Level != "warn" || events[1].Level != "error" ||
		events[2].Level != "info" || events[3].Level != "info" {
		t.Fatalf("levels = %q %q %q %q", events[0].Level, events[1].Level, events[2].Level, events[3].Level)
	}
	if events[0].Message != "warn line" || events[1].Message != "error line" {
		t.Fatalf("messages changed: %+v", events[:2])
	}
	if events[3].Source != "系统" {
		t.Fatalf("empty source = %q, want 系统", events[3].Source)
	}
}

func TestEventLogRedactsTokens(t *testing.T) {
	log := newEventLog(nil, false)
	log.Record("系统", EventLevelInfo, "token secret", 0, "", []string{"secret"})
	events := log.Snapshot()
	if len(events) != 1 || events[0].Message == "token secret" {
		t.Fatalf("message was not redacted: %+v", events)
	}
}

func TestEventLogSince(t *testing.T) {
	log := newEventLog(nil, false)
	log.Record("系统", EventLevelInfo, "one", 0, "", nil)
	log.Record("系统", EventLevelInfo, "two", 0, "", nil)
	events, latest := log.Since(0)
	if latest != 2 || len(events) != 2 || events[0].Seq != 1 || events[1].Seq != 2 {
		t.Fatalf("Since(0) = %v, %d", events, latest)
	}
	events, latest = log.Since(1)
	if latest != 2 || len(events) != 1 || events[0].Message != "two" {
		t.Fatalf("Since(1) = %v, %d", events, latest)
	}
	events, latest = log.Since(2)
	if latest != 2 || len(events) != 0 {
		t.Fatalf("Since(2) = %v, %d", events, latest)
	}
	// A cursor ahead of the log (restarted manager) resynchronises with the
	// full retained history.
	events, latest = log.Since(99)
	if latest != 2 || len(events) != 2 || events[0].Seq != 1 {
		t.Fatalf("Since(99) = %v, %d", events, latest)
	}
}
