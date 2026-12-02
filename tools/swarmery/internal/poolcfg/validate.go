package poolcfg

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrUnknownKey is returned (wrapped) for a key outside the closed set.
var ErrUnknownKey = errors.New("unknown resource setting")

// ErrUnknownOrigin is returned (wrapped) for an origin other than api | preset.
var ErrUnknownOrigin = errors.New("unknown change origin")

// BoundsError is a refused value: unparsable, out of range, or one that would
// put a profile share above the pool. Min, Max and Unit are the key's bounds
// on this machine, formatted as values of that key are.
type BoundsError struct {
	Key    string
	Raw    string
	Min    string
	Max    string
	Unit   string
	Reason string
}

func (e *BoundsError) Error() string {
	return fmt.Sprintf("%s = %q: %s (allowed %s–%s %s)", e.Key, e.Raw, e.Reason, e.Min, e.Max, e.Unit)
}

// parsed is a raw value read against its key's type: off, or a number (a count,
// or a duration in nanoseconds).
type parsed struct {
	off bool
	n   int64
}

// parseRaw reads raw as a value of spec's type, without bounds. The reason is
// non-empty when it does not parse.
func parseRaw(s keySpec, raw string) (parsed, string) {
	raw = strings.TrimSpace(raw)
	if strings.EqualFold(raw, "off") {
		if s.offOK {
			return parsed{off: true}, ""
		}
		return parsed{}, "off is not a value of this key"
	}
	switch s.typ {
	case typeDuration:
		d, err := time.ParseDuration(raw)
		if err != nil {
			return parsed{}, "not a duration"
		}
		return parsed{n: int64(d)}, ""
	default:
		// Counts parse at 32 bits: every count bound fits, and a value read here
		// is later converted to int.
		n, err := strconv.ParseInt(raw, 10, 32)
		if errors.Is(err, strconv.ErrRange) {
			return parsed{}, "out of range"
		}
		if err != nil {
			return parsed{}, "not an integer"
		}
		return parsed{n: n}, ""
	}
}

// format renders a parsed value in its canonical form: "off", an integer, or a
// Go duration string ("30m0s", what runcore injects as SWARMERY_CMD_TIMEOUT).
func (s keySpec) format(p parsed) string {
	switch {
	case p.off:
		return "off"
	case s.typ == typeDuration:
		return time.Duration(p.n).String()
	default:
		return strconv.FormatInt(p.n, 10)
	}
}

// boundsStrings is the key's bounds on m, formatted.
func (s keySpec) boundsStrings(m Machine) (lo, hi string) {
	l, h := s.bounds(m)
	return s.format(parsed{n: l}), s.format(parsed{n: h})
}

func (s keySpec) boundsError(m Machine, raw, reason string) *BoundsError {
	lo, hi := s.boundsStrings(m)
	return &BoundsError{Key: s.key, Raw: raw, Min: lo, Max: hi, Unit: s.unit, Reason: reason}
}

// Validate checks raw as a value of key on m and returns its canonical form —
// the form stored and compared for a no-op. An unknown key wraps ErrUnknownKey;
// anything else refused is a *BoundsError. The cross-field rule (no profile
// above the pool) needs the whole snapshot and is the Resolver's.
func Validate(m Machine, key, raw string) (string, error) {
	s, ok := specByKey[key]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnknownKey, key)
	}
	p, reason := parseRaw(s, raw)
	if reason != "" {
		return "", s.boundsError(m, raw, reason)
	}
	if !p.off {
		lo, hi := s.bounds(m)
		if p.n < lo || p.n > hi {
			return "", s.boundsError(m, raw, "out of range")
		}
	}
	return s.format(p), nil
}

// violations lists every profile share above the pool in s, keyed by the
// profile key; a rule that is off is not checked.
func violations(s Snapshot) map[string]string {
	out := map[string]string{}
	for _, k := range Kinds {
		p := s.Profiles[k]
		if !s.WorkersOff && p.Workers > s.PoolWorkers {
			out[ProfileWorkersKey(k)] = fmt.Sprintf("%s (%d) would exceed %s (%d)",
				ProfileWorkersKey(k), p.Workers, KeyPoolWorkers, s.PoolWorkers)
		}
		if !s.MemOff && p.MemMB > s.PoolMemMB {
			out[ProfileMemKey(k)] = fmt.Sprintf("%s (%d) would exceed %s (%d)",
				ProfileMemKey(k), p.MemMB, KeyPoolMemMB, s.PoolMemMB)
		}
	}
	return out
}

// newViolation finds a profile share above the pool in next that the write
// introduced or worsened: the profile key and the reason, which names both keys.
// A contradiction already in force (an env share above an env pool) is a warning
// of the snapshot, not a reason to refuse an unrelated write — but only while the
// write leaves it no worse: a larger share or a smaller pool for an already
// violating key is refused like a new violation.
func newViolation(cur, next Snapshot) (key, reason string, found bool) {
	before := violations(cur)
	after := violations(next)
	for _, k := range Keys() {
		reason, bad := after[k]
		if !bad {
			continue
		}
		if _, had := before[k]; had && !worsened(cur, next, k) {
			continue
		}
		return k, reason, true
	}
	return "", "", false
}

// worsened reports whether profile key k's share grew, or the pool it is
// checked against shrank, between cur and next.
func worsened(cur, next Snapshot, k string) bool {
	for _, kind := range Kinds {
		switch k {
		case ProfileWorkersKey(kind):
			return next.Profiles[kind].Workers > cur.Profiles[kind].Workers ||
				next.PoolWorkers < cur.PoolWorkers
		case ProfileMemKey(kind):
			return next.Profiles[kind].MemMB > cur.Profiles[kind].MemMB ||
				next.PoolMemMB < cur.PoolMemMB
		}
	}
	return false
}

func validOrigin(origin string) error {
	if origin == OriginAPI || origin == OriginPreset {
		return nil
	}
	return fmt.Errorf("%w: %q", ErrUnknownOrigin, origin)
}
