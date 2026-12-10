package poolcfg

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Duration bounds of cmd.timeout.
const (
	minCmdTimeout = time.Minute
	maxCmdTimeout = 24 * time.Hour
)

// Count bounds that do not depend on the machine.
const (
	minSessions   = 1
	maxSessions   = 64
	minPoolMemMB  = 512
	minShareMemMB = 256
)

// Float bounds of pressure.load_factor.
const (
	minLoadFactor = 0.5
	maxLoadFactor = 4
)

// BoundsError is a value a key does not accept: out of range, unparsable, an
// "off" where off is not allowed, or a share above the pool it draws from.
// Min, Max and Unit always describe the key's accepted range.
type BoundsError struct {
	Key    string
	Raw    string
	Min    string
	Max    string
	Unit   string
	Reason string
}

func (e *BoundsError) Error() string {
	return fmt.Sprintf("%s = %q: %s (accepted %s–%s %s)", e.Key, e.Raw, e.Reason, e.Min, e.Max, e.Unit)
}

// countBounds is a count key's accepted range on machine m.
func countBounds(key string, m Machine) (lo, hi int) {
	switch key {
	case KeySessionsMax:
		return minSessions, maxSessions
	case KeyPoolWorkers, KeyOverrideMaxWorkers:
		return 1, m.cpus()
	case KeyPoolMemMB, KeyOverrideMaxMemMB:
		return minPoolMemMB, m.maxMemMB()
	case KeyPressureMinFreeMB:
		return 0, m.maxMemMB()
	}
	for _, k := range Kinds {
		switch key {
		case ProfileWorkersKey(k):
			if k == KindOrchestrator || k == KindPlanning {
				return 0, m.cpus() // kinds that run no tests may reserve none
			}
			return 1, m.cpus() // kinds that run tests need one worker
		case ProfileMemKey(k):
			return minShareMemMB, m.maxMemMB()
		}
	}
	return 0, 0
}

// boundStrings is the range as BoundsError and Value report it.
func boundStrings(s keySpec, m Machine) (lo, hi string) {
	switch s.kind {
	case kindDuration:
		return "1m", "24h"
	case kindBool:
		return "false", "true"
	case kindFloat:
		return formatFloat(minLoadFactor), formatFloat(maxLoadFactor)
	}
	l, h := countBounds(s.Key, m)
	return strconv.Itoa(l), strconv.Itoa(h)
}

// parsed is one key's value: off, a count, a duration, a bool, or a float.
type parsed struct {
	off bool
	n   int
	d   time.Duration
	b   bool
	f   float64
}

// formatFloat is the canonical text form of a float value — the shortest
// representation that round-trips, so "1.5" stays "1.5" and "2" stays "2".
func formatFloat(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

// canonical is the text form stored and logged.
func (p parsed) canonical(s keySpec) string {
	switch {
	case p.off:
		return "off"
	case s.kind == kindDuration:
		return p.d.String()
	case s.kind == kindBool:
		return strconv.FormatBool(p.b)
	case s.kind == kindFloat:
		return formatFloat(p.f)
	default:
		return strconv.Itoa(p.n)
	}
}

// parseRaw parses raw for key spec s without range checks; reason != "" on failure.
func parseRaw(s keySpec, raw string) (parsed, string) {
	raw = strings.TrimSpace(raw)
	if s.kind == kindBool {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return parsed{}, "not a bool (true/false/1/0)"
		}
		return parsed{b: b}, ""
	}
	if strings.EqualFold(raw, "off") {
		if !s.offOK {
			return parsed{}, "off is not accepted for this key"
		}
		return parsed{off: true}, ""
	}
	if raw == "" {
		return parsed{}, "empty value"
	}
	if s.kind == kindDuration {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return parsed{}, "not a duration"
		}
		return parsed{d: d}, ""
	}
	if s.kind == kindFloat {
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return parsed{}, "not a number"
		}
		return parsed{f: f}, ""
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return parsed{}, "not an integer"
	}
	return parsed{n: n}, ""
}

// inBounds reports whether p lies in key s's range on machine m (off and bool
// always do: a bool has no range to be out of).
func inBounds(s keySpec, p parsed, m Machine) bool {
	if p.off || s.kind == kindBool {
		return true
	}
	if s.kind == kindDuration {
		return p.d >= minCmdTimeout && p.d <= maxCmdTimeout
	}
	if s.kind == kindFloat {
		return p.f >= minLoadFactor && p.f <= maxLoadFactor
	}
	lo, hi := countBounds(s.Key, m)
	return p.n >= lo && p.n <= hi
}

// Validate checks one value for key on machine m and returns its canonical
// form. An unknown key is an *UnknownKeyError; anything else wrong is a
// *BoundsError. The cross-field rule is checked by the Resolver on write.
func Validate(key, raw string, m Machine) (string, error) {
	s, err := lookupSpec(key)
	if err != nil {
		return "", err
	}
	p, reason := parseRaw(s, raw)
	if reason == "" && !inBounds(s, p, m) {
		reason = "out of range"
	}
	if reason != "" {
		lo, hi := boundStrings(s, m)
		return "", &BoundsError{Key: key, Raw: raw, Min: lo, Max: hi, Unit: s.Unit, Reason: reason}
	}
	return p.canonical(s), nil
}

// parseStored reads a value from resource_settings. It was validated on write,
// but the machine may have changed since: only the parse and the LOWER bound
// are enforced (an upper bound from a bigger machine is taken literally).
func parseStored(s keySpec, raw string, m Machine) (parsed, bool) {
	p, reason := parseRaw(s, raw)
	if reason != "" {
		return parsed{}, false
	}
	if p.off || s.kind == kindBool {
		return p, true
	}
	if s.kind == kindDuration {
		return p, p.d > 0
	}
	if s.kind == kindFloat {
		return p, p.f >= minLoadFactor
	}
	lo, _ := countBounds(s.Key, m)
	return p, p.n >= lo
}

// parseEnv reads a daemon env value with runcore's stance: a positive integer
// (or positive duration) wins, "off" where the key accepts it, anything else is
// unusable — the caller warns once and uses the default. No upper bound: the
// env's meaning is unchanged from before this package existed.
func parseEnv(s keySpec, raw string) (parsed, bool) {
	p, reason := parseRaw(s, raw)
	if reason != "" {
		return parsed{}, false
	}
	switch {
	case p.off:
		return p, true
	case s.kind == kindBool:
		return p, true
	case s.kind == kindDuration:
		return p, p.d > 0
	case s.kind == kindFloat:
		return p, p.f > 0
	default:
		return p, p.n > 0
	}
}

// shareViolation is one profile share above the pool it draws from.
type shareViolation struct {
	shareKey, poolKey string
	share, pool       int
}

func (v shareViolation) id() string { return v.shareKey }

// shareViolations lists every profile share above its pool in snap. A share a
// kind inherits from the default profile is reported once, under the default
// key; an unknown memory pool (0: RAM unreadable) is not checked.
func shareViolations(snap *Snapshot) []shareViolation {
	var out []shareViolation
	for _, k := range Kinds {
		p := snap.Profiles[k]
		wk, mk := ProfileWorkersKey(k), ProfileMemKey(k)
		if (k == KindDefault || snap.value(wk).Source != SourceDefault) && p.Workers > snap.PoolWorkers {
			out = append(out, shareViolation{wk, KeyPoolWorkers, p.Workers, snap.PoolWorkers})
		}
		if snap.PoolMemMB > 0 && (k == KindDefault || snap.value(mk).Source != SourceDefault) && p.MemMB > snap.PoolMemMB {
			out = append(out, shareViolation{mk, KeyPoolMemMB, p.MemMB, snap.PoolMemMB})
		}
	}
	return out
}

// crossCheck is the cross-field rule for a write: no profile share above the
// effective pool in the snapshot the write would produce. A contradiction the
// current snapshot already carries (an env value against a stored pool) does
// not block an unrelated write; it blocks a write that touches either key.
func crossCheck(before, after *Snapshot, written map[string]bool, m Machine) error {
	had := map[string]bool{}
	for _, v := range shareViolations(before) {
		had[v.id()] = true
	}
	for _, v := range shareViolations(after) {
		if had[v.id()] && !written[v.shareKey] && !written[v.poolKey] {
			continue
		}
		s := specIndex[v.shareKey]
		lo, hi := boundStrings(s, m)
		return &BoundsError{
			Key: v.shareKey, Raw: strconv.Itoa(v.share), Min: lo, Max: hi, Unit: s.Unit,
			Reason: fmt.Sprintf("%s (%d) is above %s (%d)", v.shareKey, v.share, v.poolKey, v.pool),
		}
	}
	return nil
}
