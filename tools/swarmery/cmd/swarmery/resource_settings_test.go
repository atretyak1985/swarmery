package main

import (
	"bytes"
	"log"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/api"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// The start-up line names the values in force and how many come from the store
// and the env.
func TestAttachResourceSettingsLogsTheLine(t *testing.T) {
	t.Setenv("SWARMERY_MAX_RUNS", "3")
	t.Setenv("SWARMERY_TEST_WORKERS", "")
	t.Setenv("SWARMERY_SESSION_MEM_MB", "")
	t.Setenv("SWARMERY_CMD_TIMEOUT", "off")
	t.Setenv("SWARMERY_POOL_WORKERS", "")
	t.Setenv("SWARMERY_POOL_MEM_MB", "2048")
	db, err := store.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(prevOut); log.SetFlags(prevFlags) })

	attachResourceSettings(db, 16384)
	t.Cleanup(func() { api.AttachResourcePool(nil) })

	var line string
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.HasPrefix(l, "resource settings: ") {
			line = l
		}
	}
	// pool.mem_mb 2048 from the env over 3 sessions → a 682 MB default share.
	for _, want := range []string{"sessions=3 ", "/2048MB ", "share=", "/682MB ", "timeout=off ", "(stored=0 env=3)"} {
		if !strings.Contains(line, want) {
			t.Errorf("start-up line %q lacks %q (log: %s)", line, want, buf.String())
		}
	}
}
