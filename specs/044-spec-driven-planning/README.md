# spec-driven planning — `spec.md` artifact + spec↔phase traceability

**Started:** 2026-08-11 · **Status:** archived

**Objective.** Adopt the two highest-leverage ideas from GitHub spec-kit's spec-driven development into swarmery: (1) an optional business-level `plan/spec.md` artifact (WHAT/WHY: user stories + `SC-n` acceptance criteria) rendered as a Spec tab on the Plans page, and (2) a deterministic traceability lint — each phase doc declares `**Covers:** SC-…`, the dashboard shows coverage, and the whole-plan run is gated on full coverage. See `spec.md` in this dir (which itself dogfoods the new format).

## Key architecture decisions

1. **spec.md is optional and additive.** `wsingest` already hashes every `*.md` under `plan/` (`internal/wsingest/epics.go:453` `planHash`), so a `spec.md` edit invalidates the parse gate with no gate change. `phaseDocRe` (`epics.go:37`) does not match `spec.md`, so it never becomes a phase. Plans without `spec.md` are byte-for-byte unaffected — the parser version bump (`epics.go:448`, `"v3"` → `"v4"`) is required so already-indexed plans re-parse and pick up the new fields.
2. **One checkbox parser.** Spec criteria reuse the existing checkbox line shape (`checkboxRe`, `epics.go:35`; the single-definition rule is documented at `epics.go:166-172`) with an id marker: `- [ ] **SC-1** — text`. Only SC-tagged checkboxes are criteria.
3. **Coverage is declared in phase docs, not the spec.** A `**Covers:** SC-1, SC-3` header line (mirroring `parseDocRepo`, `epics.go:144`) keeps the spec WHAT/WHY-pure. Storage mirrors `depends_on`: JSON array in a new `epic_phases.covers` column (`0028_epic_phases.sql:22` precedent).
4. **DB is the display path; files are the gate path.** The Plans list DTO builds coverage from SQLite (`spec_criteria` table + `epic_phases.covers`), like the two-pass `listEpics` (`internal/api/epics.go:170`). The plan-run gate re-reads `spec.md` + phase docs from disk via exported `wsingest.ParseSpecCriteria` / `wsingest.ParseCovers` (import direction proven: `phaserun/service.go:440` already imports wsingest), so the gate is truthful even mid-rescan.
5. **Gate only the whole-plan run.** Insertion point `internal/planrun/service.go:298-304` (after the README read, before `runRoot`), in the admission block so failure leaves no state. New structured `SpecUncoveredError` mirroring `PlanSpansReposError`; API 409 code `spec_uncovered` in `internal/api/runconflict.go`. `hasSpec` follows the `HasSummary` `os.Stat` precedent (`internal/api/epics.go:233-237`).
6. **Prompts make it self-propagating.** The wizard PHASE B prompt (`internal/planning/prompt.go:35-44`) and the core planner agents (`plugins/core/agents/{implementation-planner,task-planner}.md`) get the spec.md + Covers contract, so new plans arrive traceable by construction. Core plugin semver minor bump; marketplace `metadata.version` follows (repo convention).

## Phase sequencing

| # | Phase | Doc | Depends on | Covers |
|---|-------|-----|------------|--------|
| 1 | wsingest spec parser + schema | `phase-1-wsingest-spec-parser.md` | — | SC-1, SC-2 |
| 2 | API coverage DTO + plan-run gate | `phase-2-api-coverage-and-gate.md` | 1 | SC-3, SC-5 |
| 3 | Plans UI Spec tab + coverage | `phase-3-ui-spec-tab.md` | 2 | SC-4 |
| 4 | Planner prompts + core templates | `phase-4-planner-prompts.md` | — | SC-6 |

**Critical path:** 1 → 2 → 3. Phase 4 touches only `internal/planning/prompt*.go` + `plugins/core` and runs in parallel with 1–3. All phases land on one branch `feat/spec-driven-planning` (repo `/Volumes/Work/swarmery`, worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`) → one PR.

## Cross-cutting risks

- **Parser-version trap:** without the `"v4"` bump, plans whose bytes never change are never re-parsed and every new column stays NULL (`epics.go:466-472`). Phase 1 acceptance pins this.
- **`task_artifacts.kind` CHECK constraint** (`0028_epic_phases.sql:38`) does NOT get a new kind — the existing `'plan'` hash gate already covers `spec.md`. No table rebuild.
- **Local test hazard:** `go test ./internal/planrun` hangs on the pre-existing `TestHealStale` (known, not this branch) — all verification commands use `-skip 'TestHealStale'`.
- **Shared checkout:** other agent sessions commit in `/Volumes/Work/swarmery` mid-task — ALL work happens in the dedicated worktree; never switch branches in the main checkout.
- **Frozen contracts:** `WizardStatus` field names and the 6-value planning status union stay untouched (no new wizard stage in this iteration); `epicDTO` only gains fields, never renames.
- **Neutrality ratchet:** `plugins/core` edits must keep `bash scripts/scan-flavor.sh` at "✓ clean".

## Definition of Done

- All SC-1…SC-6 in `spec.md` ticked; each phase's Completion Report filled.
- `cd tools/swarmery && go vet ./... && go test ./internal/wsingest ./internal/store ./internal/api ./internal/planrun -skip 'TestHealStale' ./internal/planning` green.
- `cd tools/swarmery/web && npm run build` green (tsc + vite).
- `bash scripts/scan-flavor.sh` reports ✓ clean.
- PR from `feat/spec-driven-planning` into `main` opened with the coverage screenshot-worthy summary of the new tab and gate.
