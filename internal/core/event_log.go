package core

import (
	"log"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/redact"
)

// maxEvents bounds the in-memory console history returned by /api/status.
const maxEvents = 300

// Event levels returned in Event.Level. "debug" lines are only kept while
// debug logging is enabled; "warn" and "error" mark problems so the console
// (and future alerting) does not have to guess from the message text.
const (
	EventLevelDebug = "debug"
	EventLevelInfo  = "info"
	EventLevelWarn  = "warn"
	EventLevelError = "error"
)

// NormalizeEventLevel maps unknown or empty levels to "info".
func NormalizeEventLevel(level string) string {
	switch level {
	case EventLevelDebug, EventLevelWarn, EventLevelError:
		return level
	default:
		return EventLevelInfo
	}
}

// eventLog owns the in-memory console event ring and its sequence counter.
type eventLog struct {
	mu     sync.Mutex
	events []Event
	seq    uint64
	logger *log.Logger
	debug  bool
}

func newEventLog(logger *log.Logger, debug bool) *eventLog {
	return &eventLog{
		events: make([]Event, 0, maxEvents),
		logger: logger,
		debug:  debug,
	}
}

func (l *eventLog) SetDebug(enabled bool) {
	l.mu.Lock()
	l.debug = enabled
	l.mu.Unlock()
}

func (l *eventLog) Record(source, level, message string, room int, profile string, tokens []string) {
	l.mu.Lock()
	level = NormalizeEventLevel(level)
	if level == EventLevelDebug && !l.debug {
		l.mu.Unlock()
		return
	}
	if source == "" {
		source = "系统"
	}
	if level == EventLevelDebug {
		message = "[DEBUG] " + message
	}
	for _, token := range tokens {
		message = redact.Sanitize(message, token)
	}
	l.seq++
	event := Event{
		Seq: l.seq, Time: time.Now().Format("15:04:05"),
		Source: source, Level: level, Message: message, Room: room, Profile: profile,
	}
	l.events = append(l.events, event)
	if len(l.events) > maxEvents {
		l.events = l.events[len(l.events)-maxEvents:]
	}
	l.mu.Unlock()

	if l.logger != nil {
		l.logger.Println("[" + source + "] " + message)
	}
}

func (l *eventLog) Snapshot() []Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Event{}, l.events...)
}

// Since returns the events recorded after seq plus the latest sequence number.
// A cursor ahead of this log (the console reconnected to a restarted manager)
// returns the full retained history so the console can resynchronise.
func (l *eventLog) Since(seq uint64) ([]Event, uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if seq > l.seq {
		return append([]Event{}, l.events...), l.seq
	}
	out := make([]Event, 0, len(l.events))
	for _, event := range l.events {
		if event.Seq > seq {
			out = append(out, event)
		}
	}
	return out, l.seq
}
