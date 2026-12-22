package phaserun

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/route"
)

// The phaserun ladders in active mode (plan phase 4), first non-empty wins:
//
//	model   request → doc **Model:** → ROUTE → SWARMERY_PHASERUN_MODEL → planning.DefaultModel
//	effort  request → doc **Effort:** → ROUTE → SWARMERY_PHASERUN_EFFORT → DefaultEffort
//
// The fixture's phase 1 has no prior forecast, so the default policy scores it
// 10 (file scope unknown) ⇒ tier S ⇒ haiku / low. Both values differ from every
// other rung's, so each assertion names exactly one rung.

// quietKnobs clears every env knob the phaserun spawn depends on.
func quietKnobs(t *testing.T) {
	t.Helper()
	for _, k := range []string{modelEnv, effortEnv, claudeflags.EffortEnv, permEnv, claudeflags.ModeEnv, timeoutEnv, route.EnvPolicy} {
		t.Setenv(k, "")
	}
}

// startPhase runs phase 1 of a fresh fixture in mode; prep edits the fixture
// first. It returns the runner (every spec it saw) and the db.
func startPhase(t *testing.T, mode, model, effort string, prep func(db *sql.DB, p1 int64)) (*stubRunner, *sql.DB) {
	t.Helper()
	t.Setenv(routeModeEnv, mode)
	db, _, p1, _ := fixture(t)
	if prep != nil {
		prep(db, p1)
	}
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, model, effort); err != nil {
		t.Fatalf("mode=%s Start: %v", mode, err)
	}
	return r, db
}

func withDocModel(t *testing.T, model string) func(db *sql.DB, p1 int64) {
	return func(db *sql.DB, p1 int64) {
		mustExec(t, db, `UPDATE epic_phases SET doc_model=? WHERE id=?`, model, p1)
	}
}

func withDocEffort(t *testing.T, effort string) func(db *sql.DB, p1 int64) {
	return func(db *sql.DB, p1 int64) {
		mustWriteDoc(t, phaseDocPath(t, db, p1), "# Phase 1 — Schema\n\n**Effort:** "+effort+"\n\n- [ ] a\n- [ ] b\n")
	}
}

type routeRow struct {
	mode, wonRung, usedModel, usedEffort, tier, pickModel string
	applied                                               int
}

func readRouteRow(t *testing.T, db *sql.DB) routeRow {
	t.Helper()
	var r routeRow
	if err := db.QueryRow(`SELECT mode, applied, won_rung, used_model, used_effort, tier, pick_model
		FROM route_decisions`).Scan(&r.mode, &r.applied, &r.wonRung, &r.usedModel, &r.usedEffort,
		&r.tier, &r.pickModel); err != nil {
		t.Fatalf("read route row: %v", err)
	}
	return r
}

// ── ladders, unit ──

func TestRouteActive_ResolveModelLadder(t *testing.T) {
	quietKnobs(t)
	const routed = route.ModelHaiku
	cases := []struct {
		name, choice, doc, routed, env, want string
	}{
		{"request beats doc and route", "sonnet", "fable", routed, "env-model", planning.Models["sonnet"]},
		{"doc beats route", "", "fable", routed, "env-model", planning.Models["fable"]},
		{"route beats env", "", "", routed, "env-model", routed},
		{"env when no route", "", "", "", "env-model", "env-model"},
		{"default last", "", "", "", "", planning.DefaultModel},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(modelEnv, tc.env)
			got, err := resolveModel(tc.choice, tc.doc, "/plan/phase-1.md", tc.routed)
			if err != nil || got != tc.want {
				t.Errorf("resolveModel = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	// A bad doc model still fails loudly — a route pick never papers over it.
	if _, err := resolveModel("", "gpt-9", "/plan/phase-1.md", routed); !errors.As(err, new(*DocModelError)) {
		t.Errorf("bad doc model with a route pick: err = %v, want *DocModelError", err)
	}
}

func TestRouteActive_ResolveEffortLadder(t *testing.T) {
	quietKnobs(t)
	doc := "# P\n\n**Effort:** high\n"
	none := "# P\n\nnothing\n"
	cases := []struct {
		name, choice, doc, routed, env, want string
	}{
		{"request beats doc and route", "max", doc, "low", "xhigh", "max"},
		{"doc beats route", "", doc, "low", "xhigh", "high"},
		{"route beats env", "", none, "low", "xhigh", "low"},
		{"env when no route", "", none, "", "xhigh", "xhigh"},
		{"default last", "", none, "", "", DefaultEffort},
		{"unusable route falls through", "", none, "ludicrous", "xhigh", "xhigh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(effortEnv, tc.env)
			got, err := resolveEffort(tc.choice, tc.doc, "/plan/phase-1.md", tc.routed)
			if err != nil || got != tc.want {
				t.Errorf("resolveEffort = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// ── ladders, through Start ──

func TestRouteActive_ModelLadderThroughStart(t *testing.T) {
	quietKnobs(t)
	t.Setenv(modelEnv, "claude-env-pinned")
	for _, tc := range []struct {
		name, request string
		prep          func(db *sql.DB, p1 int64)
		want, rung    string
	}{
		{"request", "sonnet", withDocModel(t, "fable"), planning.Models["sonnet"], route.RungRequest},
		{"doc", "", withDocModel(t, "fable"), planning.Models["fable"], route.RungDoc},
		{"route over env", "", nil, route.ModelHaiku, route.RungRoute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, db := startPhase(t, "active", tc.request, "", tc.prep)
			if got := r.firstSpec().Model; got != tc.want {
				t.Errorf("model = %q, want %q", got, tc.want)
			}
			if row := readRouteRow(t, db); row.wonRung != tc.rung || row.usedModel != tc.want || row.mode != "active" {
				t.Errorf("row = %+v, want won_rung=%s used_model=%s mode=active", row, tc.rung, tc.want)
			}
		})
	}
	// Off: the env knob is back on top of the default, exactly as before.
	r, _ := startPhase(t, "off", "", "", nil)
	if got := r.firstSpec().Model; got != "claude-env-pinned" {
		t.Errorf("off model = %q, want the env knob", got)
	}
}

func TestRouteActive_EffortLadderThroughStart(t *testing.T) {
	quietKnobs(t)
	t.Setenv(effortEnv, "xhigh")
	for _, tc := range []struct {
		name, request string
		prep          func(db *sql.DB, p1 int64)
		want          string
	}{
		{"request", "max", withDocEffort(t, "high"), "max"},
		{"doc", "", withDocEffort(t, "high"), "high"},
		{"route over env", "", nil, "low"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := startPhase(t, "active", "", tc.request, tc.prep)
			if got := r.firstSpec().Effort; got != tc.want {
				t.Errorf("effort = %q, want %q", got, tc.want)
			}
		})
	}
	r, _ := startPhase(t, "off", "", "", nil)
	if got := r.firstSpec().Effort; got != "xhigh" {
		t.Errorf("off effort = %q, want the env knob", got)
	}
}

// applied is true only when the router's model ran (won_rung = route): a route
// effort under a request-pinned model is not an applied route.
func TestRouteActive_AppliedAndWonRung(t *testing.T) {
	quietKnobs(t)
	for _, tc := range []struct {
		name, model, effort string
		applied             int
		rung                string
	}{
		{"router owns both", "", "", 1, route.RungRoute},
		{"request model, route effort", "sonnet", "", 0, route.RungRequest},
		{"route model, request effort", "", "max", 1, route.RungRoute},
		{"request owns both", "sonnet", "max", 0, route.RungRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, db := startPhase(t, "active", tc.model, tc.effort, nil)
			row := readRouteRow(t, db)
			if row.mode != "active" || row.applied != tc.applied || row.wonRung != tc.rung {
				t.Errorf("row = %+v, want active applied=%d won_rung=%s", row, tc.applied, tc.rung)
			}
		})
	}
	// Shadow is untouched: applied=0, never the route rung.
	_, db := startPhase(t, "shadow", "", "", nil)
	if row := readRouteRow(t, db); row.mode != "shadow" || row.applied != 0 || row.wonRung == route.RungRoute {
		t.Errorf("shadow row = %+v", row)
	}
}

// A continuation is a resume of the same run: it must carry the route's model
// and effort, not re-walk the ladders (it copies the whole spec).
func TestRouteActive_ContinuationKeepsRoutePicks(t *testing.T) {
	quietKnobs(t)
	t.Setenv(routeModeEnv, "active")
	db, _, p1, _ := fixture(t)
	doc := phaseDocPath(t, db, p1)
	r := &stubRunner{}
	r.runFn = func(spec RunSpec) (*Run, error) {
		if spec.Resume {
			mustWriteDoc(t, doc, "# Phase 1 — Schema\n\n- [x] a\n- [x] b\n")
			seedTranscript(t, db, spec.SessionUUID, "Finished.\n\nPHASE DONE")
			return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
		}
		mustWriteDoc(t, doc, "# Phase 1 — Schema\n\n- [x] a\n- [ ] b\n")
		seedTranscript(t, db, spec.SessionUUID, "Did the first one. Shall I continue?")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if n := r.specCount(); n != 2 {
		t.Fatalf("spawned %d times, want original + one continuation", n)
	}
	first, cont := r.firstSpec(), r.lastSpec()
	if !cont.Resume || first.Model != route.ModelHaiku || first.Effort != "low" ||
		cont.Model != first.Model || cont.Effort != first.Effort {
		t.Errorf("first %s/%s, continuation %s/%s (resume=%v), want haiku/low on both",
			first.Model, first.Effort, cont.Model, cont.Effort, cont.Resume)
	}
}

// ── haiku ──

func TestRouteHaiku(t *testing.T) {
	quietKnobs(t)
	r, db := startPhase(t, "active", "", "", nil)
	sp := r.firstSpec()
	if sp.Model != route.ModelHaiku {
		t.Fatalf("S-tier spawn model = %q, want the full haiku ID %q (and no ErrUnknownModel)", sp.Model, route.ModelHaiku)
	}
	if a := argvOf(sp); !strings.Contains(strings.Join(a, " "), "--model "+route.ModelHaiku+" --effort low") {
		t.Errorf("argv = %q", a[2:])
	}
	row := readRouteRow(t, db)
	if row.tier != route.TierS || row.pickModel != "haiku" || row.usedModel != route.ModelHaiku {
		t.Errorf("row = %+v, want tier S, pick haiku (alias), used %s", row, route.ModelHaiku)
	}
}

// ── off golden ──

// TestRouteOffGolden pins mode=off to the argv phaserun produced BEFORE the
// router existed (captured from eec509c0 with startOnce's fixture): the whole
// argv — prompt included — hashed, plus the flag tail spelled out.
func TestRouteOffGolden(t *testing.T) {
	quietKnobs(t)
	// Re-pinned when the prompt gained the [LAND]/[MANUAL] bullet (phase-run
	// outcomes plan, phase 3): the hash covers the prompt, the flag tail is unchanged.
	//
	// Re-pinned again when the prompt moved last, after `--` (daemon API
	// hardening): golden is today's argv, captured from this test's own builder
	// output; legacyGolden is the previous pin, which the argv put back into the
	// old `-p <prompt> --session-id …` order must still match — proof that the
	// move changed the prompt's position and nothing else.
	//
	// Both re-pinned when the prompt gained the D-n/SC-n citation bullet
	// (verify-not-trust phase 12): the prompt text changed, the flag tail did not.
	//
	// And again when the prompt gained the four stop-shape bullets (finish then
	// stop, no prose questions, paid calls, red base): prompt text only.
	//
	// And again when a doc without a guard gained the stop block's shape: prompt
	// text only.
	//
	// And again when DefaultEffort became medium: the flag tail only.
	const golden = "15c3724d0447aa78c1f0b1752c78de02bd128252b60079ecffde85898b99d4b3"
	const legacyGolden = "f1331d8e754953a956c9f37822e0c716bf57eb86e56c996036f5f98acc65bd0d"
	wantTail := []string{"--session-id", "uuid-1", "--model", "claude-opus-5-5", "--effort", "medium"}
	specs, db, _ := startOnce(t, "off", "", "")
	if len(specs) != 1 {
		t.Fatalf("spawned %d times, want 1", len(specs))
	}
	a := argvOf(specs[0])
	n := len(a)
	if n < 3 || a[0] != "-p" || a[n-2] != "--" {
		t.Fatalf("off argv %q is not `-p … -- <prompt>`", a)
	}
	flags := a[1 : n-2]
	sum := sha256.Sum256([]byte(strings.Join(a, "\x00")))
	if got := hex.EncodeToString(sum[:]); got != golden {
		t.Errorf("off argv drifted from the pre-router golden: sha %s, flags %q", got, flags)
	}
	legacy := append([]string{"-p", a[n-1]}, flags...)
	legacySum := sha256.Sum256([]byte(strings.Join(legacy, "\x00")))
	if got := hex.EncodeToString(legacySum[:]); got != legacyGolden {
		t.Errorf("off argv in the old prompt order no longer matches the previous pin: sha %s", got)
	}
	if strings.Join(flags, " ") != strings.Join(wantTail, " ") {
		t.Errorf("off flags = %q, want %q", flags, wantTail)
	}
	if n := routeRowCount(t, db); n != 0 {
		t.Errorf("off wrote %d route rows", n)
	}
}
