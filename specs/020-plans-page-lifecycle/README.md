# Plans Page Lifecycle — Implementation Plan

**Started:** 2026-07-26 · **Status:** archived

> **For agentic workers:** execute phase-by-phase (phase docs are self-contained; each has a copy-paste agent prompt). A phase is NOT complete until its acceptance-criteria checkboxes in its phase doc are flipped to `[x]`.

**Goal:** Keep markdown files in the workspace as the source of truth for plans, but make the platform's Plans page (`/p/:project/plans`) live and complete: instant progress via fsnotify + a new `plan_updated` WS message, a real plan lifecycle (pause / resume / archive / restore) implemented as file operations, a phase detail view, honest status chips instead of an always-visible Activate button, and a standardized workspace naming scheme (top-level **Phase**, inner **Step** = acceptance-criteria checkboxes; leaf task folder = slug **without** date prefix).

**Architecture:** The daemon stays a read-mostly indexer. `internal/wsingest` gains an fsnotify watcher (mirroring the existing `internal/sysscan` pattern) that triggers a debounced rescan and publishes `plan_updated` on the ingest bus whenever a plan's content hash changes. Lifecycle mutations live in `internal/api` (which already writes plan docs with backups): pause/resume edit the task-card README `**Статус**:` field; archive/restore move the task dir between `working/` and `archive/` zones — the same operation `agent-work.sh complete` performs. Progress keeps being derived from `- [ ]` checkboxes; the fix for "progress is always 0" is a hard executor contract (agents MUST tick checkboxes) enforced by prompt gates + promptfoo evals, combined with instant reindex so ticks show up in seconds, not minutes.

**Tech stack:** Go 1.x (`fsnotify v1.10.1` — already in go.mod), SQLite (no new migration needed: `tasks.status` has no CHECK constraint), React 19 + TS strict + Tailwind 4 (web/), bash + shellcheck (plugins/core), promptfoo (evals/).

---

## Key architecture decisions (grounded)

1. **Files stay the source of truth; DB stays a cache.** `internal/wsingest/wsingest.go:1-11` declares the scanner READ-ONLY over the workspace — we keep that contract. All file writes happen in `internal/api` (pattern: `internal/api/epics.go:636` `writePlanDocFile` with `.backups/<ts>/`).
2. **fsnotify instead of the 60 s rescan lag.** `wsingest.go:30-32` says "fsnotify is deliberately not used (E-lite)" — this plan revokes that E-lite scope decision. The watcher pattern (debounce, degrade to rescan-only mode on setup failure) is copied from `internal/sysscan/sysscan.go:251-330`.
3. **New WS message `plan_updated` is additive.** `internal/ingest/bus.go` constants are additive-only ("nothing above this line may change") — we append `NotePlanUpdated`, reusing the existing `TaskID` field of `Notification`. Frozen-contract sync points: `web/src/api/types.ts` (`WSMessageType`) and `docs/ws-protocol.md`.
4. **Plan status is derived, not stored as new truth.** Zone `archive/` → `archived`; task-card README `**Статус**: paused` → `paused` (new value parsed in `internal/wsingest/wsingest.go` `parseCard`, stored in `tasks.status` — no CHECK constraint exists on that column, verified across `internal/store/migrations/*.sql`); all checkboxes done (`rollup.total > 0 && done == total`) → `done`; else `active`.
5. **Lifecycle = file ops, mirroring `agent-work.sh`.** Archive moves `working/YYYY/MM/DD/<slug>` → `archive/YYYY/MM/DD/<slug>` exactly like `plugins/core/bin/agent-work.sh` lines 163-213 (`cmd_complete`), so CLI and UI converge on the same filesystem state. INDEX.md regeneration stays owned by `agent-work.sh index` (the daemon does not write INDEX.md).
6. **Naming standard.** Top-level unit = **Phase** (`phase-N-<slug>.md`, both planners); a phase's inner **Steps** are its acceptance-criteria checkboxes. `phaseDocRe` in `internal/wsingest/epics.go:36` already accepts both `phase-` and `step-` filenames, so legacy plans keep working. Leaf task folder = kebab slug **without** date (already the v5.2 standard in `agent-work.sh:6-7` and derived `external_id` in `wsingest.go:417`); legacy dated folders are NOT renamed (renaming would change `external_id` and orphan DB rows).
7. **Activate stays, but only where it means something** — it mints a board task (`internal/api/epics.go:227` `activateEpicPhase`); the button hides for done phases and paused/archived plans.

## Phase sequencing

| # | Phase | Doc | Depends on | Repo(s) | Parallelizable |
|---|-------|-----|------------|---------|----------------|
| 1 | Daemon: live progress + lifecycle API | `phase-1-daemon-live-progress-and-lifecycle.md` | — | tools/swarmery | with 3 |
| 2 | Plans UI rework | `phase-2-plans-ui-rework.md` | 1 | tools/swarmery/web | no |
| 3 | Workspace order + agent contracts | `phase-3-workspace-order-and-agent-contracts.md` | — | plugins/core, CLAUDE.md, evals | with 1 |
| 4 | Quality gate | `phase-4-quality-gate.md` | 1, 2, 3 | all | no |

**Critical path:** 1 → 2 → 4. Phase 3 runs in parallel with 1/2.

## Cross-cutting risks

- **Agent discipline is the real progress fix.** fsnotify makes ticks visible in seconds, but if executors don't tick checkboxes nothing changes. Mitigation: phase 3 makes ticking a hard verification gate in `implementation-agent`, `tech-lead`, and the `run-plan` skill, plus promptfoo eval cases; phase 4 smoke-tests the whole loop.
- **WS contract is frozen.** Adding `plan_updated` must be additive and mirrored in `types.ts` + `docs/ws-protocol.md` in the same commit (phase 1 does the Go+doc side, phase 2 the TS side; the union member is added in phase 1's doc update so tsc in phase 2 stays the single sync check).
- **Dir moves race the scanner.** Archive/restore moves a directory the watcher may be watching. Mitigation: lifecycle handler updates the `tasks` row directly (status, archived_at) and publishes `plan_updated` itself; the next periodic rescan converges (scan is an idempotent upsert keyed on `workspace_id, external_id` — `wsingest.go:653-663` — and external_id does not change on zone move because it is derived from the YYYY/MM/DD path + leaf, which the move preserves).
- **Legacy dated leaf folders** (e.g. `2026-07-25-verification-contour-v2`): left as-is; `agent-work.sh` has a `find()` fallback by slug leaf (line 76). Only the forward rule changes.

## Definition of Done

- Ticking a checkbox in a plan doc (by an agent via Edit, or in the UI drawer) is reflected in the Plans page progress within ~2 s without a manual reload.
- Every phase row is clickable and opens the doc in a preview drawer with interactive checkboxes.
- Each phase shows a status chip (pending / in progress / done / blocked); Activate is visible only for non-done phases of non-paused, non-archived plans with resolved dependencies.
- Plan header exposes Pause / Resume / Archive / Restore; archived plans live under an Archived filter; a fully-ticked plan shows status `done`.
- `agent-work.sh` gains `pause` / `resume` / `restore` (archive = existing `complete`); UI and CLI produce identical filesystem state.
- Both planners emit `phase-N-<slug>.md` + a parseable phase-sequencing table; executor agents carry the mandatory-tick contract; CLAUDE.md §11 (user) + repo CLAUDE.md state "leaf folder = slug without date".
- `make test` green, Go coverage ≥ 70 % floor, `web npm run build` (tsc) green, shellcheck `-S error` clean, `scan-flavor.sh` clean, new promptfoo cases present in `evals/`.
