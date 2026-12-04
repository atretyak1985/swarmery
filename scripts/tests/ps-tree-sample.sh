#!/bin/bash
# ps-tree-sample.sh — sample the process trees under one or more root pids.
#
#   ps-tree-sample.sh <out.csv> <interval-s> <root-pid>…
#
# Each tick takes ONE `ps -axo pid,ppid,rss,etime,command` snapshot, walks the
# descendants of every root (the root included) and appends one line per root
# that is still alive:
#
#   ts,root,jest_workers,total_rss_kb
#
# ts = epoch seconds; jest_workers = processes in that tree whose command line
# names jest-worker (jest's pool children); total_rss_kb = the summed RSS of the
# tree. The header is written once, when the file is empty. The sampler exits
# when every root is gone. It reads the process table and nothing else — it
# never signals a process.
#
# bash 3.2 (macOS /bin/bash) clean; used by live-test-worker-budget-integration.sh.
set -u

if [ "$#" -lt 3 ]; then
  echo "usage: ps-tree-sample.sh <out.csv> <interval-s> <root-pid>…" >&2
  exit 2
fi
OUT="$1"
INTERVAL="$2"
shift 2
case "$INTERVAL" in
  '' | *[!0-9.]*) echo "ps-tree-sample: interval must be a number of seconds, got '$INTERVAL'" >&2; exit 2 ;;
esac
for r in "$@"; do
  case "$r" in
    '' | *[!0-9]*) echo "ps-tree-sample: root pid must be a number, got '$r'" >&2; exit 2 ;;
  esac
done
ROOTS="$*"

[ -s "$OUT" ] || echo "ts,root,jest_workers,total_rss_kb" > "$OUT"

while :; do
  alive=0
  for r in $ROOTS; do
    if kill -0 "$r" 2>/dev/null; then alive=1; fi
  done
  [ "$alive" -eq 1 ] || break
  ts=$(date +%s)
  # One snapshot per tick, so every root is measured against the same table.
  ps -axo pid=,ppid=,rss=,etime=,command= 2>/dev/null | awk -v roots="$ROOTS" -v ts="$ts" '
    {
      pid = $1; pp[pid] = $2; rss[pid] = $3
      c = $0; sub(/^ *[0-9]+ +[0-9]+ +[0-9]+ +[^ ]+ +/, "", c); cmd[pid] = c
      order[++n] = pid
    }
    END {
      nr = split(roots, rl, " ")
      for (k = 1; k <= nr; k++) {
        root = rl[k]
        if (!(root in rss)) continue
        delete inn
        inn[root] = 1; changed = 1
        while (changed) {
          changed = 0
          for (i = 1; i <= n; i++) {
            p = order[i]
            if (!(p in inn) && (pp[p] in inn)) { inn[p] = 1; changed = 1 }
          }
        }
        w = 0; tot = 0
        for (p in inn) {
          tot += rss[p]
          if (cmd[p] ~ /jest-worker/) w++
        }
        printf "%s,%s,%d,%d\n", ts, root, w, tot
      }
    }' >> "$OUT"
  sleep "$INTERVAL"
done
