package core

import (
	"errors"
	"testing"
	"time"
)

func TestOwnerPingLevel(t *testing.T) {
	cases := []struct {
		name string
		err  error
		rtt  time.Duration
		want uint8
	}{
		{name: "ping failed", err: errors.New("timeout"), want: ownerPingNoData},
		{name: "green", rtt: 40 * time.Millisecond, want: ownerPingGreen},
		{name: "green boundary", rtt: 100 * time.Millisecond, want: ownerPingGreen},
		{name: "yellow", rtt: 180 * time.Millisecond, want: ownerPingYellow},
		{name: "yellow boundary", rtt: 250 * time.Millisecond, want: ownerPingYellow},
		{name: "red", rtt: 400 * time.Millisecond, want: ownerPingRed},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := ownerPingLevel(test.err, test.rtt); got != test.want {
				t.Fatalf("level = %d, want %d", got, test.want)
			}
		})
	}
}
