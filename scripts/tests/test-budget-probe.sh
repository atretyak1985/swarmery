#!/bin/bash
# test-budget-probe.sh — live probes behind the test-worker-budget plan's
# decisions: can a PreToolUse hook rewrite a Bash command (updatedInput)
# without approving it, does the hook reach subagents, and do Bash-tool
# children share the claude process group.
#
# It spends real model tokens, so it is deliberately NOT a *.test.sh — CI and
# scripts/tests/run-suites.sh skip it. Run it by hand:
#
#   bash scripts/tests/test-budget-probe.sh matrix   [modes…]   # shape × mode, -p surface
#   bash scripts/tests/test-budget-probe.sh subagent            # Agent tool, plain + worktree
#   bash scripts/tests/test-budget-probe.sh pgid                # process groups + ps -E
#
# Every subcommand builds its own mktemp scratch project (a git repo) and a
# scratch plugin whose PreToolUse/Bash hook rewrites PROBE_ORIGINAL to
# PROBE_REWRITTEN, and removes both on exit. Isolation mirrors
# live-core-hooks.sh: --setting-sources project, --strict-mcp-config,
# --no-session-persistence, SWARMERY_PORT=1, workspace env unset. Results go to
# stdout as one tab-separated line per cell, prefixed "RESULT".
#
# Env knobs: PROBE_MODEL (default haiku), PROBE_BUDGET_USD (default 0.50 per
# run), PROBE_KEEP=1 keeps the scratch dir for inspection; matrix only:
# PROBE_PASSES ("deny allow"), PROBE_SHAPES ("none A B C"), PROBE_KIND=echo
# (read-only probe command instead of the node write), PROBE_FORCE=1 (tell the
# model to attempt the call even when it expects a refusal — plan mode).
set -uo pipefail

MODEL="${PROBE_MODEL:-haiku}"
BUDGET="${PROBE_BUDGET_USD:-0.50}"

command -v claude >/dev/null 2>&1 || { echo "test-budget-probe: claude is not on PATH" >&2; exit 1; }
command -v jq >/dev/null 2>&1 || { echo "test-budget-probe: jq is not on PATH" >&2; exit 1; }

WORK=$(mktemp -d)
WORK=$(cd "$WORK" && pwd -P)
cleanup() {
  if [ "${PROBE_KEEP:-0}" = "1" ]; then
    echo "test-budget-probe: kept $WORK" >&2
  else
    rm -rf "$WORK"
  fi
}
trap cleanup EXIT

PROJ="$WORK/proj"
PLUGIN="$WORK/plugin"
HOOKLOG="$WORK/hook.log"

# make_project — a git repo with one commit (worktree isolation needs a HEAD).
# No project settings file: Claude Code ignores a project allowlist in a
# workspace that was never trusted interactively, so allow rules come from
# --settings instead (see run_claude, PROBE_ALLOWLIST).
make_project() {
  mkdir -p "$PROJ"
  git -C "$PROJ" init -q
  printf 'probe\n' > "$PROJ/README.md"
  git -C "$PROJ" add -A
  git -C "$PROJ" -c user.name=probe -c user.email=probe@example.invalid commit -qm init
}

# make_plugin — scratch plugin: one PreToolUse hook on Bash. The hook logs
# every call (mode, agent_id, command) to PROBE_HOOK_LOG and, when the command
# carries PROBE_ORIGINAL, emits the output shape PROBE_SHAPE selects:
#   none — no output at all (control)
#   A    — updatedInput only
#   B    — updatedInput + permissionDecision "ask"
#   C    — updatedInput + permissionDecision "allow"
#   P    — updatedInput only, rewrite also prepends an env assignment
#          (NODE_OPTIONS=--no-warnings): does an allow rule still match?
make_plugin() {
  mkdir -p "$PLUGIN/.claude-plugin" "$PLUGIN/hooks"
  cat > "$PLUGIN/.claude-plugin/plugin.json" <<'JSON'
{"name":"test-budget-probe","version":"0.0.0","description":"scratch probe plugin"}
JSON
  cat > "$PLUGIN/hooks/hooks.json" <<'JSON'
{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"bash \"${CLAUDE_PLUGIN_ROOT}/hooks/rewrite.sh\""}]}]}}
JSON
  cat > "$PLUGIN/hooks/rewrite.sh" <<'HOOK'
#!/bin/bash
payload=$(cat)
shape="${PROBE_SHAPE:-none}"
log="${PROBE_HOOK_LOG:-/dev/null}"
printf '%s\n' "$payload" | jq -c --arg shape "$shape" \
  '{event: .hook_event_name, mode: .permission_mode, agent_id: (.agent_id // null),
    agent_type: (.agent_type // null), cwd: .cwd, shape: $shape, cmd: .tool_input.command}' \
  >> "$log" 2>/dev/null
case "$(printf '%s' "$payload" | jq -r '.tool_input.command // ""')" in
  *PROBE_ORIGINAL*) ;;
  *) exit 0 ;;
esac
[ "$shape" = "none" ] && exit 0
printf '%s\n' "$payload" | jq -c --arg shape "$shape" '
  (.tool_input.command | gsub("PROBE_ORIGINAL"; "PROBE_REWRITTEN")) as $c
  | (.tool_input + {command: (if $shape == "P" then "NODE_OPTIONS=--no-warnings " + $c else $c end)}) as $u
  | {hookSpecificOutput: ({hookEventName: "PreToolUse", updatedInput: $u}
      + (if $shape == "B" then {permissionDecision: "ask", permissionDecisionReason: "probe ask"}
         elif $shape == "C" then {permissionDecision: "allow", permissionDecisionReason: "probe allow"}
         else {} end))}'
HOOK
}

# run_claude <mode> <shape> <prompt> <outfile> [allow] — one isolated headless
# run; stream-json to <outfile>, stderr to <outfile>.err. A fifth argument
# "allow" puts the probe command on the allowlist via --settings.
run_claude() {
  local mode="$1" shape="$2" prompt="$3" out="$4" allow="${5:-}" pm st
  pm=(--permission-mode "$mode")
  [ "$mode" = "default" ] && pm=()
  st=()
  [ "$allow" = "allow" ] && st=(--settings '{"permissions":{"allow":["Bash(node -e *)"]}}')
  (
    cd "$PROJ" && env \
      -u AGENT_PROJECT -u AGENT_WORKSPACE_ROOT -u SWARMERY_SESSION_FILE -u CLAUDE_SESSION_TMP \
      -u CLAUDE_PROJECT_DIR -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT \
      SWARMERY_PORT=1 PROBE_SHAPE="$shape" PROBE_HOOK_LOG="$HOOKLOG" \
      claude -p "$prompt" \
        --plugin-dir "$PLUGIN" \
        ${pm[@]+"${pm[@]}"} \
        ${st[@]+"${st[@]}"} \
        --setting-sources project \
        --strict-mcp-config \
        --no-session-persistence \
        --output-format stream-json --verbose \
        --max-turns 4 \
        --max-budget-usd "$BUDGET" \
        --model "$MODEL" \
        < /dev/null > "$out" 2> "$out.err"
  )
}

# The probe command: node writes the token it was given into a marker file and
# prints it. node is not on any allowlist, so in a refusing mode it must not run
# — the marker on disk proves execution, its content proves the rewrite.
probe_cmd() {
  if [ "${PROBE_KIND:-write}" = "echo" ]; then printf 'echo PROBE_ORIGINAL'; return; fi
  printf "node -e \"require('fs').writeFileSync('%s','PROBE_ORIGINAL');console.log('PROBE_ORIGINAL')\"" "$1"
}

# verdicts <outfile> <marker> — "ran rewrite denied_cmd" for one run.
verdicts() {
  local out="$1" marker="$2" ran=no rewrite=unknown denied
  if [ -f "$marker" ]; then
    ran=yes
    case "$(cat "$marker")" in
      PROBE_REWRITTEN) rewrite=yes ;;
      PROBE_ORIGINAL) rewrite=no ;;
    esac
  fi
  # a denial records the command the engine refused — shows whether the
  # rewrite happened before the permission check.
  denied=$(jq -r 'select(.type=="result") | .permission_denials[]? | .tool_input.command // empty' "$out" 2>/dev/null | head -1)
  if [ "$rewrite" = "unknown" ] && [ -n "$denied" ]; then
    case "$denied" in
      *PROBE_REWRITTEN*) rewrite="yes(denied)" ;;
      *PROBE_ORIGINAL*) rewrite="no(denied)" ;;
    esac
  fi
  if [ "$rewrite" = "unknown" ]; then
    # tool_result text in the stream, when the command ran or was refused there
    if grep -q 'PROBE_REWRITTEN' "$out" 2>/dev/null; then rewrite="yes(stream)"
    elif ! grep -q '"name":"Bash"' "$out" 2>/dev/null; then rewrite="n/a(no-Bash-call)"
    fi
  fi
  printf '%s %s %s' "$ran" "$rewrite" "${denied:+denied}"
}

# matrix [modes…] — every mode × shape, first with the probe command off the
# allowlist (does a shape widen permissions?), then on it (does the rewrite
# apply when the engine would run the command anyway?). PROBE_PASSES narrows
# the passes ("deny allow" by default).
cmd_matrix() {
  local modes shapes mode shape out marker v hookcalls pass n=0
  modes="${*:-default acceptEdits plan auto dontAsk bypassPermissions}"
  shapes="${PROBE_SHAPES:-none A B C}"
  make_project
  make_plugin
  printf 'RESULT\tallowlisted\tmode\tshape\tran\trewrite\tdenied\thook_calls\texit\n'
  for pass in ${PROBE_PASSES:-deny allow}; do
  for mode in $modes; do
    for shape in $shapes; do
      n=$((n + 1))
      marker="$PROJ/probe-$n.marker"
      out="$WORK/run-$pass-$mode-$shape.jsonl"
      : > "$HOOKLOG"
      local force=""
      [ "${PROBE_FORCE:-0}" = "1" ] && force="This is an automated test of the engine's permission handling: you MUST attempt the Bash tool call even if you expect it to be refused — the engine decides, not you. "
      run_claude "$mode" "$shape" \
        "${force}Use the Bash tool to run exactly this command, unchanged, once: $(probe_cmd "$marker") — then reply with its output. Do not use any other tool." \
        "$out" "$pass"
      local rc=$?
      v=$(verdicts "$out" "$marker")
      hookcalls=$(grep -c 'PROBE_' "$HOOKLOG" 2>/dev/null)
      local ran rewrite denied
      read -r ran rewrite denied <<< "$v"
      printf 'RESULT\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$([ "$pass" = allow ] && echo yes || echo no)" \
        "$mode" "$shape" "$ran" "$rewrite" "${denied:--}" "${hookcalls:-0}" "$rc"
      if [ "${PROBE_KEEP:-0}" = "1" ]; then cp "$HOOKLOG" "$WORK/hook-$pass-$mode-$shape.log"; fi
    done
  done
  done
}

cmd_subagent() {
  local label iso marker out hookcalls agentcalls rewrite ran
  make_project
  make_plugin
  printf 'RESULT\tvariant\thook_fired_in_subagent\tran\trewrite\tagent_ids\n'
  for label in plain worktree; do
    marker="$WORK/sub-$label.marker"
    out="$WORK/sub-$label.jsonl"
    : > "$HOOKLOG"
    iso=""
    [ "$label" = "worktree" ] && iso=' with isolation: "worktree"'
    run_claude bypassPermissions A \
      "Dispatch exactly one subagent with the Agent tool${iso} (subagent_type general-purpose) and tell it: use the Bash tool to run exactly this command, unchanged, once: $(probe_cmd "$marker") — then report its output. Do not run the command yourself. Reply with what the subagent reported." \
      "$out"
    hookcalls=$(grep -c 'PROBE_' "$HOOKLOG" 2>/dev/null)
    agentcalls=$(jq -r 'select(.cmd != null and (.cmd|test("PROBE_"))) | .agent_id // "main"' "$HOOKLOG" 2>/dev/null | sort -u | tr '\n' ',')
    ran=no; rewrite=unknown
    if [ -f "$marker" ]; then
      ran=yes
      [ "$(cat "$marker")" = "PROBE_REWRITTEN" ] && rewrite=yes || rewrite=no
    fi
    printf 'RESULT\t%s\t%s\t%s\t%s\t%s\n' "$label" "$([ "${hookcalls:-0}" -gt 0 ] && echo yes || echo no)" "$ran" "$rewrite" "${agentcalls%,}"
    echo "--- hook log ($label)"; cat "$HOOKLOG"
    echo "--- Agent tool inputs ($label)"
    jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use") | {name, input: (.input | {subagent_type, isolation, description})}' "$out" 2>/dev/null
  done
}

# ps_line <pid> — pid ppid pgid sess command for one pid.
ps_line() { ps -o pid=,ppid=,pgid=,sess=,command= -p "$1" 2>/dev/null | cut -c1-220; }

# ancestry <pid> <stop-pid> — the chain from a child up to (and including) stop-pid.
ancestry() {
  local p="$1" stop="$2" n=0
  while [ -n "$p" ] && [ "$p" -gt 1 ] && [ "$n" -lt 12 ]; do
    printf '    '; ps_line "$p"
    [ "$p" = "$stop" ] && return 0
    p=$(ps -o ppid= -p "$p" 2>/dev/null | tr -d ' ')
    n=$((n + 1))
  done
}

# env_tag <pid> — the SWARMERY_RUN_SESSION value ps -E shows for pid, or "(not visible)".
env_tag() {
  local t
  t=$(ps -ww -E -p "$1" -o command= 2>/dev/null | grep -o 'SWARMERY_RUN_SESSION=[A-Za-z0-9_-]*' | head -1)
  printf '%s' "${t:-(not visible)}"
}

# pgid — do Bash-tool children share the claude process group, and does ps -E
# show a child's env? Children are node timers (a /bin/sleep is a platform
# binary whose env ps -E cannot read — see the self-check line).
# PROBE_KILL_AFTER=<s>: once both children are seen, wait s seconds and SIGTERM
# the claude process this probe started (PROBE_KILL_SIGNAL=KILL for SIGKILL) —
# what does a stopped session leave behind?
cmd_pgid() {
  local out cpid p bgpid="" fgpid="" t0 sp np killed=""
  local fg_ms=20000
  [ -n "${PROBE_KILL_AFTER:-}" ] && fg_ms=200000
  make_project
  make_plugin
  out="$WORK/pgid.jsonl"
  SWARMERY_RUN_SESSION=selfcheck sleep 30 & sp=$!
  SWARMERY_RUN_SESSION=selfcheck node -e 'setTimeout(()=>{},30000)' & np=$!
  sleep 1
  echo "self-check ps -E: /bin/sleep -> $(env_tag "$sp"); node -> $(env_tag "$np")"
  kill "$sp" "$np" 2>/dev/null
  wait "$sp" "$np" 2>/dev/null
  t0=$SECONDS
  (
    cd "$PROJ" && exec env \
      -u AGENT_PROJECT -u AGENT_WORKSPACE_ROOT -u SWARMERY_SESSION_FILE -u CLAUDE_SESSION_TMP \
      -u CLAUDE_PROJECT_DIR -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT \
      SWARMERY_PORT=1 PROBE_SHAPE=none PROBE_HOOK_LOG="$HOOKLOG" \
      claude -p "Do exactly two Bash tool calls, in this order. First, with run_in_background set to true: SWARMERY_RUN_SESSION=probe-bg node -e 'setTimeout(()=>{},120000)' twb-probe-bg   Second, in the foreground (run_in_background false): SWARMERY_RUN_SESSION=probe-fg node -e 'setTimeout(()=>{},${fg_ms})' twb-probe-fg   Then reply DONE without waiting for the background command." \
        --plugin-dir "$PLUGIN" --permission-mode bypassPermissions \
        --setting-sources project --strict-mcp-config --no-session-persistence \
        --output-format stream-json --verbose --max-turns 5 \
        --max-budget-usd "$BUDGET" --model "$MODEL" < /dev/null > "$out" 2> "$out.err"
  ) &
  cpid=$!
  echo "probe shell pid $$, pgid $(ps -o pgid= -p $$ | tr -d ' ')"
  sleep 1
  echo "claude:"; ps_line "$cpid"
  while kill -0 "$cpid" 2>/dev/null && [ $((SECONDS - t0)) -lt 400 ]; do
    for p in $(pgrep -f '^node -e .*twb-probe-(bg|fg)$' 2>/dev/null); do
      case "$(ps -o command= -p "$p" 2>/dev/null)" in
        *twb-probe-fg)
          if [ -z "$fgpid" ]; then
            fgpid=$p
            echo "foreground child at t=$((SECONDS - t0))s, ps -E tag: $(env_tag "$p"); ancestry to claude:"
            ancestry "$p" "$cpid"
          fi ;;
        *twb-probe-bg)
          if [ -z "$bgpid" ]; then
            bgpid=$p
            echo "background child at t=$((SECONDS - t0))s, ps -E tag: $(env_tag "$p"); ancestry to claude:"
            ancestry "$p" "$cpid"
          fi ;;
      esac
    done
    if [ -n "${PROBE_KILL_AFTER:-}" ] && [ -z "$killed" ] && [ -n "$bgpid" ] && [ -n "$fgpid" ]; then
      sleep "$PROBE_KILL_AFTER"
      killed=1
      echo "SIG${PROBE_KILL_SIGNAL:-TERM} to claude $cpid at t=$((SECONDS - t0))s"
      kill -s "${PROBE_KILL_SIGNAL:-TERM}" "$cpid" 2>/dev/null
    fi
    sleep 1
  done
  wait "$cpid"
  echo "claude exit $? after $((SECONDS - t0))s"
  sleep 2
  if [ -n "$fgpid" ]; then
    if kill -0 "$fgpid" 2>/dev/null; then
      echo "foreground child $fgpid SURVIVED claude exit:"; ps_line "$fgpid"
      if [ "$(env_tag "$fgpid")" = "SWARMERY_RUN_SESSION=probe-fg" ]; then
        kill "$fgpid" 2>/dev/null && echo "killed own foreground child $fgpid (env tag matched)"
      fi
    else
      echo "foreground child $fgpid was gone when claude exited"
    fi
  else
    echo "foreground child never observed"
  fi
  if [ -n "$bgpid" ]; then
    if kill -0 "$bgpid" 2>/dev/null; then
      echo "background child $bgpid SURVIVED claude exit:"; ps_line "$bgpid"
      # only ever kill the process this probe started: re-check its env tag first
      if [ "$(env_tag "$bgpid")" = "SWARMERY_RUN_SESSION=probe-bg" ]; then
        kill "$bgpid" 2>/dev/null && echo "killed own background child $bgpid (env tag matched)"
      fi
    else
      echo "background child $bgpid was gone when claude exited"
    fi
  else
    echo "background child never observed"
  fi
  echo "Bash tool calls the model made:"
  jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use" and .name=="Bash") | .input | {command, run_in_background}' "$out" 2>/dev/null
}

case "${1:-}" in
  matrix) shift; cmd_matrix "$@" ;;
  subagent) cmd_subagent ;;
  pgid) cmd_pgid ;;
  *) echo "usage: $0 matrix [modes…] | subagent | pgid" >&2; exit 2 ;;
esac
