package core

import (
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
)

func TestReadyBroadcastInterval(t *testing.T) {
	cases := []struct {
		name    string
		seconds int
		want    time.Duration
	}{
		{name: "default", seconds: config.DefaultReadyBroadcastSeconds, want: 2 * time.Second},
		{name: "unnormalised zero", seconds: 0, want: 2 * time.Second},
		{name: "custom", seconds: 10, want: 10 * time.Second},
		{name: "minimum", seconds: 1, want: time.Second},
		{name: "maximum", seconds: 300, want: 300 * time.Second},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.Defaults()
			cfg.ReadyBroadcastSeconds = test.seconds
			if got := readyBroadcastInterval(cfg); got != test.want {
				t.Fatalf("interval = %s, want %s", got, test.want)
			}
		})
	}
}
