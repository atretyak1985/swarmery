# Phase 2 — Surfacing: daemon hook + advisor R8 + first-pass API + Retro chips

**Repo:** `swarmery` · **Area:** `tools/swarmery` (Go + web) · **Branch:** `feat/trajeval-surfacing` · **Depends on:** Phase 1 · **Estimate:** ~0.5–1 day

## Objective

Make Phase 1's scores visible: run `trajeval.Compute` on the daemon tick, emit advisor **R8** anti-pattern findings (notification-only), expose per-agent first-pass rate over the API, and render trajectory chips in Retro.

## Design

- **Daemon hook:** call `trajeval.Compute(db, now)` immediately before each `advisor.Run(db, now)` call site — no new loop.
- **R8:** a new rule following the R7 template in `internal/advisor/rules.go`; one finding per (agent, anti-pattern kind) whose count exceeds a floor in the trailing window. Notification only (advisor findings never hard-block).
- **API:** `GET /api/analytics/first-pass` → `[{agent, sessions, firstPass, rate}]`.
- **Web:** a first-pass tile in Analytics + trajectory chips in the Retro scorecard.

## Copy-paste agent prompt

> **Repo:** `/Volumes/Work/swarmery/tools/swarmery` — branch `feat/trajeval-surfacing` off `feat/trajeval-core` (needs Phase 1 merged or rebased in).
> **Read first:** `internal/advisor/rules.go` (R7 rule shape + `finding` struct + the rule slice inside `Run`), `internal/advisor/advisor.go` (`Run` signature, `upsert`), `cmd/swarmery/main.go:855` and `internal/api/retro.go:1270` (the two `advisor.Run` call sites), `internal/api/analytics.go` (`breakdownTurns` + handler-registration pattern), `web/` Analytics + Retro pages.
> **Do the tasks in order, TDD-first.** Report back: `go test ./internal/advisor/... ./internal/api/...` output, and a screenshot or curl of `/api/analytics/first-pass`.

---

### Task 1: Daemon + manual hook for `Compute`

**Files:**
- Modify: `cmd/swarmery/main.go:855` (before `advisor.Run`)
- Modify: `internal/api/retro.go:1270` (before `advisor.Run`)

- [ ] **Step 1: Add the call at the daemon tick** — insert immediately above `stats, err := advisor.Run(db, time.Now())` in `main.go`:

```go
			if err := trajeval.Compute(db, time.Now()); err != nil {
				log.Printf("trajeval.Compute: %v", err)
			}
			stats, err := advisor.Run(db, time.Now())
```

Add the import `"github.com/atretyak1985/swarmery/tools/swarmery/internal/trajeval"`.

- [ ] **Step 2: Add the call at the manual retro trigger** — same insertion above `advisor.Run(h.DB, time.Now())` in `retro.go` (best-effort; log on error).

- [ ] **Step 3: Build + vet**

Run: `cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go build ./cmd/swarmery`
Expected: no error.

- [ ] **Step 4: Commit**

```bash
git add cmd/swarmery/main.go internal/api/retro.go
git commit -m "feat(swarmery): compute trajectory scores on the advisor tick"
```

---

### Task 2: Advisor rule **R8** (TDD)

**Files:**
- Modify: `internal/advisor/rules.go` (add `r8TrajectoryAntiPatterns` + register in the `Run` rule slice)
- Modify: `internal/advisor/advisor_test.go` (add R8 test)

- [ ] **Step 1: Write the failing test** — seed a `trajectory_findings` row above the floor and assert R8 proposes a finding:

```go
func TestR8FlagsRecurringAntiPattern(t *testing.T) {
	db := openAdvisorTestDB(t) // reuse this file's existing test-DB helper
	// R8 reads only trajectory_* — no sessions/turns rows needed. (session_id
	// on trajectory_scores has a FK to sessions; if the test DB enforces FKs,
	// insert a minimal projects+sessions row first, matching 0001_init cols.)
	mustExec(t, db, `INSERT INTO trajectory_scores(id, session_id, agent, first_pass, computed_at)
	                 VALUES (1,1,'implementation-agent',1,'2026-07-25T00:00:00Z')`)
	for i := 0; i < R8MinHits; i++ {
		mustExec(t, db, `INSERT INTO trajectory_findings(score_id, kind, severity, evidence_turn_ids)
		                 VALUES (1,'verify-skip','warn','[1]')`)
	}
	win := window{From: "2026-07-01T00:00:00Z", To: "2026-08-01T00:00:00Z"}
	got, err := r8TrajectoryAntiPatterns(db, win)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].rule != "R8" {
		t.Fatalf("expected an R8 finding, got %+v", got)
	}
	if got[0].target != "implementation-agent" {
		t.Errorf("target = %q, want implementation-agent", got[0].target)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/advisor/ -run TestR8 -v`
Expected: FAIL — `undefined: r8TrajectoryAntiPatterns` / `undefined: R8MinHits`.

- [ ] **Step 3: Implement** (add near R7 in `rules.go`; mirror R7's `finding` construction):

```go
// R8MinHits is the anti-pattern count within the window that makes R8 fire.
const R8MinHits = 3

// r8TrajectoryAntiPatterns proposes a review when one agent accumulates
// R8MinHits+ trajectory anti-patterns of the same kind in-window. Notification
// only — advisor findings never block a merge.
func r8TrajectoryAntiPatterns(db *sql.DB, win window) ([]finding, error) {
	rows, err := db.Query(`
		SELECT s.agent, f.kind, COUNT(*)
		FROM trajectory_findings f
		JOIN trajectory_scores s ON s.id = f.score_id
		WHERE s.computed_at >= ? AND s.computed_at < ?
		GROUP BY s.agent, f.kind
		HAVING COUNT(*) >= ?
		ORDER BY s.agent, f.kind`, win.From, win.To, R8MinHits)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []finding
	for rows.Next() {
		var agent, kind string
		var n int
		if err := rows.Scan(&agent, &kind, &n); err != nil {
			return nil, err
		}
		agent = normAgent(agent)
		out = append(out, finding{
			rule:       "R8",
			targetKind: "agent",
			target:     agent,
			title:      "Recurring trajectory anti-pattern: " + kind + " (" + agent + ")",
			detail: fmt.Sprintf(
				"agent %s hit %q %d times in-window. Deterministic trajectory detector (search-loop / verify-skip). Review the agent's harness — a missing verification step or a search that never converges.",
				agent, kind, n),
			evidence: map[string]any{
				"window": win,
				"counts": map[string]int{kind: n},
			},
		})
	}
	sortFindings(out)
	return out, rows.Err()
}
```

- [ ] **Step 4: Register R8** in the rule slice inside `Run` (where R1–R7 are listed):

```go
		{"R8", func() ([]finding, error) { return r8TrajectoryAntiPatterns(db, win) }},
```

- [ ] **Step 5: Run to verify it passes**

Run: `go test ./internal/advisor/ -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/advisor/rules.go internal/advisor/advisor_test.go
git commit -m "feat(swarmery): advisor R8 — recurring trajectory anti-pattern rule"
```

---

### Task 3: First-pass API endpoint (TDD)

**Files:**
- Modify: `internal/api/analytics.go` (add `firstPassRates` handler)
- Modify: the route registration (wherever `/api/analytics/*` routes are registered)
- Modify: `internal/api/analytics_test.go`

- [ ] **Step 1: Write the failing test**

```go
func TestFirstPassRates(t *testing.T) {
	h := newTestHandler(t) // existing analytics test harness
	seedScores(t, h.DB, []struct {
		agent    string
		firstPass int
	}{
		{"tech-lead", 1}, {"tech-lead", 1}, {"tech-lead", 0}, // 2/3
	})
	rr := doGET(t, h, "/api/analytics/first-pass")
	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	var out []struct {
		Agent    string  `json:"agent"`
		Sessions int     `json:"sessions"`
		FirstPass int    `json:"firstPass"`
		Rate     float64 `json:"rate"`
	}
	mustJSON(t, rr, &out)
	if len(out) != 1 || out[0].Agent != "tech-lead" || out[0].Rate < 0.66 || out[0].Rate > 0.67 {
		t.Errorf("got %+v, want tech-lead rate ~0.667", out)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `go test ./internal/api/ -run TestFirstPassRates -v`
Expected: FAIL (404 or undefined handler).

- [ ] **Step 3: Implement the handler**

```go
// firstPassRates returns per-agent first-pass success rate from trajectory_scores.
func (h *Handler) firstPassRates(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT agent, COUNT(*), SUM(first_pass)
		FROM trajectory_scores
		GROUP BY agent
		ORDER BY agent`)
	if err != nil {
		httpError(w, err)
		return
	}
	defer rows.Close()
	type row struct {
		Agent     string  `json:"agent"`
		Sessions  int     `json:"sessions"`
		FirstPass int     `json:"firstPass"`
		Rate      float64 `json:"rate"`
	}
	var out []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.Agent, &x.Sessions, &x.FirstPass); err != nil {
			httpError(w, err)
			return
		}
		if x.Sessions > 0 {
			x.Rate = float64(x.FirstPass) / float64(x.Sessions)
		}
		out = append(out, x)
	}
	writeJSON(w, out) // use whatever JSON writer analytics.go already uses
}
```

> Register `/api/analytics/first-pass` next to the other analytics routes. Use the exact `httpError`/`writeJSON` helpers already present in `internal/api` — do not introduce new ones.

- [ ] **Step 4: Run to verify it passes**

Run: `go test ./internal/api/ -run TestFirstPassRates -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/api/analytics.go internal/api/analytics_test.go
git commit -m "feat(swarmery): /api/analytics/first-pass per-agent rate endpoint"
```

---

### Task 4: Web — first-pass tile + Retro chips

**Files:**
- Modify: the Analytics page component in `web/` (add a first-pass rate tile)
- Modify: the Retro scorecard component in `web/` (render trajectory chips)

- [ ] **Step 1: Fetch + render the tile** — follow the existing Analytics data-fetch hook. Minimal component:

```tsx
// FirstPassTile.tsx — per-agent first-pass success rate.
type Row = { agent: string; sessions: number; firstPass: number; rate: number };

export function FirstPassTile() {
  const { data } = useApi<Row[]>("/api/analytics/first-pass");
  if (!data?.length) return null;
  return (
    <section className="tile">
      <h3>First-pass success rate</h3>
      <table>
        <tbody>
          {data.map((r) => (
            <tr key={r.agent}>
              <td>{r.agent}</td>
              <td>{Math.round(r.rate * 100)}%</td>
              <td className="muted">{r.firstPass}/{r.sessions}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
```

Mount `<FirstPassTile />` in the Analytics page. For Retro chips: where the scorecard already lists per-agent eval chips, add a small chip per distinct `trajectory_findings.kind` for that agent (reuse the existing chip component; label = kind, tone = warn).

- [ ] **Step 2: Type-check + build**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build`
Expected: `tsc --noEmit` clean + Vite build succeeds.

- [ ] **Step 3: Commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery
git add web/
git commit -m "feat(swarmery): Analytics first-pass tile + Retro trajectory chips"
```

## Acceptance criteria

- [ ] `trajeval.Compute` runs on the daemon tick and the manual retro trigger; build clean.
- [ ] Advisor **R8** proposes a finding when an agent hits ≥`R8MinHits` same-kind anti-patterns in-window; notification only.
- [ ] `GET /api/analytics/first-pass` returns per-agent `{sessions, firstPass, rate}`.
- [ ] Analytics shows a first-pass tile; Retro shows trajectory chips.
- [ ] `go test ./internal/advisor/... ./internal/api/...` green; `npm run build` clean; gated coverage ≥70%.
