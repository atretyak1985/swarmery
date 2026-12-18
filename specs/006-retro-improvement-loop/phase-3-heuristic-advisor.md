# Phase 3 — Heuristic Advisor + Recommendation Lifecycle

- **Repo**: /Volumes/Work/swarmery (module `tools/swarmery`)
- **Branch**: `feat/retro-advisor` (from `main` after phase 2 merges)
- **Depends on**: phase-1 (scorecard aggregates), phase-2 (`task_loops`, `task_delegations`, `retro_improvements`)
- **Estimate**: ~1.5 days

## Objective

A deterministic (no LLM) rule engine that converts aggregates into concrete, evidenced improvement recommendations with a lifecycle: `proposed → accepted|dismissed → adopted → verified`. Adoption is auto-detected via `agent_versions` (agent prompt changed after acceptance); verification compares metrics before/after. Surfaced as a recommendations rail on the Retro page.

## Design

### Migration — `internal/store/migrations/0018_recommendations.sql`

(Renumber to next free if taken.)

```sql
CREATE TABLE recommendations (
  id          INTEGER PRIMARY KEY,
  rule        TEXT NOT NULL,      -- 'R1'..'R6'
  target_kind TEXT NOT NULL CHECK (target_kind IN ('tool','agent','error_group','process','config')),
  target      TEXT NOT NULL,      -- tool name / agent name / error group key / free label
  title       TEXT NOT NULL,
  detail      TEXT NOT NULL,      -- human-readable rationale with numbers baked in
  evidence    TEXT NOT NULL,      -- JSON: {window:{from,to}, counts, session_ids[], source_rows[]}
  status      TEXT NOT NULL DEFAULT 'proposed'
              CHECK (status IN ('proposed','accepted','dismissed','adopted','verified')),
  dedup_key   TEXT NOT NULL UNIQUE,  -- rule + ':' + target (one live rec per rule+target)
  baseline    TEXT,               -- JSON metric snapshot, written when status -> accepted
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);
CREATE INDEX idx_recommendations_status ON recommendations(status);
```

Dedup contract: while a `(rule, target)` recommendation is in `proposed|accepted|adopted`, the engine updates its `evidence`/`detail` in place instead of inserting. `dismissed` suppresses re-proposal for 30 days (engine checks `updated_at`); `verified` closes it permanently — a later regression creates a fresh row via dedup_key suffix `:2`, `:3`, …

### Engine — new package `internal/advisor` (`advisor.go`, `rules.go`, `advisor_test.go`)

`func Run(db *sql.DB, now time.Time) (Stats, error)` — evaluates all rules over a fixed 14-day window ending `now`, upserts recommendations, advances lifecycle. Wired in `cmd/swarmery` daemon startup: run once at boot + `time.Ticker` every 24h (same pattern as the existing sysscan/wsingest periodic runs), plus on-demand endpoint below.

Rules (thresholds are package-level constants; every rule embeds its numbers into `detail` and full sources into `evidence`):

| Rule | Trigger (14d window) | Recommendation |
|---|---|---|
| **R1 tool friction** | tool `denied ≥ 5` AND no enabled `approval_rules` row matching the tool | `target_kind=tool`: "Add auto-approve rule for {tool} — {denied} denials cost ~{wait_min} min of waiting" |
| **R2 agent error rate** | agent `runs ≥ 10` AND `error_rate > 2×` median error_rate across agents with ≥10 runs | `target_kind=agent`: "Review @{agent} prompt — error rate {x}% vs fleet median {m}%; top error group: {key}" |
| **R3 recurring error** | error group (by `normalizeErrKey`) seen on `≥ 3 distinct days` | `target_kind=error_group`: "Recurring failure '{example…}' — {count} hits across {days} days; sessions: …" |
| **R4 re-dispatch** | agent has `≥ 3` ledger rows AND `re_dispatch_rate > 0.25` (from `task_delegations`, phase-2 regex) | `target_kind=agent`: "@{agent} re-dispatched in {pct}% of delegations — tighten its brief/DoD; consider a promptfoo eval case" |
| **R5 stale improvement** | `retro_improvements` row with `priority` matching `(?i)high|p0|p1` AND `status` not matching `(?i)done|closed` AND its retro `ingested_at` older than 14 days | `target_kind=process`: "Retro improvement still open since {date}: '{text}' (task {external_id})" |
| **R6 cache regression** | cache hit rate (cache_read / (cache_read + uncached input), same math as the Analytics cache summary) dropped `> 10 p.p.` vs the preceding 14-day window | `target_kind=config`: "Cache hit rate fell {a}%→{b}% — check prompt/session structure changes" |

Lifecycle automation inside `Run`:

- **accepted → adopted** (target_kind=agent only): the agent's `agents.current_version_id` points to an `agent_versions` row with `created_at >` the recommendation's accepted `updated_at`. (`agents`/`agent_versions` from migration 0001_init.sql.)
- **adopted → verified**: ≥ 7 days after adoption, recompute the rule's metric for the post-adoption window; if improved ≥ 20% relative to `baseline` JSON → `verified`; if not, stays `adopted` (detail annotated with "no measurable improvement yet").
- **baseline** snapshot is written at the moment status becomes `accepted` (via the PATCH endpoint below), containing the rule's current metric values.

Tests: fixture DB per rule — one triggering and one non-triggering case each; dedup update-in-place; dismissed 30-day suppression; adopted detection with a synthetic `agent_versions` insert; verified math with a controlled before/after fixture.

### API — extend `internal/api/retro.go`

```go
mux.HandleFunc("GET /api/retro/recommendations", h.retroRecommendations)                    // ?status=proposed|accepted|... default: proposed+accepted+adopted
mux.HandleFunc("PATCH /api/retro/recommendations/{id}", requireLocalOrigin(h.patchRecommendation)) // body {"status":"accepted"|"dismissed"} — only these two via API; writes baseline on accept
mux.HandleFunc("POST /api/retro/advise", requireLocalOrigin(h.retroAdvise))                 // runs advisor.Run now; returns Stats
```

`requireLocalOrigin` wrapper as used for approval-rules writes (`routes.go:128–131`). PATCH validates legal transitions (`proposed→accepted`, `proposed→dismissed`, `accepted→dismissed`); `adopted`/`verified` are engine-only and rejected with 422.

### UI — extend `web/src/pages/Retro.tsx`

**Recommendations rail** (top of page, above the health strip — it is the point of the feature):

- Card per recommendation: rule chip (R1–R6 with distinct hue), title, detail, evidence expander (counts + session ids as plain monospace list), age.
- Actions: `Accept` / `Dismiss` (PATCH); status chips for `accepted` (amber "waiting for adoption"), `adopted` (blue "change detected — verifying"), `verified` (green, shown in a collapsed "Verified" history section).
- `Analyze now` button → `POST /api/retro/advise`, then refetch.
- Nav badge: extend the App.tsx badge pattern (see sessions/system badges, `App.tsx:159–174`) — `Retro` item badge = count of `proposed` recommendations, fetched once on mount from `/api/retro/recommendations?status=proposed`.

Types: `Recommendation`, `RecommendationsResp`, `AdvisorStats` in `web/src/api/types.ts`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/retro-advisor off main (phases 1–2 merged). Work only inside tools/swarmery.

Read first:
- tools/swarmery/internal/api/retro.go + retro_test.go (existing endpoints, helpers, fixture pattern)
- tools/swarmery/internal/api/routes.go (:128–131 requireLocalOrigin write pattern)
- tools/swarmery/internal/api/errors.go (normalizeErrKey), analytics.go (cache-summary math in timeseriesCache :428)
- tools/swarmery/internal/store/migrations/0001_init.sql (agents/agent_versions/eval tables), 0017_retro.sql (phase-2 tables)
- tools/swarmery/cmd/swarmery (daemon startup — where sysscan/wsingest periodic runs are wired)
- tools/swarmery/web/src/pages/Retro.tsx, web/src/App.tsx (:159–174 badge pattern)

Tasks:
1. Add migration internal/store/migrations/0018_recommendations.sql exactly as in plan/phase-3-heuristic-advisor.md (renumber if taken).
2. Create internal/advisor package: Run(db, now) evaluating rules R1–R6 over a 14d window with the thresholds from the plan table; dedup via dedup_key with update-in-place; dismissed = 30d suppression; accepted→adopted via agent_versions.created_at; adopted→verified after ≥7d with ≥20% relative improvement vs baseline JSON.
3. Create internal/advisor/advisor_test.go: per-rule trigger/non-trigger fixtures, dedup, suppression, adoption, verification.
4. Wire advisor.Run into the daemon: once at boot + 24h ticker, alongside the existing periodic scans in cmd/swarmery.
5. Extend internal/api/retro.go: GET /api/retro/recommendations, PATCH /api/retro/recommendations/{id} (legal transitions only, baseline snapshot on accept, requireLocalOrigin), POST /api/retro/advise. Extend retro_test.go.
6. Extend web/src/pages/Retro.tsx with the recommendations rail (accept/dismiss, evidence expander, Analyze now, verified history) and add the proposed-count badge to the Retro nav item in App.tsx. Add types.
7. Verify: cd tools/swarmery && make test && cd web && npm run build. Paste go test ./internal/advisor ./internal/api output.

Report back: files changed, migration number, rule thresholds implemented, lifecycle test evidence, any contract deviation with rationale.
```

## Acceptance criteria

- [ ] `advisor.Run` emits recommendations for all six rules on trigger fixtures and none on non-trigger fixtures; re-run updates in place (no duplicates)
- [ ] `dismissed` suppresses re-proposal for 30 days; `accepted→adopted` flips automatically when the agent's version changes; `adopted→verified` requires ≥7d + ≥20% improvement (all proven by tests)
- [ ] PATCH rejects illegal transitions with 422; writes are local-origin-only
- [ ] Retro page shows the rail with working Accept/Dismiss/Analyze-now; nav badge = proposed count
- [ ] Daemon runs the advisor at boot + every 24h; `make test` and `npm run build` green; coverage ≥ 70%
