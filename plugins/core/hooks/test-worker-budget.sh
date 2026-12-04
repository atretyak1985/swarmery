#!/bin/bash
# test-worker-budget.sh — PreToolUse hook on the Bash tool: keeps a test run
# inside the session's worker budget.
#
# WHY. A test runner given no worker flag sizes its pool from the CPU count, so
# several agent sessions that each "run the tests" on one machine ask for
# sessions × cores workers and the machine thrashes. This hook reads the command
# an agent (or any subagent, isolated worktree included — the payload carries
# its agent_id and cwd) is about to run, asks lib/test-runner-detect.sh what the
# same command looks like inside the budget, and applies that answer.
#
# BUDGET (D-1, D-5).
#   SWARMERY_TEST_WORKERS=<n>   n workers (the daemon sets it for its sessions)
#   SWARMERY_TEST_WORKERS=off   the hook does nothing
#   unset / anything else       max(1, (ncpu − 2) / 4) — the local default for an
#                               interactive session with the core plugin enabled;
#                               ncpu from `sysctl -n hw.ncpu`, else
#                               `getconf _NPROCESSORS_ONLN`, read only after the
#                               cheap match below hits.
#
# OUTPUT (D-2: rewrite, measured in plan evidence spike-matrix-updatedinput.md).
#   PASS     exit 0, no output — the normal permission flow is untouched.
#   REWRITE  exit 0 with {"hookSpecificOutput":{"hookEventName":"PreToolUse",
#            "updatedInput":<tool_input with the new command>}} on stdout and NO
#            permissionDecision: "allow" widened permissions in default,
#            acceptEdits and dontAsk; updatedInput alone never did, in any mode.
#            The engine checks allow rules against the rewritten command. One
#            note line goes to stderr.
#   BLOCK    exit 2, the detector's message (it carries the corrected command
#            whenever one can be written) on stderr, where the model reads it.
#
# DAEMON ENV (D-10, D-9). In a daemon session SWARMERY_CPU_CAP is set and
# NODE_OPTIONS holds the daemon's `--require=…cpu-cap….cjs`; an inline
# `NODE_OPTIONS=…` in the command would drop it, so that entry is handed to the
# detector as TRD_DAEMON_NODE_OPTIONS to merge back in. SWARMERY_SESSION_MEM_MB
# becomes TRD_MEM_MB (unset or `off`: no heap check). Without the daemon env
# nothing is merged, and the heap check runs only if the operator set
# SWARMERY_SESSION_MEM_MB in their own shell.
#
# CPU-CAP PRELOAD (D-3). For a command no flag can reach, the detector adds
# `--require=<dir>/cpu-cap-<n>.cjs`: the preload shipped beside the detector,
# copied under a name that carries the cap, because turbo's and nx's strict env
# modes pass NODE_OPTIONS on but strip SWARMERY_CPU_CAP. <dir> is
# SWARMERY_CPU_CAP_DIR when set, else the directory of the daemon's own preload
# entry in a daemon session, else ~/.swarmery/lib. The hook writes a missing
# copy (atomically, never over an existing one) before the command runs; a
# copy it cannot write leaves the command as it is.
#
# FAIL-OPEN. This hook runs before every Bash call; a bug here must never stop
# unrelated work. Missing jq, an unreadable payload, a missing or crashing
# detector, an unknown CPU count: one stderr line, exit 0, command untouched.
#
# COST. The raw payload is matched against the runner names first (one grep);
# a command naming none of them exits before jq, the detector or sysctl run.
#
# bash 3.2 (/bin/bash on macOS): no bash-4 builtins anywhere in this file.
# Covered by scripts/tests/test-worker-budget.test.sh (hook-level cases) and
# scripts/tests/live-test-worker-budget.sh (live, by hand).

set -uo pipefail

TAG='test-worker-budget'
HOOK_DIR="${BASH_SOURCE[0]%/*}"
[ "$HOOK_DIR" = "${BASH_SOURCE[0]}" ] && HOOK_DIR="."
LIB="$HOOK_DIR/lib/test-runner-detect.sh"
CAP_FILE="$HOOK_DIR/lib/cpu-cap.cjs"

# The detector's own cheap match, loosened for the JSON-encoded payload: a
# newline or tab inside the command arrives as the two characters `\n` / `\t`,
# so those count as word boundaries too. Over-matching only costs a jq call.
PREFILTER='(^|[^[:alnum:]_-]|\\[nt])(jest|vitest|playwright|turbo|nx|go([[:space:]]|\\[nt])+test|npm|pnpm|yarn|bun|bunx|npx)([^[:alnum:]_-]|\\[nt]|$)'

note() { printf '%s: %s\n' "$TAG" "$1" >&2; }

# budget — the worker budget on stdout; returns 1 when the hook is switched off,
# 2 when no budget can be worked out.
budget() {
  local v=${SWARMERY_TEST_WORKERS-} n b
  case $v in
    off | OFF | Off) return 1 ;;
    '' | *[!0-9]*) ;;
    *)
      v=$((10#$v))
      if [ "$v" -gt 0 ]; then
        printf '%s' "$v"
        return 0
      fi ;;
  esac
  n=$(sysctl -n hw.ncpu 2>/dev/null) || n=''
  case $n in '' | *[!0-9]*) n=$(getconf _NPROCESSORS_ONLN 2>/dev/null) || n='' ;; esac
  case $n in '' | *[!0-9]*) return 2 ;; esac
  b=$(((n - 2) / 4))
  [ "$b" -lt 1 ] && b=1
  printf '%s' "$b"
}

# daemon_node_options — the daemon's preload entries in the session NODE_OPTIONS
# (only when SWARMERY_CPU_CAP marks a daemon session), space-separated.
daemon_node_options() {
  local -a ws=()
  local w out=''
  [ -n "${SWARMERY_CPU_CAP-}" ] || return 0
  read -r -a ws <<<"${NODE_OPTIONS-}"
  for w in ${ws[@]+"${ws[@]}"}; do
    case $w in --require=*cpu-cap*.cjs | --require=\"*cpu-cap*.cjs\") out="${out:+$out }$w" ;; esac
  done
  printf '%s' "$out"
}

# cap_dir — where the capped preload copies live (see CPU-CAP PRELOAD); empty
# when no usable directory is known. A path with whitespace would split inside
# NODE_OPTIONS, so it counts as none.
cap_dir() {
  local d=${SWARMERY_CPU_CAP_DIR-} e
  if [ -z "$d" ]; then
    for e in $TRD_DAEMON_NODE_OPTIONS; do
      e=${e#--require=}
      e=${e#\"}
      e=${e%\"}
      case $e in */*) d=${e%/*}; break ;; esac
    done
  fi
  if [ -z "$d" ] && [ -n "${HOME-}" ]; then d=$HOME/.swarmery/lib; fi
  case $d in '' | *[[:space:]]* | [!/]*) return 0 ;; esac
  printf '%s' "$d"
}

# ensure_caps <text> <dir> — every <dir>/cpu-cap-<n>.cjs the text names exists:
# a missing one is copied from the shipped preload (temp file + rename, so a
# node process never reads half a script). Returns 1 when one cannot be written.
ensure_caps() {
  local t=$1 dir=$2 n f tmp
  while :; do
    case $t in *"$dir/cpu-cap-"[0-9]*.cjs*) ;; *) return 0 ;; esac
    t=${t#*"$dir/cpu-cap-"}
    n=${t%%[!0-9]*}
    t=${t#"$n"}
    case $t in .cjs*) ;; *) continue ;; esac
    f="$dir/cpu-cap-$n.cjs"
    [ -f "$f" ] && continue
    mkdir -p "$dir" 2>/dev/null || return 1
    tmp=$(mktemp "$dir/.cpu-cap-$n.XXXXXX" 2>/dev/null) || return 1
    if ! cp "$CAP_FILE" "$tmp" 2>/dev/null || ! chmod 0644 "$tmp" 2>/dev/null || ! mv -f "$tmp" "$f" 2>/dev/null; then
      rm -f "$tmp"
      return 1
    fi
  done
}

main() {
  local input cmd cwd b rc res kind capdir=''

  case ${SWARMERY_TEST_WORKERS-} in off | OFF | Off) return 0 ;; esac
  input=$(cat)
  printf '%s' "$input" | grep -Eq "$PREFILTER" || return 0

  if ! command -v jq >/dev/null 2>&1; then
    note "jq not found; command left as it is"
    return 0
  fi
  # The trailing `x` keeps a command's own trailing newlines through $( ).
  if ! cmd=$(printf '%s' "$input" | jq -j '.tool_input.command // empty' 2>/dev/null && printf x); then
    note "hook payload unreadable; command left as it is"
    return 0
  fi
  cmd=${cmd%x}
  [ -n "$cmd" ] || return 0
  cwd=$(printf '%s' "$input" | jq -r '.cwd // empty' 2>/dev/null) || cwd=''

  b=$(budget)
  rc=$?
  [ "$rc" -eq 1 ] && return 0
  if [ "$rc" -ne 0 ]; then
    note "CPU count unknown, no budget; command left as it is"
    return 0
  fi

  if [ ! -r "$LIB" ]; then
    note "detector library missing ($LIB); command left as it is"
    return 0
  fi
  # The library is linted on its own (scripts/tests/test-worker-budget.test.sh).
  # shellcheck source=/dev/null
  if ! . "$LIB" 2>/dev/null || ! command -v trd_decide >/dev/null 2>&1; then
    note "detector library failed to load; command left as it is"
    return 0
  fi

  TRD_DAEMON_NODE_OPTIONS=$(daemon_node_options)
  export TRD_DAEMON_NODE_OPTIONS
  if [ -n "${SWARMERY_SESSION_MEM_MB-}" ]; then
    export TRD_MEM_MB="$SWARMERY_SESSION_MEM_MB"
  else
    unset TRD_MEM_MB
  fi
  # No shipped preload or no usable directory: no preload, and the detector
  # blocks what only the preload could bound.
  unset TRD_CPU_CAP_FILE
  if [ -f "$CAP_FILE" ]; then
    capdir=$(cap_dir)
    [ -n "$capdir" ] && export TRD_CPU_CAP_FILE="$capdir/cpu-cap.cjs"
  fi

  res=$(trd_decide "$cmd" "$cwd" "$b" 2>/dev/null && printf x)
  rc=$?
  if [ "$rc" -ne 0 ] || [ -z "$res" ]; then
    note "detector failed (exit $rc); command left as it is"
    return 0
  fi
  res=${res%x}
  res=${res%$'\n'}
  kind=${res%%$'\t'*}
  # A REWRITE that names a copy which cannot be written would stop every node
  # process in the command: fail open. A BLOCK stays a BLOCK either way.
  if [ -n "$capdir" ] && [ "$kind" != PASS ] && ! ensure_caps "$res" "$capdir" && [ "$kind" = REWRITE ]; then
    note "could not write the CPU-cap preload into $capdir; command left as it is"
    return 0
  fi
  case $kind in
    PASS) return 0 ;;
    REWRITE)
      res=${res#*$'\t'}
      if ! printf '%s' "$input" | jq -c --arg c "$res" \
        '{hookSpecificOutput: {hookEventName: "PreToolUse", updatedInput: (.tool_input + {command: $c})}}' 2>/dev/null; then
        note "could not write the rewrite; command left as it is"
        return 0
      fi
      note "worker budget $b — running instead: ${res%%$'\n'*}"
      return 0 ;;
    BLOCK)
      printf '%s\n' "${res#*$'\t'}" >&2
      exit 2 ;;
    *)
      note "unexpected detector answer; command left as it is"
      return 0 ;;
  esac
}

main
exit 0
