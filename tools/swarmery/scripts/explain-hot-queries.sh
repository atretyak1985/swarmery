#!/usr/bin/env bash
# explain-hot-queries.sh — EXPLAIN QUERY PLAN for the daemon's hot SQL
# statements against a swarmery DB, and fail on a full scan of a table each
# statement must seek.
#
# Usage: explain-hot-queries.sh <db-path>
#
# The statements are the ones that held the daemon's sqlite samples in the
# N = 8 loadsim profile (daemon-cpu-under-load phase 2), copied from their
# owners; each line below names the owner. `?` parameters stay unbound (NULL):
# EXPLAIN plans without running the statement.
#
# A statement FAILS when its plan has `SCAN <x>` for any <x> on its forbidden
# list (table names and the aliases the statement gives them). `events` and
# `file_changes` are forbidden for every statement: the two largest tables.
#
# Read-only: opens the DB with `sqlite3 -readonly`. A WAL-mode copy made with
# `.backup` or `cp` has no -shm file and cannot be opened read-only that way;
# the script then falls back to `immutable=1`, which is ONLY safe on a copy
# nobody writes — point it at a loadsim scratch copy, never at a live store.
# Bash 3.2-compatible (macOS). Exit: 0 every plan seeks, 1 a forbidden SCAN,
# 2 usage / unreadable DB.

set -euo pipefail

if [ $# -ne 1 ]; then
  echo "usage: explain-hot-queries.sh <db-path>" >&2
  exit 2
fi
db="$1"
[ -f "$db" ] || { echo "explain-hot-queries: no such file: $db" >&2; exit 2; }
command -v sqlite3 >/dev/null 2>&1 || { echo "explain-hot-queries: sqlite3 not found" >&2; exit 2; }

if sqlite3 -readonly "$db" "SELECT 1;" >/dev/null 2>&1; then
  plan() { sqlite3 -readonly "$db" "EXPLAIN QUERY PLAN $1"; }
elif sqlite3 "file:${db}?immutable=1" "SELECT 1;" >/dev/null 2>&1; then
  echo "note: $db opened with immutable=1 (a WAL copy without -shm) — use a copy, not a live store" >&2
  plan() { sqlite3 "file:${db}?immutable=1" "EXPLAIN QUERY PLAN $1"; }
else
  echo "explain-hot-queries: cannot open $db read-only" >&2
  exit 2
fi

# name|forbidden scans (space-separated)|statement — one per line.
statements() {
  cat <<'SQL'
ledger.ByKeyLatest (internal/runcore/ledger.go; phaserun, per run)|session_reservations|SELECT id, slot_key, session_uuid, kind, workers, mem_mb, budget_workers, budget_mem_mb, cmd_timeout_s, requested_workers, requested_mem_mb, share_source, counts_cap, admitted_at FROM session_reservations WHERE slot_key = ? AND kind = ? ORDER BY id DESC LIMIT 1
ledger.LatestByKeys (internal/runcore/ledger.go; api planPhaseGrants, once per plan)|session_reservations|SELECT id, slot_key, session_uuid, kind, workers, mem_mb, budget_workers, budget_mem_mb, cmd_timeout_s, requested_workers, requested_mem_mb, share_source, counts_cap, admitted_at FROM session_reservations WHERE kind = ? AND slot_key IN (?, ?, ?) ORDER BY id DESC
epicPhases decision subqueries (internal/phasegate ReviewDecisionSQL + TDDDecisionSQL, per phase row)|d phase_decisions|SELECT e.id, COALESCE((SELECT d.decision_id FROM phase_decisions d WHERE d.phase_id = e.id AND d.source = 'review' ORDER BY d.seq DESC LIMIT 1), ''), COALESCE((SELECT d.decision_id FROM phase_decisions d WHERE d.phase_id = e.id AND d.source = 'stop' AND d.guard_json LIKE '%"tdd":true%' ORDER BY d.seq DESC LIMIT 1), '') FROM epic_phases e WHERE e.workspace_task_id = ? ORDER BY e.seq, e.id
api.phaseSurprises (internal/api/epics_surprise.go phaseSurprisesQuery, per task)|s phase_surprise|SELECT phase_id, session_uuid FROM phase_surprise s WHERE (s.phase_id, s.session_uuid) IN (SELECT e.id, e.run_session_uuid FROM epic_phases e WHERE e.workspace_task_id = ?)
sysscan.lintUnusedMCPServers (internal/sysscan/lint.go unusedMCPCallsQuery, per lint tick)|e s|SELECT DISTINCT e.tool_name, s.project_id FROM events e JOIN sessions s ON s.id = e.session_id WHERE e.tool_name >= 'mcp__' AND e.tool_name < 'mcp_`' AND e.ts > date('now','-30 day')
SQL
}

fail=0
while IFS='|' read -r name forbidden sql; do
  [ -n "$name" ] || continue
  echo "== $name"
  out="$(plan "$sql")"
  echo "$out"
  for x in $forbidden events file_changes; do
    # `SCAN x` alone or followed by a space (`SCAN x USING …`); never a prefix
    # of a longer name.
    if printf '%s\n' "$out" | grep -Eq "SCAN ${x}( |\$)"; then
      echo "FAIL: $name scans $x" >&2
      fail=1
    fi
  done
done <<EOF
$(statements)
EOF

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "explain-hot-queries: OK — no forbidden SCAN in $(statements | grep -c '|') statement(s)" >&2
