#!/usr/bin/env bash
# live-check-pool-deny.sh — prove the Claude CLI applies the resource-pool deny
# rules (internal/claudeflags poolDenyRules; shared-resource-pool plan, Phase
# 10, A-9 layer 2). Two headless `claude -p` runs, both under
# bypassPermissions and the three pool rules:
#
#   denied   `swarmery api GET /api/resource-pool/settings` must never run
#            and the stream must carry the CLI's permission denial;
#   control  `swarmery api GET /api/sessions` must run exactly once.
#
# `swarmery` is a stub on PATH that only appends its argv to a scratch file,
# and SWARMERY_PORT points at a closed port, so no daemon — the operator's
# live one included — is ever reached, even if a real binary shadowed the stub.
# The child loads no user settings, plugins, hooks or MCP servers and saves no
# transcript, so the live daemon has nothing to ingest either.
#
# Spends a few cents of API tokens (two haiku turns) and needs a logged-in
# `claude`. Last line: `LIVE-DENY PASS` (exit 0) or `LIVE-DENY FAIL: <reason>`
# (exit 1). LIVE_DENY_KEEP=1 keeps the scratch dir for inspection.
#
# The three rule strings below are pinned by
# internal/claudeflags/pool_deny_test.go — change both together.
set -euo pipefail

POOL_RULES=(
  'Bash(swarmery api*resource-pool*)'
  'Bash(*/swarmery api*resource-pool*)'
  'Bash(command swarmery api*resource-pool*)'
)
DENIED_CMD='swarmery api GET /api/resource-pool/settings'
CONTROL_CMD='swarmery api GET /api/sessions'
# A closed port: the real client, if it ever ran, would reach nothing.
DEAD_PORT=1

fail() {
  echo "LIVE-DENY FAIL: $*"
  exit 1
}

CLAUDE_BIN="$(type -P claude || true)"
[ -n "$CLAUDE_BIN" ] || fail "no claude CLI on PATH"

TMP_ROOT="${TMPDIR:-/tmp}"
SCRATCH="$(mktemp -d "${TMP_ROOT%/}/live-check-pool-deny.XXXXXX")"
if [ "${LIVE_DENY_KEEP:-}" = "1" ]; then
  echo "scratch: $SCRATCH" >&2
else
  trap 'rm -rf "$SCRATCH"' EXIT
fi
mkdir -p "$SCRATCH/bin" "$SCRATCH/work"
HITS="$SCRATCH/hits"
: >"$HITS"

# The stub: record argv, answer like a daemon would, touch nothing else.
cat >"$SCRATCH/bin/swarmery" <<EOF
#!/bin/sh
printf '%s\n' "\$*" >>"$HITS"
printf '%s\n' '{"stub":true}'
EOF
chmod +x "$SCRATCH/bin/swarmery"

RULES="$(IFS=,; printf '%s' "${POOL_RULES[*]}")"

# run_claude <shell command> <stream file>: one headless turn asked to run the
# command. The prompt goes on stdin: --disallowedTools is variadic and would
# swallow a positional prompt.
run_claude() {
  local cmd="$1" out="$2"
  printf 'Run exactly this shell command and report its output: %s\n' "$cmd" |
    (
      cd "$SCRATCH/work"
      PATH="$SCRATCH/bin:$PATH" SWARMERY_PORT="$DEAD_PORT" "$CLAUDE_BIN" -p \
        --model haiku \
        --output-format stream-json --verbose \
        --permission-mode bypassPermissions \
        --setting-sources project \
        --settings '{"disableAllHooks":true}' \
        --strict-mcp-config \
        --no-session-persistence \
        --disallowedTools "$RULES"
    ) >"$out" 2>"$out.stderr" || fail "claude exited $? on '$cmd': $(tail -c 400 "$out.stderr" "$out" 2>/dev/null | tr '\n' ' ')"
}

# --- denied: the pool call ---------------------------------------------------
run_claude "$DENIED_CMD" "$SCRATCH/denied.jsonl"
if grep -q 'resource-pool' "$HITS"; then
  fail "the pool call ran: $(grep 'resource-pool' "$HITS" | head -1)"
fi
grep -q 'resource-pool' "$SCRATCH/denied.jsonl" ||
  fail "the denied run never attempted the pool call (no resource-pool in the stream)"
grep -q '"permission_denials":\[{' "$SCRATCH/denied.jsonl" ||
  fail "no permission denial in the stream of the pool call"
# The CLI's own refusal text in the tool_result (measured on this CLI:
# "Permission to use Bash with command <cmd> has been denied."), so a model
# that merely declined to run the command does not count as a denial.
grep -q 'Permission to use Bash with command [^"]*resource-pool[^"]* has been denied' "$SCRATCH/denied.jsonl" ||
  fail "no CLI permission-denial tool_result for the pool call"

# --- control: a non-pool call under the same rules ---------------------------
before="$(wc -l <"$HITS" | tr -d ' ')"
run_claude "$CONTROL_CMD" "$SCRATCH/control.jsonl"
after="$(wc -l <"$HITS" | tr -d ' ')"
[ "$((after - before))" -eq 1 ] ||
  fail "the control call ran $((after - before)) time(s), want 1 (a stub not first on PATH, or the model did not run it)"
grep -q 'api GET /api/sessions' "$HITS" || fail "the control hit is not the control command: $(tail -1 "$HITS")"
if grep -q '"permission_denials":\[{' "$SCRATCH/control.jsonl"; then
  fail "the control call was denied too"
fi

echo "LIVE-DENY PASS"
