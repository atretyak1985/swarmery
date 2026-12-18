# Phase 4 — `scripts/eval-gate.sh` + marketplace CI step

**Repo:** `swarmery` · **Area:** `scripts/`, `.github/workflows/ci.yml` · **Branch:** `feat/eval-gate` · **Depends on:** Phase 3 · **Estimate:** ~0.5 day

## Objective

Add a hybrid gate: run the seed promptfoo corpus in the marketplace CI, then block the PR **only** when a deterministic (non-`llm-rubric`) assert failed; `llm-rubric` failures become `::warning::` annotations, never a block. Wire it into `.github/workflows/ci.yml` (the workflow that runs on every PR and owns `plugins/**` + `evals/**`), not `swarmery-ci.yml`.

## Design

- promptfoo `results.json` carries, per test result, `gradingResult.componentResults[]`, each with `{pass, assertion:{type}}`.
- **Hard fail** = any component with `pass=false` and `assertion.type != "llm-rubric"`.
- **Soft** = a failing `llm-rubric` component → `::warning::` annotation, exit 0.
- Missing/invalid `results.json` → exit 2 (loud CI error), never a silent pass.
- The Retro import (`internal/evals.Import`) is a **control-plane** action and stays out of CI; the same `results.json` is fed to it daemon-side via the existing retro-loop path. No new import code here.

## Copy-paste agent prompt

> **Repo:** `/Volumes/Work/swarmery` — branch `feat/eval-gate` off `dev` (needs Phase 3's suites).
> **Read first:** `.github/workflows/ci.yml` (job + step style, pinned action SHAs), `.github/workflows/swarmery-ci.yml` (the shell-gate style to mirror — `set -euo pipefail`, awk/jq gates), `scripts/tests/protect-sensitive-files.test.sh` (the repo's bash-test convention), `evals/promptfooconfig.yaml`.
> **Do the tasks in order, TDD-first (shell test before script).** Report back: `bash scripts/tests/eval-gate.test.sh` output and the diff of `ci.yml`.

---

### Task 1: Shell test for the gate (write first)

**Files:**
- Create: `scripts/tests/eval-gate.test.sh`
- Create fixtures inline in the test.

- [ ] **Step 1: Write the failing test**

```bash
#!/usr/bin/env bash
# Test scripts/eval-gate.sh classification: hard fail blocks, soft warns.
set -euo pipefail
here="$(cd "$(dirname "$0")/../.." && pwd)"
gate="$here/scripts/eval-gate.sh"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT

# Fixture A: a failing deterministic (contains) assert => hard fail (exit 1).
cat > "$tmp/hard.json" <<'JSON'
{"results":{"results":[
  {"gradingResult":{"componentResults":[
    {"pass":false,"assertion":{"type":"contains"}},
    {"pass":true,"assertion":{"type":"llm-rubric"}}
  ]}}
]}}
JSON

# Fixture B: only a failing llm-rubric => soft (exit 0 + warning).
cat > "$tmp/soft.json" <<'JSON'
{"results":{"results":[
  {"gradingResult":{"componentResults":[
    {"pass":true,"assertion":{"type":"contains"}},
    {"pass":false,"assertion":{"type":"llm-rubric"}}
  ]}}
]}}
JSON

# Fixture C: all pass => exit 0.
cat > "$tmp/pass.json" <<'JSON'
{"results":{"results":[
  {"gradingResult":{"componentResults":[
    {"pass":true,"assertion":{"type":"contains"}}
  ]}}
]}}
JSON

set +e
bash "$gate" "$tmp/hard.json"; hard=$?
bash "$gate" "$tmp/soft.json"; soft=$?
bash "$gate" "$tmp/pass.json"; pass=$?
bash "$gate" "$tmp/missing.json"; missing=$?
set -e

fail=0
[ "$hard" -eq 1 ]    || { echo "FAIL: hard exit=$hard want 1"; fail=1; }
[ "$soft" -eq 0 ]    || { echo "FAIL: soft exit=$soft want 0"; fail=1; }
[ "$pass" -eq 0 ]    || { echo "FAIL: pass exit=$pass want 0"; fail=1; }
[ "$missing" -eq 2 ] || { echo "FAIL: missing exit=$missing want 2"; fail=1; }
[ "$fail" -eq 0 ] && echo "eval-gate.test.sh: OK"
exit "$fail"
```

- [ ] **Step 2: Run to verify it fails**

Run: `bash scripts/tests/eval-gate.test.sh`
Expected: FAIL — `eval-gate.sh` does not exist yet (non-zero from the missing script).

---

### Task 2: Implement `scripts/eval-gate.sh`

**Files:**
- Create: `scripts/eval-gate.sh`

- [ ] **Step 1: Write the script**

```bash
#!/usr/bin/env bash
# Hybrid eval gate (Verification Contour v2, Pipeline B).
# Usage: eval-gate.sh <promptfoo-results.json>
# Exit: 0 = ok (deterministic asserts passed; soft failures only warn),
#       1 = a deterministic (non-llm-rubric) assert failed,
#       2 = results file missing or unparseable (fail loud).
set -euo pipefail

results="${1:?usage: eval-gate.sh <results.json>}"
if [ ! -f "$results" ] || ! jq -e . "$results" >/dev/null 2>&1; then
  echo "::error::eval-gate: results file missing or invalid: $results"
  exit 2
fi

# Count failing components split by assertion class.
hard=$(jq '[.results.results[].gradingResult.componentResults[]?
            | select(.pass == false and .assertion.type != "llm-rubric")] | length' "$results")
soft=$(jq '[.results.results[].gradingResult.componentResults[]?
            | select(.pass == false and .assertion.type == "llm-rubric")] | length' "$results")

if [ "${soft:-0}" -gt 0 ]; then
  echo "::warning::eval-gate: ${soft} soft (llm-rubric) assertion(s) failed — not blocking."
fi

if [ "${hard:-0}" -gt 0 ]; then
  echo "::error::eval-gate: ${hard} deterministic assertion(s) failed — blocking merge."
  exit 1
fi

echo "eval-gate: deterministic asserts green (soft failures: ${soft:-0})."
exit 0
```

- [ ] **Step 2: Make executable + run the test to verify it passes**

```bash
chmod +x scripts/eval-gate.sh
bash scripts/tests/eval-gate.test.sh
```
Expected: `eval-gate.test.sh: OK`.

- [ ] **Step 3: Shellcheck (repo CI floor is `-S error`)**

Run: `shellcheck -S error scripts/eval-gate.sh scripts/tests/eval-gate.test.sh`
Expected: no output (clean).

- [ ] **Step 4: Commit**

```bash
git add scripts/eval-gate.sh scripts/tests/eval-gate.test.sh
git commit -m "feat: hybrid eval-gate.sh (hard-block deterministic, soft-warn llm-rubric)"
```

---

### Task 3: Wire the gate into `.github/workflows/ci.yml`

**Files:**
- Modify: `.github/workflows/ci.yml` (add an `agent-evals` job)

- [ ] **Step 1: Add the job** — appended to `ci.yml` `jobs:` (uses the same pinned-SHA action style already in the file):

```yaml
  agent-evals:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0 # v7.0.0
      - uses: actions/setup-node@820762786026740c76f36085b0efc47a31fe5020 # v7.0.0
        with:
          node-version: '22'
      - name: Run agent evals
        working-directory: evals
        env:
          ANTHROPIC_API_KEY: ${{ secrets.ANTHROPIC_API_KEY }}
        run: npx promptfoo@latest eval -c promptfooconfig.yaml -o results.json
      - name: Gate on deterministic asserts
        run: bash scripts/eval-gate.sh evals/results.json
```

> **Bash-test test-suite:** also add `bash scripts/tests/eval-gate.test.sh` to the existing "Hook behavioral tests" step (or a new `Shell tests` step) so the gate script itself is regression-tested in CI without an API key.

- [ ] **Step 2: Validate the workflow YAML**

Run: `node -e "require('js-yaml') && console.log('has yaml')" 2>/dev/null || python3 -c "import yaml,sys; yaml.safe_load(open('.github/workflows/ci.yml')); print('ci.yml valid')"`
Expected: `ci.yml valid`.

- [ ] **Step 3: Commit**

```bash
git add .github/workflows/ci.yml
git commit -m "ci: gate PRs on agent evals (hard-block deterministic asserts)"
```

## Acceptance criteria

- [ ] `scripts/eval-gate.sh`: exit 1 on a failing deterministic assert, exit 0 (with `::warning::`) on a failing `llm-rubric` only, exit 0 on all-pass, exit 2 on missing/invalid results.
- [ ] `scripts/tests/eval-gate.test.sh` passes and is run in CI (no API key needed).
- [ ] `shellcheck -S error` clean on both scripts.
- [ ] `ci.yml` has an `agent-evals` job that runs promptfoo then the gate; the gate blocks the PR only on deterministic failures.
- [ ] `ANTHROPIC_API_KEY` documented as a required repo secret for the `agent-evals` job.
