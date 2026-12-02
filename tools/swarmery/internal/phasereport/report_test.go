package phasereport

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "report.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func exec1(t *testing.T, db *sql.DB, q string, args ...any) int64 {
	t.Helper()
	res, err := db.Exec(q, args...)
	if err != nil {
		t.Fatalf("exec %s: %v", q, err)
	}
	id, _ := res.LastInsertId()
	return id
}

// fixture is a project, a workspace epic and phases whose docs live in dir.
type fixture struct {
	db     *sql.DB
	dir    string
	taskID int64
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := openDB(t)
	exec1(t, db, `INSERT INTO projects(id, path, slug, first_seen) VALUES(1, '/p', 'p', '2026-01-01T00:00:00Z')`)
	taskID := exec1(t, db, `INSERT INTO tasks (project_id, title, prompt, status, created_at, started_at, source, external_id)
		VALUES (1, 'Epic', 'goal', 'running', '2026-09-01T00:00:00Z', '2026-09-01T00:00:00Z', 'workspace', '2026-09-01-epic')`)
	return fixture{db: db, dir: t.TempDir(), taskID: taskID}
}

// phase inserts a phase whose doc carries body; returns its id.
func (f fixture) phase(t *testing.T, seq int, body string) int64 {
	t.Helper()
	doc := filepath.Join(f.dir, "phase-"+string(rune('0'+seq))+".md")
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return exec1(t, f.db, `INSERT INTO epic_phases (workspace_task_id, seq, name, doc_path) VALUES (?, ?, ?, ?)`,
		f.taskID, seq, "Phase", doc)
}

// actual inserts one phase_actuals row.
func (f fixture) actual(t *testing.T, phaseID int64, uuid, outcome, start, at string, cost float64) {
	t.Helper()
	exec1(t, f.db, `INSERT INTO phase_actuals (phase_id, session_uuid, outcome, start_point, cost_usd, computed_at)
		VALUES (?, ?, ?, ?, ?, ?)`, phaseID, uuid, outcome, start, cost, at)
}

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(DateLayout, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func parseWin(t *testing.T, from, to string) (time.Time, time.Time) {
	t.Helper()
	lo, hi, err := ParseWindow(from, to)
	if err != nil {
		t.Fatalf("ParseWindow(%q, %q): %v", from, to, err)
	}
	return lo, hi
}

func rowN(t *testing.T, r Report, key string) int {
	t.Helper()
	row, ok := r.Row(key)
	if !ok {
		t.Fatalf("row %q missing; rows = %+v", key, r.Rows)
	}
	return row.N
}

func TestParseWindow(t *testing.T) {
	lo, hi, err := ParseWindow("2026-07-30", "2026-10-09")
	if err != nil {
		t.Fatal(err)
	}
	if got := lo.Format(time.RFC3339); got != "2026-07-30T00:00:00Z" {
		t.Errorf("from = %s", got)
	}
	if got := hi.Format(time.RFC3339); got != "2026-10-09T23:59:59Z" {
		t.Errorf("to = %s", got)
	}
	// An RFC3339 edge is the exact instant.
	_, hi, err = ParseWindow("2026-07-30", "2026-10-09T17:00:00Z")
	if err != nil || hi.Format(time.RFC3339) != "2026-10-09T17:00:00Z" {
		t.Errorf("rfc3339 to = %v, %v", hi, err)
	}
	for _, c := range [][2]string{{"", "2026-10-09"}, {"2026-07-30", ""}, {"30.07.2026", "2026-10-09"},
		{"2026-07-30", "2026-13-01"}, {"2026-10-09", "2026-07-30"}} {
		if _, _, err := ParseWindow(c[0], c[1]); !errors.Is(err, ErrBadWindow) {
			t.Errorf("ParseWindow(%q, %q) err = %v, want ErrBadWindow", c[0], c[1], err)
		}
	}
}

// TestBuildWindowEdges: 00:00:00 on `from` and 23:59:59.999 on `to` are in;
// one millisecond either side is out — for every windowed source.
func TestBuildWindowEdges(t *testing.T) {
	f := newFixture(t)
	p := f.phase(t, 1, "- [x] done\n")
	f.actual(t, p, "before", "completed", "s", "2026-09-30T23:59:59.999Z", 1)
	f.actual(t, p, "first", "completed", "s", "2026-10-01T00:00:00Z", 1)
	f.actual(t, p, "last", "failed", "s", "2026-10-02T23:59:59.999Z", 1)
	f.actual(t, p, "after", "completed", "s", "2026-10-03T00:00:00Z", 1)
	for _, at := range []string{"2026-09-30T23:59:59.999Z", "2026-10-01T00:00:00.000Z", "2026-10-02T23:59:59.999Z", "2026-10-03T00:00:00.000Z"} {
		exec1(t, f.db, `INSERT INTO route_decisions (surface, subject, mode, signals_json, score, tier, pick_model, pick_effort, created_at)
			VALUES ('phaserun', 'phase:1', 'shadow', '{}', 1, 'S', 'sonnet', 'low', ?)`, at)
		exec1(t, f.db, `INSERT INTO verification_runs (target_key, status, started_at) VALUES ('phase:1', 'pass', ?)`, at)
		exec1(t, f.db, `INSERT INTO phase_reopens (phase_id, workspace_task_id, doc_path, reason, caught_by, created_at)
			VALUES (1, '1', '/d', 'r', 'operator', ?)`, at)
	}
	lo, hi := parseWin(t, "2026-10-01", "2026-10-02")
	rep, err := Build(f.db, lo, hi)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]int{
		KeyRuns: 2, KeyCompleted: 1, KeyFailed: 1, KeyRouter: 2, "verifier_phase_pass": 2,
		"verifier_all_pass": 2, KeyReopens: 2, "reopens_operator": 2,
	} {
		if got := rowN(t, rep, key); got != want {
			t.Errorf("%s = %d, want %d", key, got, want)
		}
	}
	if rep.From != "2026-10-01T00:00:00Z" || rep.To != "2026-10-02T23:59:59Z" {
		t.Errorf("window = %s … %s", rep.From, rep.To)
	}
}

// TestBuildRows covers every row family on one seeded store.
func TestBuildRows(t *testing.T) {
	f := newFixture(t)
	// The pre-0105 / pre-0106 schema: the split has to be ESTIMATED from the
	// docs and transcripts, and review runs read 0 with a note.
	exec1(t, f.db, `ALTER TABLE epic_phases DROP COLUMN criteria_land_open`)
	exec1(t, f.db, `ALTER TABLE epic_phases DROP COLUMN criteria_manual_open`)
	exec1(t, f.db, `DROP TABLE IF EXISTS phase_reviews`)
	// p1: a doc still waiting on a PR. Two noops from the same base, then a
	// noop from a new base.
	p1 := f.phase(t, 1, "- [x] code\n- [ ] open the pull request\n")
	f.actual(t, p1, "a1", "noop", "base1", "2026-10-01T10:00:00Z", 1.5)
	f.actual(t, p1, "a2", "noop", "base1", "2026-10-01T11:00:00Z", 2.5)
	f.actual(t, p1, "a3", "noop", "base2", "2026-10-01T12:00:00Z", 0.5)
	// p2: everything ticked now; the run's own last message names a manual step.
	p2 := f.phase(t, 2, "- [x] all\n```\n- [ ] push (inside a fence: not a criterion)\n```\n")
	f.actual(t, p2, "b1", "noop", "base3", "2026-10-02T10:00:00Z", 1)
	sid := exec1(t, f.db, `INSERT INTO sessions (project_id, session_uuid, started_at) VALUES (1, 'b1', '2026-10-02T09:00:00Z')`)
	exec1(t, f.db, `INSERT INTO turns (session_id, seq, role, started_at, text) VALUES (?, 1, 'assistant', '2026-10-02T09:00:00Z', 'working')`, sid)
	exec1(t, f.db, `INSERT INTO turns (session_id, seq, role, started_at, text) VALUES (?, 2, 'assistant', '2026-10-02T09:30:00Z', 'PHASE BLOCKED: needs a check вручну on the console')`, sid)
	// p3: the run's blocked event mentions a merge; p3's doc says nothing.
	p3 := f.phase(t, 3, "- [ ] write tests\n")
	f.actual(t, p3, "c0", "completed", "base4", "2026-09-01T10:00:00Z", 1)
	f.actual(t, p3, "c1", "noop", "base4", "2026-10-03T10:00:00Z", 1)
	exec1(t, f.db, `INSERT INTO run_events (engine, subject_id, session_uuid, kind, detail, created_at)
		VALUES ('phaserun', ?, 'c1', 'blocked', 'waiting on merge of #12', '2026-10-03T09:59:00Z')`, p3)
	// An event of the EARLIER run must not count for c1.
	exec1(t, f.db, `INSERT INTO run_events (engine, subject_id, session_uuid, kind, detail, created_at)
		VALUES ('phaserun', ?, 'c0', 'blocked', 'production deploy', '2026-09-01T09:00:00Z')`, p3)
	// p4: deleted from its plan — its run still counts, but cannot be split.
	f.actual(t, 9999, "d1", "noop", "", "2026-10-03T11:00:00Z", 0)
	// Outcomes beyond the noop.
	f.actual(t, p3, "c2", "partial", "base4", "2026-10-04T10:00:00Z", 1)
	f.actual(t, p3, "c3", "idle", "base4", "2026-10-04T11:00:00Z", 1)

	// Router: one divergent (pick sonnet, ran opus), one agreeing alias/id pair, one applied.
	exec1(t, f.db, `INSERT INTO route_decisions (surface, subject, mode, signals_json, score, tier, pick_model, pick_effort, used_model, applied, created_at)
		VALUES ('phaserun', 'phase:1', 'shadow', '{}', 1, 'S', 'sonnet', 'low', 'claude-opus-5-5', 0, '2026-10-01T00:00:00.000Z'),
		       ('phaserun', 'phase:2', 'active', '{}', 1, 'S', 'opus', 'low', 'claude-opus-5-5', 1, '2026-10-01T00:00:00.000Z'),
		       ('dispatch', 'task:1', 'shadow', '{}', 1, 'S', 'haiku', 'low', 'claude-opus-5-5', 0, '2026-10-01T00:00:00.000Z')`)
	// Verifier: phase verdicts with classes, plus a task verdict.
	exec1(t, f.db, `INSERT INTO verification_runs (target_key, status, detail, started_at) VALUES
		('phase:1', 'fail', 'tests: 3 failing', '2026-10-01T00:00:00Z'),
		('phase:2', 'inconclusive', 'env: no docker', '2026-10-01T00:00:00Z'),
		('phase:3', 'fail', '', '2026-10-01T00:00:00Z'),
		('phase:3', 'pass', 'ok', '2026-10-01T00:00:00Z'),
		('task:1', 'fail', 'x', '2026-10-01T00:00:00Z')`)
	exec1(t, f.db, `INSERT INTO phase_reopens (phase_id, workspace_task_id, doc_path, reason, caught_by, created_at) VALUES
		(1, '1', '/d', 'r', 'review', '2026-10-01T00:00:00Z'), (1, '1', '/d', 'r', 'none', '2026-10-01T00:00:00Z')`)

	lo, hi := parseWin(t, "2026-10-01", "2026-10-05")
	rep, err := Build(f.db, lo, hi)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		KeyRuns: 8, KeyCompleted: 0, KeyPartial: 1, KeyNoop: 6, KeyFailed: 0, KeyOther: 1,
		KeyNoopPushPR: 4, KeyNoopManual: 1, KeyNoopUnexplained: 1,
		KeyNoopRepeat: 1, KeyNoopAfterNoop: 2, KeyNoopCost: 6,
		KeyRouter: 2, KeyRouterApplied: 1, KeyRouterDivergent: 1,
		"verifier_phase_fail": 2, "verifier_phase_inconclusive": 1, "verifier_phase_pass": 1,
		"verifier_class:env": 1,
		"verifier_all_fail":  3, KeyReviewRuns: 0,
		KeyReopens: 2, "reopens_review": 1, "reopens_none": 1, "reopens_operator": 0,
	}
	for key, n := range want {
		if got := rowN(t, rep, key); got != n {
			t.Errorf("%s = %d, want %d", key, got, n)
		}
	}
	cost, _ := rep.Row(KeyNoopCost)
	if cost.CostUSD == nil || *cost.CostUSD != 6.5 {
		t.Errorf("noop cost = %v, want 6.5", cost.CostUSD)
	}
	push, _ := rep.Row(KeyNoopPushPR)
	if !push.Estimated {
		t.Error("noop push/PR row must be estimated before criteria_land_open exists")
	}
	if !hasNote(rep, "phase_reviews is absent") || !hasNote(rep, "1 noop run(s) had no phase doc") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// TestBuildRecordedNoopSplit: with the recorded open-criteria counts (migration
// 0105, part of every fresh store), they decide and the rows stop being estimates.
func TestBuildRecordedNoopSplit(t *testing.T) {
	f := newFixture(t)
	p1 := f.phase(t, 1, "- [ ] nothing that matches\n")
	p2 := f.phase(t, 2, "- [ ] open the PR\n")
	exec1(t, f.db, `UPDATE epic_phases SET criteria_land_open = 2, criteria_manual_open = 1 WHERE id = ?`, p1)
	exec1(t, f.db, `UPDATE epic_phases SET criteria_land_open = 0, criteria_manual_open = 1 WHERE id = ?`, p2)
	f.actual(t, p1, "a", "noop", "", "2026-10-01T00:00:00Z", 0)
	f.actual(t, p2, "b", "noop", "", "2026-10-01T00:00:00Z", 0)
	f.actual(t, 777, "c", "noop", "", "2026-10-01T00:00:00Z", 0)
	rep, err := Build(f.db, day(t, "2026-10-01"), day(t, "2026-10-01").Add(24*time.Hour-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if rowN(t, rep, KeyNoopPushPR) != 1 || rowN(t, rep, KeyNoopManual) != 1 || rowN(t, rep, KeyNoopUnexplained) != 1 {
		t.Errorf("rows = %+v", rep.Rows)
	}
	if row, _ := rep.Row(KeyNoopPushPR); row.Estimated {
		t.Error("recorded split must not be estimated")
	}
}

// TestBuildFallbackRows: a phase whose last run has no actuals row is counted
// beside the main rows, by its derived outcome; one WITH an actuals row is not.
func TestBuildFallbackRows(t *testing.T) {
	f := newFixture(t)
	p1 := f.phase(t, 1, "- [x] a\n")
	p2 := f.phase(t, 2, "- [ ] a\n")
	exec1(t, f.db, `UPDATE epic_phases SET run_state = 'done', run_session_uuid = 'u1', run_ended_at = '2026-10-01T05:00:00Z',
		checkboxes_total = 1, checkboxes_done = 1, run_checkboxes_before = 0, run_checkboxes_after = 1 WHERE id = ?`, p1)
	exec1(t, f.db, `UPDATE epic_phases SET run_state = 'done', run_session_uuid = 'u2', run_ended_at = '2026-10-01T06:00:00Z',
		checkboxes_total = 1, checkboxes_done = 0 WHERE id = ?`, p2)
	f.actual(t, p2, "u2", "noop", "", "2026-10-01T06:00:00Z", 0)
	rep, err := Build(f.db, day(t, "2026-10-01"), day(t, "2026-10-01").Add(24*time.Hour-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if rep.FallbackRows.N != 1 || rep.FallbackRows.ByOutcome["completed"] != 1 {
		t.Errorf("fallback = %+v", rep.FallbackRows)
	}
	if rowN(t, rep, KeyRuns) != 1 {
		t.Errorf("runs = %d, want 1 (fallback never folds into the main rows)", rowN(t, rep, KeyRuns))
	}
}

// TestBuildOnOldSchema: a store without the newer tables (the CLI's
// no-migrate path on an older daemon DB) reports zeros and notes, not errors.
func TestBuildOnOldSchema(t *testing.T) {
	db := openDB(t)
	for _, tbl := range []string{"phase_reopens", "phase_actuals", "route_decisions", "verification_cache", "verification_runs", "run_events"} {
		exec1(t, db, `DROP TABLE IF EXISTS `+tbl)
	}
	rep, err := Build(db, day(t, "2026-10-01"), day(t, "2026-10-02"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{KeyRuns, KeyRouter, "verifier_phase_fail", KeyReviewRuns, KeyReopens} {
		if rowN(t, rep, key) != 0 {
			t.Errorf("%s != 0", key)
		}
	}
	for _, n := range []string{"phase_actuals is absent", "route_decisions is absent", "verification_runs is absent", "phase_reopens is absent"} {
		if !hasNote(rep, n) {
			t.Errorf("note %q missing: %v", n, rep.Notes)
		}
	}
}

func TestBuildPhaseReviewsTable(t *testing.T) {
	f := newFixture(t)
	// The real table (migration 0106) carries many NOT NULL columns; the report
	// only reads started_at, so a minimal stand-in with that column is enough.
	exec1(t, f.db, `DROP TABLE IF EXISTS phase_reviews`)
	exec1(t, f.db, `CREATE TABLE phase_reviews (id INTEGER PRIMARY KEY, started_at TEXT NOT NULL)`)
	exec1(t, f.db, `INSERT INTO phase_reviews (started_at) VALUES ('2026-10-01T01:00:00Z'), ('2026-11-01T01:00:00Z')`)
	rep, err := Build(f.db, day(t, "2026-10-01"), day(t, "2026-10-02"))
	if err != nil {
		t.Fatal(err)
	}
	if rowN(t, rep, KeyReviewRuns) != 1 {
		t.Errorf("review runs = %d", rowN(t, rep, KeyReviewRuns))
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		text         string
		land, manual bool
	}{
		{"open the PR", true, false},
		{"gh pr create", true, false},
		{"Push the branch", true, false},
		{"pushed already", false, false},
		{"merge to main", true, false},
		{"reprocess", false, false},
		{"перевірити вручну", false, true},
		{"деплой на прод", false, true},
		{"продукт", false, false},
		{"check it manually in the Console", false, true},
		{"production rollout", false, true},
	}
	for _, c := range cases {
		land, man := classify([]string{c.text})
		if land != c.land || man != c.manual {
			t.Errorf("classify(%q) = %v/%v, want %v/%v", c.text, land, man, c.land, c.manual)
		}
	}
}

func TestVerdictClass(t *testing.T) {
	if got := verdictClass("  tests: 3 failing"); got != "tests" {
		t.Errorf("got %q", got)
	}
	if got := verdictClass(strings.Repeat("x", 80)); len([]rune(got)) != 61 {
		t.Errorf("long class not capped: %q", got)
	}
}

// TestVerifierClassesInconclusiveOnly: fail/error phase verdicts count toward
// verifier_phase_<status> but their detail classes are not tallied — only an
// inconclusive verdict's class is.
func TestVerifierClassesInconclusiveOnly(t *testing.T) {
	f := newFixture(t)
	exec1(t, f.db, `INSERT INTO verification_runs (target_key, status, detail, started_at) VALUES
		('phase:1', 'fail', '- **Nothing new on the branch:** x', '2026-10-01T00:00:00Z'),
		('phase:2', 'error', 'boom: y', '2026-10-01T00:00:00Z'),
		('phase:3', 'inconclusive', 'could-not-conclude: z', '2026-10-01T00:00:00Z')`)
	lo, hi := parseWin(t, "2026-10-01", "2026-10-01")
	rep, err := Build(f.db, lo, hi)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"verifier_phase_fail": 1, "verifier_phase_error": 1, "verifier_phase_inconclusive": 1,
		"verifier_class:could-not-conclude": 1,
	}
	for key, n := range want {
		if got := rowN(t, rep, key); got != n {
			t.Errorf("%s = %d, want %d", key, got, n)
		}
	}
	var classKeys []string
	for _, row := range rep.Rows {
		if strings.HasPrefix(row.Key, "verifier_class:") {
			classKeys = append(classKeys, row.Key)
		}
	}
	if len(classKeys) != 1 || classKeys[0] != "verifier_class:could-not-conclude" {
		t.Errorf("verifier_class rows = %v, want only verifier_class:could-not-conclude", classKeys)
	}
}

func TestRender(t *testing.T) {
	cost := 1.25
	rep := Report{From: "a", To: "b", Rows: []Row{
		{Key: "runs", Label: "phase runs", N: 3},
		{Key: "noop_cost", Label: "noop cost", N: 1, CostUSD: &cost},
		{Key: "noop_push_pr", Label: "noop · push", N: 2, Estimated: true},
	}, FallbackRows: Fallback{N: 2, ByOutcome: map[string]int{"noop": 1, "completed": 1}}, Notes: []string{"hello"}}
	var buf bytes.Buffer
	if err := Render(&buf, rep, false); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"phase runs        3", "$1.25", "(est.)", "fallback (no actuals row): 2 — completed 1, noop 1", "note: hello"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
	buf.Reset()
	if err := Render(&buf, rep, true); err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil || len(back.Rows) != 3 || back.FallbackRows.N != 2 {
		t.Errorf("json round trip: %v %+v", err, back)
	}
}

func hasNote(r Report, sub string) bool {
	for _, n := range r.Notes {
		if strings.Contains(n, sub) {
			return true
		}
	}
	return false
}

// --- Disagreement signals (review-independence plan, phase 3) ---

// addReview inserts one phase-scope phase_reviews row (finished when it started).
func addReview(t *testing.T, db *sql.DB, phaseID int64, runUUID, tree, verdict, findings string, fixRound int, at string) {
	t.Helper()
	exec1(t, db, `INSERT INTO phase_reviews (scope, phase_id, workspace_task_id, run_session_uuid, tree_after,
		verdict, findings, fix_round, started_at, finished_at) VALUES ('phase', ?, '1', ?, ?, ?, ?, ?, ?, ?)`,
		phaseID, runUUID, tree, verdict, findings, fixRound, at, at)
}

// addVerify inserts one verification_runs row (finished when it started).
func addVerify(t *testing.T, db *sql.DB, target, tree, status, detail, at string) {
	t.Helper()
	exec1(t, db, `INSERT INTO verification_runs (target_key, tree_hash, status, detail, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?)`, target, tree, status, detail, at, at)
}

func addReopen(t *testing.T, db *sql.DB, phaseID int64, at string) {
	t.Helper()
	exec1(t, db, `INSERT INTO phase_reopens (phase_id, workspace_task_id, doc_path, reason, caught_by, created_at)
		VALUES (?, '1', '/d', 'r', 'operator', ?)`, phaseID, at)
}

// reviewBlock is a fenced `kind: review` block as the daemon stores it.
func reviewBlock(body string) string {
	return "```yaml\nkind: review\nround: 1\nverdict: PASS\n" + body + "```\n"
}

// disagreementKeys are the rows this phase adds, in report order.
var disagreementKeys = []string{
	KeyReviewFirst, KeyReviewFirstFail, KeyReviewFirstPass, KeyReviewFirstPassClean, KeyReviewFirstInconclusive,
	KeyGatesPaired, KeyGatesAgreePass, KeyGatesAgreeFail, KeyGatesReviewPassVerFail, KeyGatesReviewFailVerPass,
	KeyReopensAfterBothPass, KeyReopensAfterOnePass,
}

func wantRows(t *testing.T, rep Report, want map[string]int) {
	t.Helper()
	for key, n := range want {
		if got := rowN(t, rep, key); got != n {
			t.Errorf("%s = %d, want %d", key, got, n)
		}
	}
}

func buildDay(t *testing.T, db *sql.DB, d string) Report {
	t.Helper()
	lo, hi := parseWin(t, d, d)
	rep, err := Build(db, lo, hi)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// TestBuildFirstReviews: the first review of each run, by verdict; a manual
// repeat, the round-2 review after a fix re-run, a plan review and a review
// whose run was first reviewed before the window are not first reviews.
func TestBuildFirstReviews(t *testing.T) {
	f := newFixture(t)
	const at = "2026-10-01T01:00:00Z"
	// p1 / r1: the first review fails; the operator's repeat passes (same pair).
	addReview(t, f.db, 1, "r1", "t1", "fail", "prose", 0, at)
	addReview(t, f.db, 1, "r1", "t1", "pass", reviewBlock("findings: []\n"), 0, "2026-10-01T02:00:00Z")
	// p1 / r2: the fix re-run's round-2 review — its own session, fix_round 1.
	addReview(t, f.db, 1, "r2", "t1b", "pass", reviewBlock("findings: []\n"), 1, "2026-10-01T03:00:00Z")
	// Passes: clean, with a finding, with drift only, and with no readable block.
	addReview(t, f.db, 2, "s1", "t2", "pass", reviewBlock("findings: []\ndrift: []\n"), 0, at)
	addReview(t, f.db, 3, "s2", "t3", "pass", reviewBlock("findings:\n  - {id: R1-1, type: quality, file: a.go, note: n}\n"), 0, at)
	addReview(t, f.db, 4, "s3", "t4", "pass", reviewBlock("drift:\n  - {criterion: c, file: b.go, note: n}\n"), 0, at)
	addReview(t, f.db, 5, "s4", "t5", "pass", "VERDICT: PASS — no block", 0, at)
	addReview(t, f.db, 6, "s5", "t6", "inconclusive", "", 0, at)
	// p7: first reviewed the day before the window; the in-window repeat is not first.
	addReview(t, f.db, 7, "s6", "t7", "fail", "", 0, "2026-09-30T23:00:00Z")
	addReview(t, f.db, 7, "s6", "t7", "pass", reviewBlock(""), 0, at)
	// A plan review is not a run's review.
	exec1(t, f.db, `INSERT INTO phase_reviews (scope, workspace_task_id, verdict, started_at) VALUES ('plan', '1', 'fail', ?)`, at)

	rep := buildDay(t, f.db, "2026-10-01")
	wantRows(t, rep, map[string]int{
		KeyReviewFirst: 6, KeyReviewFirstFail: 1, KeyReviewFirstPass: 4,
		KeyReviewFirstPassClean: 1, KeyReviewFirstInconclusive: 1,
	})
	if !hasNote(rep, "1 first-review pass(es) carry no readable review block") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// TestBuildGatePairs: the reviewer's and the verifier's last pass/fail verdict
// on the same tree; a cache row, a dirty-tree review, another target's verdict
// and a verification outside the window give no pair.
func TestBuildGatePairs(t *testing.T) {
	f := newFixture(t)
	const at = "2026-10-01T01:00:00Z"
	// p1: review pass, verifier fail — and a later inconclusive review that does not count.
	addReview(t, f.db, 1, "r1", "T1", "pass", "", 0, at)
	addReview(t, f.db, 1, "r1", "T1", "inconclusive", "", 0, "2026-10-01T04:00:00Z")
	addVerify(t, f.db, "phase:1", "T1", "fail", "tests: 1 failing", at)
	// p2: both pass; the verifier's earlier fail on the same tree is superseded.
	addReview(t, f.db, 2, "r2", "T2", "pass", "", 0, at)
	addVerify(t, f.db, "phase:2", "T2", "fail", "x", "2026-10-01T00:30:00Z")
	addVerify(t, f.db, "phase:2", "T2", "pass", "ok", at)
	// p3: review fail, verifier pass.
	addReview(t, f.db, 3, "r3", "T3", "fail", "", 0, at)
	addVerify(t, f.db, "phase:3", "T3", "pass", "ok", at)
	// p4: both fail.
	addReview(t, f.db, 4, "r4", "T4", "fail", "", 0, at)
	addVerify(t, f.db, "phase:4", "T4", "fail", "x", at)
	// p5: the only verifier row is a cache hit.
	addReview(t, f.db, 5, "r5", "T5", "pass", "", 0, at)
	addVerify(t, f.db, "phase:5", "T5", "pass", "cache", at)
	// p6: the review ran on a dirty tree.
	addReview(t, f.db, 6, "r6", "T6+dirty:0123456789abcdef", "pass", "", 0, at)
	addVerify(t, f.db, "phase:6", "T6", "pass", "ok", at)
	// p7: the verdict on T7 belongs to another phase.
	addReview(t, f.db, 7, "r7", "T7", "pass", "", 0, at)
	addVerify(t, f.db, "phase:8", "T7", "pass", "ok", at)
	// p9: the verification ran the day after the window.
	addReview(t, f.db, 9, "r9", "T9", "pass", "", 0, at)
	addVerify(t, f.db, "phase:9", "T9", "fail", "x", "2026-10-02T00:00:00Z")

	rep := buildDay(t, f.db, "2026-10-01")
	wantRows(t, rep, map[string]int{
		KeyGatesPaired: 4, KeyGatesAgreePass: 1, KeyGatesAgreeFail: 1,
		KeyGatesReviewPassVerFail: 1, KeyGatesReviewFailVerPass: 1,
	})
	if !hasNote(rep, "1 review(s) ran on a dirty tree and cannot be paired") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// TestBuildReopensAfterGates: each reopen against the phase's last review and
// verifier verdict before it, compared as parsed instants.
func TestBuildReopensAfterGates(t *testing.T) {
	f := newFixture(t)
	const reopen = "2026-10-01T10:00:00Z"
	// p1: both gates passed (one stamp with milliseconds, one without).
	addReview(t, f.db, 1, "r1", "T1", "pass", "", 0, "2026-10-01T01:00:00.500Z")
	addVerify(t, f.db, "phase:1", "T1", "pass", "ok", "2026-10-01T01:00:01Z")
	addReopen(t, f.db, 1, reopen)
	// p2: only the verifier ran, and passed.
	addVerify(t, f.db, "phase:2", "T2", "pass", "ok", "2026-10-01T01:00:00Z")
	addReopen(t, f.db, 2, reopen)
	// p3: only the review ran, and passed.
	addReview(t, f.db, 3, "r3", "T3", "pass", "", 0, "2026-10-01T01:00:00Z")
	addReopen(t, f.db, 3, reopen)
	// p4: review passed, verifier failed — neither row.
	addReview(t, f.db, 4, "r4", "T4", "pass", "", 0, "2026-10-01T01:00:00Z")
	addVerify(t, f.db, "phase:4", "T4", "fail", "x", "2026-10-01T01:00:00Z")
	addReopen(t, f.db, 4, reopen)
	// p5: no gate history at all.
	addReopen(t, f.db, 5, reopen)
	// p6: the review finished half a second AFTER the reopen. As text
	// "…10:00:00.500Z" sorts before "…10:00:00Z"; parsed it is later.
	addReview(t, f.db, 6, "r6", "T6", "pass", "", 0, "2026-10-01T10:00:00.500Z")
	addVerify(t, f.db, "phase:6", "T6", "pass", "ok", "2026-10-01T01:00:00Z")
	addReopen(t, f.db, 6, reopen)
	// p7: the verifier's last verdict before the reopen is a pass; one after it is not.
	addVerify(t, f.db, "phase:7", "T7", "fail", "x", "2026-10-01T00:00:00Z")
	addVerify(t, f.db, "phase:7", "T7", "pass", "ok", "2026-10-01T02:00:00Z")
	addVerify(t, f.db, "phase:7", "T7", "fail", "x", "2026-10-01T11:00:00Z")
	addReopen(t, f.db, 7, reopen)
	// A reopen outside the window does not count.
	addReview(t, f.db, 8, "r8", "T8", "pass", "", 0, "2026-09-01T00:00:00Z")
	addVerify(t, f.db, "phase:8", "T8", "pass", "ok", "2026-09-01T00:00:00Z")
	addReopen(t, f.db, 8, "2026-10-02T00:00:00Z")

	rep := buildDay(t, f.db, "2026-10-01")
	wantRows(t, rep, map[string]int{KeyReopensAfterBothPass: 1, KeyReopensAfterOnePass: 4, KeyReopens: 7})
	if !hasNote(rep, "1 reopen(s) have no review or verifier record before them") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// TestBuildDisagreementEmptyWindow: a window with nothing in it reads zero on
// every new row, without notes about absent tables.
func TestBuildDisagreementEmptyWindow(t *testing.T) {
	f := newFixture(t)
	addReview(t, f.db, 1, "r1", "T1", "pass", "", 0, "2026-09-01T00:00:00Z")
	addVerify(t, f.db, "phase:1", "T1", "fail", "x", "2026-09-01T00:00:00Z")
	addReopen(t, f.db, 1, "2026-09-02T00:00:00Z")
	rep := buildDay(t, f.db, "2026-10-01")
	for _, key := range disagreementKeys {
		if got := rowN(t, rep, key); got != 0 {
			t.Errorf("%s = %d, want 0", key, got)
		}
	}
	if hasNote(rep, "absent") {
		t.Errorf("unexpected absent-table note: %v", rep.Notes)
	}
}

// TestBuildDisagreementWithoutPhaseReviews: a store without phase_reviews (or
// with a stand-in lacking its columns) reads zero on the review rows, says so,
// and still weighs a reopen against the verifier alone.
func TestBuildDisagreementWithoutPhaseReviews(t *testing.T) {
	for name, setup := range map[string]string{
		"absent":   `DROP TABLE IF EXISTS phase_reviews`,
		"stand-in": `CREATE TABLE phase_reviews (id INTEGER PRIMARY KEY, started_at TEXT NOT NULL)`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			exec1(t, f.db, `DROP TABLE IF EXISTS phase_reviews`)
			if name == "stand-in" {
				exec1(t, f.db, setup)
				exec1(t, f.db, `INSERT INTO phase_reviews (started_at) VALUES ('2026-10-01T01:00:00Z')`)
			}
			addVerify(t, f.db, "phase:1", "T1", "pass", "ok", "2026-10-01T01:00:00Z")
			addReopen(t, f.db, 1, "2026-10-01T05:00:00Z")
			rep := buildDay(t, f.db, "2026-10-01")
			wantRows(t, rep, map[string]int{
				KeyReviewFirst: 0, KeyReviewFirstPass: 0, KeyGatesPaired: 0,
				KeyReopensAfterBothPass: 0, KeyReopensAfterOnePass: 1,
			})
			for _, n := range []string{"first-review rows read 0", "same-tree pairs read 0", "reopens after gates see the verifier only"} {
				if !hasNote(rep, n) {
					t.Errorf("note %q missing: %v", n, rep.Notes)
				}
			}
		})
	}
}

// TestBuildDisagreementOnOldSchema: with none of the source tables every new
// row is still present, at zero.
func TestBuildDisagreementOnOldSchema(t *testing.T) {
	db := openDB(t)
	for _, tbl := range []string{"phase_reopens", "phase_reviews", "verification_cache", "verification_runs"} {
		exec1(t, db, `DROP TABLE IF EXISTS `+tbl)
	}
	rep := buildDay(t, db, "2026-10-01")
	for _, key := range disagreementKeys {
		if got := rowN(t, rep, key); got != 0 {
			t.Errorf("%s = %d, want 0", key, got)
		}
	}
	if !hasNote(rep, "phase_reopens is absent: reopens after gates read 0") {
		t.Errorf("notes = %v", rep.Notes)
	}
}

// TestBuildKeyOrder: the rows that existed before the disagreement signals keep
// their keys and order; the new rows follow them, in order.
func TestBuildKeyOrder(t *testing.T) {
	f := newFixture(t)
	rep := buildDay(t, f.db, "2026-10-01")
	existing := []string{
		KeyRuns, KeyCompleted, KeyPartial, KeyNoop, KeyFailed,
		KeyNoopPushPR, KeyNoopManual, KeyNoopUnexplained, KeyNoopRepeat, KeyNoopAfterNoop, KeyNoopCost,
		KeyRouter, KeyRouterApplied, KeyRouterDivergent,
		"verifier_phase_pass", "verifier_phase_fail", "verifier_phase_inconclusive", "verifier_phase_error",
		"verifier_all_pass", "verifier_all_fail", "verifier_all_inconclusive", "verifier_all_error",
		KeyReviewRuns, KeyReopens, "reopens_verifier", "reopens_review", "reopens_operator", "reopens_none",
	}
	want := append(append([]string{}, existing...), disagreementKeys...)
	got := make([]string, 0, len(rep.Rows))
	for _, r := range rep.Rows {
		got = append(got, r.Key)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("keys =\n%v\nwant\n%v", got, want)
	}
}

// TestRenderDisagreementRows: the text and JSON renderings carry the new rows.
func TestRenderDisagreementRows(t *testing.T) {
	f := newFixture(t)
	addReview(t, f.db, 1, "r1", "T1", "pass", reviewBlock("findings: []\n"), 0, "2026-10-01T01:00:00Z")
	addVerify(t, f.db, "phase:1", "T1", "fail", "x", "2026-10-01T02:00:00Z")
	rep := buildDay(t, f.db, "2026-10-01")
	var buf bytes.Buffer
	if err := Render(&buf, rep, false); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"first reviews of a run", "first reviews · pass with no findings", "first reviews · inconclusive",
		"review + verifier on the same tree", "same tree · review pass, verifier fail", "same tree · both fail",
		"reopened · after review and verifier both passed", "reopened · after the only gate that ran passed",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
	buf.Reset()
	if err := Render(&buf, rep, true); err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(buf.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	for _, key := range disagreementKeys {
		if _, ok := back.Row(key); !ok {
			t.Errorf("json missing row %q", key)
		}
	}
	if row, _ := back.Row(KeyGatesReviewPassVerFail); row.N != 1 {
		t.Errorf("%s = %d, want 1", KeyGatesReviewPassVerFail, row.N)
	}
}
