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
