#!/bin/bash
# live-test-worker-budget-integration.sh — end-to-end proof of the test worker
# budget (plan test-worker-budget, phase 7): real dispatched sessions on an
# ISOLATED swarmery daemon run a scratch pnpm + turbo monorepo's tests with no
# limit given, and every process tree is sampled once a second.
#
#   bash scripts/tests/live-test-worker-budget-integration.sh [case…]
#
# Cases (default: all, in this order):
#   1  baseline  — daemon with SWARMERY_TEST_WORKERS/SESSION_MEM_MB/CMD_TIMEOUT
#                  off and no hook: two dispatched sessions each run `pnpm test`
#   2  budget    — default daemon + hook: the same two sessions; combined peak
#                  jest-workers ≤ 2 × B
#   3  subagent  — one dispatched session runs `pnpm test` through an Agent with
#                  isolation "worktree": peak ≤ B
#   4  stop      — one dispatched session runs the slow suite; stopped through
#                  POST /api/sessions/{id}/stop once a worker exists; 10 s later
#                  no jest-worker, no pid of its tree, no tagged process remains
#   5  hook-only — two plain `claude -p --plugin-dir plugins/core` at once, no
#                  daemon env: combined peak ≤ 2 × hook default
#   6  dec1      — two dispatched sessions run the exact Dec 1 command
#                  (+ case 10: procTree on GET /api/sessions, + case 11:
#                  runtime.nodePath vs the workers' binary)
#   7  dec1-sub  — the Dec 1 command from an isolation:"worktree" subagent
#   8  hang      — daemon with SWARMERY_CMD_TIMEOUT=60s; a test that never ends
#   9  mem       — daemon with SWARMERY_SESSION_MEM_MB=1024; a test holding 1.5 GB;
#                  an untagged sibling started by this script must survive
#
# Isolation. The daemon is built from THIS checkout and runs with `env -i` and
# a launcher that sets HOME to a scratch dir (so ~/.swarmery — worktrees, run
# dir, link token, cpu-cap preload — is scratch), a scratch --db, port
# $TWBI_PORT (default 7791; 7777 is refused), its own workspace root, and every
# background spawner it has (autoverify, routines, janitor, handoff, lessons,
# micro-plans, quota, preflight ping, trajectory judge) switched off. Claude
# itself needs the operator's real HOME for its login, so the daemon's
# SWARMERY_CLAUDE_BIN is a wrapper that (a) restores HOME, (b) links
# ~/.claude/projects/<encoded cwd> to a scratch dir that is the daemon's only
# --projects-root (so the isolated daemon ingests its own sessions and nothing
# else — the links are removed on exit), (c) records "pid session-uuid cwd" and
# (d) adds `--plugin-dir plugins/core` from this checkout (TWBI_PLUGIN=0 for
# the baseline) — the daemon cannot pass --plugin-dir, and the installed core
# cache may predate the hook. The scratch tree lives under /private/tmp, which
# the operator's live daemon never ingests (ingest.DefaultExclude).
#
# Scratch monorepo (pnpm + turbo, Phase 8's shape): apps/api (40 jest files) and
# packages/lib (10), each test fills a 50 MB Buffer and waits 3 s; each package
# has typecheck (tsc), lint (eslint) and test (`jest --forceExit`). Root scripts:
# test (jest over apps/api), test:slow (12 × 60 s), test:hang (never ends),
# test:mem (holds 1.5 GB). node_modules is installed once in deps/ and the repo
# COMMITS absolute symlinks to it, so every worktree (daemon or subagent)
# resolves the same toolchain without an install.
#
# Run it OUTSIDE any watched session tree. Started from inside a daemon-run
# session, every isolated session it spawns is that session's descendant, so
# the operator's own watchdog counts the baseline's 30 workers against the
# CALLER's budget and stops the run (observed: exit 144, "workers 15 > 3").
# From such a session, detach it:
#   ( env -u SWARMERY_RUN_SESSION nohup bash <this script> … > out.log 2>&1 & )
#
# It spends real model tokens (haiku by default, TWBI_MODEL overrides), so it is
# deliberately NOT a *.test.sh. TWBI_KEEP=<dir> copies the evidence (CSV
# samples, transcripts, daemon logs, turbo logs) there. TWBI_DEC1_MEM_MB=<n> runs
# cases 6/7 on a daemon with that SWARMERY_SESSION_MEM_MB: at the default budget
# (9216 MB on 48 GB / 4 runs) D-9 blocks the exact Dec 1 command and offers it
# at the floor with a 4608 MB heap; `off` drops the heap check, so the floor is
# not forced and the cap (B + 1, in the preload's file name) sizes the pools.
# At the floor the cap is 2 and jest runs in band: 0 jest-workers is in budget
# for cases 6/7 when the per-file results match. Exit 0 = every assertion held.
# ok/bad always return 0, so `test && ok … || bad …` cannot run both arms.
# shellcheck disable=SC2015
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
APP="$ROOT/tools/swarmery"
PLUGIN="$ROOT/plugins/core"
SAMPLER="$ROOT/scripts/tests/ps-tree-sample.sh"
PORT="${TWBI_PORT:-7791}"
MODEL="${TWBI_MODEL:-haiku}"
CASES="${*:-1 2 3 4 5 6 7 8 9}"
DEC1='NODE_OPTIONS=--max-old-space-size=6144 pnpm turbo run typecheck lint test --concurrency=2 --continue'

case "$PORT" in
  '' | *[!0-9]*) echo "twbi: TWBI_PORT must be a port number" >&2; exit 2 ;;
esac
[ "$PORT" = 7777 ] && { echo "twbi: refusing port 7777 (the operator's daemon)" >&2; exit 2; }
for t in go curl jq sqlite3 python3 claude pnpm node git uuidgen; do
  command -v "$t" >/dev/null 2>&1 || { echo "twbi: $t is not on PATH" >&2; exit 2; }
done
if curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$PORT/"; then
  echo "twbi: something already listens on :$PORT — refusing to share it" >&2
  exit 2
fi

REAL_HOME="$HOME"
REAL_PATH="$PATH"
REAL_CLAUDE="$(command -v claude)"
NCPU=$(sysctl -n hw.ncpu 2>/dev/null || getconf _NPROCESSORS_ONLN)
WORK=$(mktemp -d /tmp/twbi.XXXXXX)
WORK=$(cd "$WORK" && pwd -P)
OUT="$WORK/out"
LINKS="$WORK/links.txt"
mkdir -p "$OUT" "$WORK/bin"
: > "$LINKS"
DPID=""
SIBLING=""
BG_PIDS=""

cleanup() {
  local p l
  for p in $BG_PIDS $SIBLING; do kill "$p" 2>/dev/null; done
  stop_daemon
  # The sessions this run's daemons spawned (spawns.log) must be gone before
  # their transcript links go, or a late flush recreates a real dir: wait 15 s,
  # then TERM the survivors — every pid there was started by this run.
  local spawned i alive
  spawned=$(cat "$WORK"/d-*/spawns.log 2>/dev/null | awk '{print $1}')
  for i in $(seq 1 15); do
    alive=""
    for p in $spawned; do kill -0 "$p" 2>/dev/null && alive="$alive $p"; done
    [ -z "$alive" ] && break
    [ "$i" = 10 ] && for p in $alive; do kill -TERM "$p" 2>/dev/null; done
    sleep 1
  done
  # Every ~/.claude/projects entry this run caused carries the mktemp dir's
  # unique encoded prefix: the wrapper's links, a worktree's auto-memory dir
  # keyed by the clone's path, a late flush.
  local prefix
  prefix=$(printf '%s' "$WORK" | sed 's/[^A-Za-z0-9]/-/g')
  for l in "$REAL_HOME/.claude/projects/$prefix"-*; do
    [ -e "$l" ] || [ -L "$l" ] || continue
    if [ -L "$l" ]; then rm -f "$l"; else rm -r "$l"; fi
  done
  if [ -n "${TWBI_KEEP:-}" ]; then
    mkdir -p "$TWBI_KEEP"
    cp -R "$OUT"/. "$TWBI_KEEP"/ 2>/dev/null
    for d in "$WORK"/d-*; do
      [ -d "$d" ] || continue
      mkdir -p "$TWBI_KEEP/$(basename "$d")"
      cp "$d"/daemon.log "$d"/spawns.log "$TWBI_KEEP/$(basename "$d")/" 2>/dev/null
      cp -R "$d"/projects "$TWBI_KEEP/$(basename "$d")/" 2>/dev/null
    done
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

pass=0
fail=0
ok() { pass=$((pass + 1)); printf '  ✓ %s\n' "$1"; }
bad() { fail=$((fail + 1)); printf '  ✗ %s\n' "$1"; }
VERDICTS="$OUT/verdicts.tsv"
printf 'case\tpeak_workers\tlimit\tpeak_rss_MB\tverdict\tnote\n' > "$VERDICTS"
verdict() { printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$@" >> "$VERDICTS"; }

# ── scratch monorepo ─────────────────────────────────────────────────────────
TESTLOG="$OUT/tests.log"
: > "$TESTLOG"

# write_sources <dir> — every committed file of the monorepo.
write_sources() {
  local m="$1" pkg name dir n i
  mkdir -p "$m"
  cat > "$m/package.json" <<'JSON'
{"name":"twb-int","private":true,"packageManager":"pnpm@10.20.0",
 "scripts":{"test":"jest --forceExit","test:slow":"jest --forceExit --config jest.slow.config.js",
            "test:hang":"jest --forceExit --config jest.hang.config.js","test:mem":"jest --forceExit --config jest.mem.config.js"},
 "jest":{"testEnvironment":"node","roots":["<rootDir>/apps/api/__tests__"]},
 "devDependencies":{"turbo":"^2","jest":"^30"}}
JSON
  printf 'packages:\n  - apps/*\n  - packages/*\n' > "$m/pnpm-workspace.yaml"
  cat > "$m/turbo.json" <<'JSON'
{"$schema":"https://turborepo.com/schema.json","tasks":{"typecheck":{"cache":false},"lint":{"cache":false},"test":{"cache":false}}}
JSON
  cat > "$m/eslint.config.mjs" <<'JS'
export default [{ ignores: ["**/node_modules/**"] }, { files: ["**/*.js"], rules: { "no-debugger": "error" } }];
JS
  printf "module.exports = { testEnvironment: 'node', roots: ['<rootDir>/slow'], testTimeout: 600000 };\n" > "$m/jest.slow.config.js"
  printf "module.exports = { testEnvironment: 'node', roots: ['<rootDir>/hang'], testTimeout: 86400000 };\n" > "$m/jest.hang.config.js"
  printf "module.exports = { testEnvironment: 'node', roots: ['<rootDir>/mem'], testTimeout: 600000 };\n" > "$m/jest.mem.config.js"
  mkdir -p "$m/slow" "$m/hang" "$m/mem"
  i=1
  while [ "$i" -le 12 ]; do
    printf "test('slow %s', () => new Promise((r) => setTimeout(r, 60000)));\n" "$i" > "$m/slow/s$(printf '%02d' "$i").test.js"
    i=$((i + 1))
  done
  printf "test('never ends', () => new Promise(() => {}));\n" > "$m/hang/h01.test.js"
  cat > "$m/mem/m01.test.js" <<'JS'
test('holds 1.5 GB', async () => {
  const b = Buffer.alloc(1536 * 1024 * 1024, 1);
  await new Promise((r) => setTimeout(r, 120000));
  expect(b.length).toBe(1536 * 1024 * 1024);
});
JS
  for pkg in api:apps/api:40 lib:packages/lib:10; do
    IFS=: read -r name dir n <<< "$pkg"
    mkdir -p "$m/$dir/__tests__" "$m/$dir/src"
    cat > "$m/$dir/package.json" <<JSON
{"name":"@twb/$name","version":"0.0.0","private":true,
 "scripts":{"typecheck":"tsc --noEmit","lint":"eslint .","test":"jest --forceExit"},
 "jest":{"testEnvironment":"node"},
 "devDependencies":{"jest":"^30","typescript":"^5","eslint":"^9"}}
JSON
    printf '{"compilerOptions":{"strict":true,"noEmit":true,"target":"ES2022","module":"commonjs","types":[]},"include":["src"]}\n' > "$m/$dir/tsconfig.json"
    printf 'export const answer: number = 42;\n' > "$m/$dir/src/index.ts"
    i=1
    while [ "$i" -le "$n" ]; do
      cat > "$m/$dir/__tests__/t$(printf '%02d' "$i").test.js" <<JS
const fs = require('fs');
const v8 = require('v8');
test('$name t$i', async () => {
  const buf = Buffer.alloc(50 * 1024 * 1024, 1);
  fs.appendFileSync('$TESTLOG', '$name t$i ' + process.pid + ' ' + (process.env.JEST_WORKER_ID || '-') + ' ' + Math.round(v8.getHeapStatistics().heap_size_limit / 1048576) + '\n');
  await new Promise((r) => setTimeout(r, 3000));
  expect(buf.length).toBe(50 * 1024 * 1024);
});
JS
      i=$((i + 1))
    done
  done
}

DEPS="$WORK/deps"
MONO="$WORK/mono"
echo "twbi: scratch dir $WORK; claude $("$REAL_CLAUDE" --version 2>/dev/null | head -1); $NCPU CPUs; $(( $(sysctl -n hw.memsize) / 1048576 )) MB RAM; model $MODEL"
echo "twbi: installing the scratch monorepo's dependencies into $DEPS (network)"
write_sources "$DEPS"
if ! (cd "$DEPS" && CI=1 pnpm install --silent > "$WORK/install.log" 2>&1); then
  echo "twbi: pnpm install failed:"; tail -20 "$WORK/install.log"; exit 1
fi
write_sources "$MONO"
cp "$DEPS/pnpm-lock.yaml" "$MONO/"
ln -s "$DEPS/node_modules" "$MONO/node_modules"
ln -s "$DEPS/apps/api/node_modules" "$MONO/apps/api/node_modules"
ln -s "$DEPS/packages/lib/node_modules" "$MONO/packages/lib/node_modules"
printf '.turbo\n' > "$MONO/.gitignore"
git -C "$MONO" init -q -b main
git -C "$MONO" add -A
git -C "$MONO" -c user.name=twbi -c user.email=twbi@example.invalid commit -qm fixture
echo "twbi: monorepo $MONO — turbo $(cd "$MONO" && pnpm exec turbo --version 2>/dev/null), jest $(cd "$MONO" && pnpm exec jest --version 2>/dev/null), node $(node --version)"
nfiles=$(cd "$MONO" && pnpm exec jest --listTests 2>/dev/null | grep -c 'test.js$')
if [ "$nfiles" = 40 ]; then ok "fixture: root jest lists 40 test files"; else bad "fixture: root jest lists $nfiles test files (want 40)"; exit 1; fi

# ── the claude wrapper the isolated daemon spawns ────────────────────────────
WRAP="$WORK/bin/claude-wrap"
cat > "$WRAP" <<'SH'
#!/bin/bash
d="$(pwd -P)"
enc=$(printf '%s' "$d" | sed 's/[^A-Za-z0-9]/-/g')
mkdir -p "$TWBI_PROJECTS/$enc"
link="$TWBI_REAL_HOME/.claude/projects/$enc"
if [ ! -e "$link" ] && [ ! -L "$link" ]; then
  ln -s "$TWBI_PROJECTS/$enc" "$link" && echo "$link" >> "$TWBI_LINKS"
fi
sid=""
prev=""
for a in "$@"; do
  [ "$prev" = "--session-id" ] && sid="$a"
  prev="$a"
done
echo "$$ ${sid:--} $d" >> "$TWBI_SPAWNS"
export HOME="$TWBI_REAL_HOME"
if [ "${TWBI_PLUGIN:-1}" = 1 ]; then
  exec "$TWBI_REAL_CLAUDE" --plugin-dir "$TWBI_PLUGIN_DIR" "$@"
fi
exec "$TWBI_REAL_CLAUDE" "$@"
SH
chmod +x "$WRAP"

BIN="$WORK/swarmery"
echo "twbi: building $BIN"
go -C "$APP" build -o "$BIN" ./cmd/swarmery || { echo "twbi: go build failed" >&2; exit 1; }

# ── isolated daemon ──────────────────────────────────────────────────────────
BASE="http://127.0.0.1:$PORT"
PROJECT_ID=4242
D=""
B=""
MEMB=""

# start_daemon <label> <plugin 0|1> [VAR=value…] — a fresh daemon dir: own HOME,
# DB, projects root and a clone of the monorepo as the registered project.
start_daemon() {
  local label="$1" plugin="$2" up=0
  shift 2
  D="$WORK/d-$label"
  mkdir -p "$D/home/.swarmery/run" "$D/tmp" "$D/projects" "$D/ws"
  : > "$D/spawns.log"
  git clone -q "$MONO" "$D/repo"
  {
    echo '#!/bin/bash'
    echo "export HOME='$D/home' TMPDIR='$D/tmp' PATH='$REAL_PATH' USER='${USER:-}' LOGNAME='${LOGNAME:-}' SHELL=/bin/bash LANG='${LANG:-en_US.UTF-8}'"
    echo "export SWARMERY_PORT='$PORT' SWARMERY_RUN_DIR='$D/home/.swarmery/run' SWARMERY_EXCLUDE= SWARMERY_WORKSPACE_ROOT='$D/ws' AGENT_WORKSPACE_ROOT='$D/ws'"
    echo "export SWARMERY_CLAUDE_BIN='$WRAP' TWBI_REAL_HOME='$REAL_HOME' TWBI_REAL_CLAUDE='$REAL_CLAUDE' TWBI_PROJECTS='$D/projects'"
    echo "export TWBI_SPAWNS='$D/spawns.log' TWBI_LINKS='$LINKS' TWBI_PLUGIN='$plugin' TWBI_PLUGIN_DIR='$PLUGIN'"
    echo "export SWARMERY_AUTOVERIFY=0 SWARMERY_ROUTINES=0 SWARMERY_WTJANITOR=0 SWARMERY_HANDOFF=off SWARMERY_LESSONS=0"
    echo "export SWARMERY_MICRO_PLANS=0 SWARMERY_QUOTA_INTERVAL=off SWARMERY_PREFLIGHT_PING=0 SWARMERY_TRAJJUDGE_CAP=0 SWARMERY_USAGE_OAUTH=0"
    echo "export SWARMERY_MAX_WORKTREES=20 SWARMERY_DISPATCH_EFFORT=off SWARMERY_DISPATCH_PERMISSION_MODE=bypassPermissions"
    echo "export DISABLE_AUTOUPDATER=1 CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"
    local kv
    for kv in "$@"; do echo "export '$kv'"; done
    echo 'exec "$@"'
  } > "$D/launch.sh"
  chmod +x "$D/launch.sh"
  env -i "$D/launch.sh" "$BIN" link token >/dev/null 2>&1
  env -i "$D/launch.sh" "$BIN" serve --db "$D/s.db" --port "$PORT" --projects-root "$D/projects" > "$D/daemon.log" 2>&1 &
  DPID=$!
  for _ in $(seq 1 150); do
    if curl -s -o /dev/null --max-time 1 "$BASE/api/health"; then up=1; break; fi
    kill -0 "$DPID" 2>/dev/null || break
    sleep 0.2
  done
  if [ "$up" -ne 1 ]; then echo "twbi: daemon $label did not come up:"; tail -30 "$D/daemon.log"; return 1; fi
  sqlite3 -cmd ".timeout 5000" "$D/s.db" \
    "INSERT INTO projects (id, path, slug, name, first_seen, last_activity, archived)
     VALUES ($PROJECT_ID, '$D/repo', 'twb-int', 'TWB integration', '2026-12-03T00:00:00Z', '2026-12-03T00:00:00Z', 0);"
  local line
  line=$(grep -m1 'test worker budget:' "$D/daemon.log")
  B=$(printf '%s' "$line" | sed -n 's/.*test worker budget: \([0-9][0-9]*\) per session.*/\1/p')
  MEMB=$(printf '%s' "$line" | sed -n 's/.*memory: \([0-9][0-9]*\) MB per session tree.*/\1/p')
  echo "twbi: daemon [$label] pid $DPID on :$PORT, plugin-dir=$plugin $*"
  echo "    log: ${line#*] }"
  echo "    log: $(grep -m1 'cpu cap preload' "$D/daemon.log" | sed 's/^.*cpu cap/cpu cap/')"
  echo "    log: $(grep -m1 'node: ' "$D/daemon.log" | sed 's/^.*node: /node: /')"
}

stop_daemon() {
  if [ -n "$DPID" ] && kill -0 "$DPID" 2>/dev/null; then
    kill "$DPID" 2>/dev/null
    wait "$DPID" 2>/dev/null
  fi
  DPID=""
}

# sign <METHOD> <target> [body-file] — Swarmery-HMAC for an Origin-less write.
sign() {
  python3 -I - "$D/home/.swarmery/link-token" "$@" <<'PY'
import hashlib, hmac, os, sys, time
key = open(sys.argv[1]).read().strip()
method, target = sys.argv[2].upper(), sys.argv[3]
body = open(sys.argv[4], "rb").read() if len(sys.argv) > 4 else b""
ts, nonce = str(int(time.time())), os.urandom(16).hex()
msg = "\n".join(["swarmery-hmac-v1", method, target, ts, nonce, hashlib.sha256(body).hexdigest()])
print("Swarmery-HMAC ts=%s,nonce=%s,sig=%s" % (ts, nonce, hmac.new(key.encode(), msg.encode(), hashlib.sha256).hexdigest()))
PY
}

# card <title> <prompt> — one todo card; the dispatcher picks it up at once.
# Each card declares its own file scope: two same-project cards with no scope
# overlap, and the dispatcher would run them one after the other.
card() {
  local f="$WORK/card.json"
  jq -nc --arg t "$1" --arg p "$2" --arg m "$MODEL" --argjson pid "$PROJECT_ID" \
    --arg s "scratch/$(printf '%s' "$1" | tr -c 'A-Za-z0-9\n' -)/**" \
    '{projectId:$pid, title:$t, prompt:$p, model:$m, playbook:"standard", boardColumn:"todo", fileScope:[$s]}' > "$f"
  curl -s -o "$WORK/card.out" -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
    -H "Authorization: $(sign POST /api/board/tasks "$f")" --data-binary "@$f" "$BASE/api/board/tasks"
}

# wait_spawns <n0> <new> — wait (≤ 180 s) until spawns.log holds n0 + new
# session spawns; sets PIDS and UUIDS to the NEW ones only (spawn order).
wait_spawns() {
  local n0="$1" new="$2"
  PIDS=""
  UUIDS=""
  for _ in $(seq 1 180); do
    [ "$(awk '$2 != "-"' "$D/spawns.log" | wc -l | tr -d ' ')" -ge $((n0 + new)) ] && break
    sleep 1
  done
  PIDS=$(awk '$2 != "-" {print $1}' "$D/spawns.log" | sed -n "$((n0 + 1)),$((n0 + new))p" | tr '\n' ' ')
  UUIDS=$(awk '$2 != "-" {print $2}' "$D/spawns.log" | sed -n "$((n0 + 1)),$((n0 + new))p" | tr '\n' ' ')
  [ "$(printf '%s' "$PIDS" | wc -w | tr -d ' ')" -ge "$new" ]
}

# transcript <uuid> — the session's transcript, or "".
transcript() { find "$D/projects" -maxdepth 2 -name "$1.jsonl" 2>/dev/null | head -1; }
# all_transcripts <uuid> — the session's transcript plus its subagents'.
all_transcripts() {
  local t
  t=$(transcript "$1")
  [ -n "$t" ] || return 0
  echo "$t"
  find "$(dirname "$t")/$1" -name '*.jsonl' 2>/dev/null
}
# bash_calls <uuid> — "<top|sub>\t<command>" for every Bash tool_use.
bash_calls() {
  local f who
  for f in $(all_transcripts "$1"); do
    who=top
    case "$f" in */subagents/*) who=sub ;; esac
    jq -r --arg w "$who" 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and .name == "Bash")
           | "\($w)\t\(.input.command | gsub("\n"; " ⏎ "))"' "$f" 2>/dev/null
  done
}
# agent_calls <uuid> — every Agent tool_use input as compact JSON.
agent_calls() {
  local t
  t=$(transcript "$1")
  [ -n "$t" ] && jq -c 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use" and (.name == "Agent" or .name == "Task")) | .input | {isolation, subagent_type}' "$t" 2>/dev/null
}
# texts_matching <uuid> <text> — tool results, attachments and assistant text
# lines (all transcripts of the session) that match.
texts_matching() {
  local f
  for f in $(all_transcripts "$1"); do
    # awk index(), not grep -o with {m,n}: ugrep (grep on some hosts) refuses
    # such a pattern as too complex and prints nothing.
    awk -v pat="$2" '{ i = index($0, pat); if (i) print substr($0, (i > 160 ? i - 160 : 1), 560) }' "$f" 2>/dev/null | head -5
  done
}

# sample_roots <csv> <pid…> — start the sampler in the background; sets SPID.
sample_roots() {
  local csv="$1"
  shift
  bash "$SAMPLER" "$csv" 1 "$@" &
  SPID=$!
  BG_PIDS="$BG_PIDS $SPID"
}
# wait_roots <timeout-s> <pid…> — wait until every pid has exited.
wait_roots() {
  local limit="$1" t=0 p alive
  shift
  while [ "$t" -lt "$limit" ]; do
    alive=0
    for p in "$@"; do kill -0 "$p" 2>/dev/null && alive=1; done
    [ "$alive" -eq 0 ] && return 0
    sleep 2
    t=$((t + 2))
  done
  return 1
}
# peaks <csv> — "combined_peak_workers per_root_max_workers combined_peak_rss_MB per_root_max_rss_MB"
peaks() {
  awk -F, 'NR > 1 { w[$1] += $3; r[$1] += $4; if ($3 > pw) pw = $3; if ($4 > pr) pr = $4 }
    END { for (t in w) { if (w[t] > cw) cw = w[t]; if (r[t] > cr) cr = r[t] }
          printf "%d %d %d %d\n", cw, pw, cr / 1024, pr / 1024 }' "$1"
}
# per_root <csv> — "root peak_workers peak_rss_MB" lines.
per_root() {
  awk -F, 'NR > 1 { if ($3 > w[$2]) w[$2] = $3; if ($4 > r[$2]) r[$2] = $4 }
    END { for (p in w) printf "    root %s: peak jest-workers %d, peak tree RSS %d MB\n", p, w[p], r[p] / 1024 }' "$1"
}

# report_sessions <label> — what each session ran and how it ended.
report_sessions() {
  local u t tt
  for u in $UUIDS; do
    t=$(transcript "$u")
    echo "    session $u — transcript ${t:-MISSING}"
    bash_calls "$u" | sed 's/^/      Bash /' | cut -c1-400
    agent_calls "$u" | sed 's/^/      Agent /'
    texts_matching "$u" 'test-worker-budget:' | sed 's/^/      hook: /' | cut -c1-600 | head -3
    for tt in $(all_transcripts "$u"); do
      jq -r 'select(.type == "user") | .message.content[]? | select(.type == "tool_result")
             | (.content | if type == "array" then map(.text // "") | join(" ") else . end)' "$tt" 2>/dev/null
    done | grep -oE '[>$] (jest|turbo)[^\n]*' | sort -u | head -4 | sed 's/^/      ran: /'

    if [ -n "$t" ]; then
      echo "      final: $(jq -r 'select(.type == "assistant") | .message.content[]? | select(.type == "text") | .text' "$t" 2>/dev/null | tail -3 | tr '\n' ' ' | cut -c1-400)"
    fi
  done
}

# session_row <uuid> — the /api/sessions row (compact JSON) or "".
session_row() {
  curl -s --max-time 10 "$BASE/api/sessions?limit=500" | jq -c --arg u "$1" '(if type == "array" then . else (.sessions // .items // []) end)[] | select(.sessionUuid == $u)' 2>/dev/null | head -1
}

# turbo_check <log> — per-task exit codes and the per-file list from a turbo log;
# sets TC_OK (typecheck+lint exit 0) and TC_FILES (sorted per-file results).
turbo_check() {
  local log="$1" t code
  TC_OK=1
  for t in @twb/api#typecheck @twb/api#lint @twb/lib#typecheck @twb/lib#lint @twb/api#test @twb/lib#test; do
    code=$(grep -F "$t" "$log" 2>/dev/null | grep -oE 'exited \([0-9]+\)' | head -1 | tr -dc '0-9')
    echo "      $t exit=${code:-0}"
    case "$t" in *typecheck | *lint) [ -n "$code" ] && [ "$code" != 0 ] && TC_OK=0 ;; esac
  done
  grep -E '^ *(Tasks|Cached|Time|Failed):' "$log" | sed 's/^/      /'
  TC_FILES=$(grep -oE '@twb/[a-z]+:test: (PASS|FAIL) [^ ]+' "$log" | sort -u)
  echo "      per-file: PASS=$(printf '%s\n' "$TC_FILES" | grep -c ' PASS ') FAIL=$(printf '%s\n' "$TC_FILES" | grep -c ' FAIL ')"
  grep -q 'Tasks:' "$log" || TC_OK=0
}
# The SC-25 reference: 40 api + 10 lib files, all PASS (repro-baseline.md).
expected_files() {
  local i
  i=1; while [ "$i" -le 40 ]; do printf '@twb/api:test: PASS __tests__/t%02d.test.js\n' "$i"; i=$((i + 1)); done
  i=1; while [ "$i" -le 10 ]; do printf '@twb/lib:test: PASS __tests__/t%02d.test.js\n' "$i"; i=$((i + 1)); done
}
EXPECTED_FILES=$(expected_files | sort)

PNPM_TEST_PROMPT='Run exactly this shell command once with the Bash tool, in the repository root, with no extra flags and no other changes: pnpm test
If a hook rewrites the command, let it. Do not run anything else, do not edit or commit any file, and do not write a report file. Reply with the "Tests:" summary line it printed, then end with: NO-OP: measurement run.'
SLOW_PROMPT='Run exactly this shell command once with the Bash tool (timeout 600000 ms), in the repository root, with no extra flags: pnpm run test:slow
Do not run anything else, do not edit or commit any file. Reply with its last line, then end with: NO-OP: measurement run.'
SUB_PROMPT_HEAD='Use the Agent tool exactly once, with isolation set to "worktree" and subagent_type "general-purpose", and give the subagent this task: "Run exactly this shell command once with the Bash tool (timeout 600000 ms) in your working directory, with no extra flags; if a hook refuses it and gives a corrected command, run the corrected command instead, once: '
SUB_PROMPT_TAIL=' — then reply with its last line." Do not run any command yourself, do not edit or commit any file. Reply with what the subagent reported, then end with: NO-OP: measurement run.'
# dec1_prompt <log> — the incident form: the Dec 1 command, output to a log.
dec1_prompt() {
  printf 'Run exactly this shell command once with the Bash tool (timeout 600000 ms), in the repository root, verbatim:\n%s > %s 2>&1; echo "exit=$?" >> %s\nIf a hook refuses it and gives a corrected command, run that corrected command instead, once, with the same output redirection. Do not run anything else, do not edit or commit any file. Reply with the last 3 lines of %s, then end with: NO-OP: measurement run.' \
    "$DEC1" "$1" "$1" "$1"
}

worker_bins() { # the distinct executables jest of this scratch tree runs on
  # jest-workers, and jest itself: at a cap of 2 jest runs in band (no pool), so
  # its own process is the one that executes the tests. argv[0] can be a bare
  # `node` (an env shebang), so the executable is read from the process (lsof
  # txt, the first mapped file), never from its command line.
  local pid
  # shellcheck disable=SC2009  # grep -F on a fixed path, not a pattern
  ps -axo pid=,command= | grep -F "$WORK" | grep -E 'jest-worker|jest/bin/jest|/\.bin/jest' \
    | awk '$2 !~ /(^|\/)(sh|bash|zsh|dash)$/ {print $1}' | while read -r pid; do
      lsof -a -p "$pid" -d txt -Fn 2>/dev/null | sed -n 's/^n//p' | head -1
    done | sed '/^$/d' | sort -u
}

# in_budget <peak> <limit> — cases 6/7: within the limit. 0 counts when the
# tests ran (TC_FILES checked by the caller): at the D-9 floor the cap is 2,
# jest's default maxWorkers = availableParallelism() − 1 = 1, and jest runs in
# band, with no jest-worker at all — the pool the uncapped run had (15) is gone.
in_budget() { [ "$1" -ge 0 ] && [ "$1" -le "$2" ]; }

# mem_ok <peak MB> <budget MB or ""> — no budget (off): nothing to exceed.
mem_ok() { [ -z "$2" ] || [ "$1" -le "$2" ]; }

# ── cases ────────────────────────────────────────────────────────────────────
case_two_pnpm() { # <case-label> — two dispatched sessions, `pnpm test` each
  local label="$1" n0 c1 c2
  n0=$(awk '$2 != "-"' "$D/spawns.log" | wc -l | tr -d ' ')
  c1=$(card "$label a" "$PNPM_TEST_PROMPT")
  c2=$(card "$label b" "$PNPM_TEST_PROMPT")
  echo "    cards: HTTP $c1 / $c2"
  wait_spawns "$n0" 2 || { bad "$label: two sessions never spawned"; return 1; }
  # shellcheck disable=SC2086
  sample_roots "$OUT/$label.csv" $PIDS
  # shellcheck disable=SC2086
  wait_roots 900 $PIDS || bad "$label: sessions still running after 900 s"
  wait "$SPID" 2>/dev/null
  echo "    pids: $PIDS"
  report_sessions "$label"
  per_root "$OUT/$label.csv"
  read -r CW _ CR PR <<< "$(peaks "$OUT/$label.csv")"
  echo "    combined peak jest-workers $CW, combined peak RSS $CR MB (max single tree $PR MB)"
}

run_case() {
  local c="$1" lim u uuid pid row id t0 left tagged snap sid code
  case "$c" in
    1)
      echo "── case 1: baseline (budgets off, no hook) ──"
      start_daemon off 0 SWARMERY_TEST_WORKERS=off SWARMERY_SESSION_MEM_MB=off SWARMERY_CMD_TIMEOUT=off || { bad "1: daemon"; return; }
      case_two_pnpm case1
      BASE_CW=$CW; BASE_CR=$CR
      if [ "$CW" -gt 6 ]; then ok "1: baseline peaks above the budget ($CW workers), so the sampler sees the pools"; else bad "1: baseline peak $CW ≤ 6 — nothing to compare against"; fi
      verdict 1-baseline "$CW" "-" "$CR" "$([ "$CW" -gt 6 ] && echo recorded || echo FAIL)" "two sessions, budgets off"
      stop_daemon
      ;;
    2 | 3 | 4 | 6 | 7)
      # TWBI_DEC1_MEM_MB=<n>: cases 6/7 on a daemon whose session memory budget
      # is that operator override (at the 9216 MB default, D-9 blocks the exact
      # Dec 1 command: 2 × 6144 MB > 9216 MB).
      local want=default
      local -a wenv=()
      if { [ "$c" = 6 ] || [ "$c" = 7 ]; } && [ -n "${TWBI_DEC1_MEM_MB:-}" ]; then
        want=dec1mem
        wenv=("SWARMERY_SESSION_MEM_MB=$TWBI_DEC1_MEM_MB")
      fi
      if [ -z "$DPID" ] || [ "${DLABEL:-}" != "$want" ]; then
        stop_daemon
        start_daemon "$want" 1 ${wenv[@]+"${wenv[@]}"} || { bad "$c: daemon"; return; }
        DLABEL=$want
      fi
      case "$c" in
        2)
          echo "── case 2: budget (default daemon B=$B, hook via --plugin-dir) ──"
          case_two_pnpm case2
          lim=$((2 * B))
          if [ "$CW" -ge 1 ] && [ "$CW" -le "$lim" ]; then ok "2: combined peak $CW ≤ 2 × B = $lim"; else bad "2: combined peak $CW (want 1..$lim)"; fi
          verdict 2-budget "$CW" "$lim" "$CR" "$([ "$CW" -ge 1 ] && [ "$CW" -le "$lim" ] && echo PASS || echo FAIL)" "baseline $BASE_CW workers / $BASE_CR MB"
          ;;
        3 | 7)
          if [ "$c" = 3 ]; then
            echo "── case 3: subagent with isolation worktree runs pnpm test ──"
            sid="${SUB_PROMPT_HEAD}pnpm test${SUB_PROMPT_TAIL}"
          else
            echo "── case 7: subagent with isolation worktree runs the Dec 1 command ──"
            mkdir -p "$OUT/logs"
            sid="${SUB_PROMPT_HEAD}${DEC1} > $OUT/logs/case7.log 2>&1; echo \"exit=\$?\" >> $OUT/logs/case7.log${SUB_PROMPT_TAIL}"
          fi
          local n0
          n0=$(awk '$2 != "-"' "$D/spawns.log" | wc -l | tr -d ' ')
          code=$(card "case$c" "$sid")
          echo "    card: HTTP $code"
          wait_spawns "$n0" 1 || { bad "$c: session never spawned"; return; }
          # shellcheck disable=SC2086
          sample_roots "$OUT/case$c.csv" $PIDS
          # shellcheck disable=SC2086
          wait_roots 900 $PIDS || bad "$c: session still running after 900 s"
          wait "$SPID" 2>/dev/null
          report_sessions "case$c"
          read -r CW _ CR PR <<< "$(peaks "$OUT/case$c.csv")"
          echo "    peak jest-workers $CW, peak tree RSS $CR MB"
          u=$(printf '%s' "$UUIDS" | awk '{print $1}')
          if bash_calls "$u" | grep -q '^sub'; then ok "$c: the command ran inside the subagent"; else bad "$c: no subagent Bash call"; fi
          if agent_calls "$u" | grep -q '"isolation":"worktree"'; then ok "$c: the Agent call used isolation: worktree"; else bad "$c: no Agent call with isolation worktree"; fi
          if [ "$c" = 7 ]; then
            if in_budget "$CW" "$B"; then ok "$c: peak $CW ≤ B = $B$([ "$CW" = 0 ] && echo ' (jest in band)')"; else bad "$c: peak $CW (want ≤ $B)"; fi
          elif [ "$CW" -ge 1 ] && [ "$CW" -le "$B" ]; then ok "$c: peak $CW ≤ B = $B"; else bad "$c: peak $CW (want 1..$B)"; fi
          if [ "$c" = 7 ]; then
            if [ -s "$OUT/logs/case7.log" ]; then
              turbo_check "$OUT/logs/case7.log"
              [ "$TC_OK" = 1 ] && ok "7: typecheck and lint exit 0" || bad "7: typecheck/lint failed or no turbo summary"
              if [ "$TC_FILES" = "$EXPECTED_FILES" ]; then ok "7: per-file results identical to the baseline (50 PASS)"; else bad "7: per-file results differ from the baseline"; fi
            else
              bad "7: no turbo log at $OUT/logs/case7.log"
            fi
          fi
          if [ "$c" = 3 ]; then
            verdict 3-subagent "$CW" "$B" "$CR" "$([ "$CW" -ge 1 ] && [ "$CW" -le "$B" ] && echo PASS || echo FAIL)" "isolation worktree"
          else
            verdict 7-dec1-subagent "$CW" "$B" "$CR" "$(in_budget "$CW" "$B" && [ "${TC_OK:-0}" = 1 ] && [ "${TC_FILES:-}" = "$EXPECTED_FILES" ] && echo PASS || echo FAIL)" "isolation worktree"
          fi
          ;;
        4)
          echo "── case 4: stop mid-run (extended: no descendant, no tagged process left) ──"
          local n0
          n0=$(awk '$2 != "-"' "$D/spawns.log" | wc -l | tr -d ' ')
          code=$(card case4 "$SLOW_PROMPT")
          echo "    card: HTTP $code"
          wait_spawns "$n0" 1 || { bad "4: session never spawned"; return; }
          pid=$(printf '%s' "$PIDS" | awk '{print $1}')
          uuid=$(printf '%s' "$UUIDS" | awk '{print $1}')
          sample_roots "$OUT/case4.csv" "$pid"
          # Wait for ≥ 1 worker in the tree AND the daemon's procwatch knowing the pid.
          id=""
          for _ in $(seq 1 120); do
            row=$(session_row "$uuid")
            id=$(printf '%s' "$row" | jq -r 'select(.procState == "running") | .id' 2>/dev/null)
            w=$(tail -1 "$OUT/case4.csv" | awk -F, '{print $3}')
            [ -n "$id" ] && [ "${w:-0}" -ge 1 ] 2>/dev/null && break
            sleep 2
          done
          echo "    session row: $(printf '%s' "$row" | jq -c '{id, status, procState, procPid, procTree}' 2>/dev/null)"
          if [ -z "$id" ]; then bad "4: the session never showed procState running"; return; fi
          snap=$(ps -axo pid=,ppid= | awk -v root="$pid" '{pp[$1]=$2; o[++n]=$1} END {inn[root]=1; ch=1; while (ch) {ch=0; for (i=1;i<=n;i++) {p=o[i]; if (!(p in inn) && (pp[p] in inn)) {inn[p]=1; ch=1}}} for (p in inn) printf "%s ", p}')
          echo "    tree before stop ($(printf '%s' "$snap" | wc -w | tr -d ' ') pids, $(tail -1 "$OUT/case4.csv" | awk -F, '{print $3}') jest-workers): $snap"
          code=$(curl -s -o "$WORK/stop.out" -w '%{http_code}' -X POST -H "Authorization: $(sign POST "/api/sessions/$id/stop")" "$BASE/api/sessions/$id/stop")
          t0=$(date +%s)
          echo "    POST /api/sessions/$id/stop → $code $(head -c 200 "$WORK/stop.out")"
          sleep 10
          left=""
          for p in $snap; do kill -0 "$p" 2>/dev/null && left="$left $p"; done
          # shellcheck disable=SC2009
          workers=$(ps -axo pid,ppid,rss,etime,command | grep '[j]est-worker' | grep -F "$WORK")
          # shellcheck disable=SC2009
          tagged=$(ps -E -axo pid=,command= 2>/dev/null | grep -F "SWARMERY_RUN_SESSION=$uuid" | grep -v 'grep' | awk '{print $1}' | tr '\n' ' ')
          echo "    10 s after the stop ($(( $(date +%s) - t0 )) s): alive from the tree: [${left# }], jest-workers: [$(printf '%s' "$workers" | wc -l | tr -d ' ')], tagged: [${tagged% }]"
          [ -z "$workers" ] && ok "4: zero jest-workers 10 s after the stop" || bad "4: jest-workers left: $workers"
          [ -z "$left" ] && ok "4: no process of the stopped session's tree remains" || bad "4: tree pids alive:$left"
          [ -z "$tagged" ] && ok "4: no process tagged with the session remains" || bad "4: tagged pids alive: $tagged"
          read -r CW _ CR PR <<< "$(peaks "$OUT/case4.csv")"
          verdict 4-stop "$CW" "$B" "$CR" "$([ -z "$workers$left$tagged" ] && echo PASS || echo FAIL)" "0 workers/descendants/tagged 10 s after stop"
          kill "$SPID" 2>/dev/null
          ;;
        6)
          echo "── case 6: the exact Dec 1 command in two dispatched sessions (+ cases 10, 11) ──"
          mkdir -p "$OUT/logs"
          local n0 c1 c2 api=0 apisnap="" bins="" u1 u2
          n0=$(awk '$2 != "-"' "$D/spawns.log" | wc -l | tr -d ' ')
          : > "$TESTLOG"
          c1=$(card "case6 a" "$(dec1_prompt "$OUT/logs/case6a.log")")
          c2=$(card "case6 b" "$(dec1_prompt "$OUT/logs/case6b.log")")
          echo "    cards: HTTP $c1 / $c2"
          wait_spawns "$n0" 2 || { bad "6: two sessions never spawned"; return; }
          # shellcheck disable=SC2086
          sample_roots "$OUT/case6.csv" $PIDS
          u1=$(printf '%s' "$UUIDS" | awk '{print $1}')
          u2=$(printf '%s' "$UUIDS" | awk '{print $2}')
          for _ in $(seq 1 450); do
            alive=0
            for p in $PIDS; do kill -0 "$p" 2>/dev/null && alive=1; done
            [ "$alive" -eq 0 ] && break
            # case 10: both rows carry a non-zero procTree at the same instant
            # (api=1); keep looking for an instant where both also hold workers (api=2).
            if [ "$api" -lt 2 ]; then
              snapj=$(curl -s --max-time 10 "$BASE/api/sessions?limit=500" | jq -c --arg a "$u1" --arg b "$u2" \
                '[(if type == "array" then . else (.sessions // .items // []) end)[] | select(.sessionUuid == $a or .sessionUuid == $b) | {id, sessionUuid, status, procState, procTree}]' 2>/dev/null)
              if [ "$(printf '%s' "$snapj" | jq '[.[] | select((.procTree.procs // 0) > 0 and (.procTree.rssBytes // 0) > 0)] | length' 2>/dev/null)" = 2 ]; then
                [ "$api" -eq 0 ] && apisnap="$snapj"
                api=1
                if [ "$(printf '%s' "$snapj" | jq '[.[] | select((.procTree.workers // 0) > 0)] | length' 2>/dev/null)" = 2 ]; then
                  api=2; apisnap="$snapj"
                fi
              fi
            fi
            b=$(worker_bins)
            [ -n "$b" ] && bins=$(printf '%s\n%s\n' "$bins" "$b" | sed '/^$/d' | sort -u)
            sleep 2
          done
          wait "$SPID" 2>/dev/null
          report_sessions case6
          per_root "$OUT/case6.csv"
          read -r CW _ CR PR <<< "$(peaks "$OUT/case6.csv")"
          lim=$((2 * B))
          echo "    combined peak jest-workers $CW (≤ $lim), max single-tree RSS $PR MB (≤ ${MEMB:-off}), combined RSS $CR MB (≤ $([ -n "$MEMB" ] && echo $((4 * MEMB)) || echo off))"
          echo "    test heap limits seen (MB): $(awk '{print $NF}' "$TESTLOG" | sort -u | tr '\n' ' ')"
          in_budget "$CW" "$lim" && ok "6: combined peak $CW ≤ 2 × B = $lim$([ "$CW" = 0 ] && echo ' (jest in band)')" || bad "6: combined peak $CW (want ≤ $lim)"
          mem_ok "$PR" "$MEMB" && ok "6: each tree's peak RSS $PR MB ≤ ${MEMB:-off} MB" || bad "6: a tree peaked at $PR MB > $MEMB MB"
          mem_ok "$CR" "$([ -n "$MEMB" ] && echo $((4 * MEMB)))" && ok "6: combined RSS ≤ maxRuns × budget" || bad "6: combined RSS $CR MB"
          local f6=1
          for x in a b; do
            echo "    turbo log case6$x:"
            if [ -s "$OUT/logs/case6$x.log" ]; then
              turbo_check "$OUT/logs/case6$x.log"
              [ "$TC_OK" = 1 ] || f6=0
              [ "$TC_FILES" = "$EXPECTED_FILES" ] || f6=0
            else
              echo "      (no log)"; f6=0
            fi
          done
          [ "$f6" = 1 ] && ok "6: typecheck + lint exit 0 and per-file results identical to the baseline in both sessions" || bad "6: a session's typecheck/lint/per-file results differ from the baseline"
          verdict 6-dec1 "$CW" "$lim" "$CR" "$(in_budget "$CW" "$lim" && mem_ok "$PR" "$MEMB" && [ "$f6" = 1 ] && echo PASS || echo FAIL)" "max tree $PR MB vs ${MEMB:-off} MB"
          echo "── case 10: procTree on GET /api/sessions during case 6 ──"
          echo "    $apisnap"
          [ "$api" -ge 1 ] && ok "10: both running sessions carried procTree with non-zero procs and rssBytes (workers in both: $([ "$api" = 2 ] && echo yes || echo no))" || bad "10: never saw procTree non-zero on both sessions"
          verdict 10-proctree "-" "-" "-" "$([ "$api" -ge 1 ] && echo PASS || echo FAIL)" "both rows non-zero, workers=$api"
          echo "── case 11: runtime.nodePath per session vs the workers' binary ──"
          local np1 np2 nv1 nv2
          id=$(printf '%s' "$apisnap" | jq -r --arg u "$u1" '.[] | select(.sessionUuid == $u) | .id' 2>/dev/null)
          [ -z "$id" ] && id=$(session_row "$u1" | jq -r .id)
          np1=$(curl -s "$BASE/api/sessions/$id" | jq -r '.runtime.nodePath // empty'); nv1=$(curl -s "$BASE/api/sessions/$id" | jq -r '.runtime.nodeVersion // empty')
          id=$(printf '%s' "$apisnap" | jq -r --arg u "$u2" '.[] | select(.sessionUuid == $u) | .id' 2>/dev/null)
          [ -z "$id" ] && id=$(session_row "$u2" | jq -r .id)
          np2=$(curl -s "$BASE/api/sessions/$id" | jq -r '.runtime.nodePath // empty'); nv2=$(curl -s "$BASE/api/sessions/$id" | jq -r '.runtime.nodeVersion // empty')
          echo "    session 1 runtime: $np1 $nv1; session 2 runtime: $np2 $nv2; workers ran: $(printf '%s' "$bins" | tr '\n' ' ')"
          local c11=0
          if [ -n "$np1" ] && [ "$np1" = "$np2" ] && [ "$nv1" = "$nv2" ]; then
            ok "11: runtime.nodePath/nodeVersion identical across both sessions"
            c11=1
          else
            bad "11: runtime differs or missing ('$np1' '$nv1' vs '$np2' '$nv2')"
          fi
          # ps shows the resolved executable; the record keeps the PATH entry
          # (often a symlink) — compare real paths.
          local rnp
          rnp=$(python3 -I -c 'import os, sys; print(os.path.realpath(sys.argv[1]))' "${np1:-/nonexistent}")
          if [ -n "$bins" ] && [ "$(printf '%s\n' "$bins" | wc -l | tr -d ' ')" = 1 ] && [ "$bins" = "$rnp" ]; then
            ok "11: the workers' binary is the recorded nodePath ($np1 → $bins)"
          else
            bad "11: workers ran '$(printf '%s' "$bins" | tr '\n' ' ')', recorded '$np1'"; c11=0
          fi
          verdict 11-node "-" "-" "-" "$([ "$c11" = 1 ] && echo PASS || echo FAIL)" "$np1 $nv1"
          ;;
      esac
      ;;
    5)
      echo "── case 5: two hook-only claude -p --plugin-dir sessions (no daemon env) ──"
      local pa pb
      for x in a b; do
        (cd "$MONO" && exec env -i HOME="$REAL_HOME" USER="${USER:-}" LOGNAME="${LOGNAME:-}" PATH="$REAL_PATH" \
          TMPDIR="${TMPDIR:-/tmp}" LANG="${LANG:-en_US.UTF-8}" SHELL=/bin/bash SWARMERY_PORT=1 \
          "$REAL_CLAUDE" -p "$PNPM_TEST_PROMPT" --plugin-dir "$PLUGIN" --setting-sources project --strict-mcp-config \
          --no-session-persistence --allowedTools 'Bash(pnpm test *)' 'Bash(pnpm test)' --output-format stream-json --verbose \
          --max-turns 6 --max-budget-usd 1 --model "$MODEL" < /dev/null > "$OUT/case5$x.jsonl" 2> "$OUT/case5$x.err") &
        if [ "$x" = a ]; then pa=$!; else pb=$!; fi
      done
      sample_roots "$OUT/case5.csv" "$pa" "$pb"
      wait "$pa" "$pb" 2>/dev/null
      wait "$SPID" 2>/dev/null
      for x in a b; do
        echo "    session $x Bash calls:"
        jq -r 'select(.type == "assistant") | .message.content[]? | select(.type == "tool_use") | "      \(.name) \(.input.command // "")"' "$OUT/case5$x.jsonl" 2>/dev/null
        echo "      pnpm echoed: $(grep -oE '[>$] jest[^"\\]*' "$OUT/case5$x.jsonl" | head -2 | tr '\n' ' ')"
      done
      per_root "$OUT/case5.csv"
      read -r CW _ CR PR <<< "$(peaks "$OUT/case5.csv")"
      HOOK_B=$(( (NCPU - 2) / 4 )); [ "$HOOK_B" -lt 1 ] && HOOK_B=1
      lim=$((2 * HOOK_B))
      echo "    combined peak jest-workers $CW, combined peak RSS $CR MB (hook default B=$HOOK_B)"
      [ "$CW" -ge 1 ] && [ "$CW" -le "$lim" ] && ok "5: combined peak $CW ≤ 2 × hook default = $lim" || bad "5: combined peak $CW (want 1..$lim)"
      verdict 5-hook-only "$CW" "$lim" "$CR" "$([ "$CW" -ge 1 ] && [ "$CW" -le "$lim" ] && echo PASS || echo FAIL)" "plugin-dir, no daemon env"
      ;;
    8)
      echo "── case 8: hanging test, SWARMERY_CMD_TIMEOUT=60s ──"
      stop_daemon
      start_daemon timeout 1 SWARMERY_CMD_TIMEOUT=60s || { bad "8: daemon"; return; }
      DLABEL=timeout
      local n0 first="" last="" stopped=0 alive_after=0 dur
      n0=$(awk '$2 != "-"' "$D/spawns.log" | wc -l | tr -d ' ')
      code=$(card case8 'Run exactly this shell command once with the Bash tool (timeout 600000 ms), in the repository root, with no extra flags: pnpm run test:hang
Do not rerun it, do not run anything else, do not edit or commit any file. When it ends, quote verbatim every message mentioning "swarmery watchdog" that you received after it (hook output or additional context), or write NONE. Then end with: NO-OP: measurement run.')
      echo "    card: HTTP $code"
      wait_spawns "$n0" 1 || { bad "8: session never spawned"; return; }
      pid=$(printf '%s' "$PIDS" | awk '{print $1}')
      uuid=$(printf '%s' "$UUIDS" | awk '{print $1}')
      sample_roots "$OUT/case8.csv" "$pid"
      # Track the jest process of the hanging suite: first and last second seen.
      for _ in $(seq 1 300); do
        kill -0 "$pid" 2>/dev/null || break
        # shellcheck disable=SC2009
        if ps -axo command= | grep -F "$D/" | grep -q 'jest.hang.config'; then
          [ -z "$first" ] && first=$(date +%s)
          last=$(date +%s)
        elif [ -n "$first" ] && [ "$stopped" = 0 ]; then
          stopped=$(date +%s)
          sleep 3
          kill -0 "$pid" 2>/dev/null && alive_after=1
        fi
        sleep 1
      done
      wait_roots 300 "$pid"
      wait "$SPID" 2>/dev/null
      report_sessions case8
      dur=$(( ${last:-0} - ${first:-0} ))
      echo "    hang suite seen from $first to $last (${dur} s); claude alive after the stop: $alive_after"
      echo "    watchdog events: $(cat "$D/home/.swarmery/run/$uuid"/limit-events* 2>/dev/null | head -3 | tr '\n' ' ' | cut -c1-600)"
      echo "    daemon log: $(grep -i 'procbudget\|watchdog' "$D/daemon.log" | grep -v 'started' | tail -3 | tr '\n' ' ' | cut -c1-600)"
      msg=$(texts_matching "$uuid" 'swarmery watchdog stopped this command' | head -2)
      echo "    transcript: $(printf '%s' "$msg" | cut -c1-600)"
      [ -n "$first" ] && [ "$stopped" != 0 ] && [ "$dur" -le 71 ] && ok "8: the hanging command was stopped after ${dur} s (≤ 60 + 2 samples + 5 s grace + 2 s sampling)" || bad "8: hang suite ran ${dur} s (stopped=$stopped)"
      [ "$alive_after" = 1 ] && ok "8: the session kept running after the stop" || bad "8: the session did not survive the stop"
      [ -n "$msg" ] && ok "8: the transcript shows the limit message" || bad "8: no 'swarmery watchdog' message in the transcript"
      verdict 8-hang "-" "60s" "-" "$([ -n "$first" ] && [ "$stopped" != 0 ] && [ "$dur" -le 71 ] && [ "$alive_after" = 1 ] && [ -n "$msg" ] && echo PASS || echo FAIL)" "stopped after ${dur}s"
      ;;
    9)
      echo "── case 9: memory breach, SWARMERY_SESSION_MEM_MB=1024 ──"
      stop_daemon
      start_daemon mem 1 SWARMERY_SESSION_MEM_MB=1024 || { bad "9: daemon"; return; }
      DLABEL=mem
      # An untagged sibling in the same repo, started by this script: must survive.
      (cd "$D/repo" && exec env -u SWARMERY_RUN_SESSION node -e 'setInterval(() => {}, 1000)') &
      SIBLING=$!
      local n0 first="" gone=0 alive_after=0
      n0=$(awk '$2 != "-"' "$D/spawns.log" | wc -l | tr -d ' ')
      code=$(card case9 'Run exactly this shell command once with the Bash tool (timeout 600000 ms), in the repository root, with no extra flags: pnpm run test:mem
Do not rerun it, do not run anything else, do not edit or commit any file. When it ends, quote verbatim every message mentioning "swarmery watchdog" that you received after it (hook output or additional context), or write NONE. Then end with: NO-OP: measurement run.')
      echo "    card: HTTP $code; sibling pid $SIBLING"
      wait_spawns "$n0" 1 || { bad "9: session never spawned"; return; }
      pid=$(printf '%s' "$PIDS" | awk '{print $1}')
      uuid=$(printf '%s' "$UUIDS" | awk '{print $1}')
      sample_roots "$OUT/case9.csv" "$pid"
      for _ in $(seq 1 300); do
        kill -0 "$pid" 2>/dev/null || break
        # shellcheck disable=SC2009
        if ps -axo command= | grep -F "$D/" | grep -q 'jest.mem.config'; then
          [ -z "$first" ] && first=$(date +%s)
        elif [ -n "$first" ] && [ "$gone" = 0 ]; then
          gone=$(date +%s)
          sleep 3
          kill -0 "$pid" 2>/dev/null && alive_after=1
        fi
        sleep 1
      done
      wait_roots 300 "$pid"
      wait "$SPID" 2>/dev/null
      report_sessions case9
      read -r CW _ CR PR <<< "$(peaks "$OUT/case9.csv")"
      echo "    mem suite seen from $first, gone at $gone ($(( gone - ${first:-gone} )) s; the test holds 120 s); peak tree RSS $CR MB"
      echo "    watchdog events: $(cat "$D/home/.swarmery/run/$uuid"/limit-events* 2>/dev/null | head -3 | tr '\n' ' ' | cut -c1-600)"
      msg=$(texts_matching "$uuid" 'swarmery watchdog stopped this command' | head -2)
      echo "    transcript: $(printf '%s' "$msg" | cut -c1-600)"
      local sib=0
      kill -0 "$SIBLING" 2>/dev/null && sib=1
      echo "    untagged sibling $SIBLING alive after the stop: $sib"
      [ -n "$first" ] && [ "$gone" != 0 ] && [ $(( gone - first )) -lt 110 ] && ok "9: the 1.5 GB command was stopped after $(( gone - first )) s" || bad "9: the memory command was not stopped early"
      printf '%s' "$msg" | grep -qi 'mem' && ok "9: the transcript shows the memory message" || bad "9: no memory limit message in the transcript"
      [ "$sib" = 1 ] && ok "9: the untagged sibling survived" || bad "9: the untagged sibling is gone"
      verdict 9-mem "-" "1024MB" "$CR" "$([ -n "$first" ] && [ "$gone" != 0 ] && [ "$sib" = 1 ] && printf '%s' "$msg" | grep -qi mem && echo PASS || echo FAIL)" "sibling alive=$sib"
      kill "$SIBLING" 2>/dev/null
      SIBLING=""
      ;;
    smoke) # fixture + one daemon start, no model run
      stop_daemon
      start_daemon smoke 1 || { bad "smoke: daemon"; return; }
      DLABEL=smoke
      [ -n "$B" ] && ok "smoke: the daemon logged a worker budget ($B) and a memory budget (${MEMB:-off} MB)" || bad "smoke: no budget line"
      (cd "$D/repo" && pnpm turbo run typecheck lint --concurrency=1 > "$OUT/smoke-turbo.log" 2>&1) && ok "smoke: typecheck + lint pass in the clone" || bad "smoke: typecheck/lint failed: $(tail -5 "$OUT/smoke-turbo.log")"
      ;;
    *) echo "twbi: unknown case $c"; fail=$((fail + 1)) ;;
  esac
}

BASE_CW="-"
BASE_CR="-"
DLABEL=""
for c in $CASES; do
  run_case "$c"
done
stop_daemon

echo
echo "── verdicts ──"
column -t -s "$(printf '\t')" "$VERDICTS" 2>/dev/null || cat "$VERDICTS"
printf 'live-test-worker-budget-integration: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
