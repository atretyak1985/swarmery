#!/bin/bash
# Behavioral tests for scripts/tests/resource-profile-probe.sh.
#
# Framework-free, same style as search-scope-guard.test.sh. `sample` is fed a
# recorded ps snapshot (--ps-file), never the live process table, so the suite
# is deterministic and runs the same on macOS and Linux.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PROBE="$ROOT/scripts/tests/resource-profile-probe.sh"
FIXTURE="$ROOT/scripts/tests/fixtures/resource-profile/ps-sample.txt"

TESTDIR=$(mktemp -d)
trap 'rm -rf "$TESTDIR"' EXIT

pass=0
fail=0

check() {
  local desc="$1" expected="$2" actual="$3"
  if [ "$actual" = "$expected" ]; then
    pass=$((pass + 1))
  else
    fail=$((fail + 1))
    printf '  ✗ %s\n      expected: %s\n      actual:   %s\n' "$desc" "$expected" "$actual"
  fi
}

# row_of <file> <uuid> — "kind procs workers rss_mb" of the session's row.
row_of() { awk -F'\t' -v u="$2" '$2 == u { print $3, $4, $5, $6 }' "$1"; }

# summary_of <file> <kind> — the kind's summarize line without its name.
summary_of() { awk -F'\t' -v k="$2" '$1 == k { sub(/^[^\t]*\t/, ""); gsub(/\t/, " "); print }' "$1"; }

# --- sample: one pass over the fixture -------------------------------------
ROWS="$TESTDIR/rows.tsv"
bash "$PROBE" sample --minutes 0 --interval 1 --out "$ROWS" --ps-file "$FIXTURE"
check "sample exits 0" "0" "$?"
check "one row per session root (8)" "8" "$(wc -l <"$ROWS" | tr -d ' ')"
check "every row has six tab-separated columns" "6" "$(awk -F'\t' '{ print NF }' "$ROWS" | sort -u | tr '\n' ' ' | sed 's/ $//')"
check "first column is an ISO UTC timestamp" "8" \
  "$(awk -F'\t' '$1 ~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z$/' "$ROWS" | wc -l | tr -d ' ')"

check "phase run: jest pool + go test binary, nested session excluded" \
  "phase 8 3 526" "$(row_of "$ROWS" 11111111-1111-4111-8111-111111111111)"
check "nested session gets its own row, unknown head is default" \
  "default 1 0 50" "$(row_of "$ROWS" 88888888-8888-4888-8888-888888888888)"
check "orchestrator: no workers" \
  "orchestrator 2 0 248" "$(row_of "$ROWS" 22222222-2222-4222-8222-222222222222)"
check "auto-verify: in-band vitest counts one worker" \
  "verify 3 1 276" "$(row_of "$ROWS" 33333333-3333-4333-8333-333333333333)"
check "reviewer behind a guard summary is verify (earliest marker wins)" \
  "verify 1 0 146" "$(row_of "$ROWS" 44444444-4444-4444-8444-444444444444)"
check "planning assistant is planning" \
  "planning 1 0 176" "$(row_of "$ROWS" 55555555-5555-4555-8555-555555555555)"
check "unknown prompt head is default; playwright runner over workers counts workers only" \
  "default 4 2 217" "$(row_of "$ROWS" 66666666-6666-4666-8666-666666666666)"
check "single plan-run controller is phase" \
  "phase 1 0 98" "$(row_of "$ROWS" 77777777-7777-4777-8777-777777777777)"
check "interactive session, bad uuid, missing --session-id, grep line are not roots" \
  "" "$(row_of "$ROWS" 99999999-9999-4999-8999-999999999999)$(grep -c 'not-a-uuid' "$ROWS" | grep -v '^0$')"

# A second pass appends instead of truncating.
bash "$PROBE" sample --minutes 0 --interval 1 --out "$ROWS" --ps-file "$FIXTURE"
check "second pass appends" "16" "$(wc -l <"$ROWS" | tr -d ' ')"

# --- summarize --------------------------------------------------------------
SUM="$TESTDIR/summary.tsv"
bash "$PROBE" summarize "$ROWS" >"$SUM"
check "summarize exits 0" "0" "$?"
check "header names p50/p95/max per metric" \
  "kind	samples	sessions	procs_p50	procs_p95	procs_max	workers_p50	workers_p95	workers_max	rss_mb_p50	rss_mb_p95	rss_mb_max" \
  "$(head -1 "$SUM")"
check "one line per kind, fixed order" "default phase orchestrator verify planning" \
  "$(awk -F'\t' 'NR > 1 { print $1 }' "$SUM" | tr '\n' ' ' | sed 's/ $//')"
check "phase: 4 samples, 2 sessions" "4 2 1 8 8 0 3 3 98 526 526" "$(summary_of "$SUM" phase)"
check "default: 4 samples, 2 sessions" "4 2 1 4 4 0 2 2 50 217 217" "$(summary_of "$SUM" default)"
check "orchestrator summary" "2 1 2 2 2 0 0 0 248 248 248" "$(summary_of "$SUM" orchestrator)"

# Nearest-rank percentiles over 20 rows with values 1..20.
PCT="$TESTDIR/pct.tsv"
printf '# comment lines are ignored\n' >"$PCT"
i=1
while [ "$i" -le 20 ]; do
  printf '2026-12-02T00:00:%02dZ\tu-%d\tverify\t%d\t%d\t%d\n' "$i" $((i % 3)) "$i" $((21 - i)) $((i * 100)) >>"$PCT"
  i=$((i + 1))
done
printf 'malformed\trow\n' >>"$PCT"
bash "$PROBE" summarize "$PCT" >"$SUM"
check "percentiles: p50=10, p95=19, max=20 (nearest rank)" \
  "20 3 10 19 20 10 19 20 1000 1900 2000" "$(summary_of "$SUM" verify)"
check "a kind with no samples prints dashes" \
  "0 0 - - - - - - - - -" "$(summary_of "$SUM" planning)"

# --- usage errors -----------------------------------------------------------
bash "$PROBE" >/dev/null 2>&1
check "no subcommand exits 2" "2" "$?"
bash "$PROBE" sample --minutes 1 --interval 0 --out "$TESTDIR/x" >/dev/null 2>&1
check "interval 0 exits 2" "2" "$?"
bash "$PROBE" sample --minutes 1 --interval 5 >/dev/null 2>&1
check "missing --out exits 2" "2" "$?"
bash "$PROBE" summarize "$TESTDIR/does-not-exist" >/dev/null 2>&1
check "unreadable summarize input exits 1" "1" "$?"

printf 'resource-profile-probe: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
