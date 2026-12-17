package planhome_test

import (
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// SC-11: the header row carries the start date and the archive flag.
func TestParseHeader_SC11_OneRow(t *testing.T) {
	h := planhome.ParseHeader("# Demo\n\n**Started:** 2026-12-16 · **Status:** archived\n\nbody\n")
	if want := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC); !h.Started.Equal(want) {
		t.Errorf("Started = %v, want %v", h.Started, want)
	}
	if h.Status != planhome.StatusArchived {
		t.Errorf("Status = %q, want archived", h.Status)
	}
}

func TestParseHeader_SC11_TwoRowsAndDefaults(t *testing.T) {
	h := planhome.ParseHeader("# Demo\n\n**Started:** 2026-07-20\n**Status:** Active\n")
	if h.Started.Format("2006-01-02") != "2026-07-20" || h.Status != planhome.StatusActive {
		t.Errorf("two-row header = %+v", h)
	}
	empty := planhome.ParseHeader("# Demo\n\nno header here\n")
	if !empty.Started.IsZero() || empty.Status != planhome.StatusActive {
		t.Errorf("no header = %+v, want zero Started and active", empty)
	}
	// A status beyond the first 15 lines is prose, not the header.
	late := planhome.ParseHeader("# Demo\n" + strings.Repeat("x\n", 20) + "**Status:** archived\n")
	if late.Status != planhome.StatusActive {
		t.Errorf("status on line 22 read as header: %+v", late)
	}
}

// SC-11: SetStatus changes the value alone and round-trips through ParseHeader.
func TestSetStatus_SC11_RoundTrip(t *testing.T) {
	in := "# Demo\n\n**Started:** 2026-12-16 · **Status:** active\n\nprose **Status:** keep\n"
	out := planhome.SetStatus(in, planhome.StatusArchived)
	want := "# Demo\n\n**Started:** 2026-12-16 · **Status:** archived\n\nprose **Status:** keep\n"
	if out != want {
		t.Fatalf("SetStatus =\n%q\nwant\n%q", out, want)
	}
	if got := planhome.ParseHeader(out).Status; got != planhome.StatusArchived {
		t.Errorf("round trip Status = %q", got)
	}
	if back := planhome.SetStatus(out, planhome.StatusActive); back != in {
		t.Errorf("restore =\n%q\nwant\n%q", back, in)
	}
}

func TestSetStatus_SC11_AddsRowWhenAbsent(t *testing.T) {
	// Appended to the Started row when only the date is there.
	got := planhome.SetStatus("# Demo\n\n**Started:** 2026-12-16\n", "archived")
	if got != "# Demo\n\n**Started:** 2026-12-16 · **Status:** archived\n" {
		t.Errorf("append to Started row = %q", got)
	}
	// A fresh row under the H1 when there is no header at all.
	got = planhome.SetStatus("# Demo\n\nbody\n", "archived")
	if got != "# Demo\n\n**Status:** archived\n\nbody\n" {
		t.Errorf("insert under H1 = %q", got)
	}
	// At the top when there is no H1.
	got = planhome.SetStatus("body\n", "archived")
	if got != "**Status:** archived\nbody\n" {
		t.Errorf("insert at top = %q", got)
	}
	if planhome.ParseHeader(got).Status != planhome.StatusArchived {
		t.Errorf("inserted row does not parse back")
	}
}

func TestParseDirName_SC11(t *testing.T) {
	for _, name := range []string{"001-demo", "1234-a-b", "042-x9"} {
		if _, _, ok := planhome.ParseDirName(name); !ok {
			t.Errorf("ParseDirName(%q) refused", name)
		}
	}
	for _, name := range []string{"1-x", "01-x", "001_demo", "constitution.md", "001-", "001-Demo", "001--x", "abc-x"} {
		if _, _, ok := planhome.ParseDirName(name); ok {
			t.Errorf("ParseDirName(%q) accepted", name)
		}
	}
	num, slug, _ := planhome.ParseDirName("1234-a-b")
	if num != 1234 || slug != "a-b" {
		t.Errorf("ParseDirName(1234-a-b) = %d %q", num, slug)
	}
	if got := planhome.DirName(7, "demo"); got != "007-demo" {
		t.Errorf("DirName(7, demo) = %q", got)
	}
	if got := planhome.DirName(1234, "a-b"); got != "1234-a-b" {
		t.Errorf("DirName(1234, a-b) = %q", got)
	}
}
