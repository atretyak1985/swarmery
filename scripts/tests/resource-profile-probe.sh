#!/bin/bash
# resource-profile-probe.sh — measure what each kind of headless agent session
# really holds on the machine: processes, test workers and resident memory.
#
#   resource-profile-probe.sh sample --minutes N --interval S --out FILE [--ps-file SNAPSHOT]
#   resource-profile-probe.sh summarize FILE
#
# sample    Every S seconds takes one `ps -axww -o pid=,ppid=,rss=,command=`
#           snapshot. Each process whose command line holds ` -p ` and
#           `--session-id <uuid>` is a session root; its descendants are walked
#           by ppid (a nested session root is left to its own row) and one TSV
#           row is appended to FILE:
#             ts  uuid  kind  procs  workers  rss_mb
#           procs counts the root and its descendants, rss_mb sums their RSS.
#           With --ps-file the snapshot is read from that file instead of `ps`
#           and exactly one pass runs (the test harness uses this).
# summarize Prints, per kind, the sample count, the sessions seen and the
#           p50/p95/max (nearest rank) of procs, workers and rss_mb.
#
# The script only reads `ps`. It never talks to any daemon, never reads a
# daemon's state directory and never signals a process.
#
# KIND TABLE. A session's kind comes from the head of its prompt — the argv
# word after ` -- `, which is how runcore/spawner.go passes it. The marker that
# appears EARLIEST in the first 4096 characters of the prompt wins, so a phase
# document quoted further down can never re-classify its own run. No marker →
# `default` (dispatch task runs, routines, anything else). Sources:
#   phase         internal/phaserun/prompt.go (one plan phase)
#   phase         internal/planrun/prompt.go  (single plan run: the controller
#                 implements every phase itself, so it does phase-weight work)
#   orchestrator  internal/planrun/prompt.go  (orchestrate mode: no worktree,
#                 starts daemon phase runs and watches them)
#   verify        internal/verify/prompt.go   (task auto-verify)
#   verify        internal/phaserun/review.go (phase and plan reviewer role,
#                 possibly preceded by a guard summary)
#   planning      internal/planning/prompt.go (new plan and revise)
#
# WORKER TABLE. Mirrors procbudget.Classify (internal/procbudget/tree.go):
# a pool worker (jest-worker processChild, vitest/tinypool worker, playwright
# worker process, a go `*.test` binary) counts as one worker; a test runner's
# main process (jest, vitest, `playwright test`) counts as one worker only when
# no pool worker runs beneath it (in-band tests).
set -uo pipefail

usage() {
  cat >&2 <<'EOF'
usage: resource-profile-probe.sh sample --minutes N --interval S --out FILE [--ps-file SNAPSHOT]
       resource-profile-probe.sh summarize FILE
EOF
  exit 2
}

# snapshot_rows <ts> — reads one ps snapshot on stdin, prints one TSV row per
# session root.
snapshot_rows() {
  awk -v ts="$1" '
    function base(p,   n, a) { n = split(p, a, "/"); return a[n] }

    # classify: "W" pool worker, "T" test runner main process, "" anything else.
    function classify(c,   n, w, prog, script, i, x, start, first) {
      n = split(c, w, " ")
      if (n == 0) return ""
      prog = base(w[1]); script = ""; start = 2
      if (prog == "node" || prog == "nodejs" || prog == "bun") {
        for (i = 2; i <= n; i++) {
          x = w[i]
          if (x == "-e" || x == "--eval" || x == "-p" || x == "--print") return ""
          if (x in valflag) { i++; continue }
          if (substr(x, 1, 1) == "-") continue
          script = x
          break
        }
        if (script == "") return ""
        prog = base(script); start = i + 1
      }
      first = ""
      for (i = start; i <= n; i++) if (substr(w[i], 1, 1) != "-") { first = w[i]; break }
      if (prog == "jest-worker" || (index(script, "jest-worker") && index(script, "processChild"))) return "W"
      if (index(script, "vitest/dist/worker") || index(script, "tinypool/dist/entry/process") || index(script, "tinypool/dist/esm/entry/process")) return "W"
      if (index(script, "playwright") && (script ~ /\/process\.js$/ || index(script, "workerMain") || index(script, "workerProcessEntry"))) return "W"
      if (script == "" && prog ~ /\.test$/ && prog != ".test") return "W"
      if (prog == "jest" || prog == "jest.js") return "T"
      if (prog == "vitest" || prog == "vitest.mjs" || prog == "vitest.js") return "T"
      if ((prog == "playwright" || (prog == "cli.js" && index(script, "playwright"))) && first == "test") return "T"
      return ""
    }

    function kindof(c,   p, head, best, bi, k, j) {
      p = index(c, " -- ")
      if (p == 0) return "default"
      head = substr(c, p + 4, 4096)
      best = "default"; bi = 0
      for (k = 1; k <= nm; k++) {
        j = index(head, marker[k])
        if (j > 0 && (bi == 0 || j < bi)) { bi = j; best = mkind[k] }
      }
      return best
    }

    BEGIN {
      split("-r --require --import --loader --experimental-loader -C --conditions --title --inspect-port --env-file", vf, " ")
      for (k in vf) valflag[vf[k]] = 1
      nm = 0
      marker[++nm] = "You are executing ONE phase of an approved implementation plan";  mkind[nm] = "phase"
      marker[++nm] = "You are the controller for an ENTIRE approved implementation plan"; mkind[nm] = "phase"
      marker[++nm] = "You are the ORCHESTRATOR of an entire approved plan";            mkind[nm] = "orchestrator"
      marker[++nm] = "You are a read-only verification agent.";                        mkind[nm] = "verify"
      marker[++nm] = "You are the fleet'\''s independent code reviewer";                  mkind[nm] = "verify"
      marker[++nm] = "You are the swarmery planning assistant";                        mkind[nm] = "planning"
      np = 0
    }

    {
      if (!match($0, /^[ \t]*[0-9]+[ \t]+[0-9]+[ \t]+[0-9]+[ \t]+/)) next
      split(substr($0, 1, RLENGTH), f, " ")
      pid = f[1]
      if (pid in cmd) next
      ppid[pid] = f[2]; rss[pid] = f[3]; cmd[pid] = substr($0, RLENGTH + 1)
      kids[f[2]] = kids[f[2]] " " pid
      order[++np] = pid
    }

    END {
      for (i = 1; i <= np; i++) {
        pid = order[i]; c = cmd[pid]
        if (index(" " c " ", " -p ") == 0) continue
        if (!match(c, /--session-id [0-9A-Fa-f-]+/)) continue
        u = substr(c, RSTART + 13, RLENGTH - 13)
        if (length(u) != 36) continue
        root[pid] = u
      }
      for (i = 1; i <= np; i++) {
        pid = order[i]
        if (!(pid in root)) continue
        split("", q); split("", cls); split("", hasw)
        qn = 1; q[1] = pid; h = 1; procs = 0; kb = 0
        while (h <= qn) {
          x = q[h++]
          procs++; kb += rss[x]; cls[x] = classify(cmd[x])
          nk = split(kids[x], ch, " ")
          for (k = 1; k <= nk; k++) {
            y = ch[k]
            if (y == x || (y in root)) continue
            q[++qn] = y
          }
        }
        for (k = qn; k > 1; k--) {
          x = q[k]
          if (cls[x] == "W" || (x in hasw)) hasw[ppid[x]] = 1
        }
        workers = 0
        for (k = 1; k <= qn; k++) {
          x = q[k]
          if (cls[x] == "W") workers++
          else if (cls[x] == "T" && !(x in hasw)) workers++
        }
        printf "%s\t%s\t%s\t%d\t%d\t%d\n", ts, root[pid], kindof(cmd[pid]), procs, workers, int((kb + 512) / 1024)
      }
    }
  '
}

cmd_sample() {
  local minutes="" interval="" out="" psfile="" end now ts
  while [ $# -gt 0 ]; do
    case "$1" in
      --minutes)  minutes="${2:-}"; shift 2 || usage ;;
      --interval) interval="${2:-}"; shift 2 || usage ;;
      --out)      out="${2:-}"; shift 2 || usage ;;
      --ps-file)  psfile="${2:-}"; shift 2 || usage ;;
      *) usage ;;
    esac
  done
  [ -n "$out" ] || usage
  if [ -n "$psfile" ]; then
    [ -r "$psfile" ] || { echo "resource-profile-probe: cannot read $psfile" >&2; exit 1; }
    ts=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    snapshot_rows "$ts" <"$psfile" >>"$out"
    return
  fi
  case "$minutes" in ''|*[!0-9]*) usage ;; esac
  case "$interval" in ''|*[!0-9]*|0) usage ;; esac
  end=$(( $(date +%s) + minutes * 60 ))
  while :; do
    ts=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    ps -axww -o pid=,ppid=,rss=,command= | snapshot_rows "$ts" >>"$out"
    now=$(date +%s)
    [ "$now" -lt "$end" ] || break
    sleep "$interval"
  done
}

cmd_summarize() {
  [ $# -eq 1 ] || usage
  [ -r "$1" ] || { echo "resource-profile-probe: cannot read $1" >&2; exit 1; }
  awk -F'\t' '
    function pct(kind, col, q,   n, i, j, v, a, r) {
      n = cnt[kind]
      if (n == 0) return "-"
      for (i = 1; i <= n; i++) a[i] = val[kind, col, i] + 0
      for (i = 2; i <= n; i++) {
        v = a[i]; j = i - 1
        while (j >= 1 && a[j] > v) { a[j + 1] = a[j]; j-- }
        a[j + 1] = v
      }
      r = int(q * n); if (r < q * n) r++
      if (r < 1) r = 1
      return a[r]
    }
    BEGIN {
      nk = split("default phase orchestrator verify planning", known, " ")
      for (i = 1; i <= nk; i++) { kinds[i] = known[i]; seenk[known[i]] = 1 }
    }
    /^#/ || NF != 6 { next }
    {
      k = $3
      if (!(k in seenk)) { kinds[++nk] = k; seenk[k] = 1 }
      n = ++cnt[k]
      val[k, 1, n] = $4; val[k, 2, n] = $5; val[k, 3, n] = $6
      if (!((k, $2) in sess)) { sess[k, $2] = 1; nsess[k]++ }
    }
    END {
      print "kind\tsamples\tsessions\tprocs_p50\tprocs_p95\tprocs_max\tworkers_p50\tworkers_p95\tworkers_max\trss_mb_p50\trss_mb_p95\trss_mb_max"
      for (i = 1; i <= nk; i++) {
        k = kinds[i]
        printf "%s\t%d\t%d", k, cnt[k], nsess[k]
        for (c = 1; c <= 3; c++) printf "\t%s\t%s\t%s", pct(k, c, 0.50), pct(k, c, 0.95), pct(k, c, 1.0)
        printf "\n"
      }
    }
  ' "$1"
}

[ $# -ge 1 ] || usage
sub="$1"
shift
case "$sub" in
  sample)    cmd_sample "$@" ;;
  summarize) cmd_summarize "$@" ;;
  *) usage ;;
esac
