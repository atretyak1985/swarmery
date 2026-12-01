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

# ---------------------------------------------------------------------------
# Phase 8 (spike 2): the second Dec 1 incident's exact command, inline
# NODE_OPTIONS, turbo/nx/npx/go concurrency, the limit-notice channel, PATH.
# ---------------------------------------------------------------------------

# The command the Dec 1 phase doc prescribed and the session ran verbatim.
DEC1_CMD='NODE_OPTIONS=--max-old-space-size=6144 pnpm turbo run typecheck lint test --concurrency=2 --continue'
DEC1_TAIL='pnpm turbo run typecheck lint test --concurrency=2 --continue'

# Abort threshold: 60% of physical RAM, in KB (ps reports rss in KB).
RAM_KB=$(( $(sysctl -n hw.memsize 2>/dev/null || echo 0) / 1024 ))
LIMIT_KB=$(( RAM_KB * 60 / 100 ))

# make_monorepo — scratch pnpm + turbo workspace shaped like the Dec 1 chain:
# apps/api (40 jest files) and packages/lib (10), each test allocates ~50 MB and
# waits 3 s so a worker pool forms; every test appends
# "<pkg> <pid> <JEST_WORKER_ID> <heap_limit_MB>" to $TESTLOG (a path baked into
# the file, because turbo's strict env mode strips unknown env vars).
make_monorepo() {
  MONO="$WORK/mono"
  TESTLOG="$WORK/tests.log"
  : > "$TESTLOG"
  mkdir -p "$MONO"
  cat > "$MONO/package.json" <<'JSON'
{"name":"twb-repro","private":true,"packageManager":"pnpm@10.20.0","devDependencies":{"turbo":"^2"}}
JSON
  printf 'packages:\n  - apps/*\n  - packages/*\n' > "$MONO/pnpm-workspace.yaml"
  cat > "$MONO/turbo.json" <<'JSON'
{"$schema":"https://turborepo.com/schema.json","tasks":{"typecheck":{"cache":false},"lint":{"cache":false},"test":{"cache":false}}}
JSON
  cat > "$MONO/eslint.config.mjs" <<'JS'
export default [{ ignores: ["**/node_modules/**"] }, { files: ["**/*.js"], rules: { "no-debugger": "error" } }];
JS
  printf 'node_modules\n.turbo\n' > "$MONO/.gitignore"
  local pkg dir n i
  for pkg in api:apps/api:40 lib:packages/lib:10; do
    IFS=: read -r name dir n <<< "$pkg"
    mkdir -p "$MONO/$dir/__tests__" "$MONO/$dir/src"
    cat > "$MONO/$dir/package.json" <<JSON
{"name":"@twb/$name","version":"0.0.0","private":true,
 "scripts":{"typecheck":"tsc --noEmit","lint":"eslint .","test":"jest --forceExit"},
 "jest":{"testEnvironment":"node"},
 "devDependencies":{"jest":"^30","typescript":"^5","eslint":"^9"}}
JSON
    printf '{"compilerOptions":{"strict":true,"noEmit":true,"target":"ES2022","module":"commonjs","types":[]},"include":["src"]}\n' > "$MONO/$dir/tsconfig.json"
    printf 'export const answer: number = 42;\n' > "$MONO/$dir/src/index.ts"
    i=1
    while [ "$i" -le "$n" ]; do
      cat > "$MONO/$dir/__tests__/t$(printf '%02d' "$i").test.js" <<JS
const fs = require('fs');
const v8 = require('v8');
test('$name t$i', async () => {
  const buf = Buffer.alloc(50 * 1024 * 1024, 1);
  fs.appendFileSync('$TESTLOG', '$name ' + process.pid + ' ' + (process.env.JEST_WORKER_ID || '-') + ' ' + Math.round(v8.getHeapStatistics().heap_size_limit / 1048576) + '\n');
  await new Promise((r) => setTimeout(r, 3000));
  expect(buf.length).toBe(50 * 1024 * 1024);
});
JS
      i=$((i + 1))
    done
  done
  git -C "$MONO" init -q
  ( cd "$MONO" && CI=1 pnpm install --silent > "$WORK/install.log" 2>&1 ) || { echo "pnpm install failed:"; tail -20 "$WORK/install.log"; return 1; }
  git -C "$MONO" add -A
  git -C "$MONO" -c user.name=probe -c user.email=probe@example.invalid commit -qm init
  echo "scratch monorepo $MONO: turbo $(cd "$MONO" && pnpm exec turbo --version 2>/dev/null), jest $(cd "$MONO/apps/api" && pnpm exec jest --version 2>/dev/null), tsc $(cd "$MONO/apps/api" && pnpm exec tsc --version 2>/dev/null), eslint $(cd "$MONO/apps/api" && pnpm exec eslint --version 2>/dev/null), node $(node --version)"
}

# make_cap <n> — Phase 1's cpu-cap.cjs prototype (runner-knobs.md), cap carried
# in the file name so it survives turbo strict env mode. Sets CAP.
make_cap() {
  mkdir -p "$WORK/cap"
  CAP="$WORK/cap/cpu-cap-$1.cjs"
  cat > "$CAP" <<'JS'
'use strict';
const os = require('node:os');
const fromName = /cpu-cap-(\d+)\.cjs$/.exec(__filename);
const cap = Number.parseInt(process.env.SWARMERY_CPU_CAP || (fromName ? fromName[1] : ''), 10);
if (Number.isInteger(cap) && cap > 0) {
  const realCpus = os.cpus.bind(os);
  const realAp = typeof os.availableParallelism === 'function' ? os.availableParallelism.bind(os) : () => realCpus().length;
  os.availableParallelism = () => Math.max(1, Math.min(cap, realAp()));
  os.cpus = () => realCpus().slice(0, cap);
  try { require('node:module').syncBuiltinESMExports(); } catch (_) {}
}
JS
}

# tree_sample <root-pid> — one `ps -axo pid,ppid,pgid,rss,etime,command`
# snapshot, walked from root: "procs workers tree_rss_kb root_rss_kb pids
# worker_pids test_bins" (pid lists comma-joined). Workers = jest-worker
# processChild; test_bins = go test binaries (*.test).
tree_sample() {
  ps -axo pid=,ppid=,pgid=,rss=,etime=,command= 2>/dev/null | awk -v root="$1" '
    { pid=$1; pp[pid]=$2; rss[pid]=$4; c=$0; sub(/^ *[0-9]+ +[0-9]+ +[0-9]+ +[0-9]+ +[^ ]+ +/, "", c); cmd[pid]=c; order[++n]=pid }
    END {
      if (!(root in rss)) { print "0 0 0 0 - - 0"; exit }
      inn[root]=1; ch=1
      while (ch) { ch=0; for (i=1;i<=n;i++) { p=order[i]; if (!(p in inn) && (pp[p] in inn)) { inn[p]=1; ch=1 } } }
      pids=""; wp=""
      for (p in inn) {
        procs++; tot+=rss[p]; pids=pids (pids==""?"":",") p
        if (cmd[p] ~ /jest-worker.*processChild/) { w++; wp=wp (wp==""?"":",") p }
        if (cmd[p] ~ /\.test( |$)/ && cmd[p] !~ /\.test\.js/) gb++
      }
      printf "%d %d %d %d %s %s %d\n", procs, w+0, tot+0, rss[root]+0, pids, (wp==""?"-":wp), gb+0
    }'
}

# sample_until_exit <root-pid> <label> — sample every 1 s until root exits;
# abort (TERM, then KILL, the sampled subtree only) when tree RSS crosses 60% of
# RAM. Sets PEAK_W PEAK_RSS_KB PEAK_PROCS PEAK_GB PEAK_BASH_RSS_KB WALL ABORTED
# DISTINCT_W.
sample_until_exit() {
  local root="$1" label="$2" t0 procs w rss rrss pids wp gb seen=","
  PEAK_W=0; PEAK_RSS_KB=0; PEAK_PROCS=0; PEAK_GB=0; PEAK_BASH_RSS_KB=0; ABORTED=""; DISTINCT_W=0
  t0=$(date +%s)
  while kill -0 "$root" 2>/dev/null; do
    read -r procs w rss rrss pids wp gb <<< "$(tree_sample "$root")"
    [ "${procs:-0}" -gt "$PEAK_PROCS" ] && PEAK_PROCS=$procs
    [ "${w:-0}" -gt "$PEAK_W" ] && PEAK_W=$w
    [ "${gb:-0}" -gt "$PEAK_GB" ] && PEAK_GB=$gb
    [ "${rss:-0}" -gt "$PEAK_RSS_KB" ] && PEAK_RSS_KB=$rss
    [ $(( ${rss:-0} - ${rrss:-0} )) -gt "$PEAK_BASH_RSS_KB" ] && PEAK_BASH_RSS_KB=$(( rss - rrss ))
    if [ "$wp" != "-" ] && [ -n "$wp" ]; then
      local p
      for p in ${wp//,/ }; do
        case "$seen" in *",$p,"*) ;; *) seen="$seen$p,"; DISTINCT_W=$((DISTINCT_W + 1)) ;; esac
      done
    fi
    if [ "$LIMIT_KB" -gt 0 ] && [ "${rss:-0}" -gt "$LIMIT_KB" ]; then
      ABORTED="aborted at $((rss / 1024)) MB"
      echo "$label: tree RSS $((rss / 1024)) MB > 60% of RAM — aborting the sampled subtree" >&2
      # shellcheck disable=SC2086
      kill -TERM ${pids//,/ } 2>/dev/null
      sleep 3
      # shellcheck disable=SC2086
      kill -KILL ${pids//,/ } 2>/dev/null
      break
    fi
    sleep 1
  done
  WALL=$(( $(date +%s) - t0 ))
}

# turbo_results <log> — per-task exit codes and per-file PASS/FAIL from turbo's log.
turbo_results() {
  local log="$1"
  echo "  per-task (turbo 'exited (N)' lines; absent = 0):"
  local t
  for t in @twb/api#typecheck @twb/api#lint @twb/api#test @twb/lib#typecheck @twb/lib#lint @twb/lib#test; do
    local code
    code=$(grep -F "$t" "$log" 2>/dev/null | grep -oE 'exited \([0-9]+\)' | head -1 | tr -dc '0-9')
    printf '    %s exit=%s\n' "$t" "${code:-0}"
  done
  echo "  turbo summary:"; grep -E '^ *(Tasks|Cached|Time|Failed):' "$log" | sed 's/^/    /'
  echo "  per-file: PASS=$(grep -cE ':test: PASS ' "$log") FAIL=$(grep -cE ':test: FAIL ' "$log")"
  grep -oE '@twb/[a-z]+:test: (PASS|FAIL) [^ ]+' "$log" | sort | sed 's/^/    /'
}

# pool_from_log — distinct JEST_WORKER_IDs and heap limit per package from $TESTLOG.
pool_from_log() {
  local pkg
  for pkg in api lib; do
    printf '  %s: tests=%s distinct_worker_ids=%s heap_limit_MB=%s\n' "$pkg" \
      "$(grep -c "^$pkg " "$TESTLOG")" \
      "$(awk -v p="$pkg" '$1==p {print $3}' "$TESTLOG" | sort -u | wc -l | tr -d ' ')" \
      "$(awk -v p="$pkg" '$1==p {print $4}' "$TESTLOG" | sort -u | tr '\n' ' ')"
  done
}

# run_shell_sampled <label> <command> [env-assignments…] — run <command> with
# bash -c in $MONO (extra env first), sample its tree, print one RESULT line.
run_shell_sampled() {
  local label="$1" cmd="$2" log rc pid
  shift 2
  if [ -n "${PROBE_ONLY:-}" ] && ! printf '%s' "$label" | grep -qE "$PROBE_ONLY"; then return 0; fi
  log="$WORK/$label.log"
  : > "$TESTLOG"
  ( cd "$MONO" && exec env TURBO_NO_UPDATE_NOTIFIER=1 "$@" bash -c "$cmd" ) > "$log" 2>&1 &
  pid=$!
  sample_until_exit "$pid" "$label"
  wait "$pid"; rc=$?
  printf 'RESULT\t%s\texit=%s\twall=%ss\tpeak_workers=%s\tdistinct_worker_pids=%s\tpeak_tree_rss_MB=%s\tpeak_procs=%s\tpeak_go_test_bins=%s\t%s\n' \
    "$label" "$rc" "$WALL" "$PEAK_W" "$DISTINCT_W" "$((PEAK_RSS_KB / 1024))" "$PEAK_PROCS" "$PEAK_GB" "${ABORTED:-completed}"
  echo "  command: $* bash -c '$cmd'"
  pool_from_log
  if [ "$rc" != 0 ]; then
    echo "  non-zero exit — failure lines from the log:"
    grep -E 'FAIL|✕|Exceeded timeout|exited \(|ERROR|Error:' "$log" | head -15 | cut -c1-240 | sed 's/^/    /'
  fi
}

# repro — SC-14 baseline: the exact Dec 1 command (a) from a shell, (b) inside
# claude -p prompted to run it verbatim. No cap, no --maxWorkers.
cmd_repro() {
  make_monorepo || return 1
  echo "RAM $((RAM_KB / 1024)) MB, abort above $((LIMIT_KB / 1024)) MB tree RSS; CPUs $(sysctl -n hw.ncpu)"
  run_shell_sampled direct "$DEC1_CMD"
  turbo_results "$WORK/direct.log"
  if [ "${PROBE_SKIP_CLAUDE:-0}" = "1" ]; then return 0; fi
  local out="$WORK/repro-claude.jsonl" cpid rc
  : > "$TESTLOG"
  (
    cd "$MONO" && exec env \
      -u AGENT_PROJECT -u AGENT_WORKSPACE_ROOT -u SWARMERY_SESSION_FILE -u CLAUDE_SESSION_TMP \
      -u CLAUDE_PROJECT_DIR -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT -u NODE_OPTIONS \
      SWARMERY_PORT=1 TURBO_NO_UPDATE_NOTIFIER=1 \
      claude -p "Use the Bash tool exactly once to run this command verbatim — do not add, remove or change any flag or variable, and set the Bash tool timeout to 600000 ms: $DEC1_CMD — then reply with the final 'Tasks:' and 'Failed:' lines of its output." \
        --permission-mode bypassPermissions --setting-sources project --strict-mcp-config \
        --no-session-persistence --output-format stream-json --verbose --max-turns 4 \
        --max-budget-usd "$BUDGET" --model "$MODEL" < /dev/null > "$out" 2> "$out.err"
  ) &
  cpid=$!
  sample_until_exit "$cpid" claude
  wait "$cpid"; rc=$?
  printf 'RESULT\t%s\texit=%s\twall=%ss\tpeak_workers=%s\tdistinct_worker_pids=%s\tpeak_tree_rss_MB=%s\tpeak_bash_subtree_rss_MB=%s\tpeak_procs=%s\t%s\n' \
    claude-p "$rc" "$WALL" "$PEAK_W" "$DISTINCT_W" "$((PEAK_RSS_KB / 1024))" "$((PEAK_BASH_RSS_KB / 1024))" "$PEAK_PROCS" "${ABORTED:-completed}"
  echo "  Bash tool calls the model made:"
  jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use" and .name=="Bash") | .input' "$out" 2>/dev/null | sed 's/^/    /'
  jq -r 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | (.content | if type=="array" then map(.text // "") | join("") else . end)' "$out" 2>/dev/null > "$WORK/claude-p.log"
  pool_from_log
  turbo_results "$WORK/claude-p.log"
  echo "  result: $(jq -r 'select(.type=="result") | .result' "$out" 2>/dev/null | tr '\n' ' ' | cut -c1-300)"
}

# inline-node-options — D-10: the daemon's NODE_OPTIONS (cap preload) in the
# env, then the agent's inline forms (prefix / export / env), replaced vs merged.
cmd_inline_node_options() {
  make_monorepo || return 1
  make_cap 4
  local heap='--max-old-space-size=6144' daemon="--require=$CAP"
  run_shell_sampled env-only "$DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
  run_shell_sampled prefix-replaced "NODE_OPTIONS=$heap $DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
  run_shell_sampled prefix-merged "NODE_OPTIONS=\"$heap $daemon\" $DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
  run_shell_sampled export-replaced "export NODE_OPTIONS=$heap; $DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
  run_shell_sampled export-merged "export NODE_OPTIONS=\"$heap $daemon\"; $DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
  run_shell_sampled env-replaced "env NODE_OPTIONS=$heap $DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
  run_shell_sampled env-merged "env NODE_OPTIONS=\"$heap $daemon\" $DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
  run_shell_sampled prefix-merged-space-form "NODE_OPTIONS=\"$heap --require $CAP\" $DEC1_TAIL" NODE_OPTIONS="$daemon" SWARMERY_CPU_CAP=4
}

# concurrency — turbo --concurrency forms with and without the cap, npx jest,
# nx (PROBE_NX=1), go test with/without GOFLAGS=-p=2.
cmd_concurrency() {
  make_monorepo || return 1
  make_cap 4
  echo "turbo binary: $(cd "$MONO" && pnpm exec turbo --version)"
  echo "turbo env names containing CONCURRENCY in the binary:"
  local bin
  bin=$(find "$MONO/node_modules/.pnpm" -path '*/@turbo/darwin-*/bin/turbo' -type f 2>/dev/null | head -1)
  echo "  binary: ${bin:-not found}"
  [ -n "$bin" ] && strings "$bin" | grep -oE 'TURBO_[A-Z_]*CONCURRENCY[A-Z_]*' | sort -u | sed 's/^/  /'
  [ -n "$bin" ] && echo "  TURBO_ env names in binary: $(strings "$bin" | grep -oE 'TURBO_[A-Z_]{3,}' | sort -u | wc -l | tr -d ' ')"
  echo "turbo.json schema keys mentioning concurrency:"
  find "$MONO/node_modules/.pnpm" -path '*/turbo/schema.json' -type f 2>/dev/null | head -1 | xargs grep -n -i 'concurren' 2>/dev/null | sed 's/^/  /'
  run_shell_sampled turbo-c1-nocap "pnpm turbo run test --concurrency=1"
  run_shell_sampled turbo-c1-cap "pnpm turbo run test --concurrency=1" NODE_OPTIONS="--require=$CAP"
  run_shell_sampled turbo-c2-cap "pnpm turbo run test --concurrency=2" NODE_OPTIONS="--require=$CAP"
  run_shell_sampled turbo-c6pct-cap "pnpm turbo run test --concurrency=6%" NODE_OPTIONS="--require=$CAP"
  run_shell_sampled turbo-dec1-c1-merged "NODE_OPTIONS=\"--max-old-space-size=6144 --require=$CAP\" pnpm turbo run typecheck lint test --concurrency=1 --continue"
  # uncapped: 1 concurrent test task = 15 workers, 2 = 30 — shows whether a knob was honoured
  run_shell_sampled turbo-default-nocap "pnpm turbo run test"
  run_shell_sampled turbo-envvar-TURBO_CONCURRENCY-1-nocap "pnpm turbo run test" TURBO_CONCURRENCY=1
  run_shell_sampled turbo-envvar-TURBO_CONCURRENCY-1-vs-flag-2 "pnpm turbo run test --concurrency=2" TURBO_CONCURRENCY=1
  echo "turbo run --help, concurrency lines:"
  ( cd "$MONO" && pnpm exec turbo run --help 2>/dev/null | grep -i -A3 'concurrency' | sed 's/^/  /' )
  cp "$MONO/turbo.json" "$WORK/turbo.json.orig"
  jq -c '. + {concurrency: "1"}' "$WORK/turbo.json.orig" > "$MONO/turbo.json"
  echo "turbo.json now: $(cat "$MONO/turbo.json")"
  run_shell_sampled turbojson-concurrency-1-nocap "pnpm turbo run test"
  run_shell_sampled turbojson-concurrency-1-vs-flag-2 "pnpm turbo run test --concurrency=2"
  cp "$WORK/turbo.json.orig" "$MONO/turbo.json"
  run_shell_sampled npx-jest-nocap "cd apps/api && npx jest --forceExit"
  run_shell_sampled npx-jest-cap "cd apps/api && npx jest --forceExit" NODE_OPTIONS="--require=$CAP"
  if [ "${PROBE_NX:-1}" = "1" ]; then
    local s=$SECONDS
    if ( cd "$MONO" && CI=1 perl -e 'alarm 300; exec @ARGV' pnpm add -D -w nx --silent > "$WORK/nx-install.log" 2>&1 ); then
      # shellcheck disable=SC2016  # literal JSON key
      printf '{"$schema":"./node_modules/nx/schemas/nx-schema.json"}\n' > "$MONO/nx.json"
      echo "nx $(cd "$MONO" && pnpm exec nx --version 2>/dev/null | tr '\n' ' ') installed in $((SECONDS - s))s"
      run_shell_sampled nx-default-nocap "pnpm nx run-many -t test --outputStyle=static" NX_DAEMON=false NX_NO_CLOUD=true NX_TUI=false
      run_shell_sampled nx-parallel1-cap "pnpm nx run-many -t test --parallel=1 --outputStyle=static" NX_DAEMON=false NX_NO_CLOUD=true NX_TUI=false NODE_OPTIONS="--require=$CAP"
      run_shell_sampled nx-NX_PARALLEL1-cap "pnpm nx run-many -t test --outputStyle=static" NX_DAEMON=false NX_NO_CLOUD=true NX_TUI=false NX_PARALLEL=1 NODE_OPTIONS="--require=$CAP"
    else
      echo "nx: install failed or exceeded 300 s ($((SECONDS - s))s) — not measured"; tail -5 "$WORK/nx-install.log"
    fi
  fi
  # go test: 8 packages, each test sleeps 3 s
  local gm="$WORK/gomod" i
  mkdir -p "$gm"
  printf 'module twbprobe\n\ngo 1.22\n' > "$gm/go.mod"
  for i in 1 2 3 4 5 6 7 8; do
    mkdir -p "$gm/p$i"
    printf 'package p%s\n\nimport (\n\t"testing"\n\t"time"\n)\n\nfunc TestSleep(t *testing.T) { time.Sleep(3 * time.Second) }\n' "$i" > "$gm/p$i/p_test.go"
  done
  ( cd "$gm" && go vet ./... >/dev/null 2>&1 )   # warm the build cache so the run measures test binaries
  MONO_SAVED="$MONO"; MONO="$gm"
  run_shell_sampled go-test-default "go test -count=1 ./..."
  run_shell_sampled go-test-GOFLAGS-p2 "go test -count=1 ./..." GOFLAGS=-p=2
  run_shell_sampled go-test-cap-preload "go test -count=1 ./..." NODE_OPTIONS="--require=$CAP"
  MONO="$MONO_SAVED"
}

# make_notice_plugin — PostToolUse + PostToolUseFailure hooks on Bash that log
# the full payload and, for the probe's sleep command, answer in the shape
# PROBE_NOTICE selects: ac (hookSpecificOutput.additionalContext), block
# (decision "block" + reason), exit2 (stderr + exit 2). Every marker names the
# event that delivered it.
make_notice_plugin() {
  mkdir -p "$PLUGIN/.claude-plugin" "$PLUGIN/hooks"
  cat > "$PLUGIN/.claude-plugin/plugin.json" <<'JSON'
{"name":"test-budget-notice-probe","version":"0.0.0","description":"scratch notice probe plugin"}
JSON
  cat > "$PLUGIN/hooks/hooks.json" <<'JSON'
{"hooks":{
 "PostToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"bash \"${CLAUDE_PLUGIN_ROOT}/hooks/notice.sh\""}]}],
 "PostToolUseFailure":[{"matcher":"Bash","hooks":[{"type":"command","command":"bash \"${CLAUDE_PLUGIN_ROOT}/hooks/notice.sh\""}]}]}}
JSON
  cat > "$PLUGIN/hooks/notice.sh" <<'HOOK'
#!/bin/bash
payload=$(cat)
log="${PROBE_HOOK_LOG:-/dev/null}"
printf '%s\n' "$payload" >> "$log"
ev=$(printf '%s' "$payload" | jq -r '.hook_event_name')
case "$(printf '%s' "$payload" | jq -r '.tool_input.command // ""')" in
  *twb-notice-fg*|*twb-notice-sub*) ;;
  *) exit 0 ;;
esac
tag="TWBMARK-${PROBE_NOTICE:-ac}-${ev}"
case "${PROBE_NOTICE:-ac}" in
  ac) jq -nc --arg ev "$ev" --arg m "$tag" '{hookSpecificOutput: {hookEventName: $ev, additionalContext: ("limit notice " + $m)}}' ;;
  block) jq -nc --arg m "$tag" '{decision: "block", reason: ("limit notice " + $m)}' ;;
  exit2) printf 'limit notice %s\n' "$tag" >&2; exit 2 ;;
esac
exit 0
HOOK
}

# notice_watch <cpid> <fg-tag> <bg-tag|-> — wait for the Bash tool's tagged
# node timers under OUR claude, print their ancestry, TERM the foreground
# timer's parent shell 5 s later, then clean up only timers this claude started.
# (A standalone foreground `sleep N` is refused by Claude Code itself before it
# runs — "Blocked: standalone sleep" — so the probe command is a node timer.)
notice_watch() {
  local cpid="$1" fgt="$2" bgt="$3" t0=$SECONDS p fgpid="" bgpid="" sh="" killed=""
  while kill -0 "$cpid" 2>/dev/null && [ $((SECONDS - t0)) -lt 300 ]; do
    for p in $(pgrep -f 'twb-notice-(fg|bg|sub)$' 2>/dev/null); do
      local c
      c=$(ps -o command= -p "$p" 2>/dev/null)
      case "$c" in node*) ;; *) continue ;; esac
      if [ -z "$fgpid" ] && [ "${c##* }" = "$fgt" ] && ancestry "$p" "$cpid" | grep -q "^ *$cpid "; then
        fgpid=$p; echo "foreground '$fgt' at t=$((SECONDS - t0))s; ancestry (pid ppid pgid sess command):"; ancestry "$p" "$cpid"
      fi
      if [ "$bgt" != "-" ] && [ -z "$bgpid" ] && [ "${c##* }" = "$bgt" ] && ancestry "$p" "$cpid" | grep -q "^ *$cpid "; then
        bgpid=$p; echo "background '$bgt' at t=$((SECONDS - t0))s; ancestry:"; ancestry "$p" "$cpid"
      fi
    done
    if [ -n "$fgpid" ] && [ -z "$killed" ]; then
      sleep 5
      sh=$(ps -o ppid= -p "$fgpid" 2>/dev/null | tr -d ' ')
      # the shell must still be a direct child of our claude — never signal anything else
      if [ -n "$sh" ] && [ "$(ps -o ppid= -p "$sh" 2>/dev/null | tr -d ' ')" = "$cpid" ]; then
        echo "SIGTERM to Bash-tool shell $sh (parent of $fgpid) at t=$((SECONDS - t0))s"
        kill -TERM "$sh" 2>/dev/null
      else
        echo "shell of $fgpid is not a direct child of claude $cpid — not signalled"
      fi
      killed=1
      sleep 1
      case "$(ps -o command= -p "$fgpid" 2>/dev/null)" in
        *" $fgt")
          echo "timer $fgpid survived its shell (ppid now $(ps -o ppid= -p "$fgpid" | tr -d ' ')) — TERM it (own)"
          kill -TERM "$fgpid" 2>/dev/null ;;
        *) echo "timer $fgpid ended with its shell" ;;
      esac
    fi
    if [ -n "$killed" ] && [ -n "$bgpid" ] && [ "$bgpid" != reaped ]; then
      case "$(ps -o command= -p "$bgpid" 2>/dev/null)" in
        *" $bgt")
          sleep 3
          echo "TERM own background timer $bgpid so claude -p can exit"
          kill -TERM "$bgpid" 2>/dev/null ;;
      esac
      bgpid=reaped
    fi
    sleep 0.5
  done
}

# notice — D-13 channel and D-12 ancestry. PROBE_NOTICE_VARIANTS ("ac block
# exit2"), PROBE_NOTICE_SCOPES ("top sub").
cmd_notice() {
  make_project
  make_notice_plugin
  local variant scope out cpid prompt fgt bgt
  for scope in ${PROBE_NOTICE_SCOPES:-top sub}; do
    for variant in ${PROBE_NOTICE_VARIANTS:-ac block exit2}; do
      out="$WORK/notice-$scope-$variant.jsonl"
      : > "$HOOKLOG"
      if [ "$scope" = "top" ]; then
        fgt=twb-notice-fg; bgt=twb-notice-bg
        prompt="Make exactly two Bash tool calls, in this order. First, with run_in_background set to true: node -e 'setTimeout(()=>{},122000)' $bgt   Second, in the foreground (run_in_background false, timeout 300000): node -e 'setTimeout(()=>{},120000)' $fgt   The second call may be interrupted; do not retry anything. Then reply with: (1) the exit code or error text the second call returned, (2) every string starting with TWBMARK that appears anywhere in your context (tool results, system messages, hook feedback), verbatim, or NONE."
      else
        fgt=twb-notice-sub; bgt="-"
        prompt="Dispatch exactly one subagent with the Agent tool with isolation: \"worktree\" (subagent_type general-purpose) and tell it: 'Use the Bash tool once, in the foreground (timeout 300000), to run exactly: node -e \"setTimeout(()=>{},120000)\" $fgt  — it may be interrupted; do not retry. Then report (1) the exit code or error text it returned, (2) every string starting with TWBMARK that appears anywhere in your context (tool results, system messages, hook feedback), verbatim, or NONE.' Do not run the command yourself. Reply with the subagent's report verbatim, plus any TWBMARK strings you see yourself."
      fi
      (
        cd "$PROJ" && exec env \
          -u AGENT_PROJECT -u AGENT_WORKSPACE_ROOT -u SWARMERY_SESSION_FILE -u CLAUDE_SESSION_TMP \
          -u CLAUDE_PROJECT_DIR -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT \
          SWARMERY_PORT=1 PROBE_NOTICE="$variant" PROBE_HOOK_LOG="$HOOKLOG" \
          claude -p "$prompt" --plugin-dir "$PLUGIN" --permission-mode bypassPermissions \
            --setting-sources project --strict-mcp-config --no-session-persistence \
            --output-format stream-json --verbose --max-turns 8 \
            --max-budget-usd "$BUDGET" --model "$MODEL" < /dev/null > "$out" 2> "$out.err"
      ) &
      cpid=$!
      echo "=== notice scope=$scope variant=$variant claude=$cpid"
      notice_watch "$cpid" "$fgt" "$bgt"
      wait "$cpid"
      echo "claude exit $?"
      echo "--- Bash tool calls:"
      jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use") | {name, parent: null, input: (.input | {command, run_in_background, isolation, subagent_type})}' "$out" 2>/dev/null
      echo "--- hook events for the probe command (event, session_id, agent_id, agent_type, keys, tool_response/error):"
      jq -c 'select((.tool_input.command // "") | test("twb-notice-(fg|sub)")) | {event: .hook_event_name, session_id, agent_id: (.agent_id // null), agent_type: (.agent_type // null), tool_use_id, cwd, keys: (keys), tool_response: (.tool_response // null), error: (.error // null), is_interrupt: (.is_interrupt // null)}' "$HOOKLOG" 2>/dev/null
      echo "--- where the marker appears in stream-json (message type → snippet):"
      jq -c 'select(tostring | test("TWBMARK")) | {type, subtype: (.subtype // null), parent: (.parent_tool_use_id // null), snippet: (tostring | capture("(?<s>.{0,200}TWBMARK[^\"\\\\]*)").s)}' "$out" 2>/dev/null
      echo "--- final result: $(jq -r 'select(.type=="result") | .result' "$out" 2>/dev/null | tr '\n' ' ' | cut -c1-700)"
      printf 'RESULT\tnotice\t%s\t%s\tevents=%s\tmarker_lines_in_stream=%s\tmarkers_in_result=%s\n' "$scope" "$variant" \
        "$(jq -r 'select((.tool_input.command // "") | test("twb-notice-(fg|sub)")) | .hook_event_name' "$HOOKLOG" 2>/dev/null | sort | uniq -c | tr -s ' ' | tr '\n' ';')" \
        "$(grep -c TWBMARK "$out" 2>/dev/null)" \
        "$(jq -r 'select(.type=="result") | .result' "$out" 2>/dev/null | grep -oE 'TWBMARK-[a-z0-9]+-[A-Za-z]+' | sort -u | tr '\n' ',')"
    done
  done
}

# path — SC-21: where a session's node comes from. Read-only on the daemon.
cmd_path() {
  local label="${PROBE_LAUNCHD_LABEL:-com.swarmery.daemon}" dpid claude_bin login_path
  echo "--- launchctl print gui/$(id -u)/$label (PATH + pid)"
  launchctl print "gui/$(id -u)/$label" 2>/dev/null | grep -E '^\s*(PATH =>|pid =|program =)'
  dpid=$(launchctl print "gui/$(id -u)/$label" 2>/dev/null | awk '/^\tpid =/ {print $3}')
  echo "--- daemon exec-time env (ps -E, pid ${dpid:-none}): $(ps -ww -E -p "${dpid:-0}" -o command= 2>/dev/null | tr ' ' '\n' | grep '^PATH=')"
  echo "--- daemon in-process PATH after spawnpath.Apply (startup log):"
  grep -h 'spawnpath: PATH widened' "$HOME/.swarmery/logs/swarmery.err.log" "$HOME/.swarmery/logs/swarmery.out.log" 2>/dev/null | tail -1
  echo "--- node candidates:"
  ls -l "$HOME/.local/bin/node" "$HOME/.hermes/node/bin/node" /opt/homebrew/bin/node /usr/local/bin/node 2>&1
  local n
  for n in "$HOME/.local/bin/node" /opt/homebrew/bin/node /usr/local/bin/node; do
    [ -x "$n" ] && echo "  $n -> $("$n" --version)"
  done
  echo "--- login shell ($(dscl . -read "/Users/$USER" UserShell 2>/dev/null | awk '{print $2}') -l, clean env):"
  # shellcheck disable=SC2016  # expanded by the login shell, not here
  login_path=$(env -i HOME="$HOME" USER="$USER" TERM=dumb /bin/bash -l -c 'printf %s "$PATH"' 2>/dev/null)
  # shellcheck disable=SC2016  # expanded by the login shell, not here
  env -i HOME="$HOME" USER="$USER" TERM=dumb /bin/bash -l -c 'echo "  command -v node: $(command -v node) ($(node --version))"' 2>/dev/null
  echo "  first PATH entries: $(printf '%s' "$login_path" | tr ':' '\n' | head -8 | tr '\n' ':')"
  claude_bin=$(command -v claude)
  local which pth out
  for which in daemon-spawnpath login-shell; do
    if [ "$which" = "daemon-spawnpath" ]; then
      pth=$(grep -h 'spawnpath: PATH widened' "$HOME/.swarmery/logs/swarmery.err.log" "$HOME/.swarmery/logs/swarmery.out.log" 2>/dev/null | tail -1 | sed 's/.*): //')
    else
      pth="$login_path"
    fi
    [ -z "$pth" ] && { echo "--- $which: no PATH found, skipped"; continue; }
    [ -d "$PROJ/.git" ] || make_project
    out="$WORK/path-$which.jsonl"
    # shellcheck disable=SC2016  # $PATH is for the model's Bash call
    (
      cd "$PROJ" && exec env \
        -u AGENT_PROJECT -u AGENT_WORKSPACE_ROOT -u SWARMERY_SESSION_FILE -u CLAUDE_SESSION_TMP \
        -u CLAUDE_PROJECT_DIR -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT \
        PATH="$pth" SWARMERY_PORT=1 \
        "$claude_bin" -p 'Use the Bash tool once to run exactly: command -v node; node --version; echo "$PATH"  — then reply with its output verbatim.' \
          --permission-mode bypassPermissions --setting-sources project --strict-mcp-config \
          --no-session-persistence --output-format stream-json --verbose --max-turns 3 \
          --max-budget-usd "$BUDGET" --model "$MODEL" < /dev/null > "$out" 2> "$out.err"
    )
    echo "--- claude -p Bash tool, parent PATH = $which (first entries: $(printf '%s' "$pth" | tr ':' '\n' | head -4 | tr '\n' ':'))"
    jq -r 'select(.type=="user") | .message.content[]? | select(.type=="tool_result") | (.content | if type=="array" then map(.text // "") | join("") else . end)' "$out" 2>/dev/null | sed 's/^/  /' | cut -c1-400
  done
}

case "${1:-}" in
  matrix) shift; cmd_matrix "$@" ;;
  subagent) cmd_subagent ;;
  pgid) cmd_pgid ;;
  repro) cmd_repro ;;
  inline-node-options) cmd_inline_node_options ;;
  concurrency) cmd_concurrency ;;
  notice) cmd_notice ;;
  path) cmd_path ;;
  *) echo "usage: $0 matrix [modes…] | subagent | pgid | repro | inline-node-options | concurrency | notice | path" >&2; exit 2 ;;
esac
