# Phase 15 — Area-scoped lesson injection and graduation

**Covers:** SC-26, SC-27

## Context

- Always-loaded auto-memory has a budget and is already over-used (R10, `internal/advisor/rules_memory.go`); lessons must not be dumped there.
- Swarmery builds the prompts for phase/plan runs itself (`internal/phaserun/prompt.go`, `internal/planning/prompt.go`, `internal/planrun`), and the phase's forecast areas are known before the run starts (prior) — so relevant lessons can be selected deterministically.
- Graduation rule (repo CLAUDE.md): components are born project-local and flow up only with de-flavoring and operator approval.

## Steps

- [x] **15.1** Selection: active lessons whose `area_globs` overlap the prior forecast's areas/files (for planning runs: the plan's declared areas, or none). Rank by recent effectiveness (phase 16) then recency; cut at `SWARMERY_LESSON_BUDGET_TOKENS` (default 600).
- [x] **15.2** Injection block appended to the prompt: "Lessons from earlier runs in these areas (cite the id if you rely on one): [L-12] … [L-31] …". Calm, informational, no MUST.
- [x] **15.3** Record `lesson_uses(phase_run_id, lesson_id)`; detect citations of lesson ids in the transcript/Completion Report as "relied on".
- [x] **15.4** Promotion action: write the lesson into the consumer repo's nested `CLAUDE.md` for the area directory (created if absent, one bullet per lesson, id kept), as a normal file change on a branch for the operator to review; log promotion. Cross-project lessons can be proposed for a pack/core following the graduation rule (neutrality scan applies).
- [x] **15.5** Interactive sessions: document how the operator can pull area lessons in manually (`/find` or a small skill in core that lists lessons for the current directory via the daemon API) — read-only, no hooks injecting context automatically.
- [x] **15.6** Tests: selection by glob overlap, budget cut, prompt golden with and without lessons.

## Agent prompt

> In /Volumes/Work/swarmery, inject active, area-scoped lessons into headless
> phase and plan runs and support promotion to nested CLAUDE.md, as specified in
> steps 15.1–15.6. Never add lessons to always-loaded MEMORY.md and never inject
> via hooks. Done means: selection and budget tests pass, golden prompts cover
> both cases, promotion creates a reviewable branch change in a fixture repo,
> `make test`, `npm run build`, `scan-flavor.sh` green.

## Acceptance criteria

- [x] Injection never exceeds the budget; zero lessons → prompt identical to before.
- [x] Every injected lesson is recorded in `lesson_uses`.

## Forecast

```yaml
kind: posterior
written_at: 2026-09-23T12:40:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/internal/phaserun, tools/swarmery/internal/planrun, tools/swarmery/internal/surprise, tools/swarmery/internal/api, tools/swarmery/internal/store/migrations, tools/swarmery/cmd/swarmery, tools/swarmery/web/src, plugins/core/skills]
files: [tools/swarmery/internal/lessons/inject.go, tools/swarmery/internal/lessons/promote.go, tools/swarmery/internal/store/migrations/0085_lesson_uses.sql, tools/swarmery/internal/api/lessons.go, tools/swarmery/web/src/pages/Lessons.tsx, plugins/core/skills/area-lessons/SKILL.md]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["golden prompt byte-identity for the zero-lesson case", "promotion must never touch the checked-out branch", "docgen coverage may demand a usage guide for the new skill", "tool-call budget"]
confidence: 0.6
```

## Completion Report

All six steps and both acceptance criteria shipped in commit `d554187` on `swarm/plan-546`, built on `14dd2d7` and reconciled 3-way onto `9c9d23d`. Core is bumped to 3.7.1, and the marketplace metadata tracks it.

**What shipped**
- **15.1 — selection.** `internal/lessons/inject.go` selects only operator-accepted `surprise_lessons` with status `active`.
  - `retro_lessons` are deliberately excluded. Every row defaults to area `*` and wsingest rewrites them on each rescan, so including them would inject every retro lesson into every run.
  - A lesson matches when one of its globs `path.Match`es the phase's prior-forecast areas or files, or overlaps them by path prefix. This reuses phase 13's matcher (`surprise.NormArea` / `AreaOverlap`, now exported).
  - Lessons are ranked by the phase-16 `Effectiveness` hook, then newest-activated first.
  - The cut is strict: header included, the block stays within `SWARMERY_LESSON_BUDGET_TOKENS` (default 600; `off` or `0` disables). Tokens are estimated as bytes/4.
- **15.2 — injection block.** It is appended after the unchanged prompt: "Lessons from earlier runs in these areas (cite the id if you rely on one):", followed by one `- [L-n] …` line per lesson. There is no MUST. It is wired as optional hooks on the phaserun and planrun services. With zero lessons nothing is appended, and neither `prompt.go` changed.
- **15.3 — recording.** `lesson_uses` (migration `0085`) is written *before* the text is returned; if the write fails, nothing is injected. After a run, `[L-n]` ids cited in the assistant text or the Completion Report set `relied_on`.
- **15.4 — promotion.** `POST /api/lessons/{id}/promote` works on active lessons only.
  - It writes `- [L-<id>] guidance` into `<area>/CLAUDE.md` (created if absent) on a new `swarm/lesson-L<id>` branch, using a temporary git worktree that is removed afterwards.
  - Every attempt is logged in `lesson_promotions`, and the Lessons page has a promote button.
  - A fixture test proves the main checkout's branch, HEAD and working tree are untouched.
- **15.5 — interactive sessions.** A new read-only core skill, `plugins/core/skills/area-lessons/SKILL.md`, backed by a `?area=` filter on `GET /api/lessons`.
- **15.6 — tests.** Glob-overlap table; budget cuts at 0/10/100/250/600; ranking; recording and citations; promotion; API codes; prompt goldens with and without lessons.

**Verification (controller re-ran it)**
- `go build`, `go vet` and `go test ./...` all pass. Gated coverage is **82.7%**.
- `npm run build` ✓; `npm run lint` finds nothing across 217 files.
- `validate-agent-refs.sh` checked 26 with 0 problems; `docgen/check-coverage.sh` 108/108 with 0 problems; both manifests parse; `apply-counts.sh --check` is clean.
- `scan-flavor.sh` reports `✓ clean`, but in this worktree that result is **VACUOUS**: the gitignored token files are absent. It must be re-run in the main checkout before any tag.

**Deviations**
- Planning runs get no lessons, because a plan has no declared areas yet.
- Plan runs detect citations from the transcript only.
- Proposing a cross-project lesson for a pack or core is a documented manual step, not automated.
- The spec's `phase_run_id` is named `session_uuid`.
- The executor regenerated the README and site counts (`apply-counts.sh`). Most of that drift predated this phase.

**[LOW-CONFIDENCE]**
- The citation hook runs when the run exits, so transcript citations ingested later may be missed. Citations in the Completion Report are read reliably.
- Selection uses the prior forecast as of the last wsingest scan.
- Promotion relies on the consumer repo's own git identity and hooks.
- The UI has not been clicked through (headless run).

**[LIVE SIDE EFFECT]** The post-commit `sync-cache.sh` rsynced core 3.7.1 (with the new skill) into the installed plugin caches on this machine. This is the known dogfooding behaviour.

**Blocked calls:** 3 executor calls were refused by the worktree guard (`git -C`, a Python in-place edit, `cd && git`). Each was redone as a separate call or with Edit.

**Delegation cost:** 1 implementer, 199k tokens, 141 tool calls, ~15 min. 1 reviewer; see the ledger.

**What would have made this cheaper:** a shared area matcher exported from phase 13 up front, instead of retrofitting the exports here.

**Review round 1: SHIP=NO**, fixed by the controller in `7848d65`. Each fix has a test that fails without it.
- **P1:** promotion followed symlinks. A committed `CLAUDE.md -> /abs/path` was appended to at the link target, which is in the operator's checkout, and the cleanup could not undo it. Now every path segment is `Lstat`-checked and a symlink is refused (`TestPromoteRefusesASymlinkedClaudeMD`).
- **P2:** a run was credited with the `[L-n]` citations an earlier run had left in the Completion Report. Now report citations that already exist at injection time are snapshotted (`lesson_uses.prior_in_report`, added to the unreleased migration 0085) and ignored (`TestStaleReportCitationIsNotCreditedToTheNextRun`).
- **Still open, non-blocking:** the promotion branch is cut from whatever is checked out in the consumer repo, so it carries the operator's unmerged commits. Cutting it from the base branch would avoid that.
