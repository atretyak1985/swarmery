// Package sctrace links a plan's spec criteria (`SC-n`, plan/spec.md) to the
// tests that prove them (SC-7).
//
// The convention: a test file mentions the criterion id — in a comment or a
// test name — and the mention counts when the file is in the run's red commit
// (the test-first check's first commit). That commit's suites failed red and
// passed green, so a tag there is backed by the TDD proof; a bare comment
// anywhere else is a claim, which is what the `partial` state says.
//
// The package is pure apart from Upsert/Load: the tag parse, the state table
// and the never-downgrade merge are all decided here, and phaserun only feeds
// them the red commit, the verdict and the phase's `**Covers:**` ids.
package sctrace

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
)

// The three states a traced criterion can be in (spec_trace.state).
const (
	// Verified: a red-commit test is tagged with the id and the verdict is pass.
	Verified = "verified"
	// Partial: a tagged test exists but nothing proved it test-first — the
	// verdict is not pass, or the phase does not run the TDD check.
	Partial = "partial"
	// None: the phase covers the id and no test is tagged with it.
	None = "none"
)

// verdictPass is tddcheck.VerdictPass, spelled here so this package stays a
// leaf (tddcheck imports nothing of ours, but neither should a parser).
const verdictPass = "pass"

// Git is the narrow git seam — `git -C dir args…`. worktree.Git satisfies it.
type Git interface {
	Run(dir string, args ...string) (string, error)
}

// tagRe is the tag: `SC-<digits>` on word boundaries, uppercase only — the
// spelling spec.md and `**Covers:**` use, so `sc-3` in prose is not a tag.
var tagRe = regexp.MustCompile(`\bSC-\d+\b`)

// IDs returns the distinct SC ids text mentions, in first-seen order; nil when
// none.
func IDs(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range tagRe.FindAllString(text, -1) {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

// Tags reads each file AT commit (`git show <commit>:<path>`, so the answer is
// the commit's content, never the working tree's) and maps every SC id found to
// the sorted files that mention it. A file git cannot show — deleted, a
// submodule, a binary path — is skipped: a missing tag reads as `none`, which
// is the honest answer for a test nobody can read. Empty for no commit or no git.
func Tags(repoRoot, commit string, files []string, git Git) map[string][]string {
	out := map[string][]string{}
	if commit == "" || git == nil {
		return out
	}
	for _, f := range files {
		body, err := git.Run(repoRoot, "show", commit+":"+f)
		if err != nil {
			continue
		}
		for _, id := range IDs(body) {
			out[id] = append(out[id], f)
		}
	}
	for id, fs := range out {
		out[id] = union(nil, fs)
	}
	return out
}

// State is the table:
//
//	tagged, TDD on,  verdict pass     → verified
//	tagged, anything else             → partial
//	untagged                          → none
//
// A pass with TDD off is never verified: without the check there is no red
// commit whose failure backs the tag.
func State(tagged bool, verdict string, tddOn bool) string {
	switch {
	case !tagged:
		return None
	case tddOn && verdict == verdictPass:
		return Verified
	default:
		return Partial
	}
}

// Trace is one criterion's traced state.
type Trace struct {
	State   string
	Tests   []string
	PhaseID int64
}

// rank orders the states; anything unknown ranks below none, so a garbage row
// is always replaced.
func rank(state string) int {
	switch state {
	case Verified:
		return 3
	case Partial:
		return 2
	case None:
		return 1
	}
	return 0
}

// Merge folds next (this phase's answer) into prev (what the row holds): the
// better state wins and keeps the phase that set it — a later phase upgrades
// partial to verified and never downgrades a verified — and the tests are the
// union of both, so a path that once backed the criterion stays listed.
func Merge(prev, next Trace) Trace {
	out := prev
	if rank(next.State) > rank(prev.State) || (rank(next.State) == rank(prev.State) && next.PhaseID == prev.PhaseID) {
		out.State, out.PhaseID = next.State, next.PhaseID
	}
	out.Tests = union(prev.Tests, next.Tests)
	return out
}

// union is the sorted, deduped union of two path lists; nil when both are empty.
func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range [][]string{a, b} {
		for _, p := range list {
			if p != "" && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}

// DB is the slice of *sql.DB / *sql.Tx this package needs.
type DB interface {
	Exec(query string, args ...any) (sql.Result, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Upsert merges next into the (taskID, scID) row and writes the result. now is
// the RFC 3339 stamp for updated_at.
func Upsert(db DB, taskID int64, scID string, next Trace, now string) error {
	var (
		prev Trace
		js   string
	)
	err := db.QueryRow(`SELECT state, tests_json, phase_id FROM spec_trace WHERE task_id = ? AND sc_id = ?`,
		taskID, scID).Scan(&prev.State, &js, &prev.PhaseID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		prev = Trace{}
	case err != nil:
		return err
	default:
		prev.Tests = decodeTests(js)
	}
	m := Merge(prev, next)
	tests := m.Tests
	if tests == nil {
		tests = []string{}
	}
	b, err := json.Marshal(tests)
	if err != nil {
		return err
	}
	_, err = db.Exec(`
		INSERT INTO spec_trace (task_id, sc_id, state, tests_json, phase_id, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(task_id, sc_id) DO UPDATE SET
			state      = excluded.state,
			tests_json = excluded.tests_json,
			phase_id   = excluded.phase_id,
			updated_at = excluded.updated_at`,
		taskID, scID, m.State, string(b), m.PhaseID, now)
	return err
}

// Querier is what Load reads through.
type Querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// Load returns every traced criterion of one plan, keyed by SC id. Tests is
// never nil.
func Load(db Querier, taskID int64) (map[string]Trace, error) {
	rows, err := db.Query(`SELECT sc_id, state, tests_json, phase_id FROM spec_trace WHERE task_id = ?`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Trace{}
	for rows.Next() {
		var (
			id, js string
			tr     Trace
		)
		if err := rows.Scan(&id, &tr.State, &js, &tr.PhaseID); err != nil {
			return nil, err
		}
		tr.Tests = decodeTests(js)
		out[id] = tr
	}
	return out, rows.Err()
}

// decodeTests reads tests_json; an unreadable column is an empty list, never nil.
func decodeTests(js string) []string {
	var out []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(js)), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

// LooksLikeTest is the fallback test-file test for a project that declares no
// `tdd.suites`: the common naming conventions of the stacks swarmery runs
// against (Go `_test.go`, JS/TS `.test.` / `.spec.`, `__tests__/`, Python
// `test_*.py` / `*_test.py`, Swift `*Tests.swift`). A project that declares
// suites is judged by their globs instead.
func LooksLikeTest(path string) bool {
	p := strings.ReplaceAll(path, "\\", "/")
	if strings.Contains("/"+p, "/__tests__/") {
		return true
	}
	base := p[strings.LastIndex(p, "/")+1:]
	switch {
	case strings.HasSuffix(base, "_test.go"),
		strings.Contains(base, ".test."),
		strings.Contains(base, ".spec."),
		strings.HasSuffix(base, "Tests.swift"),
		strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")):
		return true
	}
	return false
}
