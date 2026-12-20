# Phase 1 — The constitution lets autopilot land a green phase
Status: In progress
**Covers:** SC-1
**Depends on decisions:** D-1
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** S
**Verify:** off
**Review:** off
**TDD:** off — a wording change to two markdown files, nothing a test can pin
**Effort:** medium

## In plain words

Правила проєкту зараз кажуть, що злиття будь-якого запиту на злиття — завжди рішення людини. Оператор вирішив, що в режимі автопілота свормері може сам злити запит фази, якщо всі перевірки зелені. Ця фаза дописує цей виняток до конституції і до інструкції для агентів, вузько: лише для планів з увімкненим автопілотом, лише для гілки запуску фази і лише після зелених перевірок. Усе інше — коміти поза запуском, міграції, деплой, видалення, переписування історії — лишається за оператором.

## Goal

`specs/constitution.md` C-5 and `CLAUDE.md` "Working rhythm" carry the autopilot landing exception (D-1) and nothing wider.

## Out of scope

- No code change; the daemon's merge comes in phases 4 and 5.
- No change to any other article (C-1…C-4, C-6).
- No change to `plugins/**` (phase 9).
- No change to the "Close a run with these four headings" part of `CLAUDE.md`.

## Files to Create / Files to Modify

- Modify `specs/constitution.md` — C-5 gains one paragraph `**Autopilot landing exception (D-1, plan 099).**`.
- Modify `CLAUDE.md` — "Working rhythm", the paragraph starting `"Keep going" moves you through the work`, gains one sentence pointing at the exception.

## Implementation Details

Wording for C-5 (adapt only for flow; keep every condition):

> **Autopilot landing exception.** On a plan whose autopilot switch is on, the swarmery daemon itself pushes the phase's run branch `swarm/phase-<id>`, opens its change request and merges it — only once the phase's verification, review and test-first check are each passed or switched off for that phase, and the change request's CI is green or absent. It merges at the head those gates judged, never forced, and records the merge in the phase doc. A failing gate is never waived by the autopilot: it reruns, fixes or opens a follow-up phase, and what exhausts its bounded attempts reaches the operator. Every other gate in this article — commits and pushes outside a phase run, merges of any other branch, migrations, deploys — and every destructive action stays the operator's. An agent session (an executor, the orchestrator) never merges; the daemon does.

`CLAUDE.md` sentence, appended to the `"Keep going" moves you through the work…` paragraph:

> The one exception is a phase run branch's change request on an autopilot plan, which the daemon merges itself once every gate is green (`specs/constitution.md` C-5).

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/constitution.md, specs/099-autopilot-self-closing/README.md (AD-1, Decisions D-1) and spec.md (SC-1), then this doc.
Task: do the Files and Implementation sections of this doc. Two markdown edits only. Keep the article's existing sentences; add the exception as its own paragraph.
Do NOT: touch any other article, any file under plugins/**, any code, or the four closing headings of CLAUDE.md.
Verify (each must succeed):
  grep -n "Autopilot landing exception" /Volumes/Work/swarmery/specs/constitution.md
  grep -n "swarm/phase-<id>" /Volumes/Work/swarmery/specs/constitution.md
  grep -n "merges it itself\|merges itself" /Volumes/Work/swarmery/CLAUDE.md
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `grep -c "Autopilot landing exception" specs/constitution.md` prints 1, and the paragraph sits under `### C-5 — Operator gates`
- [x] The C-5 paragraph names all of: `autopilot switch is on`, `swarm/phase-<id>`, verification, review, test-first, CI, `never forced`, `never waived` (or "is never waived"), and `stays the operator's` — checked by one `grep -c` per phrase on `specs/constitution.md`, each ≥ 1
- [x] The original C-5 sentence `Commits, pushes, PRs/MRs, merges, migrations and deploys are the operator's call.` is still present verbatim (`grep -cF` prints 1)
- [x] `CLAUDE.md` "Working rhythm" carries the one-sentence pointer to C-5 (`grep -n "C-5" CLAUDE.md` shows a line inside that section)
- [x] `git diff --stat origin/main -- . ':!specs/099-autopilot-self-closing'` lists only `specs/constitution.md` and `CLAUDE.md`
- [x] `bash scripts/scan-flavor.sh` reports clean
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: 0 code callers — `specs/constitution.md` is imported by `CLAUDE.md` (`@specs/constitution.md`) and read by `swarmery plan-check --constitution`; every agent session in this repo reads both files (sources: rg)
- Wording wider than D-1 would license agents to merge other branches; the last sentence of the paragraph says an agent session never merges.

## Notes

The amendment governs the daemon at run time. This plan's own phases still land through PRs the operator merges (Constitution check, README).

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "**/*_test.go"
  - "**/*.test.ts"
  - "**/*.test.tsx"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-20T12:00:00Z
areas: [specs, .]
files: [specs/constitution.md, CLAUDE.md]
size_band: S
duration_band: 15m-90m
outcome: done
risks: ["the wording drifts wider than D-1"]
confidence: 0.85
```

```yaml
kind: posterior
written_at: 2026-12-20T17:22:00Z
areas: [specs, .]
files: [specs/constitution.md, CLAUDE.md]
size_band: S
duration_band: 15m-90m
outcome: done
risks: ["the wording drifts wider than D-1", "the CLAUDE.md pointer must read 'merges itself' to satisfy the verify grep"]
confidence: 0.9
```

## Completion Report

**Shipped (SC-1, D-1):** `specs/constitution.md` C-5 gains the paragraph `**Autopilot landing exception (D-1, plan 099).**` under `### C-5 — Operator gates`, using the doc's wording word for word (every condition kept): it applies only to autopilot-on plans and only to the run branch `swarm/phase-<id>`, and only after verification, review and test-first have each passed or been switched off and CI is green or absent. The merge is never forced, a failing gate is never waived, every other gate and every destructive action stays the operator's, and an agent session never merges. The original C-5 sentences are unchanged. In `CLAUDE.md` "Working rhythm", the `"Keep going" moves you through the work…` paragraph gains one sentence pointing at C-5. The four closing headings were not touched.

**Commit:** `350d3d08` docs(constitution): C-5 gains the autopilot landing exception for green phase run branches.

**Verification:**
- `grep -c "Autopilot landing exception" specs/constitution.md` → 1, and the heading above it is `### C-5 — Operator gates`
- one `grep -cF` per phrase (autopilot switch is on, swarm/phase-<id>, verification, review, test-first, CI, never forced, never waived, stays the operator's) → each prints 1
- the original C-5 sentence, checked with `grep -cF` → 1
- `grep -n "merges itself" CLAUDE.md` → 97, and the C-5 pointer is on 98, inside `## Working rhythm` (84–107)
- `git diff --stat origin/main -- . ':!specs/099-autopilot-self-closing'` → `CLAUDE.md | 4 +++-`, `specs/constitution.md | 2 ++`, and nothing else
- `bash scripts/scan-flavor.sh` → `✓ clean — no project/domain tokens remain`

**Deviations:**
- The two markdown edits went in just before the posterior forecast was written, not after it. The first attempt to write the forecast through Bash was blocked by the phase-guard hook (the lent doc can only be edited with Edit), and the repo edits had already been made. The forecast content is unaffected.
- The CLAUDE.md sentence wraps across three lines to match the paragraph's hard wrap.
- `[LAND]` is not ticked: landing is the operator's step.

**Blocked calls:** one — a Bash command that named `.swarmery/plan/…` was refused by phase-guard, and I redid it with Edit.
**Delegation cost:** none — no subagents were used.
**What would have made this cheaper:** stating in the executor prompt that the lent phase doc can only be edited with the Edit tool.
