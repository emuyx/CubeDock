package netease

import (
	"fmt"
	"strings"
	"time"
)

// chatLogInterval bounds how often chat connection problems are summarized.
// A failed reconnect is retried every few seconds, so one line per attempt
// would flood the debug log and push out useful events.
const chatLogInterval = 5 * time.Minute

// chatLogAggregator folds chat disconnects and reconnect failures into one
// summary line per interval. A single drop after a quiet period is still
// reported immediately; rapid repeats accumulate until the interval elapses.
type chatLogAggregator struct {
	interval     time.Duration
	lastLog      time.Time
	disconnects  int
	dialFailures int
	lastErr      string
}

func newChatLogAggregator(interval time.Duration, now time.Time) *chatLogAggregator {
	return &chatLogAggregator{interval: interval, lastLog: now}
}

func (a *chatLogAggregator) reset(now time.Time) {
	a.disconnects, a.dialFailures, a.lastErr = 0, 0, ""
	a.lastLog = now
}

func (a *chatLogAggregator) summary(now time.Time) string {
	if a.disconnects == 0 && a.dialFailures == 0 {
		return ""
	}
	parts := make([]string, 0, 2)
	if a.disconnects > 0 {
		parts = append(parts, fmt.Sprintf("断开 %d 次", a.disconnects))
	}
	if a.dialFailures > 0 {
		parts = append(parts, fmt.Sprintf("重连失败 %d 次", a.dialFailures))
	}
	line := fmt.Sprintf("聊天连接：过去 %s %s", now.Sub(a.lastLog).Round(time.Second), strings.Join(parts, "，"))
	if a.lastErr != "" {
		line += "（最近：" + a.lastErr + "）"
	}
	a.reset(now)
	return line
}

// due returns a summary line once the interval has elapsed since the last
// logged line, provided anything was accumulated.
func (a *chatLogAggregator) due(now time.Time) string {
	if now.Sub(a.lastLog) < a.interval {
		return ""
	}
	return a.summary(now)
}

func (a *chatLogAggregator) recordDisconnect(now time.Time, err error) string {
	a.disconnects++
	if err != nil {
		a.lastErr = err.Error()
	}
	if now.Sub(a.lastLog) >= a.interval {
		return a.summary(now)
	}
	return ""
}

func (a *chatLogAggregator) recordDialFailure(now time.Time, err error) string {
	a.dialFailures++
	if err != nil {
		a.lastErr = err.Error()
	}
	if now.Sub(a.lastLog) >= a.interval {
		return a.summary(now)
	}
	return ""
}

// recordRecovered flushes pending counts when a reconnect succeeds.
func (a *chatLogAggregator) recordRecovered(now time.Time) string {
	return a.summary(now)
}
