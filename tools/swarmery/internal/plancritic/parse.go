package plancritic

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxPoints is how many points a critique keeps: the weakest one and up to four
// more (AD-5).
const maxPoints = 5

// maxFieldRunes caps every text field of a point, cut on a rune boundary so a
// Cyrillic field never ends in half a letter.
const maxFieldRunes = 1200

// maxEvidence caps the evidence list of one point.
const maxEvidence = 10

// Point is one weakness the critic names (AD-5). File is the plan file the
// change belongs to, relative to the plan dir.
type Point struct {
	What       string   `json:"what"`
	Evidence   []string `json:"evidence"`
	Cost       string   `json:"cost"`
	Change     string   `json:"change"`
	Confidence string   `json:"confidence"`
	File       string   `json:"file"`
}

// Critique is the parsed reply: at most maxPoints valid points and what the
// critic says it did not check.
type Critique struct {
	Points     []Point `json:"points"`
	NotChecked string  `json:"not_checked"`
}

// Parse errors. A reply that yields one of them is stored as failed with its
// text; no second model call repairs it.
var (
	ErrNoBlock    = errors.New("the reply has no fenced json block")
	ErrBadJSON    = errors.New("the reply's json block does not parse")
	ErrNoPoints   = errors.New("the reply's json block has no valid point")
	jsonBlockExpr = regexp.MustCompile("(?s)```json[ \t]*\r?\n(.*?)\r?\n[ \t]*```")
)

// rawPoint decodes a point with a confidence that may come as a number.
type rawPoint struct {
	What       string          `json:"what"`
	Evidence   []string        `json:"evidence"`
	Cost       string          `json:"cost"`
	Change     string          `json:"change"`
	Confidence json.RawMessage `json:"confidence"`
	File       string          `json:"file"`
}

type rawCritique struct {
	Points     []rawPoint `json:"points"`
	NotChecked string     `json:"not_checked"`
}

// Parse reads the LAST fenced json block of reply, trims and caps every field,
// drops a point without `what` or evidence and keeps the first maxPoints valid
// ones. Zero valid points is an error: the brief always asks for one.
func Parse(reply string) (Critique, error) {
	m := jsonBlockExpr.FindAllStringSubmatch(reply, -1)
	if len(m) == 0 {
		return Critique{}, ErrNoBlock
	}
	var raw rawCritique
	if err := json.Unmarshal([]byte(m[len(m)-1][1]), &raw); err != nil {
		return Critique{}, fmt.Errorf("%w: %v", ErrBadJSON, err)
	}
	c := Critique{NotChecked: clip(raw.NotChecked)}
	for _, rp := range raw.Points {
		p := Point{
			What:       clip(rp.What),
			Cost:       clip(rp.Cost),
			Change:     clip(rp.Change),
			Confidence: clip(confidence(rp.Confidence)),
			File:       clip(rp.File),
		}
		for _, e := range rp.Evidence {
			if e = clip(e); e != "" && len(p.Evidence) < maxEvidence {
				p.Evidence = append(p.Evidence, e)
			}
		}
		if p.What == "" || len(p.Evidence) == 0 {
			continue
		}
		c.Points = append(c.Points, p)
		if len(c.Points) == maxPoints {
			break
		}
	}
	if len(c.Points) == 0 {
		return Critique{}, ErrNoPoints
	}
	return c, nil
}

// confidence renders a json string or number as text; anything else is "".
func confidence(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

// clip trims s and cuts it to maxFieldRunes runes.
func clip(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= maxFieldRunes {
		return s
	}
	n := 0
	for i := range s {
		if n == maxFieldRunes {
			return strings.TrimSpace(s[:i])
		}
		n++
	}
	return s
}
