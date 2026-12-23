#!/bin/bash
# Behavioral tests for plugins/core/hooks/test-budget-notice.sh.
#
# Framework-free, same style as search-scope-guard.test.sh: feed a hook payload on
# stdin, with a scratch run dir holding (or not) a limit-events.jsonl, and
# assert stdout, the files left behind and the exit code.
#
# The hook is EXECUTED by path, never as `bash "$HOOK"`: Claude Code runs it by
# its shebang, which on macOS is bash 3.2, and that is the shell to prove.
#
# jq is stubbed on PATH with a wrapper that logs every call, so the cheap paths
# (no env, no file) can be shown to run no jq; the no-env and no-file cases also
# run with a PATH where nothing at all exists, so ANY external command there
# would leave a "command not found" on stderr.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
HOOK="$ROOT/plugins/core/hooks/test-budget-notice.sh"

TESTDIR=$(mktemp -d)
trap 'rm -rf "$TESTDIR"' EXIT
RUN="$TESTDIR/run"
UUID='0f3c2a9e-1b2c-4d5e-8f90-a1b2c3d4e5f6'
SESS="$RUN/$UUID"
EVENTS="$SESS/limit-events.jsonl"

pass=0
fail=0
ok() { pass=$((pass + 1)); }
bad() {
  fail=$((fail + 1))
  printf '  ✗ %s\n' "$1"
  shift
  for l in "$@"; do printf '      %s\n' "$l"; done
}

REAL_JQ=$(command -v jq) || { printf 'test-budget-notice: jq is required\n'; exit 1; }
JQLOG="$TESTDIR/jq.calls"
mkdir -p "$TESTDIR/bin"
cat > "$TESTDIR/bin/jq" <<EOF
#!/bin/bash
printf '%s\n' "\$*" >> "$JQLOG"
exec "$REAL_JQ" "\$@"
EOF
chmod +x "$TESTDIR/bin/jq"
STUB_PATH="$TESTDIR/bin:$PATH"

# No jq, but the few tools the slow path uses.
NOJQ="$TESTDIR/nojq"
mkdir -p "$NOJQ"
for t in mv date tr; do ln -sf "$(command -v "$t")" "$NOJQ/$t"; done

HOUT="$TESTDIR/out"
HERR="$TESTDIR/err"

# payload <event> — a minimal Post* payload for a Bash call that ran $RAN
# (RAN="" → a tool_input without a command).
RAN='pnpm turbo run test'
payload() {
  # shellcheck disable=SC2016  # $ev / $c are jq variables, not shell ones
  "$REAL_JQ" -nc --arg ev "$1" --arg c "$RAN" '{session_id:"s-1", hook_event_name:$ev, tool_name:"Bash",
    tool_input:(if $c == "" then {} else {command:$c} end), error:"Exit code 144"}'
}

# run_hook <path> <event> [VAR=value…] — run the hook in a clean env; sets HRC.
run_hook() {
  local path="$1" ev="$2"
  shift 2
  : > "$JQLOG"
  payload "$ev" | env -i HOME="$TESTDIR/home" PATH="$path" SWARMERY_RUN_DIR="$RUN" "$@" "$HOOK" >"$HOUT" 2>"$HERR"
  HRC=$?
}

# ctx — the additionalContext the hook printed ("" when none).
ctx() { "$REAL_JQ" -r '.hookSpecificOutput.additionalContext // ""' "$HOUT" 2>/dev/null; }

reset_run() { rm -rf "$RUN"; mkdir -p "$SESS"; }
delivered_count() {
  local n=0 f
  for f in "$SESS"/limit-events.*.delivered; do [ -f "$f" ] && n=$((n + 1)); done
  printf '%s' "$n"
}

EV1='{"ts":"2026-12-02T10:00:00Z","limit":"workers","observed":14,"budget":2,"unit":"workers","command":"pnpm turbo run test","rerun":"rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=2","pid":4242}'
EV2='{"ts":"2026-12-02T10:05:00Z","limit":"memory","observed":9100,"budget":8192,"unit":"MB","command":"pnpm test","rerun":"rerun one package at a time","pid":4343}'
EV3='{"ts":"2026-12-02T10:09:00Z","limit":"time","observed":1900,"budget":1800,"unit":"s","command":"go test ./...","rerun":"split it","pid":4444}'
BROKEN='not json {"limit": oops'

# ── silent ×2: the cheap paths ──────────────────────────────────────────────
reset_run
printf '%s\n' "$EV1" > "$EVENTS"

# 1. no SWARMERY_RUN_SESSION: silent even with an event pending, which stays.
run_hook "$STUB_PATH" PostToolUseFailure
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && [ ! -s "$HERR" ]; then ok; else bad "no env: exit 0, silent" "exit $HRC" "out: $(cat "$HOUT")" "err: $(cat "$HERR")"; fi
if [ -s "$JQLOG" ]; then bad "no env: jq ran" "calls: $(tr '\n' ';' < "$JQLOG")"; else ok; fi
if [ -s "$EVENTS" ] && [ "$(delivered_count)" = 0 ]; then ok; else bad "no env: the pending event was consumed"; fi
# …and with nothing on PATH at all: no external command on this path.
payload PostToolUseFailure | env -i HOME="$TESTDIR/home" PATH="$TESTDIR/empty" SWARMERY_RUN_DIR="$RUN" "$HOOK" >"$HOUT" 2>"$HERR"
HRC=$?
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && [ ! -s "$HERR" ]; then ok; else bad "no env, empty PATH: exit 0, silent" "exit $HRC" "err: $(cat "$HERR")"; fi

# 2. env set, no file / empty file: silent, no jq, no external command.
rm -f "$EVENTS"
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && [ ! -s "$HERR" ]; then ok; else bad "no file: exit 0, silent" "exit $HRC" "out: $(cat "$HOUT")" "err: $(cat "$HERR")"; fi
if [ -s "$JQLOG" ]; then bad "no file: jq ran" "calls: $(tr '\n' ';' < "$JQLOG")"; else ok; fi
payload PostToolUse | env -i HOME="$TESTDIR/home" PATH="$TESTDIR/empty" SWARMERY_RUN_DIR="$RUN" SWARMERY_RUN_SESSION="$UUID" "$HOOK" >"$HOUT" 2>"$HERR"
HRC=$?
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && [ ! -s "$HERR" ]; then ok; else bad "no file, empty PATH: exit 0, silent" "exit $HRC" "err: $(cat "$HERR")"; fi
: > "$EVENTS"
run_hook "$STUB_PATH" PostToolUse SWARMERY_RUN_SESSION="$UUID"
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && [ ! -s "$JQLOG" ] && [ "$(delivered_count)" = 0 ]; then ok; else bad "empty file: silent, untouched"; fi

# A session value that is not a uuid never names a path.
reset_run
mkdir -p "$RUN/x"
printf '%s\n' "$EV1" > "$RUN/x/limit-events.jsonl"
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="../run/x"
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && [ -s "$RUN/x/limit-events.jsonl" ]; then ok; else bad "path-like session value: ignored"; fi

# The default run dir is $HOME/.swarmery/run when SWARMERY_RUN_DIR is unset.
mkdir -p "$TESTDIR/home/.swarmery/run/$UUID"
printf '%s\n' "$EV1" > "$TESTDIR/home/.swarmery/run/$UUID/limit-events.jsonl"
payload PostToolUseFailure | env -i HOME="$TESTDIR/home" PATH="$STUB_PATH" SWARMERY_RUN_SESSION="$UUID" "$HOOK" >"$HOUT" 2>"$HERR"
case "$(ctx)" in
  *'workers limit'*) ok ;;
  *) bad "default run dir \$HOME/.swarmery/run is read" "out: $(cat "$HOUT")" ;;
esac
if [ ! -e "$TESTDIR/home/.swarmery/run/$UUID/limit-events.jsonl" ]; then ok; else bad "default run dir: event not consumed"; fi

# ── one event ──────────────────────────────────────────────────────────────
reset_run
printf '%s\n' "$EV1" > "$EVENTS"
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
msg=$(ctx)
want='swarmery watchdog stopped this command: workers limit — observed 14 workers, budget 2 workers. The session is still running. Rerun within the limit: rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=2. Stopped command: pnpm turbo run test. Settings: SWARMERY_TEST_WORKERS / SWARMERY_SESSION_MEM_MB / SWARMERY_CMD_TIMEOUT (operator-side).'
if [ "$HRC" -eq 0 ] && [ "$msg" = "$want" ]; then ok; else bad "one event: the full message" "exit $HRC" "want: $want" "got:  $msg" "err: $(cat "$HERR")"; fi
if [ "$("$REAL_JQ" -r '.hookSpecificOutput.hookEventName' "$HOUT" 2>/dev/null)" = PostToolUseFailure ]; then ok; else bad "one event: hookEventName echoes PostToolUseFailure"; fi
if "$REAL_JQ" -e '(.hookSpecificOutput | has("permissionDecision") | not) and (has("decision") | not)' "$HOUT" >/dev/null 2>&1; then ok; else bad "one event: no permissionDecision / decision in the output"; fi
if [ ! -e "$EVENTS" ] && [ "$(delivered_count)" = 1 ]; then ok; else bad "one event: file renamed to .delivered" "$(ls "$SESS")"; fi
if grep -qxF "$EV1" "$SESS"/limit-events.*.delivered; then ok; else bad "one event: the .delivered file keeps the line"; fi
# consumed once: the next call is silent.
run_hook "$STUB_PATH" PostToolUse SWARMERY_RUN_SESSION="$UUID"
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && [ ! -s "$JQLOG" ]; then ok; else bad "after delivery: the next call is silent" "out: $(cat "$HOUT")"; fi

# PostToolUse: the event name is echoed and the wording does not claim THIS call.
reset_run
printf '%s\n' "$EV3" > "$EVENTS"
run_hook "$STUB_PATH" PostToolUse SWARMERY_RUN_SESSION="$UUID"
msg=$(ctx)
if [ "$("$REAL_JQ" -r '.hookSpecificOutput.hookEventName' "$HOUT" 2>/dev/null)" = PostToolUse ]; then ok; else bad "PostToolUse: hookEventName echoes PostToolUse" "out: $(cat "$HOUT")"; fi
case $msg in
  'swarmery watchdog stopped a command in this session: time limit — observed 1900 s, budget 1800 s.'*) ok ;;
  *) bad "PostToolUse: 'a command in this session', unit s" "got: $msg" ;;
esac

# ── two events → two messages ───────────────────────────────────────────────
reset_run
printf '%s\n%s\n' "$EV1" "$EV2" > "$EVENTS"
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
msg=$(ctx)
n=$(printf '%s\n' "$msg" | grep -c '^swarmery watchdog stopped ')
if [ "$HRC" -eq 0 ] && [ "$n" = 2 ]; then ok; else bad "two events: two messages" "count $n" "got: $msg"; fi
case $msg in
  *'workers limit — observed 14 workers, budget 2 workers'*'memory limit — observed 9100 MB, budget 8192 MB'*) ok ;;
  *) bad "two events: both, in file order" "got: $msg" ;;
esac
# …and each is worded against the command this call ran: EV1 is it, EV2 is not.
first=$(printf '%s\n' "$msg" | sed -n 1p)
second=$(printf '%s\n' "$msg" | sed -n 2p)
case "$first|$second" in
  'swarmery watchdog stopped this command: workers limit'*'|swarmery watchdog stopped a command in this session: memory limit'*) ok ;;
  *) bad "two events: 'this command' only for the call's own command" "got: $msg" ;;
esac

# ── PostToolUseFailure: whose command was stopped ───────────────────────────
# A different command than the one this call ran → not "this command".
reset_run
printf '%s\n' "$EV1" > "$EVENTS"
RAN='npm run lint'
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
case "$(ctx)" in
  'swarmery watchdog stopped a command in this session: workers limit'*) ok ;;
  *) bad "differing command: 'a command in this session'" "got: $(ctx)" ;;
esac
# Surrounding whitespace is not a difference.
reset_run
printf '%s\n' "$EV1" > "$EVENTS"
RAN='  pnpm turbo run test  '
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
case "$(ctx)" in
  'swarmery watchdog stopped this command: '*) ok ;;
  *) bad "same command, padded: 'this command'" "got: $(ctx)" ;;
esac
# A command the watchdog clipped ("…") matches as a prefix.
reset_run
printf '%s\n' '{"limit":"workers","observed":9,"budget":2,"unit":"workers","command":"pnpm turbo run te…","rerun":"x"}' > "$EVENTS"
RAN='pnpm turbo run test --filter=web'
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
case "$(ctx)" in
  'swarmery watchdog stopped this command: '*) ok ;;
  *) bad "clipped event command: prefix match → 'this command'" "got: $(ctx)" ;;
esac
# No command in the payload → nothing to compare: "this command".
reset_run
printf '%s\n' "$EV2" > "$EVENTS"
RAN=''
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
case "$(ctx)" in
  'swarmery watchdog stopped this command: memory limit'*) ok ;;
  *) bad "no command in payload: 'this command'" "got: $(ctx)" ;;
esac
RAN='pnpm turbo run test'

# ── malformed line → raw line, the good one still formatted ─────────────────
reset_run
printf '%s\n%s\n' "$BROKEN" "$EV2" > "$EVENTS"
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
msg=$(ctx)
case $msg in
  *"(unparsed event): $BROKEN "*) ok ;;
  *) bad "malformed: the raw line is the message" "got: $msg" ;;
esac
case $msg in
  *'memory limit — observed 9100 MB'*) ok ;;
  *) bad "malformed: the valid line beside it is still formatted" "got: $msg" ;;
esac
if [ "$HRC" -eq 0 ] && [ "$(delivered_count)" = 1 ]; then ok; else bad "malformed: exit 0, consumed" "exit $HRC"; fi
# A JSON line that is not an event object passes through raw too.
reset_run
printf '%s\n' '["workers",14]' > "$EVENTS"
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
case "$(ctx)" in
  *'(unparsed event): ["workers",14] '*) ok ;;
  *) bad "non-object JSON line: raw" "got: $(ctx)" ;;
esac

# ── no jq on PATH → fail open: raw lines, valid JSON, exit 0 ────────────────
if PATH="$NOJQ" /bin/bash -c 'command -v jq' >/dev/null 2>&1; then bad "jq is still reachable on the no-jq PATH"; else ok; fi
reset_run
printf '%s\n%s\n' "$EV1" "$BROKEN" > "$EVENTS"
printf '%s\n' 'tab	and "quote" and back\slash' >> "$EVENTS"
run_hook "$NOJQ" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
if [ "$HRC" -eq 0 ] && "$REAL_JQ" -e . "$HOUT" >/dev/null 2>&1; then ok; else bad "no jq: exit 0 with valid JSON" "exit $HRC" "out: $(cat "$HOUT")" "err: $(cat "$HERR")"; fi
msg=$(ctx)
n=$(printf '%s\n' "$msg" | grep -c '^swarmery watchdog stopped this command (unparsed event): ')
if [ "$n" = 3 ]; then ok; else bad "no jq: one raw message per line" "count $n" "got: $msg"; fi
case $msg in
  *"(unparsed event): $EV1 "*) ok ;;
  *) bad "no jq: the event line verbatim" "got: $msg" ;;
esac
case $msg in
  *'tab	and "quote" and back\slash'*) ok ;;
  *) bad "no jq: tab, quote and backslash survive the escaping" "got: $msg" ;;
esac
if [ "$("$REAL_JQ" -r '.hookSpecificOutput.hookEventName' "$HOUT" 2>/dev/null)" = PostToolUseFailure ] && [ "$(delivered_count)" = 1 ]; then ok; else bad "no jq: event name and consume"; fi

# A jq that crashes falls back to the raw path too.
mkdir -p "$TESTDIR/badjq"
printf '#!/bin/bash\nexit 3\n' > "$TESTDIR/badjq/jq"
chmod +x "$TESTDIR/badjq/jq"
reset_run
printf '%s\n' "$EV2" > "$EVENTS"
run_hook "$TESTDIR/badjq:$NOJQ" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
case "$(ctx)" in
  *"(unparsed event): $EV2 "*) ok ;;
  *) bad "crashing jq: raw fallback" "out: $(cat "$HOUT")" ;;
esac
if [ "$HRC" -eq 0 ]; then ok; else bad "crashing jq: exit 0" "exit $HRC"; fi

# Blank lines only: consumed, nothing said.
reset_run
printf '\n\n' > "$EVENTS"
run_hook "$STUB_PATH" PostToolUseFailure SWARMERY_RUN_SESSION="$UUID"
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ]; then ok; else bad "blank lines: silent" "out: $(cat "$HOUT")"; fi

printf 'test-budget-notice: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
