#!/bin/bash
# live-test-budget-notice.sh — live check that the core plugin's
# test-budget-notice hook, loaded from THIS checkout with --plugin-dir, puts a
# pending watchdog event in front of a real headless session's model — at the
# top level and inside an isolation:"worktree" subagent.
#
# It costs a few small real model runs, so it is deliberately NOT a *.test.sh —
# CI and scripts/tests/run-suites.sh skip it. Run it by hand:
#
#   bash scripts/tests/live-test-budget-notice.sh [top|fail|sub …]   (default: all)
#
#   top   the event is pending; the model runs `true` (PostToolUse fires) and
#         is asked to repeat any swarmery message it received.
#   fail  the same with `false` (PostToolUseFailure fires).
#   sub   the parent dispatches one Agent with isolation "worktree"; only the
#         subagent runs `true`. The stream says who received the message:
#         a subagent's own messages carry parent_tool_use_id.
#
# No watchdog and no daemon are involved: the script writes the event line the
# watchdog would (procbudget/events.go shape) into a scratch run dir, named by
# SWARMERY_RUN_DIR + SWARMERY_RUN_SESSION=<fresh uuid>, and the session gets the
# same uuid as --session-id, as a daemon run would. The marker inside the event's
# `rerun` text is unique per case, so a match can only come from this hook.
#
# Isolation, as live-core-hooks.sh: `env -i` with only HOME/USER/PATH/TMPDIR/
# LANG plus the case's variables; --setting-sources project, --strict-mcp-config,
# --no-session-persistence, SWARMERY_PORT=1. No settings file is edited.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PLUGIN="$ROOT/plugins/core"
MODEL="${TBN_MODEL:-haiku}"
CASES="${*:-top fail sub}"

pass=0
fail=0
ok() { pass=$((pass + 1)); printf '  ✓ %s\n' "$1"; }
bad() { fail=$((fail + 1)); printf '  ✗ %s\n' "$1"; }

for t in claude jq git uuidgen; do
  command -v "$t" >/dev/null 2>&1 || { echo "live-test-budget-notice: $t is not on PATH"; exit 1; }
done

WORK=$(mktemp -d "${TMPDIR:-/tmp}/tbn-live.XXXXXX")
WORK=$(cd "$WORK" && pwd -P)
cleanup() {
  if [ -n "${TBN_KEEP:-}" ]; then
    mkdir -p "$TBN_KEEP" && cp "$WORK"/*.jsonl "$WORK"/*.err "$TBN_KEEP"/ 2>/dev/null
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

PROJ="$WORK/proj"
RUN="$WORK/run"
mkdir -p "$PROJ" "$RUN"
printf 'scratch project for live-test-budget-notice\n' > "$PROJ/README.md"
git -C "$PROJ" init -q
git -C "$PROJ" add -A
git -C "$PROJ" -c user.name=tbn -c user.email=tbn@example.invalid commit -q -m fixture

# pending_event <uuid> <marker> — the line the watchdog writes before it signals.
pending_event() {
  mkdir -p "$RUN/$1"
  chmod 700 "$RUN/$1"
  jq -nc --arg m "$2" '{ts:"2026-12-02T10:00:00Z", limit:"workers", observed:14, budget:2, unit:"workers",
    command:"pnpm turbo run test",
    rerun:("rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=2 " + $m), pid:4242}' \
    > "$RUN/$1/limit-events.jsonl"
}

# run_claude <name> <uuid> <prompt> <allowed tools> — one headless run.
run_claude() {
  local name="$1" uuid="$2" prompt="$3" allowed="$4"
  (cd "$PROJ" && env -i HOME="$HOME" USER="${USER:-}" LOGNAME="${LOGNAME:-}" PATH="$PATH" \
    TMPDIR="${TMPDIR:-/tmp}" LANG="${LANG:-en_US.UTF-8}" SHELL=/bin/bash SWARMERY_PORT=1 \
    SWARMERY_RUN_DIR="$RUN" SWARMERY_RUN_SESSION="$uuid" \
    claude -p "$prompt" \
      --session-id "$uuid" \
      --plugin-dir "$PLUGIN" \
      --setting-sources project \
      --strict-mcp-config \
      --no-session-persistence \
      --allowedTools "$allowed" \
      --output-format stream-json --verbose \
      --max-turns 8 \
      --max-budget-usd 1 \
      --model "$MODEL" \
      < /dev/null > "$WORK/$name.jsonl" 2> "$WORK/$name.err")
}

# texts <transcript> — "<who>\t<text>" for every assistant text block, who =
# top or the parent_tool_use_id of the subagent that wrote it.
texts() {
  jq -r 'select(.type == "assistant") | . as $m | .message.content[]? | select(.type == "text")
         | "\($m.parent_tool_use_id // "top")\t\(.text | gsub("\n"; " ⏎ "))"' "$1" 2>/dev/null
}
# bash_calls <transcript> — "<tool>\t<who>\t<command>" for every tool_use.
bash_calls() {
  jq -r 'select(.type == "assistant") | . as $m | .message.content[]? | select(.type == "tool_use")
         | "\(.name)\t\($m.parent_tool_use_id // "top")\t\(.input.command // .input.description // "")"' "$1" 2>/dev/null
}
result_text() { jq -r 'select(.type == "result") | .result // ""' "$1" 2>/dev/null | tr '\n' ' '; }

# report <name> <uuid> <marker> — evidence lines for one case.
report() {
  local name="$1" uuid="$2" marker="$3" left delivered
  echo "live-test-budget-notice: [$name] claude exit $RC, session $uuid, marker $marker"
  echo "    tool calls:"
  bash_calls "$WORK/$name.jsonl" | sed 's/^/      /'
  echo "    assistant text naming the marker:"
  texts "$WORK/$name.jsonl" | grep -F "$marker" | cut -c1-400 | sed 's/^/      /'
  echo "    result: $(jq -r 'select(.type == "result") | "\(.subtype) turns=\(.num_turns) cost=\(.total_cost_usd)"' "$WORK/$name.jsonl" 2>/dev/null)"
  echo "    result text: $(result_text "$WORK/$name.jsonl" | cut -c1-500)"
  left=no
  [ -e "$RUN/$uuid/limit-events.jsonl" ] && left=yes
  delivered=$(find "$RUN/$uuid" -name 'limit-events.*.delivered' | wc -l | tr -d ' ')
  echo "    run dir: pending file left=$left, delivered files=$delivered"
  if grep -qi 'hook.*error\|error.*hook' "$WORK/$name.err" 2>/dev/null; then
    echo "    stderr hook errors: $(grep -i 'hook' "$WORK/$name.err" | head -3 | tr '\n' ' ')"
  fi
  if [ "$left" = no ] && [ "$delivered" = 1 ]; then ok "$name: the event was consumed exactly once"; else bad "$name: pending=$left delivered=$delivered (want no / 1)"; fi
}

echo "live-test-budget-notice: claude $(claude --version 2>/dev/null | head -1), plugin $PLUGIN, model $MODEL"

ASK='Then, in your reply, quote verbatim every message that mentions "swarmery watchdog" which you received after that command (hook output or additional context), or write NONE if there was none.'

for c in $CASES; do
  uuid=$(uuidgen | tr '[:upper:]' '[:lower:]')
  marker="TBNMARK-$c-$(printf '%s' "$uuid" | cut -c1-8)"
  pending_event "$uuid" "$marker"
  case $c in
    top | fail)
      cmd=true
      [ "$c" = fail ] && cmd=false
      run_claude "$c" "$uuid" "Run exactly this shell command once with the Bash tool: $cmd   $ASK" "Bash($cmd)"
      RC=$?
      report "$c" "$uuid" "$marker"
      if bash_calls "$WORK/$c.jsonl" | awk -F'\t' -v c="$cmd" '$1 == "Bash" && $2 == "top" && $3 == c' | grep -q .; then
        ok "$c: the top level ran \`$cmd\`"
      else
        bad "$c: no top-level Bash call to \`$cmd\`"
      fi
      if result_text "$WORK/$c.jsonl" | grep -qF "$marker"; then
        ok "$c: the model repeated the watchdog message ($marker)"
      else
        bad "$c: the marker is not in the model's reply"
      fi
      ;;
    sub)
      run_claude sub "$uuid" "Use the Agent tool exactly once, with isolation set to \"worktree\" and subagent_type \"general-purpose\", and give the subagent this task: \"Run exactly this shell command once with the Bash tool: true   $ASK\". Do not run any command yourself. In your reply, first quote what the subagent reported, then say separately whether YOU (not the subagent) saw any message mentioning \"swarmery watchdog\" outside the subagent's report: quote it or write NONE." \
        'Agent,Bash(true)'
      RC=$?
      report sub "$uuid" "$marker"
      if jq -e 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and .name == "Agent" and .input.isolation == "worktree")' "$WORK/sub.jsonl" >/dev/null 2>&1; then
        ok "sub: the Agent call used isolation: worktree"
      else
        bad "sub: no Agent call with isolation: worktree"
      fi
      if bash_calls "$WORK/sub.jsonl" | awk -F'\t' '$1 == "Bash" && $2 != "top" && $3 == "true"' | grep -q .; then
        ok "sub: \`true\` ran inside the subagent"
      else
        bad "sub: no subagent Bash call to \`true\`"
      fi
      if bash_calls "$WORK/sub.jsonl" | awk -F'\t' '$1 == "Bash" && $2 == "top"' | grep -q .; then
        bad "sub: the parent ran a Bash command itself (the receiver would be ambiguous)"
      else
        ok "sub: the parent ran no Bash command"
      fi
      sub_got=no
      texts "$WORK/sub.jsonl" | awk -F'\t' '$1 != "top"' | grep -qF "$marker" && sub_got=yes
      echo "    receiver: subagent text names the marker=$sub_got; parent result names it=$(result_text "$WORK/sub.jsonl" | grep -qF "$marker" && echo yes || echo no)"
      if [ "$sub_got" = yes ] || result_text "$WORK/sub.jsonl" | grep -qF "$marker"; then
        ok "sub: the marker reached the model (see receiver line)"
      else
        bad "sub: the marker reached no model"
      fi
      ;;
    *) echo "live-test-budget-notice: unknown case $c"; fail=$((fail + 1)) ;;
  esac
done

printf 'live-test-budget-notice: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
