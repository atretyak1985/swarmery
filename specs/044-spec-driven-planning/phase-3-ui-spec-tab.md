# Phase 3 — Plans UI Spec tab + coverage

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`) |
| **Branch** | `feat/spec-driven-planning` |
| **Depends on** | 2 |
| **Covers** | SC-4 |
| **Estimate** | ~2h |

## Objective

Render the spec on the Plans page: a `spec` tab on the plan detail (markdown + per-criterion coverage + progress bar), visible only when the plan has a `spec.md`. Plans without a spec look exactly as today.

## Design

All paths under `tools/swarmery/web/src/`.

### Types (`api/types.ts`)

Next to `Epic` (~:2769), mirroring the Go json tags from Phase 2:

```ts
export interface SpecCriterion {
  cid: string
  text: string
  done: boolean
  coveredBy: number[] // phase seqs; empty = uncovered
}
export interface SpecUnknownRef {
  seq: number
  cid: string
}
export interface EpicSpec {
  criteria: SpecCriterion[]
  covered: number
  total: number
  unknownRefs: SpecUnknownRef[]
}
```

`Epic` gains `hasSpec: boolean` and `spec: EpicSpec | null`.

### Plans page (`pages/Plans.tsx`)

- `PlanDetailTab` (:367): `'plan' | 'spec' | 'summary' | 'edit'`.
- `PlanDetailPanel` (:2149): tabs array (:2165-2169) — insert `spec` after `plan`, present only when `epic.hasSpec`; degrade like the summary idiom at :2164 (`tab === 'spec' && !epic.hasSpec → 'plan'`); body switch (:2193-2199) gains the `spec` case.
- New `PlanSpec({ epic }: { epic: Epic })` component next to `PlanReadme` (:2205):
  - doc: `usePlanDoc(epic.taskId, 'spec.md', null)` (:1361) → `<Markdown text={...} />` (`lib/markdown.tsx:276`).
  - coverage rail above the doc, only when `epic.spec` is non-null: `<RailSection>` (:1688) titled `coverage` containing `<ProgressBar done={spec.covered} total={spec.total} />` (:2313) and one row per criterion: ✓/○ glyph (reuse the `ChecksList` visual language, :1702), the `cid` in a mono chip, the text, then either phase chips (`phaseChip()` tone, :230) `P{seq}` per `coveredBy` entry, or an amber `uncovered` chip (follow `OUTCOME_CHIP` amber tone, :248).
  - `unknownRefs.length > 0` ⇒ amber note line: `phase {seq} covers {cid}, which the spec never declares` per ref.
- Plan action row (:866-907): when `epic.hasSpec && epic.spec`, add a small text chip `spec {covered}/{total}` (tooltip via `data-tip`: "spec coverage — criteria covered by at least one phase") next to the summary button, amber when `covered < total`, green tone when full.
- Update the tab-contract header comment (:17-23).

### Mocks (`mock/data.ts`)

- `epics()` (:2193): give the taskId-7011 epic `hasSpec: true` and a `spec` object (3 criteria: two covered by seqs [1]/[2], one uncovered; one unknownRef `{seq: 2, cid: 'SC-9'}`); every other mock epic gets `hasSpec: false, spec: null`.
- `planDoc()` (:2249): add a `spec.md` branch returning a small canned spec (heading, one user story, `## Acceptance criteria` with the same 3 `- [ ] **SC-n** — …` lines).

## Agent prompt (copy-paste)

> You are working in the git worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning` (branch `feat/spec-driven-planning`). Phases 1–2 are committed: the API now serves `hasSpec` + `spec` on each epic (shape in the Design section). Do NOT touch the main checkout. Work only under `tools/swarmery/web/`.
>
> **Read first:** `web/src/pages/Plans.tsx` header comment :1-44 and the anchors named in Design (tab union :367, `PlanDetailPanel` :2149-2199, `PlanReadme` :2205, `usePlanDoc` :1361, `ChecksList` :1702, `ProgressBar` :2313, `RailSection` :1688, `phaseChip` :230, `OUTCOME_CHIP` :248, action row :866-907); `web/src/api/types.ts` Epic block ~:2769; `web/src/mock/data.ts` :2193 and :2249; `web/src/lib/markdown.tsx` :276.
>
> **Tasks (implement exactly the Design section above):**
> 1. `api/types.ts`: `SpecCriterion`, `SpecUnknownRef`, `EpicSpec`; extend `Epic`.
> 2. `pages/Plans.tsx`: tab union + tabs array + degradation + body case + `PlanSpec` component + action-row chip + header-comment update. Match existing Tailwind token idiom (`ink`, `line`, `surface2`, amber/green tones) — no new CSS.
> 3. `mock/data.ts`: both branches, so `VITE_MOCK` mode renders the tab without a daemon.
>
> **Verify (must be green, paste output):**
> `cd /Volumes/Work/swarmery-worktrees/spec-driven-planning/tools/swarmery/web && npm run build`
> (if `node_modules` is missing in the worktree, run `npm ci` first).
>
> **Commit** as `feat(swarmery): ✨ Plans spec tab — coverage chips + spec_uncovered surfacing` staging only touched files, then **report back**: files changed, build output tail, deviations.

## Acceptance criteria

- [x] Plan detail shows a `spec` tab only when `epic.hasSpec`; selecting it renders spec.md markdown plus the coverage rail (progress bar, per-criterion covered-by phase chips, amber `uncovered`, unknown-ref notes).
- [x] Action row shows the `spec n/m` chip (amber when incomplete) only for plans with a spec; spec-less plans render pixel-identical to before.
- [x] Mock mode (`VITE_MOCK`) renders the tab end-to-end with the canned spec.
- [x] `npm run build` (tsc + vite) green in the worktree; work committed on `feat/spec-driven-planning`.

## Completion Report

**Shipped** (commit `c1ce258` on `feat/spec-driven-planning`, worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`):

- `tools/swarmery/web/src/api/types.ts` — `SpecCriterion`, `SpecUnknownRef`, `EpicSpec` interfaces mirroring the Go DTOs from `dbd9c71` (json names verified against `internal/api/epics.go`); `Epic` gained `hasSpec: boolean` and `spec: EpicSpec | null`.
- `tools/swarmery/web/src/pages/Plans.tsx` — `PlanDetailTab` union gained `'spec'`; `PlanDetailPanel` inserts the Spec tab after Plan only when `epic.hasSpec`, degrades a stale `spec` selection to `plan` (same idiom as summary), and routes the body case to the new `PlanSpec` component (spec.md via `usePlanDoc` → `<Markdown>`, coverage `RailSection` with `ProgressBar`, ✓/○ glyphs, mono cid chips, `P{seq}` phase chips toned via `phaseChip(phaseStatus(...))`, amber `uncovered` chips, amber unknown-ref notes). Action row renders a `spec {covered}/{total}` chip (amber `<` total, green when full, `data-tip` tooltip) next to the summary button only when `epic.hasSpec && epic.spec`. Tab-contract header comment updated.
- `tools/swarmery/web/src/mock/data.ts` — epic 7011 gained `hasSpec: true` + a 3-criterion spec (SC-1→[1], SC-2→[2], SC-3 uncovered; unknownRef `{seq: 2, cid: 'SC-9'}`); epic 7010 gained `hasSpec: false, spec: null`; `planDoc()` serves a canned `spec.md` for 7011 with the same 3 `- [ ] **SC-n** — …` lines.

**Verification**: `npm run build` (tsc + vite) exit 0 in the worktree — `✓ built`, Plans chunk 55.61 kB. Spec-less plans are unchanged: every new surface is gated behind `epic.hasSpec` / `epic.spec !== null`.

**Re-verification (2026-08-11 re-run, worktree `phase-6971`)**: fast-forwarded onto `c1ce258`, re-ran `npm run build` — green (`✓ built in 272ms`). Live `VITE_MOCK=1` browser smoke via Playwright against `/p/swarmery/plans`: epic 7011 shows the `spec 2/3` action-row chip and the Spec tab; the tab renders the coverage rail (2/3 progress bar; SC-1→P1, SC-2→P2, SC-3 amber `uncovered`; note "phase 2 covers SC-9, which the spec never declares") above the rendered spec.md; spec-less epic 7010 shows no chip and no Spec tab. The prior report's "not a live browser session" caveat is now closed.

**Deviations**: two judgment calls inside the design's degrees of freedom — (1) the `P{seq}` chips take their tone from the covering phase's own derived status via `phaseChip(phaseStatus(p, resolvedSeqs), false)` (the literal reading of "phaseChip() tone"), falling back to the pending tone for a seq with no matching phase; (2) the action-row `spec n/m` chip is a non-interactive `span` (the design says "text chip", unlike the explicitly-button summary sibling). Mock-mode rendering was verified by types + build, not a live browser session.
