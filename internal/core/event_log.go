package core

import (
	"log"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/redact"
)

// maxEvents bounds the in-memory console history returned by /api/status.
const maxEvents = 300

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

func (l *eventLog) Record(source, message string, debug bool, room int, profile string, tokens []string) {
	l.mu.Lock()
	if debug && !l.debug {
		l.mu.Unlock()
		return
	}
	if source == "" {
		source = "系统"
	}
	level := "info"
	if debug {
		level = "debug"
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
