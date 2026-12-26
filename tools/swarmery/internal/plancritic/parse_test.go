package plancritic

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func point(i int) map[string]any {
	return map[string]any{
		"what":       fmt.Sprintf("weak %d", i),
		"evidence":   []string{fmt.Sprintf("a.go:%d", i)},
		"cost":       "cost",
		"change":     "change",
		"confidence": "high",
		"file":       "README.md",
	}
}

func block(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return "```json\n" + string(b) + "\n```"
}

// SC-3: at most five points, each with evidence; a reply with no readable block
// is an error; the last block wins; fields are capped on a rune boundary.
func TestParse(t *testing.T) {
	t.Run("five of seven kept", func(t *testing.T) {
		var ps []map[string]any
		for i := 1; i <= 7; i++ {
			ps = append(ps, point(i))
		}
		c, err := Parse("prose\n" + block(t, map[string]any{"points": ps, "not_checked": "tests"}))
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Points) != 5 {
			t.Fatalf("kept %d points, want 5", len(c.Points))
		}
		if c.Points[0].What != "weak 1" || c.Points[4].What != "weak 5" {
			t.Errorf("kept the wrong points: %+v", c.Points)
		}
		if c.NotChecked != "tests" {
			t.Errorf("not_checked = %q", c.NotChecked)
		}
	})

	t.Run("point without evidence dropped", func(t *testing.T) {
		bad := point(1)
		bad["evidence"] = []string{}
		noWhat := point(2)
		noWhat["what"] = "  "
		c, err := Parse(block(t, map[string]any{"points": []any{bad, noWhat, point(3)}}))
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Points) != 1 || c.Points[0].What != "weak 3" {
			t.Errorf("points = %+v, want only weak 3", c.Points)
		}
	})

	t.Run("only invalid points is an error", func(t *testing.T) {
		bad := point(1)
		delete(bad, "evidence")
		if _, err := Parse(block(t, map[string]any{"points": []any{bad}})); err == nil {
			t.Error("want an error for zero valid points")
		}
	})

	t.Run("no block", func(t *testing.T) {
		if _, err := Parse("I think the plan is fine."); err == nil {
			t.Error("want an error for a reply without a json block")
		}
	})

	t.Run("broken json", func(t *testing.T) {
		if _, err := Parse("```json\n{\"points\": [ {\"what\": \n```"); err == nil {
			t.Error("want an error for broken json")
		}
	})

	t.Run("two blocks, last wins", func(t *testing.T) {
		first := block(t, map[string]any{"points": []any{point(1)}})
		last := block(t, map[string]any{"points": []any{point(9)}})
		c, err := Parse(first + "\nrevised:\n" + last)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Points) != 1 || c.Points[0].What != "weak 9" {
			t.Errorf("points = %+v, want the last block's", c.Points)
		}
	})

	t.Run("over-long cyrillic field cut on a rune boundary", func(t *testing.T) {
		p := point(1)
		p["what"] = strings.Repeat("ї", 2000)
		c, err := Parse(block(t, map[string]any{"points": []any{p}}))
		if err != nil {
			t.Fatal(err)
		}
		w := c.Points[0].What
		if !utf8.ValidString(w) {
			t.Error("cut field is not valid UTF-8")
		}
		if n := utf8.RuneCountInString(w); n != maxFieldRunes {
			t.Errorf("cut field has %d runes, want %d", n, maxFieldRunes)
		}
	})

	t.Run("numeric confidence and trimmed fields", func(t *testing.T) {
		p := point(1)
		p["confidence"] = 0.8
		p["what"] = "  padded  "
		c, err := Parse(block(t, map[string]any{"points": []any{p}}))
		if err != nil {
			t.Fatal(err)
		}
		if c.Points[0].Confidence != "0.8" || c.Points[0].What != "padded" {
			t.Errorf("point = %+v", c.Points[0])
		}
	})
}
