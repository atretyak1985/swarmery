# Phase 3 — Wizard UI

Status: Done

Repo: `/Volumes/Work/swarmery` · Branch: `feat/interactive-planning-v2`
Depends on: phase 2 · Estimate: 1–1.5 days
Files touched: `tools/swarmery/web/src/pages/PlanningMode.tsx`, new
`tools/swarmery/web/src/pages/planning/*`, `web/src/api.ts`,
`web/src/api/types.ts`, `web/src/mock/data.ts`

## Objective

Rework the Planning page into the two-pane wizard: structured question card,
running-plan panel, history drawer with expandable AI reasoning, refine modal,
proceed confirmation, and the raw-text fallback. Remove the "Activate plan" board
button. React 19 + Vite 8 + Tailwind 4, strict TS (`npm run build` runs
`tsc --noEmit`).

## Design

### 1. Types — `web/src/api/types.ts` (append near `PlanningStatus`, ~line 1168)

```ts
export interface PlanningOption {
  id: string;
  label: string;
  description?: string;
  pros?: string[];
  cons?: string[];
  isOther?: boolean;
}

export interface PlanningSummary {
  title: string;
  description: string;
  proposedChanges?: string[];
  acceptanceCriteria?: string[];
  suggestedSize?: 'S' | 'M' | 'L';
}

export interface PlanningQuestion {
  id: string;
  type: 'single_select' | 'multi_select';
  question: string;
  description?: string;
  options: PlanningOption[];
  runningPlan?: PlanningSummary;
}

export interface PlanningAnswer {
  kind: 'answer' | 'refine';
  selectedOptionIds?: string[];
  otherText?: string;
  instructions?: string;
}

export interface PlanningTurn {
  seq: number;
  question: PlanningQuestion;
  answer: PlanningAnswer | null;
  reasoning: string;
}

export type PlanningWizardStatus =
  | 'generating' | 'awaiting_answer' | 'proceeding'
  | 'done' | 'failed' | 'cancelled';

export interface PlanningStatus {
  active: boolean;
  sessionUuid: string;
  sessionId: number | null;
  startedAt: string | null;
  status: PlanningWizardStatus | null;   // null ⇒ no session yet (idle)
  currentQuestion: PlanningQuestion | null;
  runningPlan: PlanningSummary | null;
  rawReply: string | null;
  history: PlanningTurn[];
  planDir: string | null;
}
```

(The existing 4-field `PlanningStatus` is extended in place — grep its usages and
fix compile errors; the old fields are unchanged.)

### 2. API client — `web/src/api.ts` (next to `startPlanning`/`cancelPlanning`)

```ts
export function answerPlanning(projectId: number, body: {
  questionId: string; selectedOptionIds: string[]; otherText?: string;
}): Promise<{ status: string }>
export function refinePlanning(projectId: number, instructions: string): Promise<{ status: string }>
export function proceedPlanning(projectId: number): Promise<{ status: string }>
```

All POST to `/api/projects/{id}/planning/{answer|refine|proceed}` following the
fetch-wrapper idiom already used by `startPlanning`.

### 3. Components — new dir `web/src/pages/planning/`

- **`QuestionCard.tsx`** — props `{question, disabled, onSubmit(selected: string[],
  otherText?: string)}`. Renders question + description (existing markdown helper
  if one is used on the page; otherwise plain text with whitespace-pre-wrap),
  radio group (single_select) / checkboxes (multi_select), per-option description,
  collapsible "Pros / Cons" details, "Other" option reveals a textarea (submit
  requires non-empty text when Other selected). Local state only; Submit disabled
  until a selection exists.
- **`RunningPlanPanel.tsx`** — props `{plan: PlanningSummary | null, status,
  onRefine(), onProceed()}`. Title, description, "Proposed changes" and
  "Acceptance criteria" lists, size chip. Footer buttons: «Уточнити» (opens
  RefineModal) and «Продовжуйте за планом» (inline confirm → onProceed). Buttons
  disabled while status ≠ awaiting_answer.
- **`HistoryDrawer.tsx`** — props `{turns: PlanningTurn[], open, onClose}`.
  Right-side overlay panel (same pattern as existing drawers on the page/detail
  rail). Per turn: `Q{seq}` label, question text, "Your response" block (selected
  option labels resolved from `question.options`; Other text; refine instructions
  for kind=refine), collapsible "Show AI Reasoning" (monospace,
  whitespace-pre-wrap, `reasoning`).
- **`RefineModal.tsx`** — props `{open, busy, onClose, onApply(instructions)}`.
  Modal with title "Уточнити план і наступні питання", textarea (placeholder
  mirrors Fusion: "Наприклад: додай поетапний rollout, покрий відновлення після
  збоїв…"), Cancel / Apply.

### 4. PlanningMode.tsx rework

Keep: idle state (idea textarea + Start), the status polling/WS refetch loop, the
done-state settle-poll for the workspace task row, cancel button, session link.
Replace the active-state body:

- `status === 'generating' || 'proceeding'` → spinner + elapsed timer + last
  reasoning snippet (from `history.at(-1)?.reasoning` or live rawReply), plus
  History button.
- `status === 'awaiting_answer' && currentQuestion` → two-pane grid:
  `QuestionCard` (left, ~2/3) + `RunningPlanPanel` (right, ~1/3, sticky).
- `status === 'awaiting_answer' && !currentQuestion && rawReply` → fallback: raw
  reply text + free-text answer box submitting via existing
  `sendSessionMessage(sessionId, text)` (unchanged behavior).
- `status === 'done'` → existing "Plan ready" block + link to Plans; **delete the
  "Activate plan" button and its `activatePlan` handler/api import** (board
  decoupling; backend removal is phase 4, the button dies here).
- `status === 'failed'` → error card with "Start again" (re-run startPlanning with
  the same idea prefilled).
- Header: History toggle (drawer), cancel.
- Data flow: single `loadStatus()` fetching the extended DTO; refetch on
  `session_updated`/`task_updated` WS frames (existing `useLiveUpdates` wiring) +
  keep the 4s poll as reconcile net while active. Optimistic: after
  `answerPlanning` resolves, set local status to `generating` immediately.
- Answer submit errors (409 wrong question/not awaiting) → toast + forced
  `loadStatus()` (server state wins).

### 5. Mock data — `web/src/mock/data.ts`

Extend the planning mock so `VITE_MOCK=true npm run dev` shows: awaiting_answer
with a 3-option question (one with pros/cons, one isOther), a running plan, and a
2-turn history. Follow the file's existing mock-shape conventions.

## Copy-paste agent prompt

```
You are implementing Phase 3 of "Interactive Planning v2" in /Volumes/Work/swarmery.
Branch feat/interactive-planning-v2 (phases 1-2 merged — verify GET /api/projects/{id}/planning returns the extended DTO by reading tools/swarmery/internal/api/planning.go; if not, STOP and report).

READ FIRST:
1. /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/spec.md
2. This phase doc — Design is the contract (type names/fields must match the Go DTO exactly).
3. tools/swarmery/web/src/pages/PlanningMode.tsx (entire file — you are reworking it; preserve idle/done/settle-poll/cancel logic)
4. tools/swarmery/web/src/api.ts (fetch wrapper idiom) and web/src/api/types.ts (PlanningStatus)
5. tools/swarmery/web/src/lib/ws.ts (useLiveUpdates) and one existing drawer/modal component for the house style (e.g. the TaskDrawer used by Board.tsx)
6. Screenshots of the target UX: /Volumes/Work/swarmery/Temp/screens/*.png (history panel, reasoning blocks, refine modal)

TASKS (one conventional commit per task):
1. Types (Design §1) + API client fns (Design §2). Run cd tools/swarmery/web && npx tsc --noEmit — fix every usage of the old PlanningStatus.
2. Components QuestionCard, RunningPlanPanel, HistoryDrawer, RefineModal (Design §3) under web/src/pages/planning/. Match the app's existing Tailwind styling/theme tokens (inspect Board.tsx / Plans.tsx for palette classes); label buttons «Уточнити» and «Продовжуйте за планом».
3. Rework PlanningMode.tsx per Design §4, including DELETING the "Activate plan" button + its handler and unused imports.
4. Mock data (Design §5); verify with VITE_MOCK=true npm run dev and check the wizard renders (screenshot via Playwright MCP if available).
5. Verify: cd tools/swarmery/web && npm run build (tsc + vite, must be clean). Then cd tools/swarmery && make build (embeds the SPA) and make test.

DO NOT: touch Go code except none; do not remove the raw-text fallback path; no new npm dependencies.

TICK CONTRACT (live progress — do this DURING the work, not at the end): the dashboard renders this doc's checkboxes live. The moment you START this phase (before task 1), add a line `Status: In progress` directly under the H1 of this doc — the dashboard flags the phase as in-progress from that moment; remove or leave the line once every checkbox is ticked (all-ticked = done). The moment a numbered task's verification passes, edit /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/plan/phase-3-wizard-ui.md and flip every acceptance-criteria checkbox that task satisfies from "- [ ]" to "- [x]". One edit per completed task, immediately after its verification passes — never batched at the end.

REPORT BACK: commits, npm run build output tail, and screenshots (mock mode) of: question card with pros/cons open, running plan panel, history drawer with reasoning expanded, refine modal.
```

## Acceptance criteria

- [x] Extended `PlanningStatus` + `PlanningQuestion`/`PlanningSummary`/`PlanningTurn` types compile and mirror the Go DTO field-for-field
- [x] Wizard renders: question card (radio/checkbox, option descriptions, collapsible pros/cons, Other-textarea), running plan panel, refine modal, history drawer with per-turn "Show AI Reasoning"
- [x] Answer submit → optimistic `generating` state → next question appears on WS/poll refetch; refine and proceed wired to their endpoints
- [x] Raw-text fallback path preserved (no currentQuestion + rawReply ⇒ free-text UX; submits via the answer endpoint's raw mode — questionId "" + otherText — which owns the resume, per the phase-2 contract, not sendSessionMessage)
- [x] "Activate plan" button and handler removed from PlanningMode.tsx
- [x] Mock mode demonstrates the full wizard; `npm run build` clean; `make build && make test` green

## Completion Report

Planning page reworked into the Fusion-style two-pane wizard: `QuestionCard` (radio/checkbox,
pros/cons, Other-textarea), `RunningPlanPanel`, `HistoryDrawer` with per-turn AI reasoning,
`RefineModal`; raw-text fallback preserved; the "Activate plan" button and handler deleted.
Full mock-mode interview demo for VITE_MOCK development.

- Commits: `f59bcfe` (TS contract + client fns), `b5d84cf` (components), `27f48df` (PlanningMode
  rework + Activate deleted), `44512aa` (mock), `658a7e1` (a11y + stale-GET race fixes)
- Verification: `npm run build` (tsc + vite) clean; `make build && make test` green
- Deviations: none
