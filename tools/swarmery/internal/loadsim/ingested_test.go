package loadsim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// TestIngestedLines: the daemon's persisted byte offset per transcript says
// how many complete lines it has read; a transcript it never saw counts 0.
func TestIngestedLines(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "swarmery.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	full := filepath.Join(dir, "full.jsonl")
	part := filepath.Join(dir, "part.jsonl")
	never := filepath.Join(dir, "never.jsonl")
	l1, l2, l3 := `{"a":1}`+"\n", `{"b":2}`+"\n", `{"c":3}`+"\n"
	for path, body := range map[string]string{full: l1 + l2 + l3, part: l1 + l2 + l3, never: l1} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, off := range map[string]int{full: len(l1 + l2 + l3), part: len(l1 + l2)} {
		if _, err := db.Exec(`INSERT INTO file_offsets (file_path, byte_offset, inode) VALUES (?, ?, 0)`, path, off); err != nil {
			t.Fatal(err)
		}
	}

	got, err := IngestedLines(db, []string{full, part, never})
	if err != nil {
		t.Fatal(err)
	}
	if got != 5 {
		t.Errorf("IngestedLines = %d, want 5 (3 + 2 + 0)", got)
	}
}

// TestReportCarriesIngestedLines: report.json names the ingested count beside
// linesWritten, so a run says whether any line was missed.
func TestReportCarriesIngestedLines(t *testing.T) {
	b, err := json.Marshal(Report{LinesWritten: 10, IngestedLines: 9})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"ingestedLines":9`) {
		t.Errorf("report JSON lacks ingestedLines: %s", b)
	}
}
