package core

import (
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
)

func TestReadyBroadcastInterval(t *testing.T) {
	cases := []struct {
		name    string
		global  int
		profile int
		want    time.Duration
	}{
		{name: "default", global: config.DefaultReadyBroadcastSeconds, want: 2 * time.Second},
		{name: "unnormalised zero", global: 0, want: 2 * time.Second},
		{name: "custom global", global: 10, want: 10 * time.Second},
		{name: "minimum", global: 1, want: time.Second},
		{name: "maximum", global: 300, want: 300 * time.Second},
		{name: "profile overrides global", global: 10, profile: 5, want: 5 * time.Second},
		{name: "profile zero inherits", global: 7, profile: 0, want: 7 * time.Second},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.Defaults()
			cfg.ReadyBroadcastSeconds = test.global
			profile := config.DefaultProfile()
			profile.ReadyBroadcastSeconds = test.profile
			if got := readyBroadcastInterval(profile, cfg); got != test.want {
				t.Fatalf("interval = %s, want %s", got, test.want)
			}
		})
	}
}
