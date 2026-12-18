# Phase 4 — The phase card separates process state from document state

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (`tools/swarmery/web`) |
| **Branch** | `fix/phase-card-process-vs-doc-state` |
| **Depends on** | Phase 1 |
| **Estimate** | 3–5 h |

## Objective

Every chip on a phase row must say what it measures. A reader must be able to answer
"is anything running right now?" from the card alone, without cross-checking the daemon log.

## Background (verified 2026-07-29)

One observed card read:

```
Phase 2 — `/api/usage` provider contract + estimate migration
in progress          no activity · 1h 7m          ← #1        11/12        Run done
```

Four signals, three different sources, and no reading of them is coherent:

- **`in progress`** — `web/src/pages/Plans.tsx:78-91 phaseStatus`. Derived only from
  checkboxes and dependencies; `p.runState` is never consulted. Line 88 returns
  `in_progress` for any phase with `checkboxesDone > 0`.
- **`no activity · 1h 7m`** — `Plans.tsx:155-173 PhaseActivity`, the age of the phase
  doc's last edit. Its tooltip says *"the executor may be stuck"*, which is a claim about
  a process that, here, had already exited.
- **`Run done`** — `Plans.tsx:993-1000`. Not a button: a `<span>` reporting that the *last*
  run ended with `outcome === 'completed'`, i.e. `run_checkboxes_after >= total` at the
  moment it ended (`internal/phasediag/outcome.go:35`). It is compared against a live
  `11/12` measured now. The two legitimately disagree after the doc changes.

A second, related defect: because `phaseStatus` ignores `runState`, a phase that is
actively running renders as `blocked` when its dependency is unresolved. Observed on
Phase 3 (`depends_on=[2]`, Phase 2 at 11/12) while a run was in flight.

## Design

### 4.1 A live run wins the status chip

In `phaseStatus` (`Plans.tsx:78`), before the dependency gate at line 87:

```ts
// A run in flight is the strongest statement about a phase — stronger than a
// dependency gate computed from checkboxes the run is in the middle of ticking.
if (p.runState === 'running') return 'in_progress';
```

Keep the existing precedence otherwise: resolved board column → all checkboxes ticked →
`docStatus === 'in_progress'` → dependency gate → partial progress.

### 4.2 Chips say what they measure

`PHASE_CHIP` (`Plans.tsx:177-182`) currently labels the derived-from-checkboxes state
`in progress`, which reads as "a process is running". Relabel so the doc-derived states
are unmistakably about the document, and reserve running language for the run:

| state | current label | new label |
|---|---|---|
| `done` | `done` | `done` |
| `in_progress` (no live run) | `in progress` | `started` |
| `in_progress` (live run) | `in progress` | `running` |
| `blocked` | `blocked` | `blocked` |
| `pending` | `pending` | `pending` |

The `running` variant needs `phaseStatus`'s result plus `p.runState`; compute it at the
call site rather than widening the `PhaseStatus` union, so the dependency/checkbox logic
stays a pure function of the doc.

### 4.3 `PhaseActivity` stops claiming a process is stuck

`PhaseActivity` (`Plans.tsx:155-173`) is a liveness pulse and only makes sense while a run
is live. Gate it on `p.runState === 'running'`. For a phase with no live run, replace it
with a neutral, non-alarming `edited <ago>` label driven by the same `docUpdatedAt`, and
drop the "the executor may be stuck" tooltip from that path — with no process running,
there is no executor to be stuck.

### 4.4 The outcome chip is dated

`Run done` / the unresolved-outcome chips (`Plans.tsx:963-1007`) describe the last run,
not the present. Relabel the completed chip to `last run: done` and extend its tooltip to
state the count it was measured at versus the live count when they disagree, e.g.
*"the run ticked every criterion (12/12); the doc has since changed to 11/12"*. The DTO
already carries what is needed — `runCheckboxesBefore`/`runCheckboxesAfter` are exposed
through `internal/api/epics.go` and feed `phasediag.OutcomeFromRow`.

Keep the existing `RunOutcomeChip` behaviour for `noop`/`partial`/`failed` untouched — the
comment at `Plans.tsx:184-187` explains why those must stay clickable, and that reasoning
is unaffected.

### 4.5 Depends on Phase 1

Until run state survives a re-index, `p.runState` is not trustworthy input — the whole
`run_*` family can be reset to `idle` under a live run. Do not start this phase before
Phase 1 is merged.

## Agent prompt (copy-paste)

> You are implementing Phase 4 of the plan at
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/29/plan-run-recovery-and-phase-status/plan/`.
> Phase 1 of this plan must be merged first — this phase trusts `runState`, and Phase 1 is
> what makes it trustworthy.
>
> Repo: `/Volumes/Work/swarmery`. Branch `fix/phase-card-process-vs-doc-state` off `dev`.
> Frontend lives in `tools/swarmery/web` (React 19 + Vite 8 + Tailwind 4).
>
> **Read first:**
> - `plan/phase-4-phase-card-truth.md` (this doc)
> - `tools/swarmery/web/src/pages/Plans.tsx` lines 70-220 (status derivation, chips,
>   `PhaseActivity`, outcome chips) and 900-1030 (the phase row) and 1570-1730 (the
>   second render site — keep both in sync)
> - `tools/swarmery/internal/phasediag/outcome.go` (what `completed`/`partial`/`noop` mean)
> - `tools/swarmery/internal/api/epics.go` lines 285-340 (the phase DTO's fields)
>
> **Tasks**
> 1. `phaseStatus`: a `running` phase is `in_progress`, ahead of the dependency gate.
> 2. Relabel the chips per the table in the Design section; compute the `running` variant
>    at the call site without widening the `PhaseStatus` union.
> 3. Gate `PhaseActivity` on a live run; give the no-run case a neutral `edited <ago>`
>    label with no stuck-executor tooltip.
> 4. Relabel the completed outcome chip to `last run: done` and extend its tooltip to
>    disclose the measured-vs-live counts when they differ.
> 5. Leave `RunOutcomeChip` for `noop`/`partial`/`failed` behaviourally unchanged.
> 6. Apply every change to BOTH render sites in `Plans.tsx` (~1008 and ~1717) — they
>    currently duplicate this markup; if you factor them into one component, say so.
>
> **Verification**
> ```bash
> cd /Volumes/Work/swarmery/tools/swarmery/web
> npm run build          # includes tsc --noEmit
> ```
> Then, against a live daemon (`cd tools/swarmery && make install`), on a plan with a
> phase mid-run, confirm on `http://localhost:7777/p/swarmery/plans`:
> a running phase never shows `blocked` or `pending`; a phase with no live run shows no
> pulsing liveness dot.
>
> **Report back**: a before/after of the chip set for the three states (running,
> started-but-idle, blocked), whether you unified the two render sites, and the
> `npm run build` summary. Do not change any Go file in this phase.

## Acceptance criteria

- [x] `phaseStatus` returns `in_progress` for `runState === 'running'`, evaluated before
      the dependency gate.
- [x] A phase with a live run never renders `blocked` or `pending`.
- [x] The doc-derived partial state is labelled `started`; only a live run is labelled `running`.
- [x] The `PhaseStatus` union is unchanged (the running variant is resolved at the call site).
- [x] `PhaseActivity`'s pulsing dot and stuck-executor tooltip appear only while
      `runState === 'running'`; otherwise a neutral `edited <ago>` label is shown.
- [x] The completed outcome chip reads `last run: done` and its tooltip discloses the
      measured count versus the live count when they differ.
- [x] `noop`/`partial`/`failed` chips remain clickable and open the diagnosis modal as before.
- [x] Both render sites in `Plans.tsx` reflect every change.
- [x] No Go files changed in this phase; `cd web && npm run build` passes.
