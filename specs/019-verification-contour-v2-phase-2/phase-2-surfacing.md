# Phase 2 — Surfacing: daemon/retro hooks + config + API + Retro web

**Repo:** `swarmery` · **Area:** `tools/swarmery` (Go + web) · **Branch:** `feat/trajjudge-surfacing` · **Depends on:** Phase 1 · **Estimate:** ~0.5–1 day

## Objective

Wire `trajjudge.Score` into the daemon tick + manual retro trigger (bounded, best-effort, config-driven), expose judgments over the API, and render them in Retro. Advisory-only end to end.

## Design

- **Config:** `SWARMERY_TRAJJUDGE_CAP` (default `10`), `SWARMERY_TRAJJUDGE_MODEL` (default `sonnet`). `cap<=0` disables judging (a valid off switch).
- **Hooks:** call `trajjudge.Score(db, trajjudge.ClaudeRunner{Model: model}, model, time.Now(), cap)` immediately after each `trajeval.Compute` call — daemon tick (`main.go`, synchronous, already background) and manual retro (`retro.go`, in the existing goroutine). Best-effort: log on error.
- **Missing `claude` binary:** `Score` already swallows per-candidate runner errors (Phase 1), so a box without `claude` simply logs N failures and persists nothing — no crash, no gate. (No extra guard needed.)
- **API:** `GET /api/analytics/trajectory-judgments?session=<id>` → the judgment row(s) for that session.
- **Web:** a Retro judgment panel (4 score bars + review) keyed by session; minimally a "judged • <overall>" chip on the scorecard.

## Copy-paste agent prompt

> **Repo:** `/Volumes/Work/swarmery/tools/swarmery` — branch `feat/trajjudge-surfacing` off `feat/trajjudge` (Phase 1).
> **Read first:** `cmd/swarmery/main.go` (the `runAdvisor` closure that calls `trajeval.Compute` then `advisor.Run`, and the `os.Getenv("SWARMERY_*")` reads), `internal/api/retro.go` (`retroAdvise` — the async `trajeval.Compute` goroutine), `internal/api/analytics.go` + `internal/api/routes.go` (handler + route registration, `writeErr`/`writeJSON` helpers), `internal/api/analytics_test.go` (test harness), `web/src/pages/Retro.tsx` + `web/src/api.ts` (fetch hook + scorecard).
> **Do the tasks in order, TDD-first.** Locate call sites by grep (line numbers drift). Report back: `go test ./internal/api/...` output + a curl of the new endpoint.

---

### Task 1: Config + daemon/retro hooks

**Files:**
- Modify: `cmd/swarmery/main.go` (read config; call `Score` after `trajeval.Compute` in the advisor closure)
- Modify: `internal/api/retro.go` (call `Score` after `trajeval.Compute` in the goroutine)

- [x] **Step 1: Read config near the other `SWARMERY_*` env reads in `main.go`**

```go
	trajjudgeModel := os.Getenv("SWARMERY_TRAJJUDGE_MODEL")
	if trajjudgeModel == "" {
		trajjudgeModel = "sonnet"
	}
	trajjudgeCap := 10
	if v := os.Getenv("SWARMERY_TRAJJUDGE_CAP"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			trajjudgeCap = n
		}
	}
```

- [x] **Step 2: Call `Score` right after `trajeval.Compute` in the advisor closure** (`main.go`)

```go
			if err := trajeval.Compute(db, time.Now()); err != nil {
				log.Printf("trajeval.Compute: %v", err)
			}
			if err := trajjudge.Score(db, trajjudge.ClaudeRunner{Model: trajjudgeModel}, trajjudgeModel, time.Now(), trajjudgeCap); err != nil {
				log.Printf("trajjudge.Score: %v", err)
			}
			stats, err := advisor.Run(db, time.Now())
```

Add imports `"strconv"` (if not present) and `"github.com/atretyak1985/swarmery/tools/swarmery/internal/trajjudge"`.

- [x] **Step 3: Same in `retro.go`'s goroutine, after `trajeval.Compute`** — use the same env defaults inline (or a tiny package-level helper). Keep it in the existing background goroutine so the POST stays non-blocking.

- [x] **Step 4: Build + vet**

Run: `cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go build ./cmd/swarmery`
Expected: no error.

- [x] **Step 5: Commit**

```bash
git add cmd/swarmery/main.go internal/api/retro.go
git commit -m "feat(swarmery): run trajjudge on the advisor tick + manual retro (config-driven, best-effort)"
```

---

### Task 2: `GET /api/analytics/trajectory-judgments` (TDD)

**Files:**
- Modify: `internal/api/analytics.go` (add `trajectoryJudgments` handler)
- Modify: `internal/api/routes.go` (register the route)
- Modify: `internal/api/analytics_test.go`

- [x] **Step 1: Write the failing test**

```go
func TestTrajectoryJudgments(t *testing.T) {
	h := newTestHandler(t) // existing analytics test harness
	seedSessionRow(t, h.DB, 1) // projects+sessions id=1 (reuse existing seed helper; else inline)
	mustExec(t, h.DB, `INSERT INTO trajectory_judgments
		(session_id,agent,model,judged_at,end_result,instruction_compliance,pitfalls,tool_calls,overall,review)
		VALUES (1,'tech-lead','sonnet','2026-07-25T00:00:00Z',4,5,2,4,3.75,'skipped tests [t1]')`)

	rr := doGET(t, h, "/api/analytics/trajectory-judgments?session=1")
	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	var out []struct {
		Agent   string  `json:"agent"`
		Overall float64 `json:"overall"`
		Review  string  `json:"review"`
	}
	mustJSON(t, rr, &out)
	if len(out) != 1 || out[0].Agent != "tech-lead" || out[0].Overall < 3.7 || out[0].Review == "" {
		t.Errorf("got %+v", out)
	}
}
```

> Use whatever the analytics tests actually provide (`newTestHandler`/`doGET`/`mustJSON` are illustrative — copy the real helpers from `analytics_test.go`).

- [x] **Step 2: Run to verify it fails**

Run: `go test ./internal/api/ -run TestTrajectoryJudgments -v`
Expected: FAIL (404 / undefined handler).

- [x] **Step 3: Implement the handler**

```go
// trajectoryJudgments returns the advisory LLM-judge verdicts for one session.
func (h *Handler) trajectoryJudgments(w http.ResponseWriter, r *http.Request) {
	sid := r.URL.Query().Get("session")
	if sid == "" {
		writeErr(w, http.StatusBadRequest, "missing session")
		return
	}
	rows, err := h.DB.Query(`
		SELECT agent, model, judged_at, end_result, instruction_compliance,
		       pitfalls, tool_calls, overall, review
		FROM trajectory_judgments WHERE session_id = ? ORDER BY agent, model`, sid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	type row struct {
		Agent                 string  `json:"agent"`
		Model                 string  `json:"model"`
		JudgedAt              string  `json:"judgedAt"`
		EndResult             int     `json:"endResult"`
		InstructionCompliance int     `json:"instructionCompliance"`
		Pitfalls              int     `json:"pitfalls"`
		ToolCalls             int     `json:"toolCalls"`
		Overall               float64 `json:"overall"`
		Review                string  `json:"review"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.Agent, &x.Model, &x.JudgedAt, &x.EndResult,
			&x.InstructionCompliance, &x.Pitfalls, &x.ToolCalls, &x.Overall, &x.Review); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, x)
	}
	writeJSON(w, out)
}
```

> Use the exact `writeErr`/`writeJSON` helpers already in `internal/api` (do not introduce new ones). Register `GET /api/analytics/trajectory-judgments` next to the other analytics routes in `routes.go`.

- [x] **Step 4: Run to verify it passes**

Run: `go test ./internal/api/ -run TestTrajectoryJudgments -v`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add internal/api/analytics.go internal/api/routes.go internal/api/analytics_test.go
git commit -m "feat(swarmery): /api/analytics/trajectory-judgments endpoint"
```

---

### Task 3: Web — Retro judgment panel + chip

**Files:**
- Modify: `web/src/api.ts` (types + fetch)
- Modify: `web/src/pages/Retro.tsx` (panel + scorecard chip)

- [x] **Step 1: Add the fetch + types in `api.ts`**

```ts
export interface TrajectoryJudgment {
  agent: string;
  model: string;
  judgedAt: string;
  endResult: number;
  instructionCompliance: number;
  pitfalls: number;
  toolCalls: number;
  overall: number;
  review: string;
}

export function fetchTrajectoryJudgments(sessionId: number): Promise<TrajectoryJudgment[]> {
  return apiGet<TrajectoryJudgment[]>(`/api/analytics/trajectory-judgments?session=${sessionId}`);
}
```

(Use whatever the file's existing `apiGet`/fetch wrapper is named.)

- [x] **Step 2: Render a judgment panel in `Retro.tsx`** — where a session's detail/scorecard renders, add a small panel: four labeled score bars (`endResult / instructionCompliance / pitfalls / toolCalls`, each `n/5`) + the `review` text, plus a compact `judged • {overall.toFixed(1)}` chip on the scorecard when a judgment exists. Reuse the existing chip + bar components; follow the sibling data-fetch hook pattern (cancellation flag). Minimal component:

```tsx
function JudgmentPanel({ sessionId }: { sessionId: number }) {
  const [rows, setRows] = useState<TrajectoryJudgment[]>([]);
  useEffect(() => {
    let live = true;
    fetchTrajectoryJudgments(sessionId).then((r) => live && setRows(r)).catch(() => {});
    return () => { live = false; };
  }, [sessionId]);
  if (!rows.length) return null;
  const dims: [keyof TrajectoryJudgment, string][] = [
    ['endResult', 'End result'], ['instructionCompliance', 'Instructions'],
    ['pitfalls', 'Pitfalls'], ['toolCalls', 'Tool use'],
  ];
  return (
    <section className="judgment">
      {rows.map((j) => (
        <div key={`${j.agent}:${j.model}`}>
          <div className="muted">{j.agent} · judge {j.model} · {j.overall.toFixed(1)}/5</div>
          {dims.map(([k, label]) => (
            <div key={k as string}>{label}: {j[k] as number}/5</div>
          ))}
          <p>{j.review}</p>
        </div>
      ))}
    </section>
  );
}
```

- [x] **Step 3: Type-check + build**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build`
Expected: `tsc --noEmit` clean + Vite build succeeds.

- [x] **Step 4: Commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery
git add web/
git commit -m "feat(swarmery): Retro LLM-judge trajectory panel + chip"
```

## Acceptance criteria

- [x] `SWARMERY_TRAJJUDGE_CAP` (default 10) + `SWARMERY_TRAJJUDGE_MODEL` (default `sonnet`) read; `cap<=0` disables judging.
- [x] `trajjudge.Score` runs after `trajeval.Compute` on the daemon tick and the manual retro trigger; best-effort, non-blocking; build clean.
- [x] `GET /api/analytics/trajectory-judgments?session=<id>` returns per-agent verdicts (4 dims + overall + review); missing `session` → 400.
- [x] Retro shows a judgment panel + `judged • <overall>` chip when a verdict exists.
- [x] `go test ./internal/api/...` green; `npm run build` clean; gated coverage ≥70%.
- [x] No merge-gating path exists for judgments (advisory-only).
