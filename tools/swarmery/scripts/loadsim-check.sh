#!/usr/bin/env bash
# loadsim-check.sh — build this tree's daemon, run one load-simulator pass
# against a scratch copy of it (`swarmery dev loadsim`, internal/loadsim),
# print the report, and fail when the daemon's CPU is over a budget.
#
#   scripts/loadsim-check.sh --sessions N --duration D --out DIR [--max-cpu-pct P] [-- <extra loadsim flags>]
#
# Exit: 0 report written (and within --max-cpu-pct when given); 1 the run
# failed or daemonCpuPctOfCore > P; 2 usage.
#
# The scratch daemon gets its own port, HOME, projects root, run dir and an
# online read-only `sqlite3 .backup` of the live DB (--db-from, default
# ~/.swarmery/swarmery.db; ~4 GB of free disk for the copy, removed after the
# run). Nothing reaches the live daemon, its DB or ~/.claude/projects.
set -euo pipefail

usage() {
  sed -n '2,8p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

sessions="" duration="" out="" max_cpu=""
extra=()
while [ $# -gt 0 ]; do
  case "$1" in
    --sessions) sessions="${2:-}"; shift 2 ;;
    --duration) duration="${2:-}"; shift 2 ;;
    --out) out="${2:-}"; shift 2 ;;
    --max-cpu-pct) max_cpu="${2:-}"; shift 2 ;;
    --) shift; extra=("$@"); break ;;
    -h|--help) usage ;;
    *) echo "loadsim-check: unknown flag $1" >&2; usage ;;
  esac
done
[ -n "$sessions" ] && [ -n "$duration" ] && [ -n "$out" ] || usage

here="$(cd "$(dirname "$0")/.." && pwd)" # tools/swarmery
mkdir -p "$out"
out="$(cd "$out" && pwd)"
bin="$out/swarmery-loadsim"

echo "loadsim-check: building $bin" >&2
(cd "$here" && go build -o "$bin" ./cmd/swarmery)

echo "loadsim-check: $sessions session(s) for $duration → $out" >&2
(cd "$here" && "$bin" dev loadsim --sessions "$sessions" --duration "$duration" --out "$out" \
  --binary "$bin" --fixtures "$here/testdata/fixtures" ${extra[@]+"${extra[@]}"})

report="$out/report.json"
[ -s "$report" ] || { echo "loadsim-check: no report at $report" >&2; exit 1; }
cat "$report"

pct="$(sed -n 's/^ *"daemonCpuPctOfCore": *\([0-9.eE+-]*\),\{0,1\}$/\1/p' "$report" | head -1)"
[ -n "$pct" ] || { echo "loadsim-check: report has no daemonCpuPctOfCore" >&2; exit 1; }
echo "loadsim-check: daemonCpuPctOfCore=$pct" >&2
if [ -n "$max_cpu" ]; then
  if awk -v p="$pct" -v m="$max_cpu" 'BEGIN { exit !(p > m) }'; then
    echo "loadsim-check: FAIL — daemon CPU $pct% of a core is over the $max_cpu% budget" >&2
    exit 1
  fi
  echo "loadsim-check: OK — daemon CPU $pct% of a core is within the $max_cpu% budget" >&2
fi
