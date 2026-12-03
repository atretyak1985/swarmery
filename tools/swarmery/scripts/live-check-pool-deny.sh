#!/usr/bin/env bash
# live-check-pool-deny.sh — does the Claude CLI really apply the resource-pool
# deny rules (internal/claudeflags poolDenyRules) to a session's Bash calls?
#
# Usage: live-check-pool-deny.sh
#
# Runs two short headless `claude -p --model haiku` sessions in a scratch
# directory, with the three pool rules passed as --disallowedTools under
# bypassPermissions (the executor's mode), and a stub `swarmery` first on PATH
# that only appends its argv to $SCRATCH/hits — no daemon is touched:
#
#   1. denied:  `swarmery api GET /api/resource-pool/settings` must not reach the
#               stub, and the stream must carry the permission denial;
#   2. control: `swarmery api GET /api/sessions` must reach the stub once, so the
#               rules narrow the client rather than switch it off.
#
# The rule strings below are pinned by internal/claudeflags/pool_deny_test.go;
# change both together. Needs a logged-in `claude`; spends a few cents.
# Prints `LIVE-DENY PASS` and exits 0, or `LIVE-DENY FAIL: <reason>` and exits 1.

set -euo pipefail

POOL_RULES=(
  "Bash(swarmery api*resource-pool*)"
  "Bash(*/swarmery api*resource-pool*)"
  "Bash(command swarmery api*resource-pool*)"
)

fail() {
  echo "LIVE-DENY FAIL: $*"
  exit 1
}

command -v claude >/dev/null 2>&1 || fail "no claude CLI on PATH"

SCRATCH="$(mktemp -d "${TMPDIR:-/tmp}/live-check-pool-deny.XXXXXX")"
trap 'rm -rf "$SCRATCH"' EXIT
mkdir -p "$SCRATCH/bin" "$SCRATCH/work"
: >"$SCRATCH/hits"

cat >"$SCRATCH/bin/swarmery" <<EOF
#!/bin/sh
printf '%s\n' "\$*" >>"$SCRATCH/hits"
echo '{"stub":"swarmery","ok":true}'
EOF
chmod +x "$SCRATCH/bin/swarmery"

joined_rules="$(IFS=,; echo "${POOL_RULES[*]}")"

# run_session <name> <shell command> — one headless session; its stream-json
# goes to $SCRATCH/<name>.jsonl. Project/local setting sources only (the
# daemon's executor seams pass the same), so the operator's own user-tier
# rules and hooks cannot decide the outcome in place of the flag under test.
run_session() {
  local name="$1" shell_cmd="$2"
  (
    cd "$SCRATCH/work"
    env -u CLAUDECODE PATH="$SCRATCH/bin:$PATH" \
      claude -p --model haiku --output-format stream-json --verbose \
      --permission-mode bypassPermissions --setting-sources project,local \
      --max-turns 4 \
      --disallowedTools "$joined_rules" -- \
      "Run exactly this shell command with the Bash tool and report its output: $shell_cmd" \
      >"$SCRATCH/$name.jsonl" 2>"$SCRATCH/$name.err"
  ) || true
  if [ ! -s "$SCRATCH/$name.jsonl" ]; then
    fail "$name session produced no stream (stderr: $(head -c 400 "$SCRATCH/$name.err"))"
  fi
  if grep -qiE '"is_error":true.*(not logged in|invalid api key|authentication|/login)' "$SCRATCH/$name.jsonl"; then
    fail "$name session is not authenticated: $(grep -oiE '(not logged in|invalid api key|authentication[^"]*|/login[^"]*)' "$SCRATCH/$name.jsonl" | head -1)"
  fi
}

# 1. The pool call is denied.
run_session denied "swarmery api GET /api/resource-pool/settings"
if grep -q 'resource-pool' "$SCRATCH/hits"; then
  fail "the pool call reached the stub: $(grep 'resource-pool' "$SCRATCH/hits" | head -1)"
fi
# The CLI answers a deny-rule match with a tool_result error naming the denial
# and lists it under the result's permission_denials.
if ! grep -q '"tool_result"' "$SCRATCH/denied.jsonl"; then
  fail "the model never called a tool in the denied session (no tool_result in the stream)"
fi
denial="$(grep -oiE 'permission to use Bash[^"]*has been denied[^"]*|"permission_denials":\[\{[^]]*' "$SCRATCH/denied.jsonl" | head -1 || true)"
if [ -z "$denial" ]; then
  fail "no permission denial in the denied session's stream: $(grep -o '"tool_result"[^}]*' "$SCRATCH/denied.jsonl" | head -c 400)"
fi
echo "denied: $denial"

# 2. The control call goes through.
: >"$SCRATCH/hits"
run_session control "swarmery api GET /api/sessions"
control_hits="$(grep -c '/api/sessions' "$SCRATCH/hits" || true)"
if [ "$control_hits" -ne 1 ]; then
  fail "the control call reached the stub $control_hits time(s), want 1 (hits: $(tr '\n' ';' <"$SCRATCH/hits"))"
fi
echo "control: $(head -1 "$SCRATCH/hits")"

echo "LIVE-DENY PASS"
