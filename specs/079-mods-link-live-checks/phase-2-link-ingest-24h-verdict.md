# Phase 2 — Link-ingest live watch: T0 + 24 h readings and verdict
Status: Done
**Repo:** `/Volumes/Work/swarmery` (read-only; live daemon on `127.0.0.1:7777`) · **Branch:** — · **Depends on:** 1 · **Estimate:** XS (20 min) · **Earliest:** 2026-10-21
**Verify:** off
**Review:** off

## Goal

Carry the parent plan's phase 2 `[MANUAL]` to a verdict: 24 h after the
2026-10-20T09:21Z install of `0.2.2-47-g0f745b58` (bounded link ingest wait, #609
`302be574`), is there any new `link ingest: begin: context canceled` line, and is
the writer pool's wait rate acceptable?

## Files to Create / Files to Modify

- Append `## T0 + 24 h` and `## Verdict` to
  `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/reports/link-live-watch.md`
  (phase 1 wrote `## Install` and `## T0`). No repo changes.

## Implementation Details

- **Same daemon run:** `/api/health` `uptimeSec` now must be ≥ the T0 `uptimeSec`
  + 86 400. If it is smaller, the daemon restarted inside the window: record that,
  tick nothing but criterion 1's "restart detected" note, and stop — the window
  starts over from the restart (re-run this phase ≥ 24 h later).
- Readings exactly as phase 1 (README D1–D3): `build`, `uptimeSec`, cancel-line
  count, two `/api/health` reads 60 s apart → ms/s and Δ waitCount, load average.
- Decision rules:
  - **Keep** when the cancel-line delta since T0 is 0 **and** both rate samples
    (T0 and now) are ≤ 1 000 ms/s (≥17× below the pre-fix repro, README D2).
  - **Investigate** otherwise: create a new workspace plan
    (`agent-work.sh init link-writer-pool-wait infra`) whose phase 1 runs
    `tools/swarmery/scripts/repro-link-stall.sh` with its holder sampler on a
    `sqlite3 ~/.swarmery/swarmery.db ".backup <scratch>/w.db"` copy and names the
    top connection holders (the parent's phase 1 saw `retro.go:660`,
    `health.go:204`, `analytics.go:858`). Do not change `SetMaxOpenConns` here.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (read-only). Live daemon: http://127.0.0.1:7777 (GET only). Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/plan/.
Read first: ../README.md (D1–D3); ../reports/link-live-watch.md (phase 1's T0); this doc's decision rules; /Volumes/Work/swarmery-workspace/swarmery/workspace/archive/2026/10/19/mods-link-followups/plan/phase-2-link-ingest-stall-fix.md (Completion Report).

The report is EXACTLY /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/reports/link-live-watch.md — append to it, never create another.
Rate formula (phase 1 got it wrong once): rate_ms_per_s = (waitDurationMs_b − waitDurationMs_a) / (uptimeSec_b − uptimeSec_a). Use the uptime delta, not an assumed 60. T0's rate is ≈274 ms/s.

Tasks (one checkbox each):
1. Check same-run (uptimeSec ≥ T0 + 86400); take the T0 + 24 h readings; append `## T0 + 24 h` to the report.
2. Compute the cancel-line delta and both rates; append them.
3. Apply the decision rules; append `## Verdict` (keep / investigate, with numbers). For investigate, create the new plan dir and name its path.

Verify (file-backed):
- curl -s http://127.0.0.1:7777/api/health
- grep -c "link ingest: begin: context canceled" ~/.swarmery/logs/swarmery.err.log
- grep -n "^## Verdict" /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/reports/link-live-watch.md

Do NOT: restart or reinstall the daemon; write to the live DB; run `swarmery backup`; change code; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc. The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. When the last criterion is ticked, fill `## Completion Report` (≤50 lines) incl. Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty.

Report back: keep / investigate, the cancel delta, both wait rates.
```

## Dependencies

Phase 1 (the T0 readings). Time-gated: Earliest 2026-10-21; scheduled by the
daemon routine "mods-link-live-checks: phase 2" for 2026-10-21 ~09:40Z.

## Acceptance Criteria

- [x] Same daemon run confirmed (uptimeSec ≥ T0 + 86 400) and `## T0 + 24 h` readings appended to `reports/link-live-watch.md`
- [x] Cancel-line delta since T0 and both ms/s wait rates are pasted
- [x] `## Verdict` written (keep / investigate) citing the rules; for investigate, the new plan's path is named

## Notes

Moved here from `2026-10-19-mods-link-followups` phase 2 on 2026-10-20 at the
operator's request. The parent criterion said "`db.waitDurationMs` stays flat";
with a single-connection writer pool that counter is cumulative, so this phase
judges its rate (README D1).

## Completion Report

**Verdict: Keep.** The #609 fix (`302be574`, 0.2.2-47-g0f745b58) held for the full 24 h window inside one daemon run (uptimeSec 312 → 87573+, no restart). Cancel-line delta since T0 is 0 (242 → 242, no new `link ingest: begin: context canceled` lines). Wait rate at T0 + 24 h is ≈30.8 ms/s (Δ 1 846 ms / Δ 60 s uptime), down from T0's ≈274 ms/s — both well under the 1 000 ms/s decision threshold (README D2). No investigation plan created; `SetMaxOpenConns` left unchanged.

**What shipped:** appended `## T0 + 24 h` and `## Verdict` sections to
`/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/reports/link-live-watch.md`.
No repo changes beyond this phase doc's ticks (as specified — this phase makes no code change).

**Verification output:**
- `curl -s http://127.0.0.1:7777/api/health` → build `0.2.2-47-g0f745b58`, `uptimeSec: 87679` (≥ T0's 312 + 86400 = 86712) — same run confirmed.
- `grep -c "link ingest: begin: context canceled" ~/.swarmery/logs/swarmery.err.log` → `242` (unchanged from T0 and Install).
- `grep -n "^## Verdict" .../link-live-watch.md` → `72:## Verdict` — section present.

**Deviations/deferrals:** The doc has no `## Forecast` section to add a `kind: posterior` block to (unlike the harness instructions' assumed shape) — skipped, since there is nothing to mirror; the work matched the doc's XS/read-only scope exactly, no divergence from plan.

**Blocked calls:** none — ran to completion.

**Delegation cost:** none — executed directly in this turn (no subagents dispatched); two live `/api/health` reads 60 s apart plus one log grep.

**What would have made this cheaper:** nothing — the phase's own prompt already gave the exact rate formula and threshold, so no rework was needed.
