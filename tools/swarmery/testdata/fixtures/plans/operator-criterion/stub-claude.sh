#!/usr/bin/env bash
# stub-claude.sh — the `claude` a scratch dev daemon spawns during the
# operator-criterion live check (scripts/live-phase-block.sh, SWARMERY_CLAUDE_BIN).
# No model is called.
#
# A headless session (`-p --session-id <uuid> … -- <prompt>`, or `-r <uuid> -p
# …` for a continuation) writes a Claude Code transcript where the daemon's
# ingest reads it — ${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects/<cwd with every
# non-alphanumeric as '-'>/<uuid>.jsonl — and waits STUB_CLAUDE_SETTLE seconds
# (default 6) so the ingest has the final turn before the daemon reads it.
#
# In a phase worktree of this fixture (the lent doc
# .swarmery/plan/phase-1-operator-criterion.md is present) it does the phase's
# executable work first — writes and commits NOTES.md, ticks the first criterion
# in the lent doc — and ends with a criterion-impossible `kind: stop` block that
# names the operator's criterion. Any other session (a review, a judge, a probe)
# gets a one-line "OK" reply. Every call is appended to $STUB_CLAUDE_LOG when set.
#
# The backticks in the criterion text are literal markdown (SC2016).
# shellcheck disable=SC2016
set -euo pipefail

if [ -n "${STUB_CLAUDE_LOG:-}" ]; then
  printf '%s cwd=%s argv=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$PWD" "$*" >>"$STUB_CLAUDE_LOG"
fi

uuid=""
prev=""
for a in "$@"; do
  case "$prev" in
    --session-id | -r | --resume) uuid="$a" ;;
  esac
  [ "$a" = "--" ] && break
  prev="$a"
done

if [ -z "$uuid" ]; then
  # Not a session: --version, auth status, plugin listings, probes.
  case " $* " in
    *" --version "* | *" -v "*) echo "2.1.302 (Claude Code)" ;;
    *" auth "*) echo '{"loggedIn":true,"authMethod":"stub"}' ;;
    *) echo "OK" ;;
  esac
  exit 0
fi

cwd="$(pwd -P)"
doc="$cwd/.swarmery/plan/phase-1-operator-criterion.md"
operator_criterion='The operator reads `NOTES.md` on the dashboard and confirms the wording.'

if [ -f "$doc" ]; then
  if [ ! -f "$cwd/NOTES.md" ]; then
    printf 'operator-criterion: ok\n' >"$cwd/NOTES.md"
    git -C "$cwd" add NOTES.md
    git -C "$cwd" -c user.name=stub-claude -c user.email=stub-claude@localhost \
      commit -q -m "docs: add the operator note"
  fi
  tmp="$doc.stub.$$"
  sed 's/^- \[ \] `NOTES.md` exists at the repo root/- [x] `NOTES.md` exists at the repo root/' "$doc" >"$tmp"
  mv "$tmp" "$doc"
  reply="I wrote NOTES.md (committed) and ticked the first criterion. The second one is the operator's to do.

\`\`\`yaml
kind: stop
trigger: criterion-impossible
reason: Only the operator can read NOTES.md on the dashboard and confirm its wording.
criteria:
  - \"$operator_criterion\"
options:
  - id: operator-confirms
    label: I confirm the wording myself
    consequence: the phase finishes once the criterion is ticked
  - id: drop-criterion
    label: Drop the confirmation
    consequence: the criterion leaves the phase
\`\`\`

PHASE BLOCKED: criterion-impossible"
else
  reply="OK"
fi

root="${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects"
dir="$root/$(printf '%s' "$cwd" | sed 's/[^A-Za-z0-9]/-/g')"
mkdir -p "$dir"
file="$dir/$uuid.jsonl"
now="$(date -u +%Y-%m-%dT%H:%M:%S.000Z)"
branch="$(git -C "$cwd" rev-parse --abbrev-ref HEAD 2>/dev/null || echo main)"
n=1
if [ -f "$file" ]; then n=$(($(wc -l <"$file") + 1)); fi
user_id="$(printf '00000000-0000-4000-8000-%012d' "$n")"
asst_id="$(printf '00000000-0000-4000-8000-%012d' "$((n + 1))")"

# jq builds the records, so the reply's quotes and newlines are escaped right.
jq -nc --arg sid "$uuid" --arg cwd "$cwd" --arg ts "$now" --arg br "$branch" --arg id "$user_id" \
  '{parentUuid: null, isSidechain: false, type: "user", userType: "external", entrypoint: "sdk-cli",
    message: {role: "user", content: "Execute the phase."}, uuid: $id, timestamp: $ts,
    cwd: $cwd, sessionId: $sid, version: "2.1.302", gitBranch: $br}' >>"$file"
jq -nc --arg sid "$uuid" --arg cwd "$cwd" --arg ts "$now" --arg br "$branch" --arg id "$asst_id" \
  --arg parent "$user_id" --arg text "$reply" \
  '{parentUuid: $parent, isSidechain: false, type: "assistant", userType: "external", entrypoint: "sdk-cli",
    message: {model: "claude-opus-5-5", id: ("msg_stub_" + $id), type: "message", role: "assistant",
      content: [{type: "text", text: $text}], stop_reason: "end_turn", stop_sequence: null,
      usage: {input_tokens: 0, output_tokens: 0, cache_creation_input_tokens: 0, cache_read_input_tokens: 0}},
    requestId: ("req_stub_" + $id), uuid: $id, timestamp: $ts,
    cwd: $cwd, sessionId: $sid, version: "2.1.302", gitBranch: $br}' >>"$file"

printf '%s\n' "$reply"
sleep "${STUB_CLAUDE_SETTLE:-6}"
