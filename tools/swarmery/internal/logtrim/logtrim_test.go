package logtrim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTrimKeepsTheNewestLinesAndGoesOnWriting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "swarmery.err.log")
	// Opened without O_APPEND: the harder case, see Trim.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(strings.Repeat("old line\n", 100) + "line A\nline B\n"); err != nil {
		t.Fatal(err)
	}

	before, err := Trim(f, path, 500, 18)
	if err != nil || before != 914 {
		t.Fatalf("Trim = %d, %v; want 914, nil", before, err)
	}
	if got := read(t, path+".1"); got != "line A\nline B\n" {
		t.Errorf("saved tail = %q", got)
	}
	if _, err := f.WriteString("after\n"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); got != "after\n" {
		t.Errorf("log after trim = %q, want only the new line", got)
	}
}

func TestTrimLeavesOtherLogsAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "swarmery.err.log")
	body := strings.Repeat("line\n", 100)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	other, err := os.Create(filepath.Join(dir, "terminal"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	own, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()

	for name, tc := range map[string]struct {
		out  *os.File
		path string
		max  int64
	}{
		"another process's log": {other, path, 10},
		"small log":             {own, path, 1 << 20},
		"missing log":           {own, filepath.Join(dir, "none"), 10},
	} {
		if n, err := Trim(tc.out, tc.path, tc.max, 10); n != 0 || err != nil {
			t.Errorf("%s: Trim = %d, %v; want 0, nil", name, n, err)
		}
	}
	if got := read(t, path); got != body {
		t.Errorf("log changed: %d bytes, want %d", len(got), len(body))
	}
}
