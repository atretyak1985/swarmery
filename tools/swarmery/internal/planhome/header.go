package planhome

import (
	"regexp"
	"strings"
	"time"
)

// Plan statuses the header row carries.
const (
	StatusActive   = "active"
	StatusArchived = "archived"
	// StatusPaused keeps the plan in the working zone with the paused state the
	// Plans page lifecycle can set; the folder never moves for it either.
	StatusPaused = "paused"
)

// headerLines is how far into README.md the header row is looked for.
const headerLines = 15

var (
	startedRe = regexp.MustCompile(`\*\*Started:\*\*[ \t]*(\d{4}-\d{2}-\d{2})`)
	// statusRe captures the label (group 1) and the value (group 2) so a rewrite
	// touches the value alone.
	statusRe = regexp.MustCompile(`(\*\*Status:\*\*[ \t]*)([A-Za-z-]*)`)
	h1Re     = regexp.MustCompile(`^#\s+\S`)
)

// Header is what a plan's README.md header row declares.
type Header struct {
	Started time.Time // zero when the row has no **Started:** date
	Status  string    // StatusActive, StatusArchived or StatusPaused
}

// ParseHeader reads the **Started:** and **Status:** fields from the first 15
// lines of a plan README. They may share one row (`… · …`) or sit on two. A
// missing or unknown status reads as active.
func ParseHeader(readme string) Header {
	h := Header{Status: StatusActive}
	startedSeen, statusSeen := false, false
	for _, line := range firstLines(readme) {
		if !startedSeen {
			if m := startedRe.FindStringSubmatch(line); m != nil {
				if t, err := time.ParseInLocation("2006-01-02", m[1], time.UTC); err == nil {
					h.Started = t
				}
				startedSeen = true
			}
		}
		if !statusSeen {
			if m := statusRe.FindStringSubmatch(line); m != nil {
				h.Status = normStatus(m[2])
				statusSeen = true
			}
		}
	}
	return h
}

func normStatus(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case StatusArchived:
		return StatusArchived
	case StatusPaused:
		return StatusPaused
	}
	return StatusActive
}

// SetStatus returns readme with its **Status:** value set to status. Only the
// value changes when the field exists; otherwise it is appended to the
// **Started:** row, or — with no header row at all — a new row goes right
// under the H1 (or at the top when there is none). Every other byte is kept.
func SetStatus(readme, status string) string {
	lines := strings.Split(readme, "\n")
	limit := min(len(lines), headerLines)
	for i := 0; i < limit; i++ {
		if loc := statusRe.FindStringSubmatchIndex(lines[i]); loc != nil {
			lines[i] = lines[i][:loc[4]] + status + lines[i][loc[5]:]
			return strings.Join(lines, "\n")
		}
	}
	for i := 0; i < limit; i++ {
		if startedRe.MatchString(lines[i]) {
			lines[i] = strings.TrimRight(lines[i], " \t") + " · **Status:** " + status
			return strings.Join(lines, "\n")
		}
	}
	row := "**Status:** " + status
	for i := 0; i < limit; i++ {
		if h1Re.MatchString(lines[i]) {
			out := make([]string, 0, len(lines)+2)
			out = append(out, lines[:i+1]...)
			out = append(out, "", row)
			out = append(out, lines[i+1:]...)
			return strings.Join(out, "\n")
		}
	}
	return row + "\n" + readme
}

func firstLines(s string) []string {
	lines := strings.SplitN(s, "\n", headerLines+1)
	if len(lines) > headerLines {
		lines = lines[:headerLines]
	}
	return lines
}
