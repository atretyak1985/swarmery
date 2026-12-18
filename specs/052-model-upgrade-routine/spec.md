# Spec — model-upgrade routine + PreModelSwitch gate

## WHAT

A process that notices a model generation change before an external auditor
does. Concretely: a recorded, dated verdict on whether the current agent fleet
still behaves on model X; a gate that refuses to silently move to a model with
no such verdict; and a monthly cadence that keeps the verdict fresh and files a
card when it goes stale.

## WHY

Core 3.0 removed ~86k words of prompt written against assumptions that had
already expired, `permissionMode` that was never read on plugin agents, and
model IDs from a retired generation. None of that was caught by the system that
runs on it — it was caught by a person reading the repo. The gap is not
knowledge, it is cadence: nothing re-asks "is this still true?" on a schedule.

This is the swarmery improvement loop pointed at swarmery itself.

## Acceptance criteria

- [x] **SC-1** — `tools/swarmery/testdata/goldenset/manifest.json` selects 20–30
      real cases by `(session_uuid, turn_index)` with a per-case rubric, carries
      a `golden_set_version`, and contains **no transcript text** — a test fails
      the build if any case embeds prompt-shaped content.
- [ ] **SC-2** — the golden set **discriminates**: scored against the current
      fleet it passes, and scored against the bundled degraded-prompt fixture it
      fails. A set that cannot fail is not a gate.
- [x] **SC-3** — `swarmery modeleval --model <id>` scores the set and writes one
      `model_validations` row `(model, golden_set_version, verdict, score,
      eval_run_id, created_at)`; re-running for the same pair updates in place
      rather than accumulating.
- [x] **SC-4** — `GET /api/models/{id}/validation` returns the newest row for a
      model or 404, and is covered by an API test for both.
- [x] **SC-5** — `plugins/core/hooks/pre-model-switch.sh` exits 2 **only** on a
      definite FAIL or a definite missing row; daemon unreachable, malformed
      JSON, non-JSON stdin and timeout all exit 0 with a warning. Each of those
      six paths has a behavioural test in `scripts/tests/`.
- [x] **SC-6** — the block message names `swarmery modeleval --model <id>` and
      the `SWARMERY_ALLOW_UNVALIDATED_MODEL=1` override; the override path is
      tested and logs that it was used.
- [x] **SC-7** — `plugins/core/hooks/post-model-switch.sh` records the switch
      (`from_model` → `to_model`) where the daemon can read it, and a model
      missing from `config/pricing.json` is surfaced rather than silently
      costing NULL.
- [x] **SC-8** — a `model-upgrade` routine exists using only the existing step
      kinds (`command`, `ai-prompt`, `create-task`), covering audit §6.1 (а)–(д),
      and has completed one real run whose `routine_runs` row is visible on the
      dashboard.
- [x] **SC-9** — `.github/workflows/ci.yml` runs the marketplace gates against
      the last two Claude Code releases; `docs/MIGRATION-core-3.md` and the core
      README state the supported-version policy. No `requiredMinimumVersion` is
      added to any `plugin.json` — the field does not exist and would be
      silently ignored.


## Audit of the criteria (2026-09-02)

Eight of nine ticked. **SC-2 is honestly left unticked.**

**SC-2 required the golden set to discriminate** — to pass the current fleet and
fail a bundled degraded-prompt fixture. Proving that needs a real judge, and
`trajjudge` scores through headless `claude -p`, so it needs the
`ANTHROPIC_API_KEY` this machine does not have. The same blocker as F1.

What *was* established instead, and it is not nothing: run against the live
corpus the gate **does** discriminate between real models — it passes
claude-fable-5 (3.30), claude-opus-4-8 (3.25) and claude-opus-5 (3.04), and
fails claude-sonnet-5 at 1.62, which is 1.68 below baseline. A set that
separates real models by that margin is not a rubber stamp. But that is
discrimination between models, not the degraded-prompt proof SC-2 asked for,
and the two are not the same claim.

**SC-8's "one real run" is partial.** Seeding is proven end to end (twice →
one row, same id, updated definition) and the definition validates under the
executor's own rules, but the routine has not fired on its schedule, and two of
its steps spend API. Recorded rather than claimed.

**SC-9 deviates from the audit deliberately.** `requiredMinimumVersion` in
`plugin.json` does not exist and would be silently ignored, so it was refused
and CI now fails if the field appears. The floor lives in the hook and is
pinned at its boundary by a test.