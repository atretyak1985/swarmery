# Phase 1: CI compiles every eval regex assertion

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `swarm/phase-<id>` (the run's own) · **Depends on:** — · **Effort:** medium · **Estimate:** <30m

## Objective

The phase-11 forecast regexes used `(?i)`, which JS RegExp rejects, so they failed on every eval run and nobody noticed, because the suite needs a paid model run. Make CI catch that class of bug without calling any model.

## Design

- Add `evals/scripts/check-regex.mjs` (Node, no dependencies beyond `js-yaml`, which is already in `evals/node_modules` via promptfoo; if it is not resolvable, parse with the `yaml` package promptfoo ships, and say which one you used). It walks `evals/agents/*.yaml`, and for every assertion of type `regex` or `not-regex` runs `new RegExp(value)`. It prints `file:case:assert` for each failure and exits 1 if there are any.
- Wire it into `.github/workflows/ci.yml`'s `agent-evals` job as a step BEFORE the promptfoo step, so it runs even when `ANTHROPIC_API_KEY` is absent.
- Add a failing fixture test: `scripts/tests/eval-regex-compile.test.sh` copies one agent YAML into a temp dir with an injected `(?i)` pattern and asserts the checker exits 1 and names the case; and asserts exit 0 on the real `evals/agents/`.

## Agent prompt

> Implement phase 1 of the plan `2026-09-24-retro-follow-ups` in `/Volumes/Work/swarmery`.
> Read this doc first, then the files it names.
> Implement the Design exactly, then run the commands in the acceptance criteria and
> paste their output into the Completion Report.

> Work only in your worktree (a checkout of `/Volumes/Work/swarmery`). Commit with a
> conventional commit. Do NOT push, open PRs, merge, or run a package install.
> Before your first edit, add a `kind: posterior` block beside the prior in this
> doc's `## Forecast` section. Report back by filling `## Completion Report`,
> including a short "Where reality diverged" paragraph.

## Acceptance criteria

- [x] **1.1** `node evals/scripts/check-regex.mjs` exits 0 on the current `evals/agents/`.
- [x] **1.2** `bash scripts/tests/eval-regex-compile.test.sh` passes, including its injected-`(?i)` case exiting 1.
- [x] **1.3** `.github/workflows/ci.yml` runs the checker in the `agent-evals` job before the promptfoo step (show the diff).

## Forecast

```yaml
kind: prior
written_at: 2026-09-24T13:30:00Z
areas: [evals, .github/workflows, scripts/tests]
size_band: S
duration_band: <30m
outcome: done
risks: ["js-yaml not resolvable from evals/node_modules", "workflow step ordering"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-09-24T12:48:00Z
areas: [evals/scripts, .github/workflows/ci.yml, scripts/tests]
size_band: S
duration_band: <30m
outcome: done
risks: ["evals/node_modules absent in worktree and in CI's validate job (no npm ci there) — checker must resolve js-yaml via evals/ + NODE_PATH and the test must skip cleanly where no parser exists", "agent-evals job needs npm ci moved ahead of the API-key skip"]
confidence: 0.8
```

## Completion Report

**Shipped** (commit `396e697f`, `ci(evals): compile every eval regex assertion without a model run`):

- `evals/scripts/check-regex.mjs` — walks `evals/agents/*.yaml` (or a dir given as argv[2]), runs `new RegExp(value)` for every `regex` / `not-regex` assert, prints `file:case:assertIndex (type) message` per failure, exits 1 on any failure, 0 when clean, 2 when no YAML parser is resolvable. Parser: **js-yaml** (resolved via `createRequire` anchored at `evals/package.json`; falls back to `yaml`; NODE_PATH honoured).
- `scripts/tests/eval-regex-compile.test.sh` — asserts exit 0 on the real `evals/agents/`; copies `forecast.yaml` into a temp dir, appends a case with `(?i)must stay within forecast`, asserts exit 1 and that output names `forecast.yaml:injected pcre flag case:0`. SKIPs (exit 0) when the checker returns 2.
- `.github/workflows/ci.yml` — new `agent-evals` step "Compile eval regex assertions (no API key needed)" BEFORE the promptfoo step: `npm ci` → `node scripts/check-regex.mjs` → the fixture test. `npm ci` moved out of the key-gated step (it now runs unconditionally, once).

**Verification**

```
$ NODE_PATH=…/depcheck/node_modules node evals/scripts/check-regex.mjs; echo exit=$?
check-regex: ok — 12 file(s) in …/phase-26383/evals/agents
exit=0

$ NODE_PATH=…/depcheck/node_modules bash scripts/tests/eval-regex-compile.test.sh; echo exit=$?
PASS: real evals/agents compile
PASS: injected (?i) exits 1 and names the case
exit=0

$ bash scripts/tests/eval-regex-compile.test.sh   # no parser resolvable
SKIP: no YAML parser resolvable (run npm ci in evals/)

$ shellcheck scripts/tests/eval-regex-compile.test.sh && bash -n …   # clean
$ python3 -c "yaml.safe_load(ci.yml)"                                # parses
```

CI diff (1.3):

```diff
@@ -135,6 +135,15 @@ jobs:
           cache-dependency-path: evals/package-lock.json
+      - name: Compile eval regex assertions (no API key needed)
+        working-directory: evals
+        run: |
+          set -euo pipefail
+          # Catches patterns JS RegExp rejects (e.g. PCRE `(?i)`) that would
+          # otherwise only surface on a paid promptfoo run.
+          npm ci
+          node scripts/check-regex.mjs
+          bash ../scripts/tests/eval-regex-compile.test.sh
       - name: Run agent evals + gate (skips cleanly without ANTHROPIC_API_KEY)
@@ -147,7 +156,6 @@ jobs:
           fi
-          npm ci
           npx promptfoo eval -c promptfooconfig.yaml -o results.json
```

**Where reality diverged.** `evals/node_modules` is not lent into this worktree, so js-yaml was not resolvable locally; verification used an existing js-yaml from a globally installed package via `NODE_PATH` (no install run). The same gap exists in CI's `validate` job, which auto-discovers every `scripts/tests/*.test.sh` but never runs `npm ci` in `evals/` — hence the checker's distinct exit 2 and the test's SKIP path there; the real assertion runs in `agent-evals` after `npm ci`. That meant moving `npm ci` ahead of the API-key skip, so `agent-evals` now installs deps on every run (cached by setup-node).

**Deferrals / unverified:** the new CI step has not run on GitHub yet (no push per contract); js-yaml 5.2.2 (the lockfile version) was not exercised locally — the local run used depcheck's copy. The `load` export is stable across js-yaml 4/5, but the first CI run confirms it.

