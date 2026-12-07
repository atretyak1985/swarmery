#!/usr/bin/env bash
# live-phase-block.sh — the phase-block live check on a scratch dev daemon.
#
#   live-phase-block.sh up      start the daemon, onboard the fixture project,
#                               register the fixture plan, run its phase and
#                               wait for the stop; prints the URL to open
#   live-phase-block.sh status  the phase row, its state block and its decisions
#   live-phase-block.sh check   assert what the two clicks must have done
#   live-phase-block.sh answer <option> | land
#                               send what those two clicks send, for a run where
#                               nobody can unlock the dashboard to click
#   live-phase-block.sh down    stop the daemon and remove the scratch dir
#
# The fixture is tools/swarmery/testdata/fixtures/plans/operator-criterion/: a
# one-phase plan whose second criterion is the operator's but carries no
# [MANUAL] marker. Between `up` and `check` the operator (or a browser driver)
# opens the printed URL and, on that page, clicks «Передати мені ці пункти»
# once and then «Запушити й відкрити PR» once.
#
# NOTHING here touches the operator's daemon, store or workspace: the dev daemon
# runs with its own HOME, store (--db), workspace root, projects root, onboarding
# root and port (default 7791, never 7777), from `env -i`, so none of the calling
# shell's SWARMERY_* knobs (route env, decide URL, run-session tag) leak in. It
# spawns no model: SWARMERY_CLAUDE_BIN is the fixture's stub-claude.sh, which
# does the phase's work and ends with a criterion-impossible `kind: stop`. The
# project's origin reads as a github.com URL so the daemon picks its GitHub
# provider; remote.origin.pushurl is a local bare repo and the fixture's
# stub-gh.sh, first on the daemon's PATH, answers the provider's gh calls.
#
# Env: LIVE_PHASE_BLOCK_DIR (scratch dir; default $TMPDIR/swarmery-live-phase-block),
#      LIVE_PHASE_BLOCK_PORT (default 7791), SWARMERY_BIN (default: the
#      checkout's tools/swarmery/swarmery — `make build` first).
# Needs: git, jq, curl, sqlite3.
#
# The backticks in the criterion text are literal markdown (SC2016); ok/bad in
# check always return 0, so `cond && ok … || bad …` is a safe if-else (SC2015).
# shellcheck disable=SC2015,SC2016
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TOOLS="$(cd "$SCRIPT_DIR/.." && pwd)"
FIXTURE="$TOOLS/testdata/fixtures/plans/operator-criterion"
SLUG="operator-criterion"
PHASE_DOC="phase-1-operator-criterion.md"
OPERATOR_CRITERION='The operator reads `NOTES.md` on the dashboard and confirms the wording.'

tmp_root="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
S="${LIVE_PHASE_BLOCK_DIR:-$tmp_root/swarmery-live-phase-block}"
PORT="${LIVE_PHASE_BLOCK_PORT:-7791}"
BIN="${SWARMERY_BIN:-$TOOLS/swarmery}"
API="http://127.0.0.1:$PORT"

die() {
  printf 'live-phase-block: %s\n' "$*" >&2
  exit 1
}
say() { printf '%s\n' "$*"; }

[ "$PORT" != "7777" ] || die "port 7777 is the operator's daemon — pick another LIVE_PHASE_BLOCK_PORT"
for tool in git jq curl sqlite3; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is not on PATH"
done

# The dev daemon's environment, and the one `swarmery api` signs writes with
# (its link token lives under this HOME).
dev_env() {
  env -i \
    HOME="$S/home" \
    PATH="$S/bin:/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:/usr/local/bin" \
    TMPDIR="$tmp_root" USER="${USER:-live}" LANG=en_US.UTF-8 \
    SWARMERY_PORT="$PORT" \
    SWARMERY_SPAWN_PATH="$S/bin" \
    SWARMERY_CLAUDE_BIN="$S/bin/claude" \
    SWARMERY_PROJECTS_ROOTS="$S/home/.claude/projects" \
    SWARMERY_WORKSPACE_ROOT="$S/ws" \
    AGENT_WORKSPACE_ROOT="$S/ws" \
    SWARMERY_ONBOARD_ROOTS="$S/projects" \
    SWARMERY_PREFLIGHT_TTL=0 \
    SWARMERY_TRAJJUDGE_CAP=0 \
    SWARMERY_WTJANITOR=0 \
    STUB_CLAUDE_LOG="$S/claude.log" \
    STUB_GH_LOG="$S/gh.log" \
    STUB_GH_STATE="$S/gh-state" \
    "$@"
}

# daemon_pid — the pid listening on $PORT whose command line names THIS scratch
# store; nothing else is ever signalled.
daemon_pid() {
  local pid
  for pid in $(lsof -tiTCP:"$PORT" -sTCP:LISTEN 2>/dev/null); do
    if ps -o command= -p "$pid" 2>/dev/null | grep -qF -- "--db $S/swarmery.db"; then
      echo "$pid"
      return 0
    fi
  done
  return 1
}

get() { curl -fsS --max-time 20 "$API$1"; }
post() {
  local path="$1" body="${2:-}"
  if [ -n "$body" ]; then
    dev_env "$BIN" api POST "$path" --data "$body" --port "$PORT" --timeout 60s
  else
    dev_env "$BIN" api POST "$path" --port "$PORT" --timeout 60s
  fi
}

# phase_json — the fixture phase's row from GET /api/epics, with the plan's ids.
phase_json() {
  local pid
  pid="$(get /api/projects | jq -r --arg p "$S/projects/$SLUG" '[.[] | select(.path == $p)][0].id // empty')"
  [ -n "$pid" ] || return 1
  get "/api/epics?projectId=$pid" | jq -c --arg d "$PHASE_DOC" \
    '[.[]? as $e | $e.phases[]? | select((.docRelPath // .docPath // "") | endswith($d))
      | . + {taskId: $e.taskId, externalId: $e.externalId}][0] // empty'
}

wait_for() { # wait_for <seconds> <description> <command…>
  local secs="$1" what="$2"
  shift 2
  local i
  for ((i = 0; i < secs; i++)); do
    if "$@" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  die "timed out after ${secs}s waiting for $what"
}

phase_has() { phase_json | jq -e "$1" >/dev/null; }

up() {
  [ -x "$BIN" ] || die "no daemon binary at $BIN — run make -C $TOOLS build, or set SWARMERY_BIN"
  [ ! -e "$S" ] || die "$S exists — run '$0 down' first"
  if curl -fsS --max-time 2 "$API/api/health" >/dev/null 2>&1; then
    die "something already answers on $API"
  fi

  mkdir -p "$S/home/.claude/projects" "$S/bin" "$S/ws" "$S/projects" "$S/gh-state"
  S="$(cd "$S" && pwd -P)"
  cp "$FIXTURE/stub-claude.sh" "$S/bin/claude"
  cp "$FIXTURE/stub-gh.sh" "$S/bin/gh"
  chmod +x "$S/bin/claude" "$S/bin/gh"
  printf '[user]\n\tname = live-check\n\temail = live-check@localhost\n[init]\n\tdefaultBranch = main\n' >"$S/home/.gitconfig"

  # The project: one commit on main, a bare repo to push to, and an origin that
  # reads as github.com (fetch URL) but pushes to the bare repo (pushurl). The
  # remote-tracking refs are set locally, so nothing ever fetches from github.com.
  local proj="$S/projects/$SLUG"
  mkdir -p "$proj"
  printf '# operator-criterion\n\nA scratch project for the phase-block live check.\n' >"$proj/README.md"
  git -C "$proj" init -q -b main
  git -C "$proj" add README.md
  git -C "$proj" -c user.name=live-check -c user.email=live-check@localhost commit -q -m "chore: scratch project"
  git init -q --bare "$S/remote.git"
  git -C "$proj" remote add origin "https://github.com/swarmery-live/$SLUG.git"
  git -C "$proj" config remote.origin.pushurl "$S/remote.git"
  git -C "$proj" push -q origin main
  git -C "$proj" update-ref refs/remotes/origin/main main
  git -C "$proj" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main

  say "→ starting the dev daemon on $API (log: $S/daemon.log)"
  (cd "$S" && dev_env nohup "$BIN" serve --port "$PORT" --db "$S/swarmery.db" >"$S/daemon.log" 2>&1 &)
  wait_for 60 "the dev daemon to answer" get /api/health
  # The pid of the process that listens — $! would be the wrapper subshell.
  daemon_pid >"$S/daemon.pid" || die "the dev daemon answers but no listener on $PORT serves $S/swarmery.db"

  post /api/projects/onboard "$(jq -nc --arg s "$SLUG" --arg p "$proj" '{slug: $s, path: $p, packs: []}')" >/dev/null
  [ -f "$proj/.claude/project.json" ] || die "onboarding wrote no $proj/.claude/project.json"
  git -C "$proj" add .claude 2>/dev/null || true
  git -C "$proj" -c user.name=live-check -c user.email=live-check@localhost commit -q -m "chore: onboard" 2>/dev/null || true
  git -C "$proj" push -q origin main
  git -C "$proj" update-ref refs/remotes/origin/main main

  local plan_dir
  plan_dir="$S/ws/$SLUG/workspace/working/$(date +%Y/%m/%d)/$SLUG/plan"
  mkdir -p "$plan_dir"
  cp "$FIXTURE/README.md" "$FIXTURE/manifest.json" "$FIXTURE/$PHASE_DOC" "$plan_dir/"
  # The task card beside plan/ (agent-work.sh init writes one; the scan warns without it).
  printf '# %s\n\nScratch task for the phase-block live check (scripts/live-phase-block.sh).\n' "$SLUG" \
    >"$(dirname "$plan_dir")/README.md"
  printf '%s\n' "$plan_dir" >"$S/plan-dir"
  say "→ plan written to $plan_dir; waiting for the scan"
  wait_for 120 "the plan scan to index the phase" phase_has '.id and .taskId'

  local ph task phase
  ph="$(phase_json)"
  task="$(jq -r .taskId <<<"$ph")"
  phase="$(jq -r .id <<<"$ph")"
  printf '%s %s\n' "$task" "$phase" >"$S/ids"
  say "→ running phase $phase of plan $task"
  post "/api/epics/$task/phases/$phase/run" >/dev/null
  wait_for 300 "the run to settle blocked" phase_has '.runState == "blocked"'
  wait_for 60 "the stop decision" decision_open

  status
  say ""
  say "Open:  $API/plans/$(jq -r '.externalId // .taskId' <<<"$ph")/phase/1"
  say "Click «Передати мені ці пункти» once, then «Запушити й відкрити PR» once, on that page."
  say "Then:  $0 check"
}

decision_open() {
  local task
  task="$(cut -d' ' -f1 "$S/ids")"
  get "/api/epics/$task/decisions" | jq -e '[.decisions[]? | select(.source == "stop" and (.status == "undecided" or .status == "recommended"))] | length > 0'
}

status() {
  [ -f "$S/ids" ] || die "no run recorded under $S — run '$0 up' first"
  local task phase
  read -r task phase <"$S/ids"
  say "── phase row"
  phase_json | jq '{id, seq, runState, runBranch, landing: .landing.state, prUrl: .landing.prUrl, checkboxesDone, checkboxesTotal}'
  say "── state block"
  get "/api/epics/$task/phases/$phase/state" | jq '{primary: (.next // .primary), blockers: [.blockers[]? | {code, action: (.action.id // .next.id // null)}]}' 2>/dev/null ||
    get "/api/epics/$task/phases/$phase/state"
  say "── stop decisions"
  sqlite3 -readonly "file:$S/swarmery.db?mode=ro" \
    "SELECT decision_id, status, COALESCE(answer,''), json_extract(guard_json,'\$.stop.trigger'),
            option_ids_json, json_extract(guard_json,'\$.stop.criteria')
       FROM phase_decisions WHERE source = 'stop' ORDER BY id"
}

check() {
  [ -f "$S/ids" ] || die "no run recorded under $S — run '$0 up' first"
  local task phase plan_dir doc ph fails=0 branch
  read -r task phase <"$S/ids"
  plan_dir="$(cat "$S/plan-dir")"
  doc="$plan_dir/$PHASE_DOC"
  ph="$(phase_json)"
  branch="$(jq -r '.runBranch // empty' <<<"$ph")"

  ok() { say "  ✓ $*"; }
  bad() {
    say "  ✗ $*"
    fails=$((fails + 1))
  }

  grep -qF -- "- [x] \`NOTES.md\` exists at the repo root" "$doc" && ok "the run ticked its criterion" || bad "the executable criterion is not ticked in $doc"
  grep -qF -- "[MANUAL] $OPERATOR_CRITERION" "$doc" && ok "hand-over marked the operator's criterion [MANUAL]" || bad "the operator's criterion is not [MANUAL] in $doc"
  grep -qE -- '^- \*\*D-[0-9]+\*\* \(stop: criterion-impossible\).*→ hand-over' "$doc" && ok "the doc records the hand-over as a D-n line" || bad "no hand-over D-n line in $doc"
  [ -n "$branch" ] && git --git-dir="$S/remote.git" rev-parse -q --verify "refs/heads/$branch" >/dev/null &&
    ok "the run branch $branch is on the bare remote" || bad "the run branch '${branch:-?}' is not on the bare remote"
  grep -q 'pr create --head' "$S/gh.log" 2>/dev/null && ok "the daemon opened the PR through gh" || bad "no 'gh pr create' in $S/gh.log"
  [ "$(jq -r '.landing.prUrl // empty' <<<"$ph")" = "https://github.com/swarmery-live/$SLUG/pull/1" ] &&
    ok "the phase records the PR URL" || bad "the phase records no PR URL ($(jq -c '.landing' <<<"$ph"))"
  [ "$(jq -r '.landing.state // empty' <<<"$ph")" = "pr_open" ] && ok "landing state is pr_open" || bad "landing state is $(jq -r '.landing.state' <<<"$ph"), want pr_open"
  if [ "$fails" -eq 0 ]; then
    say "LIVE-PHASE-BLOCK PASS"
  else
    say "LIVE-PHASE-BLOCK FAIL ($fails)"
    return 1
  fi
}

# answer <option> — the request «Only answer» sends for the open stop decision
# (POST …/decisions/{D-n} {option}); for an unattended run of the check, where no
# one can unlock the dashboard to click.
answer() {
  local option="${1:-}" task phase did
  [ -n "$option" ] || die "usage: $0 answer <option id, e.g. hand-over>"
  read -r task phase <"$S/ids"
  did="$(sqlite3 -readonly "file:$S/swarmery.db?mode=ro" \
    "SELECT decision_id FROM phase_decisions WHERE source='stop' AND status <> 'decided' ORDER BY id DESC LIMIT 1")"
  [ -n "$did" ] || die "no open stop decision"
  say "→ POST /api/epics/$task/phases/$phase/decisions/$did {option: $option}"
  post "/api/epics/$task/phases/$phase/decisions/$did" "$(jq -nc --arg o "$option" '{option: $o}')" | jq -c '{decisionId: (.decisionId // .decision.decisionId), status: (.status // .decision.status), answer: (.answer // .decision.answer)}'
}

# land — the request «Запушити й відкрити PR» sends (POST …/land {action: "pr"}).
land() {
  local task phase
  read -r task phase <"$S/ids"
  say "→ POST /api/epics/$task/phases/$phase/land {action: pr}"
  post "/api/epics/$task/phases/$phase/land" '{"action":"pr"}' | jq -c '.'
}

down() {
  local pid=""
  [ -d "$S" ] && S="$(cd "$S" && pwd -P)"
  pid="$(daemon_pid || true)"
  if [ -n "$pid" ]; then
    if kill -0 "$pid" 2>/dev/null; then
      kill "$pid"
      for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 "$pid" 2>/dev/null || break; sleep 1; done
      kill -9 "$pid" 2>/dev/null || true
    fi
  fi
  case "$S" in
    */swarmery-live-phase-block* | "${LIVE_PHASE_BLOCK_DIR:-/nonexistent}") rm -rf "$S" ;;
    *) die "refusing to remove $S" ;;
  esac
  say "→ stopped and removed $S"
}

case "${1:-}" in
  up) up ;;
  status) status ;;
  check) check ;;
  answer) answer "${2:-}" ;;
  land) land ;;
  down) down ;;
  *)
    sed -n '2,11p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' >&2
    exit 2
    ;;
esac
