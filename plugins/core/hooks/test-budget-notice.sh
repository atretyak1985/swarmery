#!/bin/bash
# test-budget-notice.sh — PostToolUse / PostToolUseFailure hook on the Bash
# tool: tells the agent, in plain words, that the swarmery watchdog stopped its
# command and how to rerun it within the limit.
#
# WHY. When the daemon's watchdog stops a Bash-tool subtree (too many test
# workers, too much memory, a command over its time limit) the agent only sees a
# failed call — "Exit code 144", or 137 after a SIGKILL — which reads like an
# ordinary crash. The watchdog appends one JSON line per stop to
#   ~/.swarmery/run/<SWARMERY_RUN_SESSION>/limit-events.jsonl
#   {"ts","limit":"workers|memory|time","observed","budget",
#    "unit":"workers|MB|s","command","rerun","pid"}
# before it signals (D-13); this hook turns each pending line into one message.
#
# EVENT (plan evidence notice-channel.md, Claude Code 2.1.333). A command killed
# from outside fires PostToolUseFailure only; the hook is registered on
# PostToolUse too so a stop the runner turns into exit 0 — and the next call
# after a missed delivery — still carries the notice. The payload's
# hook_event_name is echoed back as hookSpecificOutput.hookEventName.
#
# OUTPUT. exit 0 with
#   {"hookSpecificOutput":{"hookEventName":"<event>","additionalContext":"<msgs>"}}
# — measured to reach the model, top level and inside an isolated-worktree
# subagent. Never a decision or permissionDecision: this hook informs, it does
# not gate anything.
#
# WHO RECEIVES IT. The file is keyed by the daemon-injected SWARMERY_RUN_SESSION
# (one per claude process); subagents run in the same process with the same env,
# so the first Bash post event of ANY agent in the session takes the notice —
# normally the agent whose command was stopped, since its failed call is the
# next Bash call to finish.
#
# COST. This runs after every Bash call. Unset SWARMERY_RUN_SESSION (an
# interactive session, not opted in) → exit 0 with no test at all; no pending
# event → one `[ -s ]` test, no fork, stdin unread, no jq.
#
# CONSUME ONCE. The file is renamed (atomic `mv`, same directory) to
# limit-events.<utc>.<pid>.delivered before it is read: a concurrent second hook
# finds no file and exits 0, and a delivered event is never shown twice.
#
# FAIL-OPEN. Missing jq, a malformed line, an unreadable payload: the raw line
# is the message, exit 0. This hook never blocks or fails a tool call.
#
# bash 3.2 (/bin/bash on macOS): no bash-4 builtins anywhere in this file.
# Covered by scripts/tests/test-budget-notice.test.sh (hook-level cases) and
# scripts/tests/live-test-budget-notice.sh (live, by hand).

# ── Fast path: builtins only ─────────────────────────────────────────────────
sid=${SWARMERY_RUN_SESSION-}
[ -n "$sid" ] || exit 0
case $sid in */* | .*) exit 0 ;; esac
file="${HOME-}/.swarmery/run/$sid/limit-events.jsonl"
[ -s "$file" ] || exit 0

# ── An event is pending ──────────────────────────────────────────────────────
set -u

input=$(cat 2>/dev/null) || input=''
event='PostToolUse'
re='"hook_event_name"[[:space:]]*:[[:space:]]*"([A-Za-z]+)"'
if [[ $input =~ $re ]]; then
  event=${BASH_REMATCH[1]}
fi

ts=$(date -u +%Y%m%dT%H%M%SZ 2>/dev/null) || ts=''
taken="${file%.jsonl}.${ts:-0}.$$.delivered"
mv -f "$file" "$taken" 2>/dev/null || exit 0

SETTINGS='Settings: SWARMERY_TEST_WORKERS / SWARMERY_SESSION_MEM_MB / SWARMERY_CMD_TIMEOUT (operator-side).'
RAW_PREFIX='swarmery watchdog stopped this command (unparsed event): '

# json_str <text> — <text> as a JSON string literal, for the no-jq path.
json_str() {
  local s
  s=$(printf '%s' "$1" | tr -d '\000-\010\013\014\016-\037')
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\t'/\\t}
  s=${s//$'\r'/\\r}
  s=${s//$'\n'/\\n}
  printf '"%s"' "$s"
}

msgs=''
if command -v jq >/dev/null 2>&1; then
  # One jq over the whole file: each non-empty line becomes one message; a line
  # that is not an event object comes back raw.
  # shellcheck disable=SC2016 # $raw / $e are jq variables
  msgs=$(jq -R -r --arg settings "$SETTINGS" --arg rawp "$RAW_PREFIX" '
    select(length > 0)
    | . as $raw
    | (try fromjson catch null) as $e
    | if ($e | type) == "object" and ($e.limit | type) == "string" then
        ($e.unit // "" | tostring | if . == "" then "" else " " + . end) as $u
        | "swarmery watchdog stopped this command: \($e.limit) limit — observed \($e.observed // "?")\($u), budget \($e.budget // "?")\($u). The session is still running. Rerun within the limit: \($e.rerun // "" | tostring | sub("^rerun as: "; "")). \($settings)"
      else $rawp + $raw end' "$taken" 2>/dev/null) || msgs=''
fi
if [ -z "$msgs" ]; then
  # No jq, or jq failed on the file: every non-empty line, raw.
  while IFS= read -r line || [ -n "$line" ]; do
    [ -n "$line" ] || continue
    msgs="${msgs:+$msgs$'\n'}$RAW_PREFIX$line"
  done < "$taken"
fi
[ -n "$msgs" ] || exit 0

if command -v jq >/dev/null 2>&1 \
  && jq -nc --arg ev "$event" --arg ctx "$msgs" \
    '{hookSpecificOutput: {hookEventName: $ev, additionalContext: $ctx}}' 2>/dev/null; then
  exit 0
fi
printf '{"hookSpecificOutput":{"hookEventName":%s,"additionalContext":%s}}\n' \
  "$(json_str "$event")" "$(json_str "$msgs")"
exit 0
