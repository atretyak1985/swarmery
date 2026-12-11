package loadsim

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

func TestPadToReachesTheLiveMeanLine(t *testing.T) {
	tpl, err := LoadTemplate(mainFixture)
	if err != nil {
		t.Fatal(err)
	}
	padded, err := tpl.PadTo(LiveLineBytes)
	if err != nil {
		t.Fatal(err)
	}
	if got := meanLine(padded); math.Abs(got-LiveLineBytes)/LiveLineBytes > 0.05 {
		t.Errorf("mean line after PadTo(%d) = %.0f B, want within 5%%", LiveLineBytes, got)
	}
	if len(padded.Lines) != len(tpl.Lines) || padded.Span != tpl.Span {
		t.Fatalf("PadTo changed the template's shape: %d lines / %s, want %d / %s",
			len(padded.Lines), padded.Span, len(tpl.Lines), tpl.Span)
	}
	grown := 0
	for i, l := range padded.Lines {
		var obj map[string]any
		if err := json.Unmarshal(l, &obj); err != nil {
			t.Fatalf("padded line %d is not JSON: %v", i+1, err)
		}
		if bytes.Equal(l, tpl.Lines[i]) {
			continue
		}
		grown++
		if _, ok := obj["toolUseResult"]; !ok {
			t.Errorf("line %d grew but carries no toolUseResult — only tool output is padded", i+1)
		}
		if !bytes.Contains(l, []byte("→func (s *Store) ListSessions")) {
			t.Errorf("line %d grew without the Read-shaped filler", i+1)
		}
	}
	if grown == 0 {
		t.Fatal("PadTo grew no line")
	}
	if tpl.Lines[8][0] != '{' || meanLine(tpl) > 1000 {
		t.Errorf("PadTo mutated its receiver (mean %.0f B)", meanLine(tpl))
	}
}

func TestPadToLeavesABigEnoughTemplate(t *testing.T) {
	tpl, err := LoadTemplate(mainFixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, mean := range []int{0, 100} {
		got, err := tpl.PadTo(mean)
		if err != nil {
			t.Fatal(err)
		}
		if got != tpl {
			t.Errorf("PadTo(%d) on a %.0f B-mean template made a copy, want the template itself", mean, meanLine(tpl))
		}
	}
}

func TestFillerIsExactAndReadShaped(t *testing.T) {
	for _, n := range []int{0, 1, 37, 5000} {
		if got := len(filler(n)); got != n {
			t.Errorf("len(filler(%d)) = %d", n, got)
		}
	}
	if f := filler(200); !bytes.HasPrefix([]byte(f), []byte("     1→func ")) {
		t.Errorf("filler does not start with a numbered Read line: %q", f[:20])
	}
}
