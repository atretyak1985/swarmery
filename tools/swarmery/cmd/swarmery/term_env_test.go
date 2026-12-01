package main

// SWARMERY_TERM_DETACH_GRACE: how long a dock terminal nobody is connected to
// keeps running before the reaper closes it. Unset, invalid and non-positive
// values all resolve to the package default; a valid Go duration wins.

import (
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/term"
)

func TestEnvTermDetachGrace(t *testing.T) {
	cases := []struct {
		env  string
		want time.Duration
	}{
		{"", term.DefaultDetachGrace},
		{"90s", 90 * time.Second},
		{"1h", time.Hour},
		{"0", term.DefaultDetachGrace},
		{"-5m", term.DefaultDetachGrace},
		{"fifteen minutes", term.DefaultDetachGrace},
	}
	for _, tc := range cases {
		t.Run(tc.env, func(t *testing.T) {
			t.Setenv("SWARMERY_TERM_DETACH_GRACE", tc.env)
			if got := envTermDetachGrace(); got != tc.want {
				t.Errorf("envTermDetachGrace() with %q = %v, want %v", tc.env, got, tc.want)
			}
		})
	}
}
