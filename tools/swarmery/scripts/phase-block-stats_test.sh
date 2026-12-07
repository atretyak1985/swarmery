#!/usr/bin/env bash
# Behavioral test for phase-block-stats.sh: builds a tiny store with only the
# columns the script reads (phase_actuals, phase_decisions, epic_phases), runs
# the script over it and asserts every figure, the --since filter, and that the
# store is opened read-only and never changes.
#
# Framework-free, like scripts/tests/*.test.sh.
# Run: bash tools/swarmery/scripts/phase-block-stats_test.sh   (VERBOSE=1 lists passing cases)
#
# ok/bad always return 0, so `cond && ok … || bad …` is a safe if-then-else here
# (SC2015); the '$' in the expected cost lines is literal (SC2016).
# shellcheck disable=SC2015,SC2016
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT="$HERE/phase-block-stats.sh"

pass=0
fail=0
TMP="$(mktemp -d "${TMPDIR:-/tmp}/phase-block-stats-test.XXXXXX")"
trap 'chmod -R u+w "$TMP" 2>/dev/null; rm -rf "$TMP"' EXIT

ok() {
  pass=$((pass + 1))
  if [ -n "${VERBOSE:-}" ]; then printf '  ✓ %s\n' "$1"; fi
}
bad() {
  fail=$((fail + 1))
  printf '  ✗ %s\n' "$1"
}

# has <name> <output> <exact line> — the output carries the line verbatim
# (after squeezing the label padding to one space).
has() {
  local name="$1" out="$2" want="$3"
  if printf '%s\n' "$out" | sed -E 's/  +/ /g; s/^ //' | grep -qxF -- "$want"; then
    ok "$name"
  else
    bad "$name — want line: $want"
    printf '%s\n' "$out" | sed 's/^/      | /'
  fi
}

hash_of() {
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | awk '{print $1}'; else sha256sum "$1" | awk '{print $1}'; fi
}

command -v sqlite3 >/dev/null 2>&1 || {
  echo "phase-block-stats_test: sqlite3 is not on PATH" >&2
  exit 1
}

# A directory name with a space and a '#' proves the file: URI escaping.
mkdir -p "$TMP/store #1"
DB="$TMP/store #1/swarmery.db"

sqlite3 "$DB" <<'SQL'
CREATE TABLE phase_actuals (
  id INTEGER PRIMARY KEY, phase_id INTEGER NOT NULL, session_uuid TEXT NOT NULL,
  run_state TEXT NOT NULL DEFAULT '', cost_usd REAL, duration_s INTEGER,
  computed_at TEXT NOT NULL, UNIQUE (session_uuid));
CREATE TABLE phase_decisions (
  id INTEGER PRIMARY KEY, phase_id INTEGER, decision_id TEXT NOT NULL,
  source TEXT NOT NULL, created_at TEXT NOT NULL, decided_at TEXT,
  guard_json TEXT NOT NULL DEFAULT '{}');
CREATE TABLE epic_phases (
  id INTEGER PRIMARY KEY, run_state TEXT NOT NULL DEFAULT 'idle',
  landing_state TEXT NOT NULL DEFAULT 'none',
  checkboxes_total INTEGER NOT NULL DEFAULT 0, checkboxes_done INTEGER NOT NULL DEFAULT 0);

-- Runs. p1: two blocked runs, each answered by a stop decision open across it.
-- p2: a blocked run in a phase with no stop decision at all. p3: a done run and a
-- blocked run whose phase has only an older, already answered decision. p4: a
-- done run before the --since window.
INSERT INTO phase_actuals (phase_id, session_uuid, run_state, cost_usd, duration_s, computed_at) VALUES
  (1, 's1', 'blocked', 1.0, 100, '2026-10-01T10:00:00Z'),
  (1, 's2', 'blocked', 2.0, 100, '2026-10-02T10:00:00Z'),
  (2, 's3', 'blocked', 3.0,  60, '2026-11-05T12:00:00Z'),
  (3, 's4', 'done',    4.0, 300, '2026-11-06T12:00:00Z'),
  (3, 's5', 'blocked', 0.5,  50, '2026-12-01T08:00:00Z'),
  (4, 's6', 'done',   10.0, 300, '2026-08-01T12:00:00Z');

-- Decisions. d1: a guard-raised stop (no agent block) created just after s1.
-- d2: an agent stop created a minute before s2 settled, still open. d3: an old
-- protected-path stop answered long before s5. d4: an interview decision, never
-- counted. d5: a stop with unreadable guard_json before the --since window.
INSERT INTO phase_decisions (phase_id, decision_id, source, created_at, decided_at, guard_json) VALUES
  (1, 'D-1', 'stop',      '2026-10-01T10:00:30Z', '2026-10-01T10:30:00Z', '{"hasGuard":true,"protectedChanged":["a.go"]}'),
  (1, 'D-2', 'stop',      '2026-10-02T09:59:00Z', NULL,                   '{"hasGuard":true,"stop":{"trigger":"criterion-impossible"}}'),
  (3, 'D-3', 'stop',      '2026-11-01T00:00:00Z', '2026-11-01T01:00:00Z', '{"stop":{"trigger":"protected-path"}}'),
  (1, 'D-4', 'interview', '2026-10-01T09:00:00Z', NULL,                   '{}'),
  (5, 'D-5', 'stop',      '2026-07-01T00:00:00Z', NULL,                   'not json');

-- Phases now. 10: blocked + merged. 11: blocked, all ticked. 12: blocked with an
-- open criterion. 13: done + merged. 14: blocked with no criteria.
INSERT INTO epic_phases (id, run_state, landing_state, checkboxes_total, checkboxes_done) VALUES
  (10, 'blocked', 'merged', 5, 3),
  (11, 'blocked', 'none',   4, 4),
  (12, 'blocked', 'none',   4, 2),
  (13, 'done',    'merged', 4, 4),
  (14, 'blocked', 'none',   0, 0);
SQL

before="$(hash_of "$DB")"
# The store is made read-only on disk: a script that tried to write would fail.
chmod 0444 "$DB"
chmod 0555 "$TMP/store #1"

# --- all time -----------------------------------------------------------------
out="$(bash "$SCRIPT" "$DB" 2>&1)"
rc=$?
[ "$rc" -eq 0 ] && ok "all time: exit 0" || bad "all time: exit $rc — $out"
has "all time: since"                 "$out" "phase-block-stats since=1970-01-01T00:00:00Z"
has "all time: runs"                  "$out" "runs 6"
has "all time: blocked share"         "$out" "blocked runs 4 (66.7%)"
has "all time: blocked cost"          "$out" 'blocked cost $6.50 of $20.50'
has "all time: month 2026-08"         "$out" "2026-08 0 of 1 (0.0%)"
has "all time: month 2026-10"         "$out" "2026-10 2 of 2 (100.0%)"
has "all time: month 2026-11"         "$out" "2026-11 1 of 2 (50.0%)"
has "all time: month 2026-12"         "$out" "2026-12 1 of 1 (100.0%)"
has "all time: stop decisions"        "$out" "stop decisions 4"
has "all time: guard stops"           "$out" "(guard) 2"
has "all time: criterion-impossible"  "$out" "criterion-impossible 1"
has "all time: protected-path"        "$out" "protected-path 1"
has "all time: phases >=2 stops"      "$out" "phases with >=2 stop decisions 1"
has "all time: phases >=2 blocked"    "$out" "phases with >=2 blocked runs 1"
has "all time: without a decision"    "$out" "blocked runs without a decision 2"
has "all time: no-decision phases"    "$out" "blocked runs in phases with no stop decision 1"
has "all time: blocked now"           "$out" "phases blocked now 4"
has "all time: stale blocked"         "$out" "stale blocked phases 2 (merged 1, all criteria ticked 1)"

# --- --since ------------------------------------------------------------------
out="$(bash "$SCRIPT" --since 2026-09-24T00:00:00Z "$DB" 2>&1)"
has "since sep: runs"                 "$out" "runs 5"
has "since sep: blocked share"        "$out" "blocked runs 4 (80.0%)"
has "since sep: blocked cost"         "$out" 'blocked cost $6.50 of $10.50'
has "since sep: stop decisions"       "$out" "stop decisions 3"
has "since sep: guard stops"          "$out" "(guard) 1"
if printf '%s\n' "$out" | grep -q '2026-08'; then bad "since sep: 2026-08 month filtered out"; else ok "since sep: 2026-08 month filtered out"; fi
has "since sep: stale is current"     "$out" "stale blocked phases 2 (merged 1, all criteria ticked 1)"

out="$(bash "$SCRIPT" "$DB" --since=2026-11-01T00:00:00+00:00 2>&1)"
has "since nov (=form, offset): runs" "$out" "runs 3"
has "since nov: blocked share"        "$out" "blocked runs 2 (66.7%)"
has "since nov: stop decisions"       "$out" "stop decisions 1"
has "since nov: without a decision"   "$out" "blocked runs without a decision 2"

# --- read-only ------------------------------------------------------------------
after="$(hash_of "$DB")"
[ "$before" = "$after" ] && ok "store bytes unchanged" || bad "store bytes changed ($before → $after)"
leftovers="$(find "$TMP/store #1" -mindepth 1 ! -name swarmery.db)"
[ -z "$leftovers" ] && ok "no journal/wal/shm left beside the store" || bad "files appeared beside the store: $leftovers"

# A stub sqlite3 first on PATH records the arguments, then runs the real one.
real_sqlite="$(command -v sqlite3)"
mkdir -p "$TMP/bin"
cat >"$TMP/bin/sqlite3" <<EOF
#!/bin/sh
printf '%s\n' "\$@" >"$TMP/argv"
exec "$real_sqlite" "\$@"
EOF
chmod +x "$TMP/bin/sqlite3"
PATH="$TMP/bin:$PATH" bash "$SCRIPT" "$DB" >/dev/null 2>&1
grep -qx -- '-readonly' "$TMP/argv" && ok "sqlite3 runs with -readonly" || bad "sqlite3 argv lacks -readonly: $(tr '\n' ' ' <"$TMP/argv")"
grep -q '^file:.*?mode=ro$' "$TMP/argv" && ok "store opened through a mode=ro URI" || bad "no mode=ro URI in argv: $(tr '\n' ' ' <"$TMP/argv")"
grep -q '%23' "$TMP/argv" && ok "'#' in the path is URI-escaped" || bad "'#' not escaped in the URI: $(tr '\n' ' ' <"$TMP/argv")"

# --- usage errors ---------------------------------------------------------------
bash "$SCRIPT" >/dev/null 2>&1
[ $? -eq 2 ] && ok "no db: exit 2" || bad "no db: want exit 2"
bash "$SCRIPT" "$TMP/missing.db" >/dev/null 2>&1
rc=$?
[ "$rc" -eq 2 ] && ok "missing db: exit 2" || bad "missing db: exit $rc, want 2"
[ ! -e "$TMP/missing.db" ] && ok "missing db: not created" || bad "missing db: the script created it"
bash "$SCRIPT" --since "yesterday'; DROP TABLE x;--" "$DB" >/dev/null 2>&1
[ $? -eq 2 ] && ok "bad --since: exit 2" || bad "bad --since: want exit 2"
bash "$SCRIPT" --bogus "$DB" >/dev/null 2>&1
[ $? -eq 2 ] && ok "unknown flag: exit 2" || bad "unknown flag: want exit 2"

echo "phase-block-stats_test: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
