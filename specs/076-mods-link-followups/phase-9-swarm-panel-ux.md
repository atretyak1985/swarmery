# Phase 9 — Swarm panel: late delivery + classifier hint
Status: Done
**Covers:** SC-12
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/swarm-panel-late-delivery` · **Depends on:** 8 · **Estimate:** S (2–3 h)
**Verify:** off
**Review:** off

## Goal

Two fixes to the swarm panel:
- **P2-a:** the SwarmPanel send form stays "failed" after a late delivery.
- **#13:** when a relay fails because the sender's auto-mode classifier "gave no
  verdict", the panel shows a raw engine string. Show an actionable hint instead.

## Files to Create / Files to Modify

- `tools/swarmery/web/src/pages/sessions/SwarmPanel.tsx`.
  - The settle helper (around lines 192–206: "A pending command whose feed row
    already settled") resolves a `failed` command against its feed row only while
    the command is pending. Change it so that a row turning `delivered === true`
    later (on a `swarm_message` frame) also moves a `failed` sent state to `done`.
    A `rejected` state, refused before sending, stays as it is.
  - When the failure reason contains `auto mode classifier` (case-insensitive),
    render the hint below the reason: "The sending session's permission mode let
    the engine's classifier refuse the send. Relay from a session in another mode
    (e.g. acceptEdits or bypassPermissions)."
- `tools/swarmery/web/src/pages/sessions/SwarmPanel.test.tsx`:
  - failed → late delivered frame → shows "✓ delivered" / done;
  - rejected stays rejected;
  - the classifier reason shows the hint;
  - another reason shows no hint.
- Lingui: `web/src/locales/{en,uk}/today-sessions.po` (SwarmPanel's catalog) with
  the uk translation; run extract/compile per `web/package.json`.

## Implementation Details

- The failure text comes from the mod as `undeliverable: <reason>` (archived
  phase 6 live check: "The server-side auto mode classifier gave no verdict…").
- Formatting with biome only. Never run `npx prettier` in web/.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (if isolated, replace this prefix with your worktree root everywhere). Branch: fix/swarm-panel-late-delivery from origin/main (phase 8 merged).
Read first: tools/swarmery/web/src/pages/sessions/SwarmPanel.tsx + SwarmPanel.test.tsx; tools/swarmery/web/src/locales/{en,uk}/today-sessions.po; tools/swarmery/docs/ws-protocol.md (swarm_message frame); tools/swarmery/web/package.json.

Tasks:
1. Late-delivery state fix + tests.
2. Classifier hint + tests.
3. Lingui en/uk.
4. Verify.

Verify (file-backed):
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test -- SwarmPanel
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run lint
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build

Do NOT: change the daemon or the mod; run prettier; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines) incl. the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: test counts, uk missing count.
```

## Dependencies

Phase 8 (the daemon now keeps the late send's verdict, which this phase renders).

## Acceptance Criteria

- [x] SwarmPanel test "failed then late delivered shows delivered" passes
- [x] SwarmPanel tests for the classifier hint (shown/absent) pass; `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test -- SwarmPanel` exits 0
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run lint` and `run build` exit 0; the uk catalog has 0 missing strings
- [x] [LAND] PR for fix/swarm-panel-late-delivery merged into main

## Notes

The engine-side cause of #13 is not ours to fix. Phase 10 documents it in MODS.md.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [web/src/pages/sessions, web/src/locales]
files: [web/src/pages/sessions/SwarmPanel.tsx, web/src/pages/sessions/SwarmPanel.test.tsx]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["state machine has more terminal states than read"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-19T17:10:00Z
areas: [web/src/pages/sessions, web/src/locales]
files: [web/src/pages/sessions/SwarmPanel.tsx, web/src/pages/sessions/SwarmPanel.test.tsx, web/src/locales/en/today-sessions.po, web/src/locales/uk/today-sessions.po]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["reconcileSent is also called with the pre-POST feed in send(); widening it beyond pending must not flip a rejected or expired state", "hint placement: the reason renders in two places (send-form status and the feed's Delivery span); the project overview has no send form, so the feed needs the hint too"]
confidence: 0.85
```

## Completion Report

**Shipped** on `fix/swarm-panel-late-delivery` (base origin/main `4e7b23e9`), commit `6129d380` (local, not pushed). Web only: no daemon or mod changes.

- `tools/swarmery/web/src/pages/sessions/SwarmPanel.tsx`:
  - `reconcileSent` also runs for a non-pending command now. A `failed` command whose feed row turns `delivered === true` becomes `done`, and the form shows "sent" in green. A failed command whose row is still `false` stays failed. A `rejected` send never gets a `messageId`, so no feed row can change it.
  - The new `ClassifierHint` checks for `/auto mode classifier/i`. It renders under the send-form status when the state is `failed`, and under an undelivered feed row (not on receive rows). The project overview has no send form, so its panel shows the hint on the feed row.
- `SwarmPanel.test.tsx`: 6 new tests.
  - "failed then late delivered shows delivered"
  - failed command stays failed while its row is undelivered
  - rejected send stays rejected when a delivered row arrives
  - send-form hint shown for a classifier reason
  - no hint for another reason
  - feed hint shown or absent per row
- `locales/{en,uk}/today-sessions.po`: one new msgid, with the uk translation.

**Verification** (all exit 0):
- `npm test -- SwarmPanel`: 27/27 passed (21 existing + 6 new).
- Red check: with the new `failed` branch disabled, "failed then late delivered shows delivered" fails (it expected "sent" and got "failed: …"). After restoring the branch, it passes.
- `npm run lint`: biome checked 388 files, no findings.
- `npm run build`: tsc and vite build ✓, built in 10.93s.
- `npm run i18n:check`: extract --clean and compile --strict pass. uk is missing 0 strings in all 4 catalogs (today-sessions has 456/456).
- Full `npm test`: 105 files, 1104/1104 tests. No flakes, so nothing was re-run.

**Deviations**: the hint also renders on the feed row, not only in the send form, because otherwise the project-overview panel would keep showing the raw engine string (#13). No other deviations.

**Blocked calls**: one `git -C <worktree> rev-parse` was refused by the worktree-isolation guard. Running it again without `-C` worked.
**Delegation cost**: none. This was a leaf run with no subagents.
**What would have made this cheaper**: the phase doc could have said whether the classifier hint belongs in the send form, the feed, or both. That would have saved re-deriving it from the project-overview mount.

**Where reality diverged**: nothing beyond the posterior. Size was S, it took about 30 minutes, and the risk that the state machine had more terminal states than read did not happen (`expired` stays as it was, as the phase scopes).

**Landing (orchestrator, 2026-10-19):** re-verified at `6129d380`: SwarmPanel 27/27, full web 1104/1104, lint, i18n:check (no drift), build, root gates (accounts-shim flaked once in the batch, 41/41 alone), `make build`, `go vet`, `go test -timeout 40m ./...` 109 ok, gofmt clean. Un-stacked from phase 8 (web only, renders frames the UI already receives). PR https://github.com/atretyak1985/swarmery/pull/601 (base main).
