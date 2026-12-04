package wsingest

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The `**Resources:**` phase-doc header (shared-resource-pool plan, Phase 8,
// README A-7): the share of the daemon's resource pool THIS phase's runs
// reserve instead of their kind's profile.
//
//	**Resources:** workers=6 mem=16g
//	| **Resources** | workers=6 mem=16g |
//
// Two functions, split the way the Model/Effort headers are: ParseResources is
// the scan (it reports what the author wrote, verbatim), ParseResourcesValue
// the grammar. Neither judges BOUNDS — those depend on the machine the daemon
// runs on and are phaserun.resolveResources's to apply at start.

var (
	// The phase doc's header table row: `| **Resources** | workers=6 mem=16g |`.
	docResourcesRowRe = regexp.MustCompile(`(?i)^\|\s*\*\*Resources:?\*\*\s*\|\s*(.+?)\s*\|\s*$`)
	// The prose header form, beside `**Effort:**`: `**Resources:** workers=6`.
	docResourcesLineRe = regexp.MustCompile(`(?i)^\s*\*\*Resources:\*\*\s*(.+?)\s*$`)
)

// ParseResources returns the `**Resources:**` value a phase doc DECLARES for its
// own runs, verbatim (trimmed, markdown decoration stripped), or "" when it
// declares none. Same scan, same bound and same first-declaration-wins contract
// as ParseEffort — including the header-block bound, which is load-bearing: every
// phase doc embeds a copy-paste agent prompt further down that may quote the row.
//
// Pure; unit-tested.
func ParseResources(md string) string {
	lines := strings.Split(md, "\n")
	if len(lines) > docStatusHeaderLines {
		lines = lines[:docStatusHeaderLines]
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") {
			break
		}
		cell := ""
		if m := docResourcesRowRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			cell = m[1]
		} else if m := docResourcesLineRe.FindStringSubmatch(line); m != nil {
			cell = m[1]
		} else {
			continue
		}
		// First declaration wins, even when it is empty after trimming.
		return strings.Trim(cell, docModelTrimSet)
	}
	return ""
}

// DocResources is a parsed `**Resources:**` value: what the doc asks for, per
// key. A nil field is a key the doc left out — the run's kind profile supplies
// it.
type DocResources struct {
	Workers *int `json:"workers"`
	MemMB   *int `json:"memMb"`
}

// Empty reports whether the value names no key at all ("no opinion").
func (r DocResources) Empty() bool { return r.Workers == nil && r.MemMB == nil }

// ParseResourcesValue parses a `**Resources:**` value: space-separated
// `key=value` pairs, keys `workers` (an integer) and `mem` (`<n>` or `<n>m` in
// MB, `<n>g` in GB × 1024). Either key may be left out; "" is no opinion (an
// Empty result, no error).
//
// It rejects an unknown key, a repeated key, a pair without `=`, a value that is
// not a number, a memory unit other than m/g, and a negative number — each with
// an error naming the offending pair. Bounds are NOT judged here.
//
// Pure; unit-tested.
func ParseResourcesValue(raw string) (DocResources, error) {
	var out DocResources
	for _, pair := range strings.Fields(raw) {
		key, val, ok := strings.Cut(pair, "=")
		if !ok {
			return DocResources{}, fmt.Errorf("%q is not key=value (keys: workers, mem)", pair)
		}
		switch strings.ToLower(key) {
		case "workers":
			if out.Workers != nil {
				return DocResources{}, fmt.Errorf("workers is given twice")
			}
			n, err := parseResourceCount(key, val)
			if err != nil {
				return DocResources{}, err
			}
			out.Workers = &n
		case "mem":
			if out.MemMB != nil {
				return DocResources{}, fmt.Errorf("mem is given twice")
			}
			n, err := parseResourceMem(val)
			if err != nil {
				return DocResources{}, err
			}
			out.MemMB = &n
		default:
			return DocResources{}, fmt.Errorf("unknown key %q (keys: workers, mem)", key)
		}
	}
	return out, nil
}

// parseResourceCount reads a non-negative decimal integer.
func parseResourceCount(key, val string) (int, error) {
	n, err := strconv.Atoi(val)
	if err != nil {
		return 0, fmt.Errorf("%s=%q is not a whole number", key, val)
	}
	if n < 0 {
		return 0, fmt.Errorf("%s=%s is negative", key, val)
	}
	return n, nil
}

// parseResourceMem reads `<n>`, `<n>m` (MB) or `<n>g` (GB × 1024) into MB.
func parseResourceMem(val string) (int, error) {
	num, mult := val, 1
	if l := len(val); l > 0 {
		switch last := val[l-1]; {
		case last == 'm' || last == 'M':
			num = val[:l-1]
		case last == 'g' || last == 'G':
			num, mult = val[:l-1], 1024
		case last < '0' || last > '9':
			return 0, fmt.Errorf("mem=%q has an unknown unit (use m or g)", val)
		}
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		return 0, fmt.Errorf("mem=%q is not a number of MB (<n>, <n>m) or GB (<n>g)", val)
	}
	if n < 0 {
		return 0, fmt.Errorf("mem=%s is negative", val)
	}
	return n * mult, nil
}
