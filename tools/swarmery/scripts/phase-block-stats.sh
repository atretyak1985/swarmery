#!/usr/bin/env bash
# phase-block-stats.sh [--since <RFC3339>] <db> — how often phase runs stop, why,
# and what is left hanging, read from a swarmery store.
#
# READ-ONLY. The store is opened with `sqlite3 -readonly` on a `mode=ro` URI, so
# neither the CLI nor SQLite can write to it: safe against the live
# ~/.swarmery/swarmery.db while the daemon runs. Never point `swarmery backup` at
# the live store instead — it migrates the source DB.
#
# What it prints (the plan's baseline, phase-block-resolution README):
#   runs / blocked        phase_actuals rows (one per phase run) since --since, and
#                         the share stamped run_state='blocked', with their cost
#                         and a per-month breakdown;
#   stop decisions        phase_decisions source='stop' since --since, by trigger:
#                         guard_json $.stop.trigger, or "(guard)" for a decision the
#                         run's guard check raised with no agent stop block;
#   phases with >=2 stops phases with two or more of those decisions, and phases
#                         with two or more blocked runs;
#   stale blocked         epic_phases still run_state='blocked' although merged or
#                         fully ticked (current state, not filtered by --since);
#   without a decision    blocked runs no stop decision answers: none of the
#                         phase's stop decisions was created by the run's end
#                         (computed_at + 15 min) and still open at its start
#                         (computed_at - duration_s - 60 s). The README's baseline
#                         figure — blocked runs in phases with no stop decision at
#                         all — is printed beside it.
#
# --since defaults to the beginning of time. Exit 2 on a usage error or an
# unreadable store.
set -euo pipefail

usage() {
  echo "usage: $0 [--since <RFC3339, e.g. 2026-09-24T00:00:00Z>] <path-to-swarmery.db>" >&2
  exit 2
}

since="1970-01-01T00:00:00Z"
db=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --since)
      [ "$#" -ge 2 ] || usage
      since="$2"
      shift 2
      ;;
    --since=*)
      since="${1#--since=}"
      shift
      ;;
    -h | --help) usage ;;
    -*)
      echo "phase-block-stats: unknown flag: $1" >&2
      usage
      ;;
    *)
      [ -z "$db" ] || usage
      db="$1"
      shift
      ;;
  esac
done
[ -n "$db" ] || usage

# The value reaches SQL as a bound parameter; the shape check only turns a typo
# into a usage error instead of an empty report.
if ! [[ "$since" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}([T\ ][0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?(Z|[+-][0-9]{2}:[0-9]{2})?)?$ ]]; then
  echo "phase-block-stats: --since is not an RFC3339 timestamp: $since" >&2
  exit 2
fi

command -v sqlite3 >/dev/null 2>&1 || {
  echo "phase-block-stats: sqlite3 is not on PATH" >&2
  exit 2
}
if [ ! -f "$db" ]; then
  echo "phase-block-stats: no such file: $db" >&2
  exit 2
fi

# file: URI of the absolute path, with the characters a URI gives meaning to
# escaped, so a path holding ?, # or % still opens the file it names.
abs="$(cd "$(dirname "$db")" && pwd -P)/$(basename "$db")"
uri_path="${abs//%/%25}"
uri_path="${uri_path//\?/%3f}"
uri_path="${uri_path//#/%23}"
uri="file:${uri_path}?mode=ro"

# A single-quoted SQL literal of $since for the .parameter line (the shape check
# above already rules out quotes; this keeps the line well-formed regardless).
since_lit="'${since//\'/\'\'}'"

sqlite3 -readonly -bail -batch "$uri" <<SQL
.parameter init
.parameter set :since "$since_lit"
.mode list
.separator ""
.headers off

CREATE TEMP TABLE runs AS
  SELECT a.phase_id, a.run_state, a.cost_usd, a.computed_at, a.duration_s
  FROM phase_actuals a
  WHERE julianday(a.computed_at) >= julianday(:since);

CREATE TEMP TABLE stops AS
  SELECT d.phase_id, d.created_at, d.decided_at,
         COALESCE(NULLIF(json_extract(CASE WHEN json_valid(d.guard_json) THEN d.guard_json ELSE '{}' END, '\$.stop.trigger'), ''), '(guard)') AS trigger
  FROM phase_decisions d
  WHERE d.source = 'stop'
    AND julianday(d.created_at) >= julianday(:since);

SELECT printf('phase-block-stats  since=%s', :since);
SELECT '';
SELECT printf('%-44s %d', 'runs', COUNT(*)) FROM runs;
SELECT printf('%-44s %d (%.1f%%)', 'blocked runs',
              COALESCE(SUM(run_state = 'blocked'), 0),
              CASE WHEN COUNT(*) = 0 THEN 0.0 ELSE 100.0 * SUM(run_state = 'blocked') / COUNT(*) END)
  FROM runs;
SELECT printf('%-44s \$%.2f of \$%.2f', 'blocked cost',
              COALESCE(SUM(CASE WHEN run_state = 'blocked' THEN cost_usd END), 0),
              COALESCE(SUM(cost_usd), 0))
  FROM runs;
SELECT 'blocked by month:';
SELECT printf('  %-42s %d of %d (%.1f%%)', strftime('%Y-%m', computed_at),
              SUM(run_state = 'blocked'), COUNT(*), 100.0 * SUM(run_state = 'blocked') / COUNT(*))
  FROM runs GROUP BY strftime('%Y-%m', computed_at) ORDER BY 1;
SELECT '';
SELECT printf('%-44s %d', 'stop decisions', COUNT(*)) FROM stops;
SELECT printf('  %-42s %d', trigger, COUNT(*)) FROM stops GROUP BY trigger ORDER BY COUNT(*) DESC, trigger;
SELECT printf('%-44s %d', 'phases with >=2 stop decisions', COUNT(*))
  FROM (SELECT phase_id FROM stops WHERE phase_id IS NOT NULL GROUP BY phase_id HAVING COUNT(*) >= 2);
SELECT printf('%-44s %d', 'phases with >=2 blocked runs', COUNT(*))
  FROM (SELECT phase_id FROM runs WHERE run_state = 'blocked' GROUP BY phase_id HAVING COUNT(*) >= 2);
SELECT '';
SELECT printf('%-44s %d', 'blocked runs without a decision', COUNT(*))
  FROM runs r
  WHERE r.run_state = 'blocked'
    AND NOT EXISTS (
      SELECT 1 FROM phase_decisions d
      WHERE d.source = 'stop' AND d.phase_id = r.phase_id
        AND julianday(d.created_at) <= julianday(r.computed_at) + 15.0 / 1440
        AND (COALESCE(d.decided_at, '') = ''
             OR julianday(d.decided_at) >= julianday(r.computed_at) - (COALESCE(r.duration_s, 0) + 60) / 86400.0));
SELECT printf('%-44s %d', 'blocked runs in phases with no stop decision', COUNT(*))
  FROM runs r
  WHERE r.run_state = 'blocked'
    AND NOT EXISTS (SELECT 1 FROM phase_decisions d WHERE d.source = 'stop' AND d.phase_id = r.phase_id);
SELECT '';
SELECT printf('%-44s %d', 'phases blocked now', COUNT(*)) FROM epic_phases WHERE run_state = 'blocked';
SELECT printf('%-44s %d (merged %d, all criteria ticked %d)', 'stale blocked phases',
              COUNT(*),
              COALESCE(SUM(landing_state = 'merged'), 0),
              COALESCE(SUM(checkboxes_total > 0 AND checkboxes_done >= checkboxes_total), 0))
  FROM epic_phases
  WHERE run_state = 'blocked'
    AND (landing_state = 'merged' OR (checkboxes_total > 0 AND checkboxes_done >= checkboxes_total));
SQL
