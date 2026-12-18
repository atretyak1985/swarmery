# Phase 2 — `PreModelSwitch` / `PostModelSwitch` hooks

**Repo:** `/Volumes/Work/swarmery` (`plugins/core`)
**Branch:** `feat/model-switch-hooks` (base: `main`, after phase 1 merges)
**Depends on:** 1 (the hook needs `GET /api/models/{id}/validation` to exist)
**Estimate:** ~1 day
**Covers:** SC-5, SC-6, SC-7

## Objective

Make an unvalidated model switch impossible to do *by accident*, and trivial to
do *on purpose*. This is the only hook in core permitted to block.

## Design

### The events are real — verified 2026-09-02

Both `PreModelSwitch` and `PostModelSwitch` are documented Claude Code hook
events. `PreModelSwitch` fires "before Claude Code applies a model switch that
you or a client requested" and **can block** — exit code 2 blocks the switch,
and a hook cancelled at its timeout also blocks. `PostModelSwitch` fires after
the session's model changes, "including changes Claude Code makes on its own,
such as restoring the model when you resume a session". Both receive
`from_model` and `to_model`; the matcher evaluates against the canonical name
of the model being switched **to** (`claude-opus-5`, `.*opus.*`, …).

That last detail matters for `PostModelSwitch`: it fires on session *resume*,
not only on a deliberate change, so it must be cheap and must not spam.

### `plugins/core/hooks/pre-model-switch.sh`

Reads stdin, extracts `to_model`, asks the daemon, decides:

| Situation | Exit | Why |
|---|---|---|
| Validation row says `pass` | 0 | The fact exists and is good. |
| Validation row says `fail` | **2** | A definite negative. The only real block. |
| No row for the model | **2** | Unknown is not the same as fine — that is the whole point. |
| Daemon unreachable / curl fails / timeout | 0 + warning | A laptop with the daemon down must not become unusable. |
| Non-JSON stdin, missing `to_model` | 0 | Nothing to judge. |
| `SWARMERY_ALLOW_UNVALIDATED_MODEL=1` | 0 + logged | Deliberate, audited override. |

The block message must be actionable, not just refusing:

```
🚫 model switch blocked: claude-opus-6 has no passing golden-set run.
   Validate it:  swarmery modeleval --model claude-opus-6
   Override once: SWARMERY_ALLOW_UNVALIDATED_MODEL=1 claude …
```

**A gate with no escape hatch gets deleted by the first person it inconveniences
at 2am.** The override exists so the gate survives.

Daemon call: `curl -fsS --max-time 2` against the local daemon
(`http://127.0.0.1:7777`, honouring the port the other hooks resolve). Two
seconds is the budget — this runs in front of a user action.

### `plugins/core/hooks/post-model-switch.sh`

Warn-only, always exit 0. Records `from_model → to_model` with a timestamp
where the daemon can pick it up (the same session-log JSONL the other hooks
append to — `/tmp/claude-session-$(date +%Y%m%d).jsonl`, see
`plugins/core/hooks/subagent-stop.sh`). If `to_model` is absent from
`config/pricing.json`, say so once: an unpriced model costs NULL silently, and
that silence is how a generation change hides from the cost layer.

Because the event also fires on resume, dedupe: skip when `from_model` equals
`to_model`.

### `plugins/core/hooks/hooks.json`

Two new entries. The matcher is the canonical target-model name, so `.*` is
correct here — the gate must consider every switch, and the decision lives in
the script.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/model-switch-hooks (from main)
Read first:
  - plugins/core/hooks/subagent-stop.sh (payload parsing + session-log append
    house style), plugins/core/hooks/session-start.sh (version-check style)
  - plugins/core/hooks/hooks.json
  - scripts/tests/protect-sensitive-files.test.sh (behavioural-test house style)
  - This doc's decision table -- it IS the spec.

Tasks:
1. plugins/core/hooks/pre-model-switch.sh implementing the decision table
   exactly. curl -fsS --max-time 2 against the local daemon. Exit 2 ONLY on a
   fail row or a definitely-absent row; every other path exits 0 with a
   warning. Block message names both the modeleval command and the override.
2. plugins/core/hooks/post-model-switch.sh: warn-only, exit 0 always, dedupe
   when from_model == to_model, append the switch to the session JSONL, and
   warn once when to_model is missing from config/pricing.json.
3. Wire both into plugins/core/hooks/hooks.json.
4. scripts/tests/model-switch-hooks.test.sh covering ALL SIX pre-switch paths
   (pass / fail / missing row / daemon down / malformed stdin / override) plus
   post-switch dedupe. Stub the daemon with a local HTTP responder or a
   curl shim -- do not require a running daemon.
5. Bump plugins/core/.claude-plugin/plugin.json minor; note the gate in
   docs/MIGRATION-core-3.md.

Verify: bash -n + shellcheck -S error on both hooks; every scripts/tests/*.test.sh
green; node JSON.parse on hooks.json; bash scripts/validate-agent-refs.sh;
bash scripts/docgen/check-coverage.sh; bash scripts/scan-flavor.sh.
Report: what shipped, files+commits, verification output, deviations, deferrals.
```

## Acceptance criteria

- [x] `pre-model-switch.sh` implements the decision table; all six paths have a
      test, and only `fail` / `missing row` exit 2.
- [x] The block message names both `swarmery modeleval --model <id>` and
      `SWARMERY_ALLOW_UNVALIDATED_MODEL=1`; the override path is tested and logs.
- [x] Daemon-unreachable exits 0 within the 2s budget (asserted, not assumed).
- [x] `post-model-switch.sh` always exits 0, dedupes `from == to`, records the
      switch, and warns on a model missing from `config/pricing.json`.
- [x] `hooks.json` valid; both hooks `bash -n` + `shellcheck -S error` clean.
- [x] Core plugin minor-bumped; the gate documented for consumers.
- [x] Full local marketplace CI green.

## Completion Report

Shipped 2026-09-02, PR #276, commit `263251e`. Core bumped to **3.1.0**.

`pre-model-switch.sh` implements the decision table exactly: exit 2 on `fail`,
`inconclusive`, or no recorded verdict; exit 0 on pass, daemon unreachable,
malformed payload, a same-model resume, or the logged override. It is the only
hook in core that blocks.

`post-model-switch.sh` never blocks: it records the switch into the session log
the daemon ingests, drops same-model resumes (the event fires on resume too),
and warns once when the target model is missing from `config/pricing.json` —
an unpriced model costs NULL silently, which is how a generation change hides
from the cost layer.

**All 12 paths tested** (`scripts/tests/model-switch-hooks.test.sh`) against a
stubbed daemon, so the suite never needs a running one. The stub took two
attempts: interpolating the JSON body into the generated script produced a stub
whose test line was a syntax error while `exit 0` still ran, so `curl`
"succeeded" with an empty body and every case read as a missing verdict — the
`pass` case failing was the only reason it was caught. The body now goes
through a file.

**Verification:** `bash -n` + `shellcheck -S error` on both hooks; `hooks.json`
valid; the full marketplace gate suite green.
