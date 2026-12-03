#!/bin/bash
# Behavioral tests for plugins/core/hooks/test-budget-notice.sh.
#
# Framework-free, same style as bash-shape-guard.test.sh: feed a hook payload on
# stdin and assert the outcome. The hook is EXECUTED by path, never run as
# `bash "$HOOK"`: Claude Code picks the interpreter from the shebang, which on
# macOS is /bin/bash 3.2 — the only honest harness for a bash-3.2 hook.
#
# Every case runs with HOME pointed at a scratch dir, so the real
# ~/.swarmery/run is never read or written. A `jq` shim first on PATH logs each
# call, so the fast paths can prove jq never ran.
# ok() always returns 0, so `test && ok || bad` cannot run both branches.
# shellcheck disable=SC2015
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
HOOK="$ROOT/plugins/core/hooks/test-budget-notice.sh"
REAL_JQ=$(command -v jq) || { echo "test-budget-notice: jq is required to run this suite"; exit 1; }

TESTDIR=$(mktemp -d)
trap 'rm -rf "$TESTDIR"' EXIT

SID='0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0'
FAKE_HOME="$TESTDIR/home"
RUN="$FAKE_HOME/.swarmery/run/$SID"
EVENTS="$RUN/limit-events.jsonl"
JQ_LOG="$TESTDIR/jq.calls"

# A logging jq shim: the fast-path cases assert it was never called.
SHIM="$TESTDIR/shim"
mkdir -p "$SHIM"
cat > "$SHIM/jq" <<EOF
#!/bin/bash
echo "\$*" >> "$JQ_LOG"
exec "$REAL_JQ" "\$@"
EOF
chmod +x "$SHIM/jq"

# A PATH with the tools the hook needs but no jq (fail-open case).
NOJQ="$TESTDIR/nojq"
mkdir -p "$NOJQ"
for t in cat mv date tr; do
  p=$(command -v "$t") && ln -s "$p" "$NOJQ/$t"
done

pass=0
fail=0
ok() { pass=$((pass + 1)); }
bad() { fail=$((fail + 1)); printf '  ✗ %s\n' "$1"; [ $# -gt 1 ] && printf '      %s\n' "$2"; }

PAYLOAD='{"session_id":"abc","hook_event_name":"PostToolUseFailure","tool_name":"Bash","tool_input":{"command":"pnpm test"},"error":"Exit code 144"}'

reset() {
  rm -rf "$FAKE_HOME" "$JQ_LOG"
  mkdir -p "$RUN"
}

# run_hook [env-assignments…] — runs the hook with $PAYLOAD; sets OUT, ERR, RC.
run_hook() {
  OUT=$(printf '%s' "$PAYLOAD" | env -u SWARMERY_RUN_SESSION HOME="$FAKE_HOME" PATH="$SHIM:$PATH" "$@" "$HOOK" 2> "$TESTDIR/err")
  RC=$?
  ERR=$(cat "$TESTDIR/err")
}

ctx() { printf '%s' "$OUT" | "$REAL_JQ" -r '.hookSpecificOutput.additionalContext' 2>/dev/null; }
delivered_count() { find "$RUN" -name 'limit-events.*.delivered' 2>/dev/null | wc -l | tr -d ' '; }

EV1='{"ts":"2026-12-03T10:00:00Z","limit":"workers","observed":14,"budget":3,"unit":"workers","command":"pnpm turbo run test","rerun":"rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=3","pid":4242}'
EV2='{"ts":"2026-12-03T10:05:00Z","limit":"memory","observed":12000,"budget":9216,"unit":"MB","command":"pnpm test","rerun":"the session'"'"'s processes held more than 9216 MB; rerun one package at a time","pid":4343}'

# ── 1. no env → silent, no jq ───────────────────────────────────────────────
reset
printf '%s\n' "$EV1" > "$EVENTS"
run_hook
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && [ -z "$ERR" ] && ok || bad "no env: want silent exit 0" "rc=$RC out=$OUT err=$ERR"
[ ! -e "$JQ_LOG" ] && ok || bad "no env: jq was invoked"
[ -s "$EVENTS" ] && ok || bad "no env: the event file was consumed"

# ── 2. env, no file → silent, no jq ─────────────────────────────────────────
reset
run_hook SWARMERY_RUN_SESSION="$SID"
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && [ -z "$ERR" ] && ok || bad "env + no file: want silent exit 0" "rc=$RC out=$OUT err=$ERR"
[ ! -e "$JQ_LOG" ] && ok || bad "env + no file: jq was invoked"

# 2b. env, empty file → same fast path
reset
: > "$EVENTS"
run_hook SWARMERY_RUN_SESSION="$SID"
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && [ ! -e "$JQ_LOG" ] && ok || bad "env + empty file: want silent, no jq" "rc=$RC out=$OUT"

# 2c. a session id that is not a plain name never names a path
reset
run_hook SWARMERY_RUN_SESSION="../$SID"
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && ok || bad "path-like session id: want silent" "rc=$RC out=$OUT"

# ── 3. one event → one message with every field, file renamed ───────────────
reset
printf '%s\n' "$EV1" > "$EVENTS"
run_hook SWARMERY_RUN_SESSION="$SID"
C=$(ctx)
[ "$RC" -eq 0 ] && ok || bad "one event: exit $RC"
[ "$(printf '%s' "$OUT" | "$REAL_JQ" -r '.hookSpecificOutput.hookEventName')" = "PostToolUseFailure" ] && ok \
  || bad "one event: hookEventName is not the payload's event" "$OUT"
printf '%s' "$OUT" | "$REAL_JQ" -e 'has("decision") or (.hookSpecificOutput | has("permissionDecision")) | not' >/dev/null \
  && ok || bad "one event: output carries a decision/permissionDecision" "$OUT"
want="swarmery watchdog stopped this command: workers limit — observed 14 workers, budget 3 workers. The session is still running. Rerun within the limit: pnpm turbo run test --concurrency=1 -- --maxWorkers=3. Settings: SWARMERY_TEST_WORKERS / SWARMERY_SESSION_MEM_MB / SWARMERY_CMD_TIMEOUT (operator-side)."
[ "$C" = "$want" ] && ok || bad "one event: message" "got:  $C"$'\n'"      want: $want"
[ ! -e "$EVENTS" ] && ok || bad "one event: limit-events.jsonl still there"
[ "$(delivered_count)" = 1 ] && ok || bad "one event: want one .delivered file, got $(delivered_count)"

# 3b. consume once: the next call is silent and does not run jq
rm -f "$JQ_LOG"
run_hook SWARMERY_RUN_SESSION="$SID"
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && [ ! -e "$JQ_LOG" ] && ok || bad "after delivery: want silent, no jq" "out=$OUT"

# 3c. PostToolUse payload → PostToolUse echoed
reset
printf '%s\n' "$EV1" > "$EVENTS"
PAYLOAD_SAVE=$PAYLOAD
PAYLOAD='{"session_id":"abc","hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"true"},"tool_response":{"stdout":""}}'
run_hook SWARMERY_RUN_SESSION="$SID"
[ "$(printf '%s' "$OUT" | "$REAL_JQ" -r '.hookSpecificOutput.hookEventName')" = "PostToolUse" ] && ok \
  || bad "PostToolUse payload: hookEventName" "$OUT"
PAYLOAD=$PAYLOAD_SAVE

# ── 4. two events → two messages, in file order ─────────────────────────────
reset
printf '%s\n%s\n' "$EV1" "$EV2" > "$EVENTS"
run_hook SWARMERY_RUN_SESSION="$SID"
C=$(ctx)
[ "$(printf '%s\n' "$C" | grep -c '^swarmery watchdog stopped this command: ')" = 2 ] && ok || bad "two events: want two messages" "$C"
[ "$(printf '%s\n' "$C" | head -1 | grep -c 'workers limit')" = 1 ] \
  && [ "$(printf '%s\n' "$C" | sed -n 2p | grep -c 'memory limit — observed 12000 MB, budget 9216 MB')" = 1 ] \
  && ok || bad "two events: order or fields" "$C"
printf '%s' "$C" | grep -qF "the session's processes held more than 9216 MB" && ok || bad "two events: rerun text lost a quote" "$C"
[ "$(delivered_count)" = 1 ] && [ ! -e "$EVENTS" ] && ok || bad "two events: file not consumed once"

# ── 5. malformed line → the raw line is the message ─────────────────────────
reset
BAD='{"limit": "workers", oops not json'
printf '%s\n%s\n' "$BAD" "$EV1" > "$EVENTS"
run_hook SWARMERY_RUN_SESSION="$SID"
C=$(ctx)
[ "$RC" -eq 0 ] && ok || bad "malformed: exit $RC"
printf '%s' "$C" | grep -qF "$BAD" && ok || bad "malformed: raw line missing" "$C"
printf '%s' "$C" | grep -qF 'workers limit — observed 14 workers' && ok || bad "malformed: the good line after it was lost" "$C"

# 5b. a JSON line that is not an event object → raw
reset
printf '%s\n' '[1,2,3]' > "$EVENTS"
run_hook SWARMERY_RUN_SESSION="$SID"
printf '%s' "$(ctx)" | grep -qF '[1,2,3]' && ok || bad "non-object line: raw line missing" "$OUT"

# ── 6. missing jq → fail-open: raw lines, valid JSON, exit 0 ────────────────
reset
printf '%s\n%s\n' "$EV1" "$BAD" > "$EVENTS"
OUT=$(printf '%s' "$PAYLOAD" | env HOME="$FAKE_HOME" PATH="$NOJQ" SWARMERY_RUN_SESSION="$SID" "$HOOK" 2> "$TESTDIR/err")
RC=$?
[ "$RC" -eq 0 ] && ok || bad "no jq: exit $RC" "$(cat "$TESTDIR/err")"
C=$(printf '%s' "$OUT" | "$REAL_JQ" -r '.hookSpecificOutput.additionalContext' 2>/dev/null)
[ -n "$C" ] && ok || bad "no jq: output is not valid hook JSON" "$OUT"
printf '%s' "$C" | grep -qF "$EV1" && printf '%s' "$C" | grep -qF "$BAD" && ok || bad "no jq: raw lines missing" "$C"
[ "$(printf '%s' "$OUT" | "$REAL_JQ" -r '.hookSpecificOutput.hookEventName' 2>/dev/null)" = "PostToolUseFailure" ] && ok \
  || bad "no jq: hookEventName" "$OUT"
[ ! -e "$EVENTS" ] && [ "$(delivered_count)" = 1 ] && ok || bad "no jq: file not consumed"

# 6b. no jq + quotes, backslashes and a tab in a line → still valid JSON
reset
printf '%s\n' 'say "hi" \ back	tab' > "$EVENTS"
OUT=$(printf '%s' "$PAYLOAD" | env HOME="$FAKE_HOME" PATH="$NOJQ" SWARMERY_RUN_SESSION="$SID" "$HOOK" 2>/dev/null)
C=$(printf '%s' "$OUT" | "$REAL_JQ" -r '.hookSpecificOutput.additionalContext' 2>/dev/null)
printf '%s' "$C" | grep -qF 'say "hi" \ back	tab' && ok || bad "no jq: escaping" "$OUT"

# ── 7. garbage payload → default event, still delivered ─────────────────────
reset
printf '%s\n' "$EV1" > "$EVENTS"
PAYLOAD='not json at all'
run_hook SWARMERY_RUN_SESSION="$SID"
PAYLOAD=$PAYLOAD_SAVE
[ "$RC" -eq 0 ] && [ "$(printf '%s' "$OUT" | "$REAL_JQ" -r '.hookSpecificOutput.hookEventName')" = "PostToolUse" ] && ok \
  || bad "garbage payload: want PostToolUse default" "$OUT"

# ── 8. concurrent hooks: exactly one delivers ───────────────────────────────
reset
printf '%s\n' "$EV1" > "$EVENTS"
for i in 1 2 3 4; do
  (printf '%s' "$PAYLOAD" | env HOME="$FAKE_HOME" PATH="$SHIM:$PATH" SWARMERY_RUN_SESSION="$SID" "$HOOK" > "$TESTDIR/c$i.out" 2>/dev/null) &
done
wait
n=0
for i in 1 2 3 4; do
  grep -q 'workers limit' "$TESTDIR/c$i.out" && n=$((n + 1))
done
[ "$n" = 1 ] && ok || bad "concurrent: want exactly one delivery, got $n"

printf 'test-budget-notice: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
