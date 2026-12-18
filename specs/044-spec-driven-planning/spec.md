# Spec — spec-driven planning: `spec.md` artifact + traceability lint

**Problem.** Workspace plans start at the architecture/phase level; the WHAT/WHY (user-visible outcomes, acceptance criteria) lives only in the README objective paragraph. Nothing checks that every promised outcome is covered by a phase, or that phases don't build things nobody asked for (speculation).

**Users.** The operator reviewing plans in the dashboard; plan-run executors; the Planning Mode wizard.

## User stories

- As an operator, I want a plan to carry a business-level spec so I can review WHAT before reviewing HOW.
- As an operator, I want to see which spec criteria each phase covers — and which are uncovered — before running the plan.
- As an operator, I want the whole-plan run refused while the spec has uncovered criteria, so executors don't burn tokens on an incomplete plan.
- As a planner (wizard or agent), I want the required spec format written into my prompt so plans come out traceable by construction.

## Acceptance criteria

- [x] **SC-1** — wsingest parses an optional `plan/spec.md`: checkbox lines shaped `- [ ] **SC-n** — text` become spec-criteria rows in SQLite; already-indexed plans re-parse (parser version bump v3 → v4).
- [x] **SC-2** — a phase doc header may declare `**Covers:** SC-1, SC-3` (line or `| **Covers** | … |` table-row form); wsingest stores the covered ids per phase.
- [x] **SC-3** — `GET /api/epics` exposes `hasSpec` plus a per-epic `spec` coverage object: criteria with `coveredBy` phase seqs, covered/total counts, and unknown refs (phase covers an id the spec never declared).
- [x] **SC-4** — the Plans page shows a Spec tab (rendered `spec.md` + per-criterion coverage chips + progress bar) only when the plan has a spec; plans without one are visually unchanged.
- [x] **SC-5** — whole-plan run (`POST /api/epics/{taskId}/run`) returns 409 with conflict code `spec_uncovered` when `spec.md` declares criteria and ≥1 is uncovered; plans without `spec.md` behave exactly as today.
- [x] **SC-6** — the Planning Mode prompt and the core planner agents (`implementation-planner`, `task-planner`) instruct writing `spec.md` + `**Covers:**` lines; core plugin semver bumped and marketplace metadata version follows.

## Out of scope

- A separate wizard stage/status for spec approval (would touch the frozen `WizardStatus` contract; follow-up).
- Gating single-phase runs (a phase legitimately covers a subset of criteria).
- Fuzzy/LLM matching of criteria to phases — traceability is explicit ids only.
