# Phase 5 — Web: outcome chips, `RunOutcomeModal`, retry in list and rail

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` |
| **Depends on** | Phase 4 |
| **Estimate** | ~3 h |

## Precondition

```bash
cd /Volumes/Work/swarmery/tools/swarmery
grep -n 'RunOutcome' internal/api/epics.go                  # phase 4 landed
grep -n 'phaseDiagnosis' internal/api/routes.go             # phase 4 landed
curl -s localhost:7777/api/epics | head -c 200              # daemon serves the new DTO
```

If `runOutcome` is absent from the DTO, phase 4 is not merged into this branch — stop and
report which branch holds it.

## Objective

Stop rendering a green success chip on a phase where nothing landed. Give every
non-completed terminal outcome a `Retry run` button and a modal that names the blockers
and the executor's own explanation.

## Design

### 1. Types

**Modify:** `tools/swarmery/web/src/api/types.ts`

Next to the existing `PhaseRunState` (used at `types.ts:2114`):

```ts
/** What a run ACHIEVED, derived server-side — mirrors internal/phasediag.Outcome.
 *  Distinct from PhaseRunState, which only says how the process ended. */
export type PhaseRunOutcome = 'idle' | 'running' | 'completed' | 'partial' | 'noop' | 'failed';

/** One reason a phase did not progress — mirrors phasediag.Blocker. */
export interface PhaseBlocker {
  kind: 'dep-incomplete' | 'dep-unmerged' | 'branch-blocks-retry' | 'branch-dirty' | 'no-criteria';
  summary: string;
  detail: string;
}

/** The executor's own last word — mirrors phasediag.AgentMessage. */
export interface PhaseAgentMessage {
  sessionUuid: string;
  text: string;
  truncated: boolean;
}

/** On-demand phase-run diagnosis — mirrors phasediag.Diagnosis. */
export interface PhaseDiagnosis {
  phaseId: number;
  seq: number;
  name: string;
  runOutcome: PhaseRunOutcome;
  criteriaTotal: number;
  /** null when the run predates measurement — render "not measured", never 0. */
  criteriaBefore: number | null;
  criteriaAfter: number;
  runStartedAt: string | null;
  runEndedAt: string | null;
  runError: string | null;
  blockers: PhaseBlocker[];
  agentMessage: PhaseAgentMessage | null;
}
```

Add to `EpicPhase` (after `runError`, `types.ts:2118`):

```ts
  /** Derived: what the run achieved, as opposed to how the process ended. */
  runOutcome: PhaseRunOutcome;
  runEndedAt: string | null;
  /** Ticked-criteria count snapshotted at run start; null for pre-0041 rows. */
  runCheckboxesBefore: number | null;
```

**Modify:** `tools/swarmery/web/src/mock/data.ts:1282-1330` — the phase factory's `run`
`Partial<Pick<…>>` and its defaults gain the three fields (`runOutcome: 'idle'`,
`runEndedAt: null`, `runCheckboxesBefore: null`), and the seeded `runState: 'done'` phase
at `data.ts:1330` gets a matching `runOutcome`. Without this `tsc --noEmit` fails.

### 2. API client

**Modify:** `tools/swarmery/web/src/api.ts` (next to `runEpicPhase`, `api.ts:1366`)

```ts
export async function fetchPhaseDiagnosis(
  taskId: number,
  phaseId: number,
): Promise<PhaseDiagnosis> {
  if (MOCK) return MOCK_PHASE_DIAGNOSIS;
  const res = await fetch(
    `/api/epics/${String(taskId)}/phases/${String(phaseId)}/diagnosis`,
  );
  if (!res.ok) throw new Error(`diagnosis failed (${String(res.status)})`);
  return (await res.json()) as PhaseDiagnosis;
}

export async function deletePhaseRunBranch(
  taskId: number,
  phaseId: number,
): Promise<{ deleted: boolean; branch: string }> {
  if (MOCK) return { deleted: true, branch: `swarm/phase-${String(phaseId)}` };
  const res = await fetch(
    `/api/epics/${String(taskId)}/phases/${String(phaseId)}/branch`,
    { method: 'DELETE' },
  );
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? `branch delete failed (${String(res.status)})`);
  }
  return (await res.json()) as { deleted: boolean; branch: string };
}
```

`runEpicPhase` (`api.ts:1366-1379`) already throws `body.error`; widen its catch so the
409 `branchDirty` body's `branch` and `commitsAhead` survive onto the thrown error:

```ts
    const body = (await res.json().catch(() => ({}))) as {
      error?: string;
      branch?: string;
      commitsAhead?: number;
    };
    const err = new Error(body.error ?? `phase run failed (${String(res.status)})`);
    if (body.branch !== undefined) {
      (err as Error & { branch?: string; commitsAhead?: number }).branch = body.branch;
      (err as Error & { branch?: string; commitsAhead?: number }).commitsAhead =
        body.commitsAhead;
    }
    throw err;
```

### 3. Client-side conflation — the same bug, second site

**Modify:** `tools/swarmery/web/src/pages/Plans.tsx:95-105`

`computeResolvedSeqs` treats a phase as resolved when `p.runState === 'done'`, exactly
the server-side mistake phase 1 removed from `depSatisfied`. It feeds the depends-on
badges and the phase-status derivation, so a 0/7 phase currently marks its dependents
runnable in the UI. Replace that disjunct with `p.runOutcome === 'completed'`:

```ts
    if (
      isResolvedColumn(p.boardColumn) ||
      (p.checkboxesTotal > 0 && p.checkboxesDone === p.checkboxesTotal) ||
      p.runOutcome === 'completed'
    )
```

### 4. Chip rendering

**Modify:** `tools/swarmery/web/src/pages/Plans.tsx:850-915`

The `status === 'done'` branch keeps the green `Run done` chip (`Plans.tsx:854-861`)
**only** when `p.runOutcome === 'completed'`; `✓ summary` is unchanged. The
`p.runState === 'done'` fallback at `Plans.tsx:881-887` — the branch that produced the
misleading chip on phases 3–6 — is replaced by an outcome-driven chip that opens the
modal:

```tsx
const OUTCOME_CHIP: Record<string, { label: (p: EpicPhase) => string; cls: string; title: string }> = {
  noop: {
    label: () => 'ran · no progress',
    cls: 'border-amber/40 bg-amber/10 text-amber',
    title: 'the run finished but ticked no acceptance criteria — click for why',
  },
  partial: {
    label: (p) => `ran · ${String(p.checkboxesDone)}/${String(p.checkboxesTotal)}`,
    cls: 'border-amber/40 bg-amber/10 text-amber',
    title: 'the run ticked some criteria but did not finish the phase — click for why',
  },
  failed: {
    label: () => 'failed',
    cls: 'border-red/40 bg-red/10 text-red',
    title: 'the run failed — click for why',
  },
};
```

For `noop | partial | failed` render the chip as a `<button>` calling
`onOpenOutcome(p.id)`, followed by the existing `Retry run` button (the markup at
`Plans.tsx:905-914` already renders `Retry run` when `runState === 'failed'` — extend its
condition to the three outcomes and key the styling on the outcome rather than on
`runState`).

**Modify:** `tools/swarmery/web/src/pages/Plans.tsx:1467-1500` (`RunStateChip`, the phase
detail header chip — its `case 'done'` renders the same misleading green `Run done`) and
`Plans.tsx:1590-1610` (`PhaseDetailPanel`'s Run button) the same way, so the detail panel
and the list agree. That button is the `Run phase` control which currently fails with
`branch already exists`.

`RunStateChip` switches on `phase.runState`; convert it to switch on `phase.runOutcome`
so the four terminal outcomes are distinguishable, keeping `running` unchanged.

**Plan-run interaction:** `PlansPanel` already computes
`const planRunning = epic.planRun?.runState === 'running'` (`Plans.tsx:586`), and
per-phase Run buttons stand down while a plan run owns the docs. Retry buttons obey the
same rule — disable them (not hide) when `planRunning`, with the existing
disabled-title idiom explaining why. The outcome chip and its modal stay clickable: the
diagnosis is read-only and is exactly what a user wants while a plan run is in flight.

`Plans.tsx` holds the modal's open state (`const [outcomeFor, setOutcomeFor] = useState<number | null>(null)`)
and renders `<RunOutcomeModal … />` at the same level as the detail panel.

### 5. The modal

**Create:** `tools/swarmery/web/src/components/RunOutcomeModal.tsx`

Follow `ImproveModal.tsx`'s structure exactly (`useState` phase union
`loading | ready | error`, `useEffect` fetch on mount, Escape/backdrop close, the same
panel classes). Content:

- **Header** — phase name, `ran <duration>` from `runStartedAt`→`runEndedAt` (reuse the
  existing `fmtElapsed` helper at `Plans.tsx:171`; export it or lift it into the shared
  `components/ui.tsx`, do not copy it), and the outcome chip.
- **Criteria line** — `0 of 7 criteria ticked` (`criteriaAfter` of `criteriaTotal`), with
  `· 3 before this run` appended when `criteriaBefore` is non-null; when it is null the run predates measurement — render `· baseline not measured`, never a fabricated 0.
- **Blockers** — one row per blocker: `summary` in `text-ink`, `detail` in
  `font-mono text-[10px] text-ink-faint`, preserving newlines (`whitespace-pre-line`) so
  `branch-dirty`'s commit subjects list correctly. Empty list renders
  `No blockers detected — the executor exited without ticking criteria; open the session
  to see why.`
- **Agent said** — the excerpt in a bordered block, `…` when `truncated`, with a
  `<Link to={'/sessions/' + agentMessage.sessionUuid}>` labelled `open session`.
- **Actions** — `Delete branch` (rendered **only** when a `branch-dirty` blocker is
  present; calls `deletePhaseRunBranch`, then refetches the diagnosis), `Retry run`
  (calls the same `onRun` handler `Plans.tsx` already owns, then closes), `Close`.

### 6. Error surface for the dirty branch

When `startRun` (`Plans.tsx:354-364`) rejects with an error carrying `branch`, set
`runMsg` to the message and open the modal for that phase, so the user lands directly on
the `branch-dirty` blocker and the `Delete branch` action.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics
Working dir for all commands: /Volumes/Work/swarmery/tools/swarmery/web

Read first, in this order:
  1. ../../../../swarmery-workspace/swarmery/workspace/working/2026/07/28/phase-run-outcome-diagnostics/plan/design.md  (section 8)
  2. src/pages/Plans.tsx:90-110      (computeResolvedSeqs — the client-side conflation)
  3. src/pages/Plans.tsx:800-920     (the phase-row chip/button block you are changing)
  4. src/pages/Plans.tsx:1467-1615   (RunStateChip + PhaseDetailPanel — the detail panel)
  5. src/components/ImproveModal.tsx (the modal idiom to follow EXACTLY)
  6. src/api.ts (runEpicPhase / cancelEpicPhaseRun — grep for them)
  7. src/api/types.ts                (EpicPhase — grep for `interface EpicPhase`)

NOTE: Plans.tsx was substantially rewritten by the plan-level-runs feature (commit
cd4b3e8) — line numbers above are for THAT version. Verify each anchor by grepping for
the symbol before editing; never trust a line number blindly.

Context: a phase whose headless run exited 0 without ticking a single acceptance
criterion currently renders a GREEN "Run done" chip with no retry — see phases 3-6 of the
plugin-drift-visibility plan, each 0/7 or 0/8. The server now exposes runOutcome plus a
diagnosis endpoint; this phase makes the UI tell the truth.

Tasks, in order:

1. src/api/types.ts: add PhaseRunOutcome, PhaseBlocker, PhaseAgentMessage and
   PhaseDiagnosis exactly as specified in the plan doc, and add runOutcome /
   runEndedAt / runCheckboxesBefore to EpicPhase.

2. src/mock/data.ts (~lines 1282-1335): widen the phase factory's `run` Partial and its
   defaults with the three new fields, and give the seeded runState:'done' phase a
   matching runOutcome. `npm run build` must typecheck.

3. src/api.ts: add fetchPhaseDiagnosis() and deletePhaseRunBranch() with MOCK branches
   following the neighbouring functions, and widen runEpicPhase's error path so a 409
   body's branch/commitsAhead ride along on the thrown Error.

4. src/pages/Plans.tsx:
   - computeResolvedSeqs: replace the `p.runState === 'done'` disjunct with
     `p.runOutcome === 'completed'`. This is the client-side twin of the server bug
     phase 1 fixed — a 0/7 phase currently marks its dependents runnable in the UI.
   - Green "Run done" renders ONLY when runOutcome === 'completed'.
   - noop | partial | failed render an amber (red for failed) chip BUTTON that opens the
     modal, plus a "Retry run" button. Amber classes: border-amber/40 bg-amber/10
     text-amber (the token already used in workspace/TaskCard.tsx).
   - Convert RunStateChip to switch on phase.runOutcome (keeping 'running' as is) and
     apply the same chip treatment to PhaseDetailPanel's Run button, so the detail
     panel matches the list.
   - Retry buttons are DISABLED (not hidden) while epic.planRun?.runState === 'running'
     — a plan run owns the docs — using the existing disabled-title idiom. The outcome
     chip and its modal stay clickable: the diagnosis is read-only.
   - Hold `outcomeFor: number | null` state and render <RunOutcomeModal/> when set.
   - In startRun's catch: if the error carries a `branch` property, open the modal for
     that phase in addition to setting runMsg.
   - Export fmtElapsed (or lift it into components/ui.tsx) so the modal reuses it — do
     NOT copy the function.

5. Create src/components/RunOutcomeModal.tsx following ImproveModal.tsx's structure
   (loading|ready|error phase union, fetch on mount, Escape + backdrop close). Sections:
   header (phase name, run duration, outcome chip); criteria line
   ("0 of 7 criteria ticked", plus "· 3 before this run" when criteriaBefore is non-null, and "· baseline not measured" when it is null — never render a fabricated 0);
   blockers list (summary + monospace detail with whitespace-pre-line, and the stated
   empty-state sentence); "Agent said" excerpt with a Link to /sessions/<uuid>; actions
   Delete branch (only when a branch-dirty blocker is present), Retry run, Close.

Verification (paste output in your report):
  npm run build        # includes tsc --noEmit — must be clean
  cd .. && make build && ./swarmery --help >/dev/null && echo BUILD_OK

Then verify against the live daemon and REPORT WHAT YOU SAW:
  - open http://localhost:7777/plans, select the "plugin drift visibility" plan
  - phase 3 must show `ran · no progress`, NOT a green "Run done"
  - its modal must list swarm/phase-697 as a ticked-but-unmerged dependency
  - screenshot both and attach them

Report back: the diff summary per file, the build output, and the two screenshots.
```

## Acceptance criteria

- [x] `PhaseRunOutcome`, `PhaseBlocker`, `PhaseAgentMessage`, `PhaseDiagnosis` exist in `web/src/api/types.ts`, and `EpicPhase` carries `runOutcome`, `runEndedAt`, `runCheckboxesBefore`.
- [x] `web/src/mock/data.ts` supplies the new fields; `npm run build` typechecks clean.
- [x] `fetchPhaseDiagnosis` and `deletePhaseRunBranch` exist in `web/src/api.ts` with MOCK branches, and `runEpicPhase` carries `branch`/`commitsAhead` onto the thrown error.
- [x] `computeResolvedSeqs` resolves a phase on `runOutcome === 'completed'`, not on `runState === 'done'`.
- [x] The green `Run done` chip renders only for `runOutcome === 'completed'`.
- [x] Retry buttons are disabled (with an explanatory title) while a plan run is in flight; the outcome chip and modal remain clickable.
- [x] `noop` renders an amber `ran · no progress` chip-button, `partial` an amber `ran · N/M`, `failed` a red `failed` — each opening the modal, each accompanied by `Retry run`.
- [x] `RunStateChip` and `PhaseDetailPanel` render the same outcome chip and retry affordance as the list.
- [x] `web/src/components/RunOutcomeModal.tsx` exists and renders header, criteria line, blockers (with `whitespace-pre-line` details), the agent excerpt with a session link, and the actions; `Delete branch` appears only when a `branch-dirty` blocker is present.
- [x] `fmtElapsed` is reused, not duplicated.
- [x] A `startRun` rejection carrying `branch` opens the modal for that phase.
- [x] `cd tools/swarmery/web && npm run build` is clean, and `cd tools/swarmery && make build` produces a binary.
- [x] Live check: a `noop` phase renders `ran · no progress` (never a green `Run done`), and its modal names a ticked-but-unmerged dependency branch — verified in the browser, see "Verification record" below.

## Verification record (2026-07-30)

**Builds** — `tools/swarmery/web && npm run build` (tsc --noEmit + vite): clean.
`tools/swarmery && make build && ./swarmery --help` → `BUILD_OK`. `make test`: green
(one flake, `internal/toolproc TestStartParsesDashboardURL`, timed out under parallel
load and passed 3/3 in isolation plus on a full re-run — unrelated, this phase touches
no Go code).

**The literal live target no longer exists.** The criterion was written against
`plugin-drift-visibility` phase 3 at 0/7 with run branch `swarm/phase-697`. On the live
daemon (`localhost:7777`) that plan is now taskId 69 with phase ids **1091–1096**, every
phase **7/7 or 8/8** and `runOutcome: "idle"` — the phases were re-run to completion and
the phase-id generation rolled over since the plan was written. A sweep of all 184 live
phases found `{idle: 183, running: 1}` and **zero** phases in `noop | partial | failed`,
so no real row currently exercises the terminal-outcome chips.

**What was verified instead** — the offline fixture path (`VITE_MOCK=1`), whose
`phaseDiagnosis` mock derives the diagnosis from the seeded phase, at
`/p/swarmery/plans`. Observed in the DOM:

- Phase 1 (`completed`) → green `✓ summary`, **no** retry affordance.
- Phase 3 (`failed`) → red `failed` chip-button + `Retry run`.
- Phase 4 (`noop`) → amber **`ran · no progress`** chip-button + `Retry run`
  (correctly disabled: deps #2/#3 unmet).
- Phase 4's modal: header `Phase 4 · Epics rollup + graph`, `ran 5m 0s`, `no progress`
  chip; criteria line `0 of 6 criteria ticked · 0 before this run`; blockers
  **`phase 2 is ticked but its branch was never merged` / `swarm/phase-2 · 3 commits
  ahead of dev`** (the ticked-but-unmerged dependency the criterion asks for) and
  `this phase's run branch already holds commits` / `swarm/phase-4 · 2 commits ahead`
  with its commit subjects on separate lines (`whitespace-pre-line` confirmed); the
  `agent said` excerpt ending in `…` with an `open session` link; actions
  `Delete branch` (present because a `branch-dirty` blocker is present), `Retry run`,
  `Close`.

`partial` (`ran · N/M`) has no seeded fixture row and no live row, so it was verified by
code inspection only, not in the browser.

**Defect found and fixed during verification.** Every `runEndedAt` in the epics fixture
was authored by this phase (`d279b61`) as `iso(-5100)`-style values, but `iso()` takes
**positive milliseconds ago** (`iso = (msAgo) => new Date(now - msAgo)`; every other call
site in the file uses `iso(<positive> * MIN)`). The negative seconds-shaped arguments put
each run a few *seconds in the future*, so `fmtElapsed` clamped every duration to `0s`
and the modal header read `ran 0s`. All 12 call sites in the epics fixture were converted
to the house convention; the header now reads `ran 5m 0s` and the running phase ticks
`Running · 6m 5s`. Mock-mode only — real API timestamps were never affected.

Screenshots were captured via the Playwright MCP server
(`phase5-list-outcome-chips.png`, `phase5-run-outcome-modal.png`) but land in that
server's own output directory, which is not reachable from this worktree, so they could
not be attached; the DOM snapshots above are the evidence of record.
