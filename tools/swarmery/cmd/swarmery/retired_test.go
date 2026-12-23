package main

import (
	"bytes"
	"flag"
	"log"
	"strings"
	"testing"
)

// SC-4: a service definition that still passes a removed flag parses, and one
// line per flag names it.
func TestRetiredServeFlagsAreIgnoredWithOneLine(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })

	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := fs.Int("port", 7777, "")
	retiredServeFlags(fs)
	if err := fs.Parse([]string{"--reply-extract", "--reply-extract-daily-cap", "50", "--port", "7000"}); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if *port != 7000 {
		t.Errorf("port = %d, want 7000: the flags after a removed one must still be read", *port)
	}
	for _, name := range []string{"--reply-extract ", "--reply-extract-daily-cap "} {
		if n := strings.Count(logged.String(), name); n != 1 {
			t.Errorf("log names %q %d times, want once:\n%s", name, n, logged.String())
		}
	}
}

// SC-4: leftover variables of a removed function are named once, without values.
func TestLogRetiredEnvNamesEachVariableOnce(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })

	logRetiredEnv([]string{"PATH=/bin", "SWARMERY_PORT=7777"})
	if logged.Len() != 0 {
		t.Fatalf("logged without a retired variable: %s", logged.String())
	}
	logRetiredEnv([]string{"SWARMERY_TRIAGE_SAMPLE=secret-value", "SWARMERY_PORT=7777", "SWARMERY_TRIAGE_MODEL=m"})
	got := logged.String()
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, "SWARMERY_TRIAGE_MODEL, SWARMERY_TRIAGE_SAMPLE belong") {
		t.Errorf("want one line naming both variables, got:\n%s", got)
	}
	if strings.Contains(got, "secret-value") || strings.Contains(got, "SWARMERY_PORT") {
		t.Errorf("log carries a value or a live variable:\n%s", got)
	}
}
