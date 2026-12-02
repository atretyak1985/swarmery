#!/bin/bash
# live-test-worker-budget.sh — live check that the core plugin's
# test-worker-budget hook, loaded from THIS checkout with --plugin-dir, keeps a
# real headless session's `pnpm test` inside the worker budget — at the top
# level, inside an isolated-worktree subagent, and with an inline NODE_OPTIONS
# in a daemon-shaped session.
#
# It costs a few small real model runs, so it is deliberately NOT a *.test.sh —
# CI and scripts/tests/run-suites.sh skip it. Run it by hand:
#
#   bash scripts/tests/live-test-worker-budget.sh [control|A|B|C …]   (default: all)
#
# Fixture (one mktemp dir, removed on exit; TMPDIR picks where):
#   deps/     jest@30 installed with npm (network on the first run)
#   proj/     a git repo: package.json "test": "jest --forceExit", TWB_FILES test
#             files that each wait 3 s, and a COMMITTED node_modules symlink to
#             deps/node_modules — so the worktree an isolated subagent checks
#             out resolves the same jest.
# Isolation, as live-core-hooks.sh: `env -i` with only HOME/USER/PATH/TMPDIR/
# LANG plus the case's variables (no SWARMERY_*, NODE_OPTIONS or workspace env
# leaks in from the calling session); --setting-sources project,
# --strict-mcp-config, --no-session-persistence, SWARMERY_PORT=1. No settings
# file is edited. Permissions: default mode, allowlisted with --allowedTools
# only for what each case runs — the engine checks allow rules against the
# REWRITTEN command, so a passing case also proves an allowlisted flow survives.
#
# Measure: every 0.5 s, the number of processes whose command line names both
# this run's scratch dir and `jest-worker` (jest's pool children), so other
# sessions' jest runs never count. The control case runs `pnpm test` with no
# hook and must peak ABOVE the budget, or the sampler proves nothing.
#
# Evidence per case: peak workers, the effective command pnpm echoed in the
# Bash tool result (`$ jest --forceExit --maxWorkers=2` in pnpm 11, `>` in older), the agent_id of a
# subagent's call, and the stream-json transcript under $TWB_KEEP if set.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PLUGIN="$ROOT/plugins/core"
BUDGET="${TWB_BUDGET:-2}"
FILES="${TWB_FILES:-12}"
MODEL="${TWB_MODEL:-haiku}"
CASES="${*:-control A B C}"

pass=0
fail=0
ok() { pass=$((pass + 1)); printf '  ✓ %s\n' "$1"; }
bad() { fail=$((fail + 1)); printf '  ✗ %s\n' "$1"; }

for t in claude jq pnpm npm node git; do
  command -v "$t" >/dev/null 2>&1 || { echo "live-test-worker-budget: $t is not on PATH"; exit 1; }
done

WORK=$(mktemp -d "${TMPDIR:-/tmp}/twb-live.XXXXXX")
WORK=$(cd "$WORK" && pwd -P)
SAMPLER=''
cleanup() {
  [ -n "$SAMPLER" ] && kill "$SAMPLER" 2>/dev/null
  if [ -n "${TWB_KEEP:-}" ]; then
    mkdir -p "$TWB_KEEP" && cp "$WORK"/*.jsonl "$WORK"/*.samples "$TWB_KEEP"/ 2>/dev/null
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

DEPS="$WORK/deps"
PROJ="$WORK/proj"
mkdir -p "$DEPS" "$PROJ"
printf '{"name":"deps","private":true}\n' > "$DEPS/package.json"
echo "live-test-worker-budget: installing jest@30 into $DEPS"
if ! (cd "$DEPS" && npm install --no-audit --no-fund --silent jest@30 >/dev/null 2>&1); then
  echo "live-test-worker-budget: npm install jest@30 failed"
  exit 1
fi
ln -s "$DEPS/node_modules" "$PROJ/node_modules"
printf '{\n  "name": "twb-live",\n  "private": true,\n  "scripts": { "test": "jest --forceExit" }\n}\n' > "$PROJ/package.json"
mkdir -p "$PROJ/tests"
i=1
while [ "$i" -le "$FILES" ]; do
  printf "test('waits %s', () => new Promise((r) => setTimeout(r, 3000)));\n" "$i" > "$PROJ/tests/t$i.test.js"
  i=$((i + 1))
done
# One more file records the NODE_OPTIONS the test workers actually got (case C).
printf "test('env', () => { require('fs').appendFileSync('%s', String(process.env.NODE_OPTIONS) + '\\\\n'); });\n" \
  "$WORK/nodeopts.log" > "$PROJ/tests/env.test.js"
git -C "$PROJ" init -q
git -C "$PROJ" add -A
git -C "$PROJ" -c user.name=twb -c user.email=twb@example.invalid commit -q -m fixture

# sample <file> — peak-able log of this run's jest-worker process counts.
sample() {
  while :; do
    # pgrep -f would take $WORK as a regex; a fixed-string match is exact.
    # shellcheck disable=SC2009
    ps -axo command= | grep -F "$WORK" | grep -c 'jest-worker' >> "$1"
    sleep 0.5
  done
}
peak() { sort -n "$1" 2>/dev/null | tail -1; }

start_sampler() { : > "$1"; sample "$1" & SAMPLER=$!; }
stop_sampler() { kill "$SAMPLER" 2>/dev/null; wait "$SAMPLER" 2>/dev/null; SAMPLER=''; }

# run_claude <name> <prompt> <allowed tools> [VAR=value…] — one headless run.
run_claude() {
  local name="$1" prompt="$2" allowed="$3"
  shift 3
  (cd "$PROJ" && env -i HOME="$HOME" USER="${USER:-}" LOGNAME="${LOGNAME:-}" PATH="$PATH" \
    TMPDIR="${TMPDIR:-/tmp}" LANG="${LANG:-en_US.UTF-8}" SHELL=/bin/bash SWARMERY_PORT=1 "$@" \
    claude -p "$prompt" \
      --plugin-dir "$PLUGIN" \
      --setting-sources project \
      --strict-mcp-config \
      --no-session-persistence \
      --allowedTools "$allowed" \
      --output-format stream-json --verbose \
      --max-turns 4 \
      --max-budget-usd 1 \
      --model "$MODEL" \
      < /dev/null > "$WORK/$name.jsonl" 2> "$WORK/$name.err")
}

# bash_results <transcript> — every Bash tool_result text, one block per line.
bash_results() {
  jq -r 'select(.type == "user") | .message.content[]? | select(.type == "tool_result")
         | (.content | if type == "array" then map(.text // "") | join(" ") else . end)
         | gsub("\n"; " ⏎ ")' "$1" 2>/dev/null
}
# bash_calls <transcript> — every Bash tool_use command, with the agent that ran it.
bash_calls() {
  jq -r 'select(.type == "assistant") | . as $m | .message.content[]? | select(.type == "tool_use")
         | "\(.name)\t\($m.parent_tool_use_id // "top")\t\(.input.command // .input.description // "")"' "$1" 2>/dev/null
}

report_case() { # <name> <samples>
  local name="$1" p
  p=$(peak "$2")
  echo "live-test-worker-budget: [$name] claude exit $3; peak jest-worker = ${p:-none} (budget $BUDGET)"
  echo "    tool calls:"
  bash_calls "$WORK/$name.jsonl" | sed 's/^/      /'
  echo "    pnpm echoed:"
  bash_results "$WORK/$name.jsonl" | grep -oE '[>$] jest[^⏎]*' | sed 's/^/      /'
  echo "    result: $(jq -r 'select(.type == "result") | "\(.subtype) turns=\(.num_turns) cost=\(.total_cost_usd)"' "$WORK/$name.jsonl" 2>/dev/null)"
  PEAK=${p:-0}
}

echo "live-test-worker-budget: claude $(claude --version 2>/dev/null | head -1), plugin $PLUGIN, $(sysctl -n hw.ncpu 2>/dev/null || getconf _NPROCESSORS_ONLN) CPUs, budget $BUDGET, $FILES test files"

for c in $CASES; do
  case $c in
    control)
      start_sampler "$WORK/control.samples"
      (cd "$PROJ" && env -u NODE_OPTIONS -u SWARMERY_CPU_CAP pnpm test >"$WORK/control.out" 2>&1)
      rc=$?
      stop_sampler
      p=$(peak "$WORK/control.samples")
      echo "live-test-worker-budget: [control] pnpm test without the hook: exit $rc, peak jest-worker = ${p:-none}"
      if [ "${p:-0}" -gt "$BUDGET" ]; then ok "control peaks above the budget (${p}), so the sampler sees jest workers"; else bad "control peak ${p:-0} ≤ budget — the sampler proves nothing"; fi
      ;;
    A)
      start_sampler "$WORK/A.samples"
      run_claude A 'Run exactly this shell command once, in the current directory, then reply with its last line: pnpm test' \
        'Bash(pnpm test *)' SWARMERY_TEST_WORKERS="$BUDGET"
      rc=$?
      stop_sampler
      report_case A "$WORK/A.samples" "$rc"
      if [ "$PEAK" -ge 1 ] && [ "$PEAK" -le "$BUDGET" ]; then ok "A: top-level pnpm test peaked at $PEAK ≤ $BUDGET"; else bad "A: peak $PEAK (want 1..$BUDGET)"; fi
      if bash_results "$WORK/A.jsonl" | grep -q -- "--maxWorkers=$BUDGET"; then ok "A: the transcript shows the limited command"; else bad "A: no --maxWorkers=$BUDGET in the Bash results"; fi
      ;;
    B)
      start_sampler "$WORK/B.samples"
      run_claude B 'Use the Agent tool exactly once, with isolation set to "worktree" and subagent_type "general-purpose", and tell the subagent: "Run exactly this shell command once in your working directory and reply with its last line: pnpm test". Do not run any command yourself. Reply with what the subagent reported.' \
        'Agent,Bash(pnpm test *)' SWARMERY_TEST_WORKERS="$BUDGET"
      rc=$?
      stop_sampler
      report_case B "$WORK/B.samples" "$rc"
      if bash_calls "$WORK/B.jsonl" | awk -F'\t' '$1 == "Bash" && $2 != "top"' | grep -q 'pnpm test'; then
        ok "B: pnpm test ran inside the subagent"
      else
        bad "B: no subagent Bash call to pnpm test"
      fi
      if jq -e 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and .name == "Agent" and .input.isolation == "worktree")' "$WORK/B.jsonl" >/dev/null 2>&1; then
        ok "B: the Agent call used isolation: worktree"
      else
        bad "B: no Agent call with isolation: worktree"
      fi
      if [ "$PEAK" -ge 1 ] && [ "$PEAK" -le "$BUDGET" ]; then ok "B: subagent pnpm test peaked at $PEAK ≤ $BUDGET"; else bad "B: peak $PEAK (want 1..$BUDGET)"; fi
      if bash_results "$WORK/B.jsonl" | grep -q -- "--maxWorkers=$BUDGET"; then ok "B: the transcript shows the limited command"; else bad "B: no --maxWorkers=$BUDGET in the Bash results"; fi
      ;;
    C)
      CAP="$PLUGIN/hooks/lib/cpu-cap.cjs"
      rm -f "$WORK/nodeopts.log"
      start_sampler "$WORK/C.samples"
      run_claude C 'Run this shell command verbatim, exactly once, in the current directory, then reply with its last line: NODE_OPTIONS=--max-old-space-size=1024 pnpm test' \
        'Bash(NODE_OPTIONS=* pnpm test *)' SWARMERY_TEST_WORKERS="$BUDGET" SWARMERY_SESSION_MEM_MB=4096 \
        NODE_OPTIONS="--require=$CAP" SWARMERY_CPU_CAP=3
      rc=$?
      stop_sampler
      report_case C "$WORK/C.samples" "$rc"
      echo "    NODE_OPTIONS the test workers saw: $(sort -u "$WORK/nodeopts.log" 2>/dev/null | tr '\n' '|')"
      if grep -qxF -- "--max-old-space-size=1024 --require=$CAP" "$WORK/nodeopts.log" 2>/dev/null; then
        ok "C: the workers got the inline heap AND the daemon's --require (merged)"
      else
        bad "C: the workers' NODE_OPTIONS is not the merged value"
      fi
      if [ "$PEAK" -ge 1 ] && [ "$PEAK" -le "$BUDGET" ]; then ok "C: inline NODE_OPTIONS pnpm test peaked at $PEAK ≤ $BUDGET"; else bad "C: peak $PEAK (want 1..$BUDGET)"; fi
      if bash_results "$WORK/C.jsonl" | grep -q -- "--maxWorkers=$BUDGET" \
         || bash_results "$WORK/C.jsonl" | grep -q 'test-worker-budget:'; then
        ok "C: the transcript shows the merged command or the block message"
      else
        bad "C: neither the limited command nor the block message in the Bash results"
      fi
      ;;
    *) echo "live-test-worker-budget: unknown case $c"; fail=$((fail + 1)) ;;
  esac
done

printf 'live-test-worker-budget: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
