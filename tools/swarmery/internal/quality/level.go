// Package quality resolves a phase's effective QUALITY LEVEL — how strictly the
// daemon's gates check the phase's work — from three inputs:
//
//   - the project's `quality.level` in .claude/project.json (off | standard |
//     strict | auto; no block means off);
//   - the phase doc's `**Quality:**` header row, which overrides it for one phase
//     (wsingest.ParseQuality keeps the row verbatim; its first word is the value,
//     the rest is the reason);
//   - the phase's PRIOR forecast size band, which is what `auto` reads.
//
// An explicit project `standard` or `strict` is a FLOOR (D-7): a header may raise
// a phase above it, never lower it — except a header `off — operator`, the
// operator's own hand-written word. The daemon-wide kill switch
// SWARMERY_QUALITY_GATES=off forces every phase to off without touching any
// project.json, for a burst of false positives in a gate.
//
// Everything here is pure except ProjectLevel (reads files) and GatesDisabled
// (reads the environment). Nothing in this package gates anything: phaserun
// stamps the resolution on epic_phases.quality_level / quality_source, and the
// gates that read it arrive in later phases.
package quality

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// Level is a quality level.
type Level string

// The four values a project or a header may declare. Effective never returns
// Auto: it is resolved by band.
const (
	Off      Level = "off"
	Standard Level = "standard"
	Strict   Level = "strict"
	Auto     Level = "auto"
)

// Where an effective level came from (epic_phases.quality_source).
const (
	// SourceDisabled: the kill switch forced off.
	SourceDisabled = "disabled"
	// SourceHeader: the phase doc's `**Quality:**` row decided.
	SourceHeader = "header"
	// SourceProject: the project's `quality.level` decided — no header, an
	// unreadable header, or the floor won over a lower header.
	SourceProject = "project"
	// SourceAuto: `auto` resolved by the phase's prior size band.
	SourceAuto = "auto"
	// SourceDefault: neither the project nor the doc said anything.
	SourceDefault = "default"
)

// EnvGates is the kill switch's environment key: `on` (default) or `off`.
const EnvGates = "SWARMERY_QUALITY_GATES"

// GatesDisabled reports whether the kill switch is off. Read on every call, so a
// change reaches the next run start without a daemon restart.
func GatesDisabled() bool {
	return strings.EqualFold(strings.TrimSpace(settings.Getenv(EnvGates)), "off")
}

// Parse normalizes a declared level. ok is false for anything else, including "".
func Parse(s string) (Level, bool) {
	switch l := Level(strings.ToLower(strings.TrimSpace(s))); l {
	case Off, Standard, Strict, Auto:
		return l, true
	}
	return "", false
}

// rank orders the resolved levels; anything else (auto, unknown) ranks with off,
// so it never satisfies a minimum above off.
func rank(l Level) int {
	switch l {
	case Standard:
		return 1
	case Strict:
		return 2
	}
	return 0
}

// AtLeast reports whether l is at least min. The question every gate asks.
func AtLeast(l, min Level) bool { return rank(l) >= rank(min) }

// Inputs is what Effective resolves from.
type Inputs struct {
	// Project is the project's `quality.level`; ProjectSet says the project.json
	// carries a `quality` block at all (ProjectLevel's second result).
	Project    Level
	ProjectSet bool
	// Header is the phase doc's `**Quality:**` row as written ("" when absent).
	Header string
	// Band is the PRIOR forecast's size_band ("" when none).
	Band string
	// Disabled is the kill switch (GatesDisabled).
	Disabled bool
}

// Resolution is the effective level and its source.
type Resolution struct {
	Level  Level
	Source string
}

// HeaderValue splits a `**Quality:**` cell into its declared value (first word,
// lowered) and its reason (what follows a dash). ok is false when the value is
// not a level — the row is then treated as absent and linted quality_invalid.
func HeaderValue(cell string) (l Level, reason string, ok bool) {
	v := strings.TrimSpace(cell)
	for _, sep := range []string{"—", "–", " - "} {
		if i := strings.Index(v, sep); i >= 0 {
			reason = strings.TrimSpace(v[i+len(sep):])
			v = v[:i]
			break
		}
	}
	if f := strings.Fields(v); len(f) > 0 {
		v = f[0]
	}
	l, ok = Parse(v)
	return l, reason, ok
}

// operatorOff reports a header `off — operator…`: the one header that may go
// below an explicit project floor.
func operatorOff(l Level, reason string) bool {
	if l != Off {
		return false
	}
	f := strings.Fields(strings.ToLower(reason))
	return len(f) > 0 && strings.Trim(f[0], ",.;:()") == "operator"
}

// floor is the explicit project floor (D-7): standard or strict, else "".
func floor(in Inputs) Level {
	if in.ProjectSet && (in.Project == Standard || in.Project == Strict) {
		return in.Project
	}
	return ""
}

// byBand resolves auto: strict for an L/XL phase, standard otherwise.
func byBand(band string) Level {
	switch strings.ToUpper(strings.TrimSpace(band)) {
	case "L", "XL":
		return Strict
	}
	return Standard
}

// Effective resolves a phase's quality level, in this order:
//
//  1. the kill switch → off/disabled;
//  2. header `off — operator` → off/header (the only way below a floor);
//  3. a valid header → that level (auto resolved by band, source auto), but
//     never below the explicit project floor — header if it raised or matched,
//     project if the floor won;
//  4. no (or an unreadable) header → the project level (source project, or
//     auto when it is auto), or off/default with no `quality` block.
func Effective(in Inputs) Resolution {
	if in.Disabled {
		return Resolution{Off, SourceDisabled}
	}
	if hl, reason, ok := HeaderValue(in.Header); ok && in.Header != "" {
		if operatorOff(hl, reason) {
			return Resolution{Off, SourceHeader}
		}
		res := Resolution{hl, SourceHeader}
		if hl == Auto {
			res = Resolution{byBand(in.Band), SourceAuto}
		}
		if f := floor(in); f != "" && rank(res.Level) < rank(f) {
			return Resolution{f, SourceProject}
		}
		return res
	}
	if !in.ProjectSet {
		return Resolution{Off, SourceDefault}
	}
	if in.Project == Auto {
		return Resolution{byBand(in.Band), SourceAuto}
	}
	if l, ok := Parse(string(in.Project)); ok {
		return Resolution{l, SourceProject}
	}
	return Resolution{Off, SourceProject}
}

// projectQuality is the subset of a project.json this package reads.
type projectQuality struct {
	Quality *struct {
		Level *string `json:"level"`
	} `json:"quality"`
}

// ProjectLevel returns the `quality.level` of the FIRST project.json in paths
// that carries a usable `quality` block — the lookup tddcheck.Suites uses. A
// block without `level` is the schema default, off. A block whose level is not
// one of the four values is skipped like an unreadable file. set is false when no
// path carries a usable block.
func ProjectLevel(paths ...string) (l Level, set bool) {
	for _, p := range paths {
		if p == "" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg projectQuality
		if err := json.Unmarshal(raw, &cfg); err != nil || cfg.Quality == nil {
			continue
		}
		if cfg.Quality.Level == nil {
			return Off, true
		}
		if l, ok := Parse(*cfg.Quality.Level); ok {
			return l, true
		}
	}
	return Off, false
}
