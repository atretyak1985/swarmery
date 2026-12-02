#!/bin/bash
# test-budget-notice.sh — PostToolUse + PostToolUseFailure hook on the Bash
# tool: tells the agent, in words, that the swarmery watchdog stopped one of
# its commands and how to run it within the limit.
#
# WHY. When the daemon's watchdog stops a command that broke the session's
# worker, memory or time budget, all the agent sees is a failed tool call
# ("Exit code 144"), which reads like an ordinary crash: it retries the same
# command, or gives up. The watchdog writes one JSON line per stop BEFORE it
# signals (D-13, procbudget/events.go):
#
#   <run dir>/<SWARMERY_RUN_SESSION>/limit-events.jsonl
#   {"ts","limit":"workers|memory|time","observed","budget","unit","command","rerun","pid"}
#
# and this hook turns each pending line into a model-visible message, once.
#
# CHANNEL (measured, plan evidence notice-channel.md, Claude Code 2.1.333). A
# Bash call killed from outside fires PostToolUseFailure only; its payload
# carries no tool_response. hookSpecificOutput.additionalContext reached the
# model at the top level and inside an isolation:"worktree" subagent (6/6). The
# hook is also registered on PostToolUse: a stop that a runner turns into exit
# 0, or one of a run_in_background command whose call already returned, is then
# reported on the next successful Bash call. permissionDecision is never used.
#
# COST. This hook runs after EVERY Bash call. Without SWARMERY_RUN_SESSION (an
# interactive session, a run the daemon did not start) it is one test; with it
# and no pending event, one `[ -s file ]` more. Neither path reads the payload,
# forks, or runs jq — scripts/tests/test-budget-notice.test.sh runs both with an
# empty PATH to prove it.
#
# CONSUME ONCE. The file is renamed to limit-events.<epoch>.<pid>.delivered
# before it is read; a concurrent second hook finds nothing and exits 0. The
# delivered files stay beside it as the record of what the agent was told.
#
# RUN DIR. ${SWARMERY_RUN_DIR:-$HOME/.swarmery/run}, the same rule as
# lib/session-file.sh, so one variable moves every hook's run state together.
#
# FAIL-OPEN. No jq, a malformed line, a jq crash: each raw line becomes the
# message (JSON-escaped in bash) and the hook still exits 0. Nothing here can
# block or fail a tool call.
#
# bash 3.2 (/bin/bash on macOS): no bash-4 builtins anywhere in this file.
# Covered by scripts/tests/test-budget-notice.test.sh (hook-level cases) and
# scripts/tests/live-test-budget-notice.sh (live, by hand).

set -u

sess=${SWARMERY_RUN_SESSION-}
[ -n "$sess" ] || exit 0
# The value names a directory: a uuid only, never a path.
case $sess in *[!A-Za-z0-9-]*) exit 0 ;; esac
dir="${SWARMERY_RUN_DIR:-${HOME-}/.swarmery/run}"
dir="${dir%/}/$sess"
[ -s "$dir/limit-events.jsonl" ] || exit 0

# ── An event is pending: from here on cost does not matter ──────────────────
payload=''
IFS= read -r -d '' payload || true
case $payload in
  *'"hook_event_name":"PostToolUseFailure"'* | *'"hook_event_name": "PostToolUseFailure"'*)
    event=PostToolUseFailure ;;
  *) event=PostToolUse ;;
esac

delivered="$dir/limit-events.$(date +%s 2>/dev/null || echo 0).$$.delivered"
mv -f "$dir/limit-events.jsonl" "$delivered" 2>/dev/null || exit 0
[ -s "$delivered" ] || exit 0

if [ "$event" = PostToolUseFailure ]; then
  what='this command'
else
  what='a command in this session'
fi
tail_text='The session is still running.'
settings='Settings: SWARMERY_TEST_WORKERS / SWARMERY_SESSION_MEM_MB / SWARMERY_CMD_TIMEOUT (operator-side).'

# esc <text> — <text> as the inside of a JSON string, for the no-jq path.
esc() {
  local s=$1
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\t'/\\t}
  printf '%s' "$s"
}

# raw_out — every line of the delivered file, verbatim, as the message.
raw_out() {
  local line clean msg=''
  while IFS= read -r line || [ -n "$line" ]; do
    # Control characters would break the JSON string; without tr, keep the line.
    clean=$(printf '%s' "$line" | tr -d '\000-\010\013-\037' 2>/dev/null) && line=$clean
    [ -n "$line" ] || continue
    [ -n "$msg" ] && msg="$msg\\n"
    msg="${msg}swarmery watchdog stopped $(esc "$what") (unparsed event): $(esc "$line") $(esc "$tail_text") $(esc "$settings")"
  done < "$delivered"
  [ -n "$msg" ] || return 0
  printf '{"hookSpecificOutput":{"hookEventName":"%s","additionalContext":"%s"}}\n' "$event" "$msg"
}

command -v jq >/dev/null 2>&1 || { raw_out; exit 0; }

# One message per line; a line that is not an event object passes through raw.
# On PostToolUseFailure an event whose command is not the one this call ran
# (another call stopped in parallel, a background command) says "a command in
# this session", not "this command". The watchdog clips a long command with a
# trailing "…", so a clipped one is compared as a prefix.
out=$(jq -Rsc --arg ev "$event" --arg what "$what" --arg tail "$tail_text" --arg settings "$settings" \
  --arg payload "$payload" '
  def unit($u): if ($u | type) == "string" and $u != "" then " " + $u else "" end;
  def trim: sub("^\\s+"; "") | sub("\\s+$"; "");
  ($payload | try (fromjson | .tool_input.command) catch null) as $ran
  | def other($c):
      $ev == "PostToolUseFailure"
      and ($c | type) == "string" and ($c | trim) != ""
      and ($ran | type) == "string" and ($ran | trim) != ""
      and (($c | trim) as $s | ($ran | trim) as $r
           | if ($s | endswith("…")) then ($r | startswith($s | rtrimstr("…")) | not)
             else $r != $s end);
  [ split("\n")[] | gsub("\r"; "") | select(test("\\S")) | . as $raw
    | (try fromjson catch null) as $e
    | if ($e | type) == "object" and ($e.limit | type) == "string" then
        (if other($e.command) then "a command in this session" else $what end) as $what
        | "swarmery watchdog stopped \($what): \($e.limit) limit — observed \($e.observed)\(unit($e.unit)), budget \($e.budget)\(unit($e.unit)). \($tail) Rerun within the limit: \($e.rerun // "run it with fewer workers"). "
        + (if ($e.command | type) == "string" and $e.command != "" then "Stopped command: \($e.command[0:300]). " else "" end)
        + $settings
      else
        "swarmery watchdog stopped \($what) (unparsed event): \($raw) \($tail) \($settings)"
      end ]
  | if length == 0 then empty
    else {hookSpecificOutput: {hookEventName: $ev, additionalContext: join("\n")}} end
' "$delivered" 2>/dev/null) || { raw_out; exit 0; }

[ -n "$out" ] && printf '%s\n' "$out"
exit 0
