# Phase 3 — Improve: form ladder, KEEP_BASE outcome, lens, strict parser
Status: Done
**Covers:** SC-5, SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/h2-3-improve-form-lens` · **Depends on:** 1 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

Harness² gets most of its gain by putting a change in the right place, not by writing more text. Teach `internal/improve` the form ladder and the cut-to-pay rule, allow KEEP_BASE as a real answer, and tag every change procedure or knowledge so phase 1 can label an applied proposal as a confounder (D7, D8). Also add the apply-gate warning for net growth of always-on text (the SC-8 half that lives here).

## Files to Create

- `tools/swarmery/internal/store/migrations/0134_proposal_outcome_lens.sql` (or next free) — `agent_change_proposals.outcome TEXT NOT NULL DEFAULT ''` (`'' | 'kept_base'`), `lens TEXT NOT NULL DEFAULT ''` (`procedure | knowledge | mixed`), `form TEXT NOT NULL DEFAULT ''`, `suggested_followups_json TEXT NOT NULL DEFAULT '[]'`, `warnings_json TEXT NOT NULL DEFAULT '[]'`. Do not touch the `status` CHECK (0074 needed a rebuild for that).
- Golden prompt fixtures for `improvePrompt` and `improveSkillPrompt`; parser fixtures (good, missing lens, missing FORM, KEEP_BASE with and without reason).

## Files to Modify

- `tools/swarmery/internal/improve/prompt.go` — a `# FORM` section in both prompts: skill (recognisable trigger) → script under the plugin's `bin/` (deterministic step done by hand or wrong) → subagent (large input, small answer) → hook (mechanical, recurring, must not be skippable) → always-on agent/CLAUDE.md text last; if the diff adds always-on lines it must remove at least as many or justify it in one sentence. The rewriter edits one target file, so forms outside its reach go to `suggested_followups`, never inlined as prose. KEEP_BASE: no diff + one paragraph why. Every hunk carries `lens: procedure|knowledge`. Keep the existing "MINIMAL change" wording. Attribution comment.
- `tools/swarmery/internal/improve/parse.go` — parse FORM, per-hunk lens, KEEP_BASE; strict (D8): missing lens on any hunk, missing FORM, or KEEP_BASE without a reason → parse error → existing `failed` (retriable) path. Proposal lens = the single hunk lens, or `mixed`.
- `tools/swarmery/internal/improve/generate.go` — store the new fields; a KEEP_BASE answer writes `status='rejected'`, `outcome='kept_base'` (terminal: `idx_agent_proposals_one_open` covers only `proposed`/`approved`, so the slot is free).
- `tools/swarmery/internal/improve/apply.go` — new `gateErr`-style warning (not a failure) when the diff adds more lines than it removes in an always-on file (agent `.md` files, `CLAUDE.md`); stored in `warnings_json`.
- `tools/swarmery/internal/lessons/confound.go` — the `proposal` confounder carries the stored lens in `detail`.
- web proposal card — lens, form, KEEP_BASE reason, follow-ups, warnings; uk+en.

## Implementation Details

- `kept_base` must be visually distinct from a human rejection on the card and must not count as an operator correction (`internal/corrections` records only operator endpoints — keep it that way).
- The strict parser will raise the failed share; golden tests are the defence. Phase 7 compares the failed share before/after; record the merge date.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/h2-3-improve-form-lens from main (phase 1 merged). Go module tools/swarmery; web in tools/swarmery/web.

Read first: CLAUDE.md; tools/swarmery/internal/improve/{improve.go,prompt.go,parse.go,generate.go,apply.go,skill.go} and tests; tools/swarmery/internal/store/migrations/{0021,0022,0074}*.sql; tools/swarmery/internal/lessons/confound.go (from phase 1); tools/swarmery/internal/corrections; the proposal card in tools/swarmery/web/src/pages (Retro.tsx / AgentHub.tsx). Plan README D7, D8 are the contract.

Tasks:
1. Migration (next free number): outcome, lens, form, suggested_followups_json, warnings_json.
2. prompt.go: FORM section, cut-to-pay rule, KEEP_BASE, per-hunk lens, in both prompts; golden prompt tests.
3. parse.go: strict parsing per D8 with fixtures (good / missing lens / missing FORM / KEEP_BASE with and without reason).
4. generate.go: store fields; KEEP_BASE → terminal status + outcome kept_base; store test that it frees the one-open slot for the same agent.
5. apply.go: always-on net-growth warning (not a failure) in warnings_json (test).
6. confound.go: proposal confounder detail includes the lens (test).
7. Web card: lens, form, KEEP_BASE reason, follow-ups, warnings; uk+en; vitest.

Verify:
- cd tools/swarmery && go test ./internal/improve/... ./internal/lessons/... ./internal/api/... -timeout 30m
- cd tools/swarmery && make test
- cd tools/swarmery/web && npm run build && npm test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (`confound.go` exists).

## Acceptance Criteria

- [x] Migration applied; `status` CHECK untouched
- [x] Both improve prompts carry the form ladder, cut-to-pay rule, KEEP_BASE and per-hunk lens; golden tests
- [x] Parser is strict per D8; fixtures cover the four cases; a parse error lands in `failed` (retriable)
- [x] KEEP_BASE stored as terminal status + `outcome='kept_base'` and does not hold the one-open slot (store test)
- [x] Apply gate stores a warning on net growth of always-on text (test); never fails the apply
- [x] Phase-1 `proposal` confounder shows the lens (test)
- [x] Card shows lens, form, KEEP_BASE reason, follow-ups and warnings; uk+en; `npm test` + `npm run build` green
- [x] `make test` green, coverage floor held
- [x] [LAND] PR for feat/h2-3-improve-form-lens merged into main

## Notes

- `idx_agent_proposals_one_open` (0022, recreated in 0074) is `WHERE status IN ('proposed','approved')`, so `rejected` + `kept_base` frees the slot without a table rebuild.

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: idx_agent_proposals_one_open
    evidence: tools/swarmery/internal/store/migrations/0074_proposals_target.sql
  - id: proposalCols
    evidence: tools/swarmery/internal/api/improve.go:278
  - id: OutcomeKeptBase
    evidence: tools/swarmery/internal/improve/parse.go
drift: []
checked_callers:
  - tools/swarmery/internal/improve/generate.go:101
  - tools/swarmery/internal/improve/generate.go:275
  - tools/swarmery/internal/improve/skill.go:109
  - tools/swarmery/internal/api/agent_hub.go:710
  - tools/swarmery/internal/api/improve.go:319
  - tools/swarmery/internal/improve/apply_realgit_test.go:66
source: daemon
written_at: "2026-11-02T22:36:14Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-23T15:00:00Z
areas: [tools/swarmery/internal/improve, tools/swarmery/internal/lessons, tools/swarmery/internal/store/migrations, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/improve/prompt.go, tools/swarmery/internal/improve/parse.go, tools/swarmery/internal/improve/generate.go, tools/swarmery/internal/improve/apply.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["existing parse fixtures assume no lens and all need updating", "the card lives in more than one page"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-11-02T22:05:00Z
areas: [tools/swarmery/internal/improve, tools/swarmery/internal/lessons, tools/swarmery/internal/store/migrations, tools/swarmery/internal/api, tools/swarmery/web/src/pages, tools/swarmery/web/src/locales]
files: [tools/swarmery/internal/improve/prompt.go, tools/swarmery/internal/improve/parse.go, tools/swarmery/internal/improve/generate.go, tools/swarmery/internal/improve/skill.go, tools/swarmery/internal/improve/apply.go, tools/swarmery/internal/lessons/confound.go, tools/swarmery/internal/api/improve.go, tools/swarmery/internal/api/agent_hub.go, tools/swarmery/internal/store/migrations/0134_proposal_outcome_lens.sql, tools/swarmery/web/src/pages/Retro.tsx, tools/swarmery/web/src/api/types.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["worktree was cut from a stale main without phase 1 — fast-forwarded to origin/main 84237ea7 before any edit (L-78)", "~28 test call sites use validOut and the api tests embed model output; all must gain ## Form + per-hunk lens", "lens rides in the @@ header trailer so git apply must keep ignoring it — verify against real git", "lingui catalog extract needs Node >= 22.18", "the proposal DTO is scanned in two api handlers (Retro list + agent hub) — share one column list"]
confidence: 0.65
```

## Decisions

- **D-8** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**Shipped** (worktree branch `swarm/phase-45264`, 4 commits on top of origin/main 84237ea7). This covers SC-5 and the apply-gate half of SC-8, and implements D7 and D8:
- `4549e9a4` feat: migration **0134** adds `outcome`, `lens`, `form`, `suggested_followups_json` and `warnings_json` (the status CHECK is untouched, and a test asserts it). Both prompts share a `# FORM` section: the ladder skill → script under `bin/` → subagent → hook → always-on last, the cut-to-pay rule, a follow-ups route for forms outside the rewriter's reach, KEEP_BASE as a real answer, and `lens: procedure|knowledge` on every hunk. The "MINIMAL change" wording stays, and the attribution comment is in `prompt.go`. `parse.go` is now a strict `parseOutput` (D8): a missing FORM, an unlensed or malformed hunk, or a KEEP_BASE without a reason is an error, and the row goes to the existing `failed` (retriable) path. The proposal lens is the single hunk lens, or `mixed`. `generate.go`/`skill.go` store the new fields. KEEP_BASE (also on Retry) writes `status='rejected'`, `outcome='kept_base'` and `decided_at`, which frees the one-open slot. The apply gate stores a non-blocking always-on net-growth warning from the staged numstat (agent `.md` and `CLAUDE.md`). The API DTO gains the five fields through one shared `proposalCols`/`scanProposal`, used by both the Retro list and the agent hub.
- `bcbec387` feat: the `proposal` confounder detail now includes `(lens X)`, or `(lens unrecorded)` for rows from before 0134.
- `c81d4605` feat: a shared `pages/agent-hub/ProposalFacets.tsx` on the Retro card and the agent-hub list. It shows form and lens chips, a dashed brand-coloured "kept as is" chip in place of the status chip (never "rejected"), the KEEP_BASE reason under its own heading, follow-ups and warnings. en + uk catalogs, 16 new uk strings.
- `f79a1c20` fix: headings followed by a note, such as `## Follow-ups (optional)`, are accepted.

**Tests added:** parser fixtures in `testdata/parse/` (good, missing_lens, missing_form, keep_base_reason, keep_base_no_reason) plus edge cases. Golden prompts (`testdata/prompt_{agent,skill}.golden`, refresh with `-update`) plus a ladder-order test. Generate tests: fields stored; strict failure → `failed` → Retry; KEEP_BASE frees the slot and writes no `operator_corrections` row; Retry → KEEP_BASE is terminal. Apply-warning tests (warns and still applies; a balanced edit clears the warning). A real-git test proving `git apply` ignores the lens trailer. Store test for 0134. API DTO test. Confounder-lens tests. Vitest `ProposalFacets.test.tsx` (8 tests, including uk).

**Verification:**
- `go test ./internal/improve/... ./internal/lessons/...`: ok. `./internal/api/...`: everything passes except `TestPhaseRun_OptionalBody_StartsRunAsBefore`, which fails only because the daemon env leaks `SWARMERY_ROUTE_PHASERUN=active`. It passes with that variable unset (see Found).
- Full `go vet ./... && go test -timeout 30m -coverprofile ./...` (routing env unset): 119 packages ok. 1 failure, `claudeacct TestTraceEnvKeepsNotARepo/trace2-from-global-config`, under load average ~17. It passes when re-run alone (`ok 2.058s`); this phase does not touch that package. **Gated coverage 84.5%** (floor 70%).
- `npm run build`: ✓ built. `npm test`: 1770/1771. The only failure is `Sessions.test.tsx` "Done today", a midnight timezone flake (local date was 11-03 while UTC was still 11-02). It passes with `TZ=UTC`, and Sessions code is untouched.

**Deviations / decisions:**
- The worktree base was stale (32c339d4, no phase 1). I fast-forwarded it to origin/main 84237ea7 before any edit (L-78).
- The lens rides in the hunk-header trailer (`@@ … @@ lens: procedure`), so the stored diff applies unchanged. This is proven against real git.
- The warning is also computed at generate time from the diff text, so the operator sees it **before** approving. The apply gate then re-measures the staged tree and overwrites it.
- An empty diff under a non-KEEP_BASE form still lands as `failed` with "model found no justified change", as before.
- Follow-ups are lenient: a bullet with an unknown form keeps its text with an empty form. D8's strict list was not widened.
- Not done: docs (`docs/retro.md` and its uk twin) do not yet describe KEEP_BASE or the lens. Deferred to keep the en/uk docs in step.
- Phase 7 needs the strict parser's merge date (to compare the failed share before and after). It isn't merged yet; record the date at [LAND].

**Blocked calls:** `phase-guard` refused a `sed` on the phase doc, so ticks were made with Edit.
**Delegation cost:** none, no subagents.
**What would have made this cheaper:** a run branch cut from a fresh origin/main; daemon-only env (`SWARMERY_ROUTE_*`) kept out of executor shells; the api package's ~11-minute runtime under load.

**Where reality diverged:** the forecast held (M, done). The extra work was the base fast-forward, shared DTO scanning in `internal/api`, and investigating two failures I didn't cause (an env leak and a load flake).
