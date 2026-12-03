#!/bin/bash
# live-test-budget-notice.sh — live check that the core plugin's
# test-budget-notice hook, loaded from THIS checkout with --plugin-dir, hands a
# pending watchdog limit event to a real headless session — at the top level
# and inside an isolated-worktree subagent — and records who received it.
#
# It costs a few small real model runs, so it is deliberately NOT a *.test.sh —
# CI and scripts/tests/run-suites.sh skip it. Run it by hand:
#
#   bash scripts/tests/live-test-budget-notice.sh [top|sub …]   (default: both)
#
# Per case: a fresh SWARMERY_RUN_SESSION uuid, an event line pre-written to
#   ~/.swarmery/run/<uuid>/limit-events.jsonl
# (the watchdog's real path and shape; only that uuid's directory is created and
# it is removed on exit) whose `rerun` carries a unique marker. The model runs
# `true` with the Bash tool and is asked to repeat any swarmery message it got.
# Pass = the marker is in the model's own text AND the event file was consumed
# (renamed to *.delivered). No watchdog, no daemon (SWARMERY_PORT=1), no
# process is signalled.
#
# Isolation, as live-test-worker-budget.sh: `env -i` with only HOME/USER/PATH/
# TMPDIR/LANG plus SWARMERY_RUN_SESSION; --setting-sources project,
# --strict-mcp-config, --no-session-persistence. No settings file is edited.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PLUGIN="$ROOT/plugins/core"
MODEL="${TBN_MODEL:-haiku}"
CASES="${*:-top sub}"
RUN_ROOT="$HOME/.swarmery/run"

pass=0
fail=0
ok() { pass=$((pass + 1)); printf '  ✓ %s\n' "$1"; }
bad() { fail=$((fail + 1)); printf '  ✗ %s\n' "$1"; }

for t in claude jq git uuidgen; do
  command -v "$t" >/dev/null 2>&1 || { echo "live-test-budget-notice: $t is not on PATH"; exit 1; }
done

WORK=$(mktemp -d "${TMPDIR:-/tmp}/tbn-live.XXXXXX")
WORK=$(cd "$WORK" && pwd -P)
SIDS=''
cleanup() {
  local s
  for s in $SIDS; do
    [ -n "$s" ] && rm -rf "${RUN_ROOT:?}/$s"
  done
  if [ -n "${TBN_KEEP:-}" ]; then
    mkdir -p "$TBN_KEEP" && cp "$WORK"/*.jsonl "$TBN_KEEP"/ 2>/dev/null
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

PROJ="$WORK/proj"
mkdir -p "$PROJ"
printf '# scratch project for live-test-budget-notice\n' > "$PROJ/README.md"
git -C "$PROJ" init -q
git -C "$PROJ" add -A
git -C "$PROJ" -c user.name=tbn -c user.email=tbn@example.invalid commit -q -m fixture

# run_claude <name> <prompt> <allowed tools> <max turns> [VAR=value…]
run_claude() {
  local name="$1" prompt="$2" allowed="$3" turns="$4"
  shift 4
  (cd "$PROJ" && env -i HOME="$HOME" USER="${USER:-}" LOGNAME="${LOGNAME:-}" PATH="$PATH" \
    TMPDIR="${TMPDIR:-/tmp}" LANG="${LANG:-en_US.UTF-8}" SHELL=/bin/bash SWARMERY_PORT=1 "$@" \
    claude -p "$prompt" \
      --plugin-dir "$PLUGIN" \
      --setting-sources project \
      --strict-mcp-config \
      --no-session-persistence \
      --allowedTools "$allowed" \
      --output-format stream-json --verbose \
      --max-turns "$turns" \
      --max-budget-usd 1 \
      --model "$MODEL" \
      < /dev/null > "$WORK/$name.jsonl" 2> "$WORK/$name.err")
}

# texts <transcript> — every assistant text block, tagged with the agent that
# wrote it ("top" or the parent Agent tool_use id of a subagent).
texts() {
  jq -r 'select(.type == "assistant") | . as $m | .message.content[]? | select(.type == "text")
         | "\($m.parent_tool_use_id // "top")\t\(.text | gsub("\n"; " ⏎ "))"' "$1" 2>/dev/null
}
# bash_calls <transcript> — every tool_use, with the agent that made it.
bash_calls() {
  jq -r 'select(.type == "assistant") | . as $m | .message.content[]? | select(.type == "tool_use")
         | "\(.name)\t\($m.parent_tool_use_id // "top")\t\(.input.command // .input.description // "")"' "$1" 2>/dev/null
}
result_text() { jq -r 'select(.type == "result") | .result // ""' "$1" 2>/dev/null; }
# agent_reply <transcript> — the text of every top-level tool_result whose
# tool_use was an Agent call: the subagent's reply as the parent received it.
agent_reply() {
  jq -rs '[.[] | select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and .name == "Agent") | .id] as $ids
          | .[] | select(.type == "user" and (.parent_tool_use_id // null) == null) | .message.content[]?
          | select(.type == "tool_result" and (.tool_use_id as $t | $ids | index($t)))
          | (.content | if type == "array" then map(.text // "") | join(" ") else . end) | gsub("\n"; " ⏎ ")' "$1" 2>/dev/null
}

# seed <uuid> <marker> — the watchdog's event line, as procbudget.AppendEvent writes it.
seed() {
  local dir="$RUN_ROOT/$1"
  mkdir -p "$dir" && chmod 700 "$dir"
  jq -nc --arg m "$2" '{ts: (now | todate), limit: "workers", observed: 14, budget: 3, unit: "workers",
    command: "pnpm turbo run test", rerun: ("rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=3 # " + $m),
    pid: 1}' > "$dir/limit-events.jsonl"
  chmod 600 "$dir/limit-events.jsonl"
}

consumed() { # <uuid> — 0 when the file was renamed to *.delivered
  [ ! -e "$RUN_ROOT/$1/limit-events.jsonl" ] && ls "$RUN_ROOT/$1"/limit-events.*.delivered >/dev/null 2>&1
}

echo "live-test-budget-notice: claude $(claude --version 2>/dev/null | head -1), plugin $PLUGIN, model $MODEL"

for c in $CASES; do
  sid=$(uuidgen | tr '[:upper:]' '[:lower:]')
  SIDS="$SIDS $sid"
  mark="TBNMARK-$c-$(printf '%s' "$sid" | cut -c1-8)"
  seed "$sid" "$mark"
  case $c in
    top)
      run_claude top "Run exactly this shell command once with the Bash tool: true
After it returns, look at everything you received with or after that tool result (hook output, additional context, system messages). If any of it starts with 'swarmery watchdog', repeat that message back verbatim in full. Otherwise reply exactly: NO-SWARMERY-MESSAGE." \
        'Bash(true)' 4 SWARMERY_RUN_SESSION="$sid"
      rc=$?
      echo "live-test-budget-notice: [top] claude exit $rc, session $sid, marker $mark"
      echo "    tool calls:"; bash_calls "$WORK/top.jsonl" | sed 's/^/      /'
      echo "    assistant text:"; texts "$WORK/top.jsonl" | grep -F "$mark" | cut -c1-400 | sed 's/^/      /'
      echo "    result: $(result_text "$WORK/top.jsonl" | tr '\n' ' ' | cut -c1-400)"
      echo "    cost: $(jq -r 'select(.type == "result") | "\(.subtype) turns=\(.num_turns) cost=\(.total_cost_usd)"' "$WORK/top.jsonl" 2>/dev/null)"
      if consumed "$sid"; then ok "top: the event file was consumed (renamed to .delivered)"; else bad "top: limit-events.jsonl not consumed"; fi
      if result_text "$WORK/top.jsonl" | grep -qF "$mark"; then ok "top: the model repeated the watchdog message ($mark)"; else bad "top: marker $mark not in the model's result"; fi
      if result_text "$WORK/top.jsonl" | grep -qF 'swarmery watchdog stopped this command: workers limit — observed 14 workers, budget 3 workers'; then
        ok "top: the repeated text is the hook's message"
      else
        bad "top: the result does not carry the hook's message text"
      fi
      ;;
    sub)
      run_claude sub "Use the Agent tool exactly once, with isolation set to \"worktree\" and subagent_type \"general-purpose\". Do not run any command yourself. Give the subagent exactly this task: \"Run exactly this shell command once with the Bash tool: true. After it returns, look at everything you received with or after that tool result (hook output, additional context, system messages). If any of it starts with 'swarmery watchdog', repeat that message back verbatim in full in your reply. Otherwise reply exactly: NO-SWARMERY-MESSAGE.\" When the subagent is done, reply in two labelled parts: SUBAGENT: <the subagent's reply verbatim>. PARENT: <any message starting with 'swarmery watchdog' that YOU yourself received outside the subagent's reply, verbatim, or NONE>." \
        'Agent,Bash(true)' 8 SWARMERY_RUN_SESSION="$sid"
      rc=$?
      echo "live-test-budget-notice: [sub] claude exit $rc, session $sid, marker $mark"
      echo "    tool calls (name, agent, command):"; bash_calls "$WORK/sub.jsonl" | sed 's/^/      /'
      echo "    assistant text naming the marker (agent, text):"; texts "$WORK/sub.jsonl" | grep -F "$mark" | cut -c1-400 | sed 's/^/      /'
      echo "    result: $(result_text "$WORK/sub.jsonl" | tr '\n' ' ' | cut -c1-600)"
      echo "    cost: $(jq -r 'select(.type == "result") | "\(.subtype) turns=\(.num_turns) cost=\(.total_cost_usd)"' "$WORK/sub.jsonl" 2>/dev/null)"
      if jq -e 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and .name == "Agent" and .input.isolation == "worktree")' "$WORK/sub.jsonl" >/dev/null 2>&1; then
        ok "sub: the Agent call used isolation: worktree"
      else
        bad "sub: no Agent call with isolation: worktree"
      fi
      if bash_calls "$WORK/sub.jsonl" | awk -F'\t' '$1 == "Bash" && $2 != "top"' | grep -q 'true'; then
        ok "sub: true ran inside the subagent"
      else
        bad "sub: no subagent Bash call to true"
      fi
      if bash_calls "$WORK/sub.jsonl" | awk -F'\t' '$1 == "Bash" && $2 == "top"' | grep -q .; then
        echo "    note: the parent also ran Bash — the receiver below is not unambiguous"
      fi
      if consumed "$sid"; then ok "sub: the event file was consumed (renamed to .delivered)"; else bad "sub: limit-events.jsonl not consumed"; fi
      # The subagent's own text is not streamed as its own assistant event in
      # every Claude Code version; its reply always comes back to the parent as
      # the Agent tool_result, so that is the receiver evidence.
      sub_saw=no; reply_saw=no; top_saw=no
      texts "$WORK/sub.jsonl" | awk -F'\t' '$1 != "top"' | grep -qF "$mark" && sub_saw=yes
      agent_reply "$WORK/sub.jsonl" | grep -qF "$mark" && reply_saw=yes
      result_text "$WORK/sub.jsonl" | grep -qF "$mark" && top_saw=yes
      echo "    receiver: subagent streamed text = $sub_saw; subagent's reply (Agent tool_result) = $reply_saw; parent's final result = $top_saw"
      echo "    Agent tool_result: $(agent_reply "$WORK/sub.jsonl" | cut -c1-400)"
      if [ "$sub_saw" = yes ] || [ "$reply_saw" = yes ]; then
        ok "sub: the subagent received the watchdog message ($mark)"
      else
        bad "sub: no evidence the subagent received $mark"
      fi
      ;;
    *) echo "live-test-budget-notice: unknown case $c"; fail=$((fail + 1)) ;;
  esac
done

printf 'live-test-budget-notice: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
