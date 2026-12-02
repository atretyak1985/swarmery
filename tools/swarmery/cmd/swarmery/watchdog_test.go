package main

import "testing"

// Interactive sessions are held to the budgets only on an explicit opt-in;
// unset, empty and anything unrecognised keep them stats-only.
func TestWatchdogInteractiveOptInOnly(t *testing.T) {
	for raw, want := range map[string]bool{
		"":      false,
		"0":     false,
		"off":   false,
		"false": false,
		"yes":   false,
		"1":     true,
		"true":  true,
		" On ":  true,
	} {
		if got := watchdogInteractive(raw); got != want {
			t.Errorf("watchdogInteractive(%q) = %v, want %v", raw, got, want)
		}
	}
}
