#!/bin/bash
# test-runner-detect.sh — will this shell command start test workers with no
# worker limit, and what is the same command with one? Sourced, never executed.
#
# WHY IT EXISTS. Several agent sessions share one machine. A test runner given
# no worker flag sizes its pool from the CPU count (jest and vitest: cores − 1,
# playwright: cores / 2, go test: GOMAXPROCS packages), so N sessions that each
# "run the tests" ask for N × cores workers and the machine thrashes. The hook
# that sources this file gives each session a worker budget B (D-5:
# max(1, floor((NumCPU − 2) / maxRuns))); this file reads the command an agent
# is about to run and says how to keep it inside B. It only decides: turning a
# REWRITE into a refusal (D-2) is the hook's switch, not this file's.
#
# CONTRACT
#   trd_decide "<command>" "<cwd>" "<budget>"
# prints one record on stdout and returns 0:
#   PASS                    leave the command alone, byte for byte
#   REWRITE<TAB><command>   run this instead; it keeps every newline the
#                           original had, so it is one line only when that was
#   BLOCK<TAB><message>     refuse; the message carries the corrected command
#                           whenever one can be written
# A budget that is not a positive integer means "no budget known": PASS.
# Environment it reads (all optional):
#   TRD_CPU_CAP_FILE        the CPU-count preload (D-3), <dir>/cpu-cap.cjs. Set:
#                           a command whose workers no flag can reach gets
#                             export NODE_OPTIONS="${NODE_OPTIONS:+$NODE_OPTIONS }--require=<dir>/cpu-cap-<w+1>.cjs";
#                           and the same entry merged into its own NODE_OPTIONS
#                           assignments. The cap rides in the FILE NAME: turbo's
#                           and nx's strict env modes pass NODE_OPTIONS on but
#                           strip SWARMERY_CPU_CAP. The caller makes that file
#                           exist (the hook copies the preload under the name).
#                           Unset: such a command is BLOCKed with a form that
#                           names the limit (the split form for turbo).
#                           A cpu-cap-<n>.cjs with n ≤ the cap a command needs,
#                           named in the command or in TRD_DAEMON_NODE_OPTIONS,
#                           means the layer is already in place (no prefix).
#   SWARMERY_CPU_CAP        the session's cap, which the daemon sets together
#                           with its preload. Without TRD_CPU_CAP_FILE a value ≤
#                           the cap a command needs means the layer is in place;
#                           a larger one gets `export SWARMERY_CPU_CAP=<w+1>; `
#                           (env only: it does not survive turbo/nx).
#   TRD_DAEMON_NODE_OPTIONS the entries the daemon put in the session's
#                           NODE_OPTIONS (D-10), space-separated. An inline
#                           `NODE_OPTIONS=…`, `export NODE_OPTIONS=…` or
#                           `env … NODE_OPTIONS=…` replaces the session value, so
#                           the entries it lacks are appended to it, its own
#                           quoting kept.
#   TRD_MEM_MB              the session memory budget in MB (D-9); unset or
#                           "off" skips the heap check.
#   NODE_OPTIONS            the session's own value: its --max-old-space-size
#                           counts when the command sets none.
#
# PURE. It reads package.json / pnpm-workspace.yaml / turbo.json / nx.json in
# <cwd> and its ancestors (stopping at the git root, never reading $HOME or
# above) and the workspace package dirs listed there. It never runs node, a
# package manager or a runner. A command the cheap grep below does not match is
# PASS before any parsing, and jq runs only once a command names a
# package-manager script or an orchestrator, never for a plain `grep jest x`.
#
# PARSING. A quote-aware scanner (single and double quotes, backslashes, $(…),
# ${…}, $'…', backticks, <(…), comments, heredoc bodies, io-numbers such as
# 2>&1) splits the command into simple commands on && || ; | & ( ) and newline,
# recording each token's byte range: every rewrite is an insertion or a
# one-token replacement on the original text, so nothing else in the command
# moves. Redirections stay with their command; a flag lands after the last
# argument word, i.e. before a trailing `> out.log 2>&1`. A command the scanner
# cannot parse (an unterminated quote, an unbalanced $( ) falls to the safe
# side: the preload prefix, or BLOCK — never a guessed REWRITE.
#
# RUNNER FLAGS AND LIMITS (a limit ≤ B is left as it is; a larger, percentage
# or computed value has that one token replaced with B):
#   jest        --maxWorkers=B   limits: --maxWorkers[=| ]N, --max-workers, -w N,
#                                --runInBand / -i (in band: no worker processes)
#   vitest      --maxWorkers=B   limits: --maxWorkers[=| ]N, --max-workers,
#                                --no-file-parallelism
#   playwright  --workers=B      limits: --workers[=| ]N, -j N  (only `playwright test`)
#   go test     -p B             limits: -p[=| ]N; inserted right after `test`, so
#                                it precedes the package list and any -args
# A flag is inserted before an existing `--` (whatever follows `--` belongs to
# the runner's positional arguments), else after the last argument word.
#
# PACKAGE-MANAGER PASSTHROUGH (how a flag reaches a script). A script is
# rewritten only when its LAST command is a runner (cross-env and VAR=x
# prefixes skipped) and no earlier command is one: `tsc && jest` qualifies,
# `jest && tsc` does not.
#   npm   `npm test -- --maxWorkers=B`: npm reads every flag before `--` as its
#         own config (npm docs, run-script: "use -- to pass flags to the script").
#   pnpm  `pnpm test --maxWorkers=B`: pnpm ≥ 7 passes everything after the script
#         name to the script verbatim, `--` included (pnpm 7.0.0 release notes),
#         so a `--` would reach jest as its positional separator. pnpm 6 is EOL.
#   yarn  `yarn test --maxWorkers=B`: v1 forwards arguments after the script name
#         (and strips a `--` with a warning), berry forwards them as they are;
#         the form without `--` is the one valid in both.
#   bun   `bun run test --maxWorkers=B`: bun forwards arguments after the name.
# Filters resolve by exact package name or ./path across the dirs listed in
# pnpm-workspace.yaml or package.json `workspaces` (simple globs, one level).
#
# ORCHESTRATORS. turbo (`turbo run <tasks>`, `turbo <task>`), nx (`run-many -t`,
# `affected -t`, `run p:t`, `nx <target> <project>`), `pnpm -r` / a multi-package
# filter. Their task concurrency multiplies the runner's workers, so the
# decision keeps concurrency × workers ≤ B by setting concurrency to 1
# (turbo --concurrency=1 right after `run`, nx --parallel=1, pnpm
# --workspace-concurrency=1; defaults 10, 3 and 4) and workers to B. When every
# task named is a test task and all its package scripts end in runners that
# share one flag, the flag is passed through (turbo `-- --maxWorkers=B`, nx and
# pnpm directly). When other tasks run too (typecheck, lint), a passed-through
# flag would reach them, so the workers are bounded by the preload layer
# instead, or the command is BLOCKed with the split form.
#
# HEAP (D-9). The effective NODE_OPTIONS of a command (its inline value, else an
# earlier `export NODE_OPTIONS=` in the same command, else the session's) is
# read for --max-old-space-size. Processes = concurrency × (workers + 1). Over
# TRD_MEM_MB, workers are lowered first, then concurrency, down to 1 each; when
# even the floor exceeds the budget the decision is BLOCK naming the requested
# heap, the process count, the budget and the largest heap that fits, with the
# command at the floor and that heap — a command this file accepts. A REWRITE
# never changes a heap: only the BLOCK message offers the smaller one.
#
# NOT COVERED (left as PASS): a runner reached only through a command
# substitution or eval, `bun test` (bun's own in-process runner), xargs, npm
# install-test, NODE_OPTIONS set inside a package.json script, nx project.json
# targets (package.json scripts are read).
#
# bash 3.2 ONLY (/bin/bash on macOS): no ${v,,}, no declare -A, no mapfile.
# Safe under `set -u`. Needs jq for package.json; without it a script or an
# orchestrator task is decided by its name alone: a test-looking name
# (*test*, *e2e*, *spec*) falls to the safe side, any other name runs no tests.
# Covered by scripts/tests/test-worker-budget.test.sh.

_TRD_CHEAP='(^|[^[:alnum:]_-])(jest|vitest|playwright|turbo|nx|go[[:space:]]+test|npm|pnpm|yarn|bun|bunx|npx)([^[:alnum:]_-]|$)'
_TRD_TAG='test-worker-budget'
_TRD_US=$'\037'

# ── public entry point ────────────────────────────────────────────────────────

trd_decide() {
  local LC_ALL=C
  local cmd=${1-} cwd=${2-} budget=${3-}
  if ! printf '%s\n' "$cmd" | grep -Eq "$_TRD_CHEAP"; then
    printf 'PASS\n'
    return 0
  fi
  case $budget in
    '' | *[!0-9]* | 0) printf 'PASS\n'; return 0 ;;
  esac
  _trd_core "$cmd" "$cwd" "$budget"
  return 0
}

# ── tokenizer ─────────────────────────────────────────────────────────────────
# _trd_tokenize <text> fills the token arrays:
#   _TK_K kind (W word, O separator, R redirection operator)
#   _TK_S/_TK_E byte range in <text>, _TK_V the word with quotes removed,
#   _TK_D 1 when the word holds an expansion ($x, $(…), `…`)
# Returns 1 when the text cannot be parsed. Runs in the C locale, so offsets
# are bytes and the splice in _trd_apply uses the same ones.

_trd_tokenize() {
  local LC_ALL=C
  local s=$1
  local n=${#s} i=0 c op rs rest chunk raw st
  local _tw_in=0 _tw_start=0 _tw_val='' _tw_dyn=0 _tw_hd=0 _hd_next=0
  _TK_K=() _TK_S=() _TK_E=() _TK_V=() _TK_D=()
  _TK_N=0
  _HB_D=() _HB_S=()
  while [ "$i" -lt "$n" ]; do
    c=${s:i:1}
    case $c in
      ' ' | $'\t' | $'\r')
        _trd_tw_end
        i=$((i + 1)) ;;
      $'\n')
        _trd_tw_end
        _trd_tk_emit O "$i" $((i + 1)) ';'
        i=$((i + 1))
        if [ "${#_HB_D[@]}" -gt 0 ]; then
          _hp=$i
          _trd_skip_bodies
          i=$_hp
        fi ;;
      '#')
        if [ "$_tw_in" = 1 ]; then
          _tw_val+=$c
          i=$((i + 1))
        else
          rest=${s:i}
          rest=${rest%%$'\n'*}
          i=$((i + ${#rest}))
        fi ;;
      "'")
        _trd_tw_start
        rest=${s:i+1}
        case $rest in *"'"*) ;; *) return 1 ;; esac
        chunk=${rest%%"'"*}
        _tw_val+=$chunk
        i=$((i + ${#chunk} + 2)) ;;
      '"')
        _trd_tw_start
        _trd_scan_dq || return 1 ;;
      \\)
        if [ "${s:i+1:1}" = $'\n' ]; then
          i=$((i + 2))
        else
          _trd_tw_start
          _tw_val+=${s:i+1:1}
          i=$((i + 2))
        fi ;;
      '$')
        _trd_tw_start
        _tw_dyn=1
        _trd_scan_dollar top || return 1 ;;
      '`')
        _trd_tw_start
        _tw_dyn=1
        _trd_scan_bq || return 1 ;;
      ';' | '&' | '|' | '(' | ')')
        _trd_tw_end
        op=$c
        case ${s:i:2} in
          '&&' | '||' | ';;' | '|&') op=${s:i:2} ;;
          '&>')
            op='&>'
            [ "${s:i+2:1}" = '>' ] && op='&>>'
            _trd_tk_emit R "$i" $((i + ${#op})) "$op"
            i=$((i + ${#op}))
            continue ;;
        esac
        _trd_tk_emit O "$i" $((i + ${#op})) "$op"
        i=$((i + ${#op})) ;;
      '<' | '>')
        if [ "${s:i+1:1}" = '(' ]; then
          _trd_tw_start
          _tw_dyn=1
          st=$i
          _trd_skip_group '(' ')' || return 1
          _tw_val+=${s:st:i-st}
          continue
        fi
        rs=$i
        if [ "$_tw_in" = 1 ]; then
          raw=${s:_tw_start:i-_tw_start}
          case $raw in
            *[!0-9]*) _trd_tw_end ;;
            *) rs=$_tw_start _tw_in=0 ;;
          esac
        fi
        case ${s:i:3} in
          '<<<' | '<<-') op=${s:i:3} ;;
          *)
            case ${s:i:2} in
              '<<' | '>>' | '<>' | '<&' | '>&' | '>|') op=${s:i:2} ;;
              *) op=$c ;;
            esac ;;
        esac
        i=$((i + ${#op}))
        _trd_tk_emit R "$rs" "$i" "$op"
        case $op in
          '<<') _hd_next=1 ;;
          '<<-') _hd_next=2 ;;
        esac ;;
      *)
        _trd_tw_start
        rest=${s:i}
        chunk=${rest%%[[:space:]\'\"\\\$\`\;\&\|\(\)\<\>]*}
        [ -n "$chunk" ] || chunk=$c
        _tw_val+=$chunk
        i=$((i + ${#chunk})) ;;
    esac
  done
  _trd_tw_end
  [ "$_hd_next" = 0 ]
}

_trd_tw_start() {
  if [ "$_tw_in" = 0 ]; then
    _tw_in=1 _tw_start=$i _tw_val='' _tw_dyn=0 _tw_hd=$_hd_next
    _hd_next=0
  fi
}

_trd_tw_end() {
  [ "$_tw_in" = 1 ] || return 0
  if [ "$_tw_hd" != 0 ]; then
    _HB_D[${#_HB_D[@]}]=$_tw_val
    _HB_S[${#_HB_S[@]}]=$_tw_hd
  fi
  _TK_K[_TK_N]=W _TK_S[_TK_N]=$_tw_start _TK_E[_TK_N]=$i _TK_V[_TK_N]=$_tw_val _TK_D[_TK_N]=$_tw_dyn
  _TK_N=$((_TK_N + 1))
  _tw_in=0
}

_trd_tk_emit() {
  _TK_K[_TK_N]=$1 _TK_S[_TK_N]=$2 _TK_E[_TK_N]=$3 _TK_V[_TK_N]=$4 _TK_D[_TK_N]=0
  _TK_N=$((_TK_N + 1))
}

# _trd_scan_dq — i at an opening double quote; leaves i after the closing one.
_trd_scan_dq() {
  local ch rest chunk
  i=$((i + 1))
  while [ "$i" -lt "$n" ]; do
    rest=${s:i}
    chunk=${rest%%[\"\\\$\`]*}
    _tw_val+=$chunk
    i=$((i + ${#chunk}))
    [ "$i" -lt "$n" ] || return 1
    ch=${s:i:1}
    case $ch in
      '"') i=$((i + 1)); return 0 ;;
      \\)
        ch=${s:i+1:1}
        case $ch in
          '"' | \\ | '$' | '`') _tw_val+=$ch ;;
          $'\n') ;;
          *) _tw_val+="\\$ch" ;;
        esac
        i=$((i + 2)) ;;
      '$') _tw_dyn=1; _trd_scan_dollar dq || return 1 ;;
      '`') _tw_dyn=1; _trd_scan_bq || return 1 ;;
    esac
  done
  return 1
}

# _trd_scan_dollar <top|dq> — i at a `$`; consumes the expansion it starts.
_trd_scan_dollar() {
  local st=$i j ch
  case ${s:i+1:1} in
    '(') _trd_skip_group '(' ')' || return 1 ;;
    '{') _trd_skip_group '{' '}' || return 1 ;;
    "'")
      if [ "$1" = dq ]; then
        i=$((i + 1))
      else
        j=$((i + 2))
        while [ "$j" -lt "$n" ]; do
          ch=${s:j:1}
          case $ch in
            \\) j=$((j + 2)) ;;
            "'") break ;;
            *) j=$((j + 1)) ;;
          esac
        done
        [ "$j" -lt "$n" ] || return 1
        i=$((j + 1))
      fi ;;
    *) i=$((i + 1)) ;;
  esac
  _tw_val+=${s:st:i-st}
}

# _trd_scan_bq — i at a backtick; leaves i after the closing one.
_trd_scan_bq() {
  local st=$i j=$((i + 1)) ch
  while [ "$j" -lt "$n" ]; do
    ch=${s:j:1}
    case $ch in
      \\) j=$((j + 2)) ;;
      '`')
        i=$((j + 1))
        _tw_val+=${s:st:i-st}
        return 0 ;;
      *) j=$((j + 1)) ;;
    esac
  done
  return 1
}

# _trd_skip_group <open> <close> — i at the character before <open> (the `$`
# of $( or ${, the `<` of <( ); leaves i after the matching <close>. Quotes and
# heredoc bodies inside are skipped whole.
_trd_skip_group() {
  local open=$1 close=$2 depth=0 j=$((i + 1)) ch rest chunk dl strip
  while [ "$j" -lt "$n" ]; do
    ch=${s:j:1}
    case $ch in
      "$open")
        depth=$((depth + 1))
        j=$((j + 1)) ;;
      "$close")
        depth=$((depth - 1))
        j=$((j + 1))
        if [ "$depth" -eq 0 ]; then
          i=$j
          return 0
        fi ;;
      \\) j=$((j + 2)) ;;
      "'")
        rest=${s:j+1}
        case $rest in *"'"*) ;; *) return 1 ;; esac
        chunk=${rest%%"'"*}
        j=$((j + ${#chunk} + 2)) ;;
      '"')
        j=$((j + 1))
        while [ "$j" -lt "$n" ]; do
          case ${s:j:1} in
            \\) j=$((j + 2)) ;;
            '"') break ;;
            *) j=$((j + 1)) ;;
          esac
        done
        [ "$j" -lt "$n" ] || return 1
        j=$((j + 1)) ;;
      '<')
        if [ "${s:j:2}" = '<<' ] && [ "${s:j:3}" != '<<<' ]; then
          j=$((j + 2))
          strip=1
          if [ "${s:j:1}" = '-' ]; then
            strip=2
            j=$((j + 1))
          fi
          while [ "${s:j:1}" = ' ' ] || [ "${s:j:1}" = $'\t' ]; do j=$((j + 1)); done
          dl=''
          while [ "$j" -lt "$n" ]; do
            ch=${s:j:1}
            case $ch in
              ' ' | $'\t' | $'\n' | ';' | '|' | '&' | '<' | '>' | '(' | ')') break ;;
              "'" | '"' | \\) ;;
              *) dl+=$ch ;;
            esac
            j=$((j + 1))
          done
          _HB_D[${#_HB_D[@]}]=$dl
          _HB_S[${#_HB_S[@]}]=$strip
        else
          j=$((j + 1))
        fi ;;
      $'\n')
        j=$((j + 1))
        if [ "${#_HB_D[@]}" -gt 0 ]; then
          _hp=$j
          _trd_skip_bodies
          j=$_hp
        fi ;;
      *) j=$((j + 1)) ;;
    esac
  done
  return 1
}

# _trd_skip_bodies — _hp at the start of a line; consumes the body of every
# pending heredoc (_HB_D delimiters, _HB_S 2 = <<- strips leading tabs) and
# leaves _hp after the last delimiter line. An unterminated body runs to the
# end of the text, as bash does.
_trd_skip_bodies() {
  local k=0 dl line rest
  while [ "$k" -lt "${#_HB_D[@]}" ]; do
    dl=${_HB_D[k]}
    while [ "$_hp" -lt "$n" ]; do
      rest=${s:_hp}
      line=${rest%%$'\n'*}
      _hp=$((_hp + ${#line} + 1))
      if [ "${_HB_S[k]}" = 2 ]; then
        while [ "${line#$'\t'}" != "$line" ]; do line=${line#$'\t'}; done
      fi
      [ "$line" = "$dl" ] && break
    done
    k=$((k + 1))
  done
  [ "$_hp" -gt "$n" ] && _hp=$n
  _HB_D=() _HB_S=()
  return 0
}

# ── driver ────────────────────────────────────────────────────────────────────

_trd_core() {
  _TRD_CMD=$1 _cwd=$2 _B=$3
  _mem=''
  case ${TRD_MEM_MB-} in '' | off | *[!0-9]*) ;; *) _mem=$TRD_MEM_MB ;; esac
  _exp_set=0 _exp_val=''
  _ED_S=() _ED_E=() _ED_T=()
  _NO_TOK=()
  _LAYER_NEED=0 _LAYER_CAP=0 _LAYER_WHY='' _LAYER_ALT=''
  _BLOCK_WHY='' _BLOCK_FIX='' _BLOCK_HEAP_FROM='' _BLOCK_HEAP_TO='' _BLOCK_HEAP_SRC=''
  _SEG_HEAP_SRC=''
  _SPLIT=0 _SPLIT_S=0 _SPLIT_E=0 _SPLIT_A='' _SPLIT_B=''
  _MODE=top
  if _trd_tokenize "$_TRD_CMD"; then
    _trd_walk
  else
    _SEG_HEAP=''
    _trd_need_layer "$_B" "the command could not be parsed, so the test runners in it could not be checked" ''
  fi
  _trd_finish
}

# _trd_walk — hands every simple command of the tokenized text to _trd_seg.
_trd_walk() {
  local t=0
  local -a seg=()
  while [ "$t" -lt "$_TK_N" ]; do
    if [ "${_TK_K[t]}" = O ]; then
      _trd_seg ${seg[@]+"${seg[@]}"}
      seg=()
    else
      seg[${#seg[@]}]=$t
    fi
    t=$((t + 1))
  done
  _trd_seg ${seg[@]+"${seg[@]}"}
}

# _trd_seg <token-index…> — one simple command: its argument words (w, v, d,
# nw — read by every function below through bash's dynamic scope), without
# redirection operators and their targets.
_trd_seg() {
  [ $# -gt 0 ] || return 0
  local -a w=() v=() d=()
  local t after_r=0 nw=0
  for t in "$@"; do
    case ${_TK_K[t]} in
      R) after_r=1 ;;
      W)
        if [ "$after_r" = 1 ]; then
          after_r=0
        else
          w[nw]=$t v[nw]=${_TK_V[t]} d[nw]=${_TK_D[t]}
          nw=$((nw + 1))
        fi ;;
    esac
  done
  [ "$nw" -gt 0 ] || return 0
  if [ "$_MODE" = probe ]; then
    _PB_I=$((_PB_I + 1))
    _PB_K[_PB_I]=none _PB_FAM[_PB_I]='' _PB_LIM[_PB_I]='' _PB_N[_PB_I]=''
    _PB_PRE[_PB_I]='' _PB_POST[_PB_I]='' _PB_LAYER[_PB_I]=0 _PB_WHY[_PB_I]=''
  fi
  _trd_cmd
}

_trd_is_assign() { # <word position>
  local name
  case ${v[$1]} in *=*) ;; *) return 1 ;; esac
  name=${_TRD_CMD:${_TK_S[${w[$1]}]}:${_TK_E[${w[$1]}]}-${_TK_S[${w[$1]}]}}
  name=${name%%=*}
  case $name in '' | [0-9]* | *[!A-Za-z0-9_]*) return 1 ;; esac
  return 0
}

_trd_cmd() {
  local p=0 k
  local -a nopts=()
  _NODEISH=0
  while [ "$p" -lt "$nw" ] && _trd_is_assign "$p"; do
    [ "${v[p]%%=*}" = NODE_OPTIONS ] && nopts[${#nopts[@]}]=$p
    p=$((p + 1))
  done
  if [ "$p" -ge "$nw" ]; then
    # A bare `NODE_OPTIONS=x` changes the (exported) session variable for the
    # rest of the command, exactly like `export NODE_OPTIONS=x`.
    for k in ${nopts[@]+"${nopts[@]}"}; do _trd_note_export "$k"; done
    return 0
  fi
  while [ "$p" -lt "$nw" ]; do
    case ${v[p]} in
      env)
        p=$((p + 1))
        while [ "$p" -lt "$nw" ]; do
          case ${v[p]} in
            -u | --unset | -C | --chdir) p=$((p + 2)) ;;
            -*) p=$((p + 1)) ;;
            *)
              _trd_is_assign "$p" || break
              [ "${v[p]%%=*}" = NODE_OPTIONS ] && nopts[${#nopts[@]}]=$p
              p=$((p + 1)) ;;
          esac
        done ;;
      cross-env | cross-env-shell)
        p=$((p + 1))
        while [ "$p" -lt "$nw" ] && _trd_is_assign "$p"; do
          [ "${v[p]%%=*}" = NODE_OPTIONS ] && nopts[${#nopts[@]}]=$p
          p=$((p + 1))
        done ;;
      time)
        p=$((p + 1))
        [ "${v[p]-}" = -p ] && p=$((p + 1)) ;;
      nohup | command | builtin | exec | '!' | '{' | '}' | then | do | else | elif | if | while | until | done | fi)
        p=$((p + 1)) ;;
      timeout | gtimeout)
        p=$((p + 1))
        while [ "$p" -lt "$nw" ]; do
          case ${v[p]} in
            -s | -k | --signal | --kill-after) p=$((p + 2)) ;;
            -*) p=$((p + 1)) ;;
            *) break ;;
          esac
        done
        p=$((p + 1)) ;;
      nice)
        p=$((p + 1))
        case ${v[p]-} in
          -n) p=$((p + 2)) ;;
          -[0-9]* | --adjustment=*) p=$((p + 1)) ;;
        esac ;;
      *) break ;;
    esac
  done
  [ "$p" -lt "$nw" ] || return 0
  if [ "${#nopts[@]}" -gt 0 ]; then
    k=${nopts[${#nopts[@]}-1]}
    _trd_heap_of "$(_trd_nodeopts_value "$k")"
    _SEG_HEAP_SRC=cmd
  elif [ "$_exp_set" = 1 ]; then
    _trd_heap_of "$_exp_val"
    _SEG_HEAP_SRC=cmd
  else
    _trd_heap_of "${NODE_OPTIONS-}"
    _SEG_HEAP_SRC='env'
  fi
  _SEG_HEAP=$_HEAP
  _trd_dispatch "$p"
  if [ "$_NODEISH" = 1 ] && [ "$_MODE" = top ]; then
    for k in ${nopts[@]+"${nopts[@]}"}; do _NO_TOK[${#_NO_TOK[@]}]=${w[k]}; done
  fi
  return 0
}

_trd_dispatch() { # <position of the command word>
  local p=$1 cmd
  while [ "$p" -lt "$nw" ]; do
    cmd=${v[p]}
    if [ "${d[p]}" = 1 ]; then
      if printf '%s\n' "$cmd" | grep -Eq "$_TRD_CHEAP"; then
        _trd_unprov "the command word \"$cmd\" is computed at run time, so what it runs cannot be checked" ''
      fi
      return 0
    fi
    case $cmd in */node_modules/.bin/*) cmd=${cmd##*/} ;; esac
    case $cmd in
      jest | vitest)
        _NODEISH=1
        _trd_runner "$cmd" $((p + 1))
        return 0 ;;
      playwright)
        _NODEISH=1
        [ "${v[p+1]-}" = test ] && _trd_runner playwright $((p + 2))
        return 0 ;;
      go)
        [ "${v[p+1]-}" = test ] && _trd_runner go $((p + 2))
        return 0 ;;
      npx | bunx)
        _NODEISH=1
        p=$((p + 1))
        while [ "$p" -lt "$nw" ]; do
          case ${v[p]} in
            -p | --package) p=$((p + 2)) ;;
            -c | --call)
              _trd_shell_c "${v[p+1]-}" "${d[p+1]-0}"
              return 0 ;;
            --) p=$((p + 1)); break ;;
            -*) p=$((p + 1)) ;;
            *) break ;;
          esac
        done
        [ "$p" -lt "$nw" ] || return 0
        case ${v[p]} in [!@]*@*) v[p]=${v[p]%%@*} ;; esac
        continue ;;
      npm | pnpm | yarn | bun)
        _NODEISH=1
        _REDISPATCH=''
        _trd_pm "$cmd" $((p + 1)) "$p"
        if [ -n "$_REDISPATCH" ]; then
          p=$_REDISPATCH
          continue
        fi
        return 0 ;;
      turbo | nx)
        _NODEISH=1
        _trd_orch "$cmd" $((p + 1))
        return 0 ;;
      cd | pushd)
        _trd_cd $((p + 1))
        return 0 ;;
      export)
        _trd_export $((p + 1))
        return 0 ;;
      bash | sh | zsh | dash | ksh)
        case ${v[p+1]-} in
          -c | -[a-z]*c) _trd_shell_c "${v[p+2]-}" "${d[p+2]-0}" ;;
        esac
        return 0 ;;
      *) return 0 ;;
    esac
  done
  return 0
}

# ── state changes: cd, export ────────────────────────────────────────────────

_trd_resolve_dir() { # <base> <dir> [<dynamic>] — absolute dir, or nothing
  local base=$1 rel=$2
  [ "${3-0}" = 1 ] && return 1
  case $rel in
    '' | -) return 1 ;;
    \~) rel=$HOME ;;
    \~/*) rel=$HOME/${rel#\~/} ;;
    /*) ;;
    *)
      [ -n "$base" ] || return 1
      rel=$base/$rel ;;
  esac
  (CDPATH='' cd -- "$rel" 2>/dev/null && pwd)
}

_trd_cd() { # <position of the first argument>
  [ "$_MODE" = top ] || return 0
  if [ "$1" -ne $((nw - 1)) ]; then
    _cwd=''
    return 0
  fi
  _cwd=$(_trd_resolve_dir "$_cwd" "${v[$1]}" "${d[$1]}") || _cwd=''
  return 0
}

_trd_note_export() { # <word position of a NODE_OPTIONS=… word>
  [ "$_MODE" = top ] || return 0
  _NO_TOK[${#_NO_TOK[@]}]=${w[$1]}
  _exp_val=$(_trd_nodeopts_value "$1")
  _exp_set=1
}

# _trd_nodeopts_value <word position of a NODE_OPTIONS=… word> — the value it
# assigns, with $NODE_OPTIONS / ${NODE_OPTIONS} / ${NODE_OPTIONS:+…} and the
# like replaced by the value in effect before it: an earlier export in the same
# command, else the session's. A word without an expansion is taken as written.
_trd_nodeopts_value() {
  local cur isset=0
  if [ "${d[$1]}" != 1 ]; then
    printf '%s' "${v[$1]#*=}"
    return 0
  fi
  if [ "$_exp_set" = 1 ]; then
    cur=$_exp_val isset=1
  else
    cur=${NODE_OPTIONS-}
    [ -n "${NODE_OPTIONS+x}" ] && isset=1
  fi
  _trd_expand_nodeopts "${v[$1]#*=}" "$cur" "$isset"
}

# _trd_expand_nodeopts <text> <value> <set 0|1> — <text> with every
# NODE_OPTIONS reference expanded to <value>, the `:+ :- + -` forms included.
_trd_expand_nodeopts() {
  local t=$1 cur=$2 isset=$3 out='' rest op word depth j ch
  while :; do
    case $t in *'$'*) ;; *) break ;; esac
    out=$out${t%%\$*}
    rest=${t#*\$}
    case $rest in
      '{NODE_OPTIONS}'*)
        out=$out$cur
        t=${rest#'{NODE_OPTIONS}'} ;;
      '{NODE_OPTIONS:+'* | '{NODE_OPTIONS:-'* | '{NODE_OPTIONS+'* | '{NODE_OPTIONS-'*)
        rest=${rest#'{NODE_OPTIONS'}
        case $rest in
          :*) op=${rest:0:2} rest=${rest:2} ;;
          *) op=${rest:0:1} rest=${rest:1} ;;
        esac
        depth=1 j=0
        while [ "$j" -lt "${#rest}" ]; do
          ch=${rest:j:1}
          case $ch in
            '{') depth=$((depth + 1)) ;;
            '}')
              depth=$((depth - 1))
              [ "$depth" -eq 0 ] && break ;;
          esac
          j=$((j + 1))
        done
        word=$(_trd_expand_nodeopts "${rest:0:j}" "$cur" "$isset")
        t=${rest:j+1}
        case $op in
          :+) [ -n "$cur" ] && out=$out$word ;;
          +) [ "$isset" = 1 ] && out=$out$word ;;
          :-) if [ -n "$cur" ]; then out=$out$cur; else out=$out$word; fi ;;
          -) if [ "$isset" = 1 ]; then out=$out$cur; else out=$out$word; fi ;;
        esac ;;
      NODE_OPTIONS*)
        t=${rest#NODE_OPTIONS}
        case $t in
          [A-Za-z0-9_]*) out="$out\$NODE_OPTIONS" ;;
          *) out=$out$cur ;;
        esac ;;
      *)
        out="$out\$"
        t=$rest ;;
    esac
  done
  printf '%s' "$out$t"
}

_trd_export() { # <position of the first argument>
  local k=$1
  while [ "$k" -lt "$nw" ]; do
    if [ "${v[k]%%=*}" = NODE_OPTIONS ] && _trd_is_assign "$k"; then
      _trd_note_export "$k"
    fi
    k=$((k + 1))
  done
}

# ── budgets: heap, layer, blocks, edits ──────────────────────────────────────

# _trd_heap_of <NODE_OPTIONS value> — _HEAP = its --max-old-space-size (MB), or ''.
_trd_heap_of() {
  local -a ws=()
  local k=0 x
  _HEAP=''
  read -r -a ws <<<"$1"
  while [ "$k" -lt "${#ws[@]}" ]; do
    x=${ws[k]}
    case $x in
      --max-old-space-size=* | --max_old_space_size=*) x=${x#*=} ;;
      --max-old-space-size | --max_old_space_size)
        k=$((k + 1))
        x=${ws[k]-} ;;
      *)
        k=$((k + 1))
        continue ;;
    esac
    case $x in '' | *[!0-9]*) ;; *) _HEAP=$x ;; esac
    k=$((k + 1))
  done
}

# _trd_fit <concurrency> <workers> — D-9. Sets _FC/_FW to the parallelism to
# apply: workers lowered first, then concurrency, down to 1 each (0 workers —
# jest in band — stays 0), until concurrency × (workers + 1) × heap fits
# TRD_MEM_MB. When even the floor does not fit it records the BLOCK and leaves
# _FC/_FW at the floor, so the corrected command in the message is the floor.
_trd_fit() {
  local heap=$_SEG_HEAP mem=$_mem floor=1 np
  _FC=$1 _FW=$2
  [ -n "$heap" ] && [ -n "$mem" ] || return 0
  [ "$_FW" -lt 1 ] && floor=$_FW
  while [ "$_FW" -gt "$floor" ] && [ $((_FC * (_FW + 1) * heap)) -gt "$mem" ]; do _FW=$((_FW - 1)); done
  while [ "$_FC" -gt 1 ] && [ $((_FC * (_FW + 1) * heap)) -gt "$mem" ]; do _FC=$((_FC - 1)); done
  np=$((_FC * (_FW + 1)))
  [ $((np * heap)) -le "$mem" ] && return 0
  if [ -z "$_BLOCK_WHY" ] && [ "$_MODE" != probe ] && [ $((mem / np)) -ge 1 ]; then
    # The offered command must be one this file accepts: the floor alone still
    # exceeds the budget, so it carries the largest heap that fits (an offer in a
    # BLOCK, never a silent rewrite — D-9).
    _BLOCK_HEAP_FROM=$heap _BLOCK_HEAP_TO=$((mem / np)) _BLOCK_HEAP_SRC=$_SEG_HEAP_SRC
    _trd_block "requested $heap MB × $np processes exceeds the session memory budget $mem MB; largest heap that fits: $((mem / np)) MB" \
      "Lower the heap or raise SWARMERY_SESSION_MEM_MB; at the lowest parallelism with a $((mem / np)) MB heap the command is"
  else
    _trd_block "requested $heap MB × $np processes exceeds the session memory budget $mem MB; largest heap that fits: $((mem / np)) MB; raise SWARMERY_SESSION_MEM_MB or lower the heap"
  fi
  return 0
}

_trd_block() { # <why> [<label for the corrected command>]
  if [ "$_MODE" = probe ]; then
    _PB_K[_PB_I]=unprov
    _PB_WHY[_PB_I]=$1
    return 0
  fi
  [ -n "$_BLOCK_WHY" ] && return 0
  _BLOCK_WHY=$1
  _BLOCK_FIX=${2-}
}

# _trd_need_layer <workers> <why> <alternative> — the workers of this command
# can only be bounded by the CPU-cap layer.
_trd_need_layer() {
  local cap=$(($1 + 1))
  _LAYER_NEED=1
  if [ "$_LAYER_CAP" = 0 ] || [ "$cap" -lt "$_LAYER_CAP" ]; then _LAYER_CAP=$cap; fi
  if [ -z "$_LAYER_WHY" ]; then
    _LAYER_WHY=$2
    _LAYER_ALT=$3
  fi
}

# _trd_unprov <why> <alternative> — a command that runs tests in a way no flag
# can reach: the layer, sized after the heap check.
_trd_unprov() {
  if [ "$_MODE" = probe ]; then
    _PB_K[_PB_I]=unprov
    _PB_WHY[_PB_I]=$1
    return 0
  fi
  _trd_fit 1 "$_B"
  _trd_need_layer "$_FW" "$1" "$2"
}

_trd_edit() { # <start> <end> <text>
  _ED_S[${#_ED_S[@]}]=$1
  _ED_E[${#_ED_E[@]}]=$2
  _ED_T[${#_ED_T[@]}]=$3
}

# Edits addressed by word position in the current simple command.
_trd_insert_after() { _trd_edit "${_TK_E[${w[$1]}]}" "${_TK_E[${w[$1]}]}" "$2"; }
_trd_insert_before() { _trd_edit "${_TK_S[${w[$1]}]}" "${_TK_S[${w[$1]}]}" "$2"; }
_trd_replace() { _trd_edit "${_TK_S[${w[$1]}]}" "${_TK_E[${w[$1]}]}" "$2"; }

# _trd_apply [<start> <end> <text>] — the command with every edit applied; with
# the optional extra edit, [start, end) is replaced by <text> and the edits
# recorded inside that range are dropped. Edits at one position keep the order
# they were recorded in.
_trd_apply() {
  local out=$_TRD_CMD xs=${1--1} xe=${2--1} xt=${3-}
  local -a S=() E=() T=() used=()
  local k=0 m=0 best bs
  while [ "$k" -lt "${#_ED_S[@]}" ]; do
    if [ "$xs" -lt 0 ] || [ "${_ED_S[k]}" -lt "$xs" ] || [ "${_ED_S[k]}" -gt "$xe" ]; then
      S[${#S[@]}]=${_ED_S[k]} E[${#E[@]}]=${_ED_E[k]} T[${#T[@]}]=${_ED_T[k]}
    fi
    k=$((k + 1))
  done
  if [ "$xs" -ge 0 ]; then
    S[${#S[@]}]=$xs E[${#E[@]}]=$xe T[${#T[@]}]=$xt
  fi
  while [ "$m" -lt "${#S[@]}" ]; do
    best=-1 bs=-1 k=0
    while [ "$k" -lt "${#S[@]}" ]; do
      if [ "${used[k]-0}" != 1 ] && [ "${S[k]}" -ge "$bs" ]; then
        best=$k bs=${S[k]}
      fi
      k=$((k + 1))
    done
    used[best]=1
    out="${out:0:${S[best]}}${T[best]}${out:${E[best]}}"
    m=$((m + 1))
  done
  printf '%s' "$out"
}

_trd_dq_escape() { # <text> — escaped for use inside double quotes
  local t=$1
  t=${t//\\/\\\\}
  t=${t//\"/\\\"}
  t=${t//\$/\\\$}
  t=${t//\`/\\\`}
  printf '%s' "$t"
}

# _trd_merge_text <raw value> <missing entries> — the value with the entries
# appended, its own quoting kept (D-10).
_trd_merge_text() {
  local raw=$1 miss=$2 inner
  case $raw in
    '')
      printf '"%s"' "$(_trd_dq_escape "$miss")"
      return 0 ;;
    \'*\')
      inner=${raw#\'}
      inner=${inner%\'}
      case $inner$miss in
        *\'*) ;;
        *) printf "'%s %s'" "$inner" "$miss"; return 0 ;;
      esac ;;
    \"*\")
      inner=${raw#\"}
      inner=${inner%\"}
      case $inner in
        *\"*) ;;
        *) printf '"%s %s"' "$inner" "$(_trd_dq_escape "$miss")"; return 0 ;;
      esac ;;
  esac
  case $raw in
    *[!A-Za-z0-9_./:=,@%+{}\$-]*) printf '%s" %s"' "$raw" "$(_trd_dq_escape "$miss")" ;;
    *) printf '"%s %s"' "$raw" "$(_trd_dq_escape "$miss")" ;;
  esac
}

# _trd_merge_nodeopts <extra entry> [<heap from> <heap to>] — D-10 edits for
# every NODE_OPTIONS assignment the command makes, plus (for a BLOCK message
# only) its --max-old-space-size=<from> written as <to>.
_trd_merge_nodeopts() {
  local -a ents=()
  local t e val miss raw name text hf=${2-} ht=${3-}
  read -r -a ents <<<"${TRD_DAEMON_NODE_OPTIONS-} ${1-}"
  [ "${#ents[@]}" -gt 0 ] || [ -n "$hf" ] || return 0
  for t in ${_NO_TOK[@]+"${_NO_TOK[@]}"}; do
    val=${_TK_V[t]#*=}
    miss=''
    for e in ${ents[@]+"${ents[@]}"}; do
      case " $val " in *" $e "*) continue ;; esac
      # A value built on $NODE_OPTIONS inherits the daemon's entries (the
      # session value, or an earlier assignment this loop merges too); only the
      # extra entry can be missing from it.
      # shellcheck disable=SC2016  # the $ is literal text of the command
      case $val in
        *'$NODE_OPTIONS'* | *'${NODE_OPTIONS'*) [ "$e" = "${1-}" ] || continue ;;
      esac
      case " $miss " in *" $e "*) continue ;; esac
      miss="${miss:+$miss }$e"
    done
    raw=${_TRD_CMD:${_TK_S[t]}:${_TK_E[t]}-${_TK_S[t]}}
    name=${raw%%=*}
    text=${raw#*=}
    [ -n "$miss" ] && text=$(_trd_merge_text "$text" "$miss")
    if [ -n "$hf" ]; then
      e=$text
      text=${text//--max-old-space-size=$hf/--max-old-space-size=$ht}
      text=${text//--max_old_space_size=$hf/--max_old_space_size=$ht}
      # The heap reached this value through $NODE_OPTIONS: a later flag wins,
      # in V8 and in _trd_heap_of alike.
      [ "$text" = "$e" ] && text=$(_trd_merge_text "$text" "--max-old-space-size=$ht")
    fi
    [ "$text" = "${raw#*=}" ] && continue
    _trd_edit $((_TK_S[t] + ${#name} + 1)) "${_TK_E[t]}" "$text"
  done
}

# _trd_named_cap <text> — the lowest n of every cpu-cap-<n>.cjs named in the
# text (a preload that carries its cap in its name), or 0 when none is.
_trd_named_cap() {
  local t=$1 n best=0
  while :; do
    case $t in *cpu-cap-[0-9]*) ;; *) break ;; esac
    t=${t#*cpu-cap-}
    n=${t%%[!0-9]*}
    t=${t#"$n"}
    [ -n "$n" ] || continue
    n=$((10#$n))
    case $t in
      .cjs*) if [ "$n" -gt 0 ] && { [ "$best" = 0 ] || [ "$n" -lt "$best" ]; }; then best=$n; fi ;;
    esac
  done
  printf '%s' "$best"
}

_trd_finish() {
  local prefix='' capentry='' adds='' sess=${SWARMERY_CPU_CAP-} missing=0 have out a b msg
  local hf='' ht=''
  if [ "$_LAYER_NEED" = 1 ]; then
    case $sess in '' | *[!0-9]*) sess='' ;; esac
    have=$(_trd_named_cap "${TRD_DAEMON_NODE_OPTIONS-} $_TRD_CMD")
    if [ "$have" -gt 0 ] && [ "$have" -le "$_LAYER_CAP" ]; then
      : # a preload carrying a low enough cap in its name already reaches it
    elif [ -n "${TRD_CPU_CAP_FILE-}" ]; then
      capentry="--require=${TRD_CPU_CAP_FILE%.cjs}-$_LAYER_CAP.cjs"
      adds=$capentry
    elif [ -n "$sess" ] && [ "$sess" -le "$_LAYER_CAP" ]; then
      :
    elif [ -n "$sess" ]; then
      case $_TRD_CMD in
        *"export SWARMERY_CPU_CAP=$_LAYER_CAP;"*) ;;
        *) prefix="export SWARMERY_CPU_CAP=$_LAYER_CAP; " ;;
      esac
    else
      missing=1
    fi
  fi
  if [ -n "$_BLOCK_HEAP_TO" ]; then
    if [ "$_BLOCK_HEAP_SRC" = cmd ]; then
      hf=$_BLOCK_HEAP_FROM ht=$_BLOCK_HEAP_TO
    else
      adds="${adds:+$adds }--max-old-space-size=$_BLOCK_HEAP_TO"
    fi
  fi
  [ -n "$adds" ] && prefix="export NODE_OPTIONS=\"\${NODE_OPTIONS:+\$NODE_OPTIONS }$(_trd_dq_escape "$adds")\"; $prefix"
  _trd_merge_nodeopts "$capentry" "$hf" "$ht"
  if [ -n "$_BLOCK_WHY" ]; then
    msg="$_TRD_TAG: $_BLOCK_WHY"
    [ -n "$_BLOCK_FIX" ] && msg="$msg. $_BLOCK_FIX: $prefix$(_trd_apply)"
    printf 'BLOCK\t%s\n' "$msg"
    return 0
  fi
  if [ "$missing" = 1 ]; then
    msg="$_TRD_TAG: $_LAYER_WHY"
    if [ "$_SPLIT" = 1 ]; then
      a=$(_trd_apply "$_SPLIT_S" "$_SPLIT_E" "$_SPLIT_A")
      b=$(_trd_apply "$_SPLIT_S" "$_SPLIT_E" "$_SPLIT_B")
      msg="$msg. Run the other tasks and the tests as two commands: $a  then: $b"
    elif [ -n "$_LAYER_ALT" ]; then
      msg="$msg. $_LAYER_ALT"
    else
      msg="$msg. Give the runner an explicit limit (jest/vitest --maxWorkers=$_B, playwright --workers=$_B) where it is invoked"
    fi
    printf 'BLOCK\t%s\n' "$msg"
    return 0
  fi
  if [ "${#_ED_S[@]}" -eq 0 ] && [ -z "$prefix" ]; then
    printf 'PASS\n'
    return 0
  fi
  out=$(_trd_apply)
  printf 'REWRITE\t%s%s\n' "$prefix" "$out"
}

# ── direct runners ────────────────────────────────────────────────────────────

_trd_flag() { # <family> — the worker flag stem
  case $1 in
    jest | vitest) printf '%s' '--maxWorkers=' ;;
    playwright) printf '%s' '--workers=' ;;
    go) printf '%s' '-p=' ;;
  esac
}

# _trd_limit_scan <family> <first word position> — the limit already written
# among the words from there up to a `--`:
#   _LS_STATE none | ok (≤ B) | over (> B, a percentage or computed) | band
#   _LS_K word holding the value, _LS_KEEP the text kept before it, _LS_N value,
#   _LS_DD position of the `--`, or -1.
_trd_limit_scan() {
  local fam=$1 k=$2 a
  _LS_STATE=none _LS_K=-1 _LS_KEEP='' _LS_N='' _LS_DD=-1
  while [ "$k" -lt "$nw" ]; do
    a=${v[k]}
    if [ "$a" = -- ]; then
      _LS_DD=$k
      break
    fi
    case $fam:$a in
      jest:--maxWorkers=* | jest:--max-workers=* | vitest:--maxWorkers=* | vitest:--max-workers=* | \
      playwright:--workers=* | playwright:-j=* | go:-p=* | go:--p=*)
        _LS_K=$k _LS_KEEP="${a%%=*}=" _LS_N=${a#*=} _LS_STATE=set ;;
      jest:--maxWorkers | jest:--max-workers | jest:-w | vitest:--maxWorkers | vitest:--max-workers | \
      playwright:--workers | playwright:-j | go:-p | go:--p)
        if [ $((k + 1)) -ge "$nw" ] || [ "${v[k+1]}" = -- ]; then
          # No value follows: the flag word itself gets the value.
          _LS_K=$k _LS_KEEP="$a " _LS_N='' _LS_STATE=set
        else
          _LS_K=$((k + 1)) _LS_KEEP='' _LS_N=${v[k+1]} _LS_STATE=set
          k=$((k + 1))
        fi ;;
      jest:--runInBand | jest:-i | jest:--runInBand=true | vitest:--no-file-parallelism | \
      vitest:--fileParallelism=false | vitest:--file-parallelism=false)
        [ "$_LS_STATE" = none ] && _LS_STATE=band ;;
    esac
    k=$((k + 1))
  done
  if [ "$_LS_STATE" = set ]; then
    _LS_STATE=over
    case $_LS_N in
      '' | *[!0-9]*) ;;
      *)
        if [ "${d[_LS_K]-0}" != 1 ] && [ "$_LS_N" -le "$_B" ]; then _LS_STATE=ok; fi ;;
    esac
  fi
  return 0
}

# _trd_band_workers <family> — workers of a runner told to run in band.
_trd_band_workers() { if [ "$1" = jest ]; then printf 0; else printf 1; fi; }

_trd_runner() { # <family> <first argument position>
  local fam=$1 a=$2 wk flag
  _trd_limit_scan "$fam" "$a"
  if [ "$_MODE" = probe ]; then
    _PB_K[_PB_I]=runner _PB_FAM[_PB_I]=$fam _PB_LIM[_PB_I]=$_LS_STATE _PB_N[_PB_I]=$_LS_N
    if [ "$_LS_DD" -ge 0 ]; then
      _PB_K[_PB_I]=unprov
      _PB_WHY[_PB_I]='its runner takes positional arguments after "--", where a passed-through flag would land'
    fi
    return 0
  fi
  case $_LS_STATE in
    none | over) wk=$_B ;;
    ok) wk=$_LS_N ;;
    band) wk=$(_trd_band_workers "$fam") ;;
  esac
  if [ "$fam" = go ]; then
    _FC=1 _FW=$wk
  else
    _trd_fit 1 "$wk"
  fi
  flag=$(_trd_flag "$fam")
  case $_LS_STATE in
    none)
      if [ "$fam" = go ]; then
        _trd_insert_after $((a - 1)) " -p $_FW"
      elif [ "$_LS_DD" -ge 0 ]; then
        _trd_insert_before "$_LS_DD" "$flag$_FW "
      else
        _trd_insert_after $((nw - 1)) " $flag$_FW"
      fi ;;
    ok) [ "$_FW" -lt "$_LS_N" ] && _trd_replace "$_LS_K" "$_LS_KEEP$_FW" ;;
    over) _trd_replace "$_LS_K" "$_LS_KEEP$_FW" ;;
  esac
  return 0
}

_trd_shell_c() { # <script text> <dynamic>
  local res
  [ "${2-0}" = 1 ] && return 0
  if [ "$_MODE" = probe ]; then
    # Decided on its own, in a subshell (it overwrites the parser's state),
    # with no layer and no heap budget: anything but PASS runs tests.
    res=$(TRD_CPU_CAP_FILE='' SWARMERY_CPU_CAP='' TRD_DAEMON_NODE_OPTIONS='' TRD_MEM_MB=off trd_decide "$1" "$_cwd" "$_B")
    if [ "$res" != PASS ]; then
      _PB_K[_PB_I]=unprov
      _PB_WHY[_PB_I]='it runs a shell string'
    fi
    return 0
  fi
  res=$(trd_decide "$1" "$_cwd" "$_B")
  case $res in
    PASS) ;;
    REWRITE*) _trd_block "the tests run inside a shell string, where no limit can be added in place; run them directly: ${res#*	}" ;;
    BLOCK*)
      res=${res#*	}
      _trd_block "${res#"$_TRD_TAG: "}" ;;
  esac
  return 0
}

# ── workspaces ────────────────────────────────────────────────────────────────

# _trd_up_find <dir> <predicate> — the first of <dir> and its ancestors for
# which <predicate dir> holds; stops at the git root and never tests $HOME.
_trd_up_find() {
  local dir=$1 fn=$2
  [ -n "$dir" ] || return 1
  while :; do
    [ "$dir" = "$HOME" ] && return 1
    if "$fn" "$dir"; then
      printf '%s' "$dir"
      return 0
    fi
    [ -e "$dir/.git" ] && return 1
    [ "$dir" = / ] && return 1
    dir=${dir%/*}
    [ -n "$dir" ] || dir=/
  done
}

_trd_has_pkg() { [ -f "$1/package.json" ]; }

_trd_is_ws_root() {
  [ -f "$1/pnpm-workspace.yaml" ] && return 0
  [ -f "$1/package.json" ] && jq -e '.workspaces' "$1/package.json" >/dev/null 2>&1
}

_trd_is_turbo_root() { [ -f "$1/turbo.json" ] || [ -f "$1/turbo.jsonc" ]; }
_trd_is_nx_root() { [ -f "$1/nx.json" ]; }

# _trd_ws_pkgs <root> — the workspace package dirs, one per line.
_trd_ws_pkgs() {
  local root=$1 pat dir
  {
    if [ -f "$root/pnpm-workspace.yaml" ]; then
      sed -n '/^packages:/,/^[^[:space:]-]/p' "$root/pnpm-workspace.yaml" |
        sed -nE "s/^[[:space:]]*-[[:space:]]*['\"]?([^'\"#[:space:]]+)['\"]?.*$/\\1/p"
    elif [ -f "$root/package.json" ]; then
      jq -r '(.workspaces | if type == "object" then .packages else . end) // [] | .[]' "$root/package.json" 2>/dev/null
    fi
  } | while IFS= read -r pat; do
    case $pat in '' | '!'*) continue ;; esac
    pat=${pat%/}
    # Unquoted on purpose: the workspace glob must expand (one level; `**`
    # without globstar matches one level too).
    # shellcheck disable=SC2231
    for dir in "$root"/$pat; do
      if [ -f "$dir/package.json" ]; then printf '%s\n' "$dir"; fi
    done
  done
}

# _trd_ws_match <root> <cwd> <selector> — package dirs a filter selects: an
# exact name, or a ./path (also {./path}); 1 for anything else.
_trd_ws_match() {
  local root=$1 base=$2 sel=$3 dir found=1
  case $sel in
    '{'*'}') sel=${sel#\{} sel=${sel%\}} ;;
  esac
  case $sel in
    .* | /*)
      dir=$(_trd_resolve_dir "$base" "$sel") || return 1
      [ -f "$dir/package.json" ] || return 1
      printf '%s\n' "$dir"
      return 0 ;;
    '' | *[*^!]* | *...*) return 1 ;;
  esac
  while IFS= read -r dir; do
    [ -n "$dir" ] || continue
    if [ "$(jq -r '.name // empty' "$dir/package.json" 2>/dev/null)" = "$sel" ]; then
      printf '%s\n' "$dir"
      found=0
    fi
  done <<EOF
$(_trd_ws_pkgs "$root")
EOF
  return "$found"
}

# _trd_body_probe <pkgdir> <script> — what a package.json script runs, as one
# record of fields separated by \037: kind fam lim n pre post layer alt why,
# computed in the caller's $( ) subshell so its state is untouched:
#   missing  no such script            none    runs no test runner
#   runner   its last command is a runner (fam, lim none|ok|band, n)
#   orch     its last command is turbo/nx: append pre (orchestrator flags) and
#            post (runner flags after `--`; @W@ = workers); layer 1 = the
#            workers need the CPU-cap layer
#   over     it sets a worker limit above the budget   unprov  anything else
#   unknown  it could not be read (no jq, unreadable package.json, nested too
#            deep): the caller decides by the script name (_trd_testlike)
# A script that calls another package script (`npm run x`, `pnpm x`, `yarn x`)
# or a shell string (`sh -c '…'`) is followed into it, bounded by _TRD_DEPTH:
# it counts as a test run only when what it calls runs one.
# alt is the script body with the limit applied, for a BLOCK message.
# It overwrites the parser's globals, so every caller runs it inside $( ).
_trd_body_probe() {
  local pj=$1/package.json body i last u=$_TRD_US
  _TRD_DEPTH=$((${_TRD_DEPTH:-0} + 1))
  if [ ! -f "$pj" ]; then
    printf 'missing%s\n' "$u$u$u$u$u$u$u$u"
    return 0
  fi
  if ! command -v jq >/dev/null 2>&1 ||
    ! body=$(jq -r --arg s "$2" '.scripts[$s] // empty | tostring' "$pj" 2>/dev/null); then
    printf 'unknown%scannot read %s\n' "$u$u$u$u$u$u$u$u" "$pj"
    return 0
  fi
  if [ -z "$body" ]; then
    printf 'missing%s\n' "$u$u$u$u$u$u$u$u"
    return 0
  fi
  if [ "$_TRD_DEPTH" -gt 3 ]; then
    printf 'unknown%sscripts nest too deep\n' "$u$u$u$u$u$u$u$u"
    return 0
  fi
  _TRD_CMD=$body _cwd=$1 _MODE=probe _PB_I=-1
  _PB_K=() _PB_FAM=() _PB_LIM=() _PB_N=() _PB_PRE=() _PB_POST=() _PB_LAYER=() _PB_WHY=()
  _ED_S=() _ED_E=() _ED_T=()
  if ! _trd_tokenize "$body"; then
    printf 'unprov%scannot parse script "%s"\n' "$u$u$u$u$u$u$u$u" "$2"
    return 0
  fi
  _trd_walk
  if [ "$_PB_I" -lt 0 ]; then
    printf 'none%s\n' "$u$u$u$u$u$u$u$u"
    return 0
  fi
  last=$_PB_I
  i=0
  while [ "$i" -lt "$last" ]; do
    case ${_PB_K[i]} in
      runner | orch | unprov | pm)
        _trd_probe_alt "$body" "$1" "script \"$2\" in $pj runs \"$body\": a test runner is not its last command, so a flag passed to the script would not reach it" unprov
        return 0 ;;
    esac
    i=$((i + 1))
  done
  case ${_PB_K[last]} in
    none) printf 'none%s\n' "$u$u$u$u$u$u$u$u" ;;
    runner)
      if [ "${_PB_LIM[last]}" = over ]; then
        _trd_probe_alt "$body" "$1" "script \"$2\" in $pj runs \"$body\", a worker limit above the budget $_B" over
      else
        printf 'runner%s%s%s%s%s%s%s\n' "$u" "${_PB_FAM[last]}" "$u" "${_PB_LIM[last]}" "$u" "${_PB_N[last]}" "$u$u$u$u$u"
      fi ;;
    orch)
      printf 'orch%s%s%s%s%s%s%s\n' "$u$u$u$u" "${_PB_PRE[last]}" "$u" "${_PB_POST[last]}" "$u" "${_PB_LAYER[last]}" "$u$u" ;;
    pm)
      printf 'unprov%sscript "%s" in %s runs another package script ("%s")\n' "$u$u$u$u$u$u$u$u" "$2" "$pj" "$body" ;;
    *)
      printf 'unprov%sscript "%s" in %s: %s\n' "$u$u$u$u$u$u$u$u" "$2" "$pj" "${_PB_WHY[last]}" ;;
  esac
}

# _trd_probe_alt <body> <dir> <why> <kind> — the record for a script that has
# to be run by hand, with its body rewritten as the alternative.
_trd_probe_alt() {
  local res alt='' u=$_TRD_US
  res=$(TRD_CPU_CAP_FILE='' SWARMERY_CPU_CAP='' TRD_MEM_MB=off trd_decide "$1" "$2" "$_B")
  case $res in REWRITE*) alt=${res#*	} ;; esac
  printf '%s%s%s%s%s\n' "$4" "$u$u$u$u$u$u$u" "$alt" "$u" "$3"
}

# _trd_read_rec <record> — splits a _trd_body_probe record into R_KIND R_FAM
# R_LIM R_N R_PRE R_POST R_LAYER R_ALT R_WHY.
_trd_read_rec() {
  IFS=$_TRD_US read -r R_KIND R_FAM R_LIM R_N R_PRE R_POST R_LAYER R_ALT R_WHY <<EOF
$1
EOF
}

# _trd_testlike <script or task name> — the name alone says it runs tests; the
# rule for a script or task whose body could not be read.
_trd_testlike() {
  case $1 in *test* | *e2e* | *spec*) return 0 ;; esac
  return 1
}

# ── package-manager scripts ──────────────────────────────────────────────────

_trd_pm() { # <pm> <first word after it> <position of the pm word>
  local pm=$1 k=$2 pmpos=$3 dir=$_cwd sub sk=-1 script='' recursive=0 wsc_k=-1 wsc_n='' wsname='' a
  local -a filters=() wss=()
  while [ "$k" -lt "$nw" ]; do
    a=${v[k]}
    case $pm:$a in
      pnpm:-C | pnpm:--dir | npm:--prefix | yarn:--cwd | bun:--cwd)
        dir=$(_trd_resolve_dir "$dir" "${v[k+1]-}" "${d[k+1]-0}") || dir=''
        k=$((k + 2)) ;;
      pnpm:--dir=* | npm:--prefix=* | yarn:--cwd=* | bun:--cwd=*)
        dir=$(_trd_resolve_dir "$dir" "${a#*=}" "${d[k]}") || dir=''
        k=$((k + 1)) ;;
      pnpm:-F | pnpm:--filter)
        filters[${#filters[@]}]=${v[k+1]-}
        k=$((k + 2)) ;;
      pnpm:--filter=*)
        filters[${#filters[@]}]=${a#*=}
        k=$((k + 1)) ;;
      pnpm:-r | pnpm:--recursive | npm:-ws | npm:--workspaces | npm:--workspaces=true)
        recursive=1
        k=$((k + 1)) ;;
      pnpm:--workspace-concurrency)
        if [ $((k + 1)) -ge "$nw" ]; then
          wsc_k=$k wsc_n=''
        else
          wsc_k=$((k + 1)) wsc_n=${v[k+1]}
        fi
        k=$((k + 2)) ;;
      pnpm:--workspace-concurrency=*)
        wsc_k=$k wsc_n=${a#*=}
        k=$((k + 1)) ;;
      pnpm:-w | pnpm:--workspace-root)
        dir=$(_trd_up_find "$dir" _trd_is_ws_root) || dir=''
        k=$((k + 1)) ;;
      npm:-w | npm:--workspace)
        wss[${#wss[@]}]=${v[k+1]-}
        k=$((k + 2)) ;;
      npm:--workspace=*)
        wss[${#wss[@]}]=${a#*=}
        k=$((k + 1)) ;;
      pnpm:--reporter | pnpm:--loglevel | npm:--loglevel | npm:--registry | npm:--userconfig | npm:--cache)
        k=$((k + 2)) ;;
      *:--) break ;;
      *:-*) k=$((k + 1)) ;;
      *) break ;;
    esac
  done
  sub=${v[k]-}
  [ -n "$sub" ] || return 0
  if [ "${d[k]-0}" = 1 ]; then
    _trd_pm_unprov "the script name \"$sub\" is computed at run time"
    return 0
  fi
  case $pm:$sub in
    pnpm:exec | pnpm:dlx | npm:exec | npm:x | yarn:exec | yarn:dlx | bun:x)
      k=$((k + 1))
      while [ "$k" -lt "$nw" ]; do
        case ${v[k]} in
          --) k=$((k + 1)); break ;;
          -c | --call) _trd_shell_c "${v[k+1]-}" "${d[k+1]-0}"; return 0 ;;
          -*) k=$((k + 1)) ;;
          *) break ;;
        esac
      done
      [ "$k" -lt "$nw" ] && _REDISPATCH=$k
      return 0 ;;
    npm:jest | npm:vitest | npm:playwright | npm:turbo | npm:nx) return 0 ;;
    *:jest | *:vitest | *:playwright | *:turbo | *:nx)
      _REDISPATCH=$k
      return 0 ;;
    bun:test) return 0 ;; # bun's own in-process runner: no worker pool to bound
    npm:test | npm:t | npm:tst | pnpm:test | pnpm:t | pnpm:tst | yarn:test)
      script=test sk=$k ;;
    npm:start | npm:stop | npm:restart)
      script=$sub sk=$k ;;
    npm:run | npm:run-script | npm:rum | npm:urn | pnpm:run | pnpm:run-script | yarn:run | bun:run)
      sk=$((k + 1)) ;;
    yarn:workspace)
      wsname=${v[k+1]-}
      k=$((k + 2))
      case ${v[k]-} in
        run) sk=$((k + 1)) ;;
        jest | vitest | playwright | turbo | nx) _REDISPATCH=$k; return 0 ;;
        *) sk=$k ;;
      esac ;;
    yarn:workspaces)
      _trd_pm_unprov "\"yarn workspaces\" runs the script in several workspaces"
      return 0 ;;
    npm:*) return 0 ;;
    pnpm:add | pnpm:audit | pnpm:bin | pnpm:c | pnpm:config | pnpm:create | pnpm:dedupe | pnpm:deploy | \
    pnpm:doctor | pnpm:env | pnpm:fetch | pnpm:help | pnpm:i | pnpm:import | pnpm:init | pnpm:install | \
    pnpm:la | pnpm:licenses | pnpm:link | pnpm:list | pnpm:ll | pnpm:ln | pnpm:ls | pnpm:outdated | \
    pnpm:pack | pnpm:patch | pnpm:patch-commit | pnpm:patch-remove | pnpm:prune | pnpm:publish | \
    pnpm:rb | pnpm:rebuild | pnpm:remove | pnpm:rm | pnpm:root | pnpm:self-update | pnpm:server | \
    pnpm:setup | pnpm:store | pnpm:un | pnpm:uninstall | pnpm:unlink | pnpm:up | pnpm:update | \
    pnpm:upgrade | pnpm:why | pnpm:approve-builds | pnpm:cache | pnpm:ci | \
    yarn:add | yarn:audit | yarn:autoclean | yarn:bin | yarn:cache | yarn:check | yarn:config | \
    yarn:constraints | yarn:dedupe | yarn:explain | yarn:generate-lock-entry | yarn:global | yarn:help | \
    yarn:import | yarn:info | yarn:init | yarn:install | yarn:licenses | yarn:link | yarn:list | \
    yarn:login | yarn:logout | yarn:npm | yarn:outdated | yarn:owner | yarn:pack | \
    yarn:patch | yarn:patch-commit | yarn:plugin | yarn:policies | yarn:publish | yarn:rebuild | \
    yarn:remove | yarn:search | yarn:set | yarn:stage | yarn:tag | yarn:team | yarn:unlink | \
    yarn:unplug | yarn:up | yarn:upgrade | yarn:upgrade-interactive | yarn:version | yarn:versions | \
    yarn:why | bun:add | bun:a | bun:build | bun:create | bun:i | bun:init | bun:install | bun:link | \
    bun:outdated | bun:patch | bun:pm | bun:publish | bun:remove | bun:repl | bun:rm | bun:update | \
    bun:upgrade | bun:audit | bun:info | bun:exec)
      return 0 ;;
    *) script=$sub sk=$k ;;
  esac
  if [ -z "$script" ]; then
    while [ "$sk" -lt "$nw" ]; do
      case ${v[sk]} in -*) sk=$((sk + 1)) ;; *) break ;; esac
    done
    [ "$sk" -lt "$nw" ] || return 0
    script=${v[sk]}
    if [ "${d[sk]}" = 1 ]; then
      _trd_pm_unprov "the script name \"$script\" is computed at run time"
      return 0
    fi
  fi
  if [ "$pm" = npm ]; then
    # npm reads its own flags anywhere before `--`, after the script name too.
    a=$((sk + 1))
    while [ "$a" -lt "$nw" ] && [ "${v[a]}" != -- ]; do
      case ${v[a]} in
        -w | --workspace) wss[${#wss[@]}]=${v[a+1]-}; a=$((a + 1)) ;;
        --workspace=*) wss[${#wss[@]}]=${v[a]#*=} ;;
        -ws | --workspaces | --workspaces=true) recursive=1 ;;
      esac
      a=$((a + 1))
    done
  fi
  _trd_pm_script
}

_trd_pm_unprov() {
  _trd_unprov "$1" ''
  if [ "$_MODE" = probe ]; then _PB_K[_PB_I]=pm; fi
  return 0
}

# _trd_pm_script — reads pm, dir, script, sk, recursive, filters, wss, wsname,
# wsc_k, wsc_n, pmpos from _trd_pm.
_trd_pm_script() {
  local pkgs='' root pdir m f multi=0 cnt=0 why=''
  local anytest=0 fams='' bad='' badalt='' unp='' unpalt='' orch=0 opre='' opost='' olayer=0 nmax=-1 needflag=0 nb
  if [ "${#filters[@]}" -gt 0 ] || [ "${#wss[@]}" -gt 0 ] || [ "$recursive" = 1 ] || [ -n "$wsname" ]; then
    if ! root=$(_trd_up_find "$dir" _trd_is_ws_root); then
      why="no workspace root was found above ${dir:-an unknown directory} for \"$script\""
    elif [ "$recursive" = 1 ]; then
      pkgs=$(_trd_ws_pkgs "$root")
      multi=1
    else
      for f in ${filters[@]+"${filters[@]}"} ${wss[@]+"${wss[@]}"} ${wsname:+"$wsname"}; do
        if ! m=$(_trd_ws_match "$root" "$dir" "$f"); then
          why="the package selector \"$f\" could not be resolved to a package.json"
          break
        fi
        pkgs="$pkgs$m"$'\n'
      done
    fi
  elif ! pkgs=$(_trd_up_find "$dir" _trd_has_pkg); then
    why="no package.json was found above ${dir:-an unknown directory} for \"$script\""
  fi
  if [ -n "$why" ]; then
    # Nothing to read: only a test-looking script name counts as a test run.
    _trd_testlike "$script" || return 0
    _trd_unprov "$why" ''
    if [ "$_MODE" = probe ]; then _PB_K[_PB_I]=pm; fi
    return 0
  fi
  if [ "$_MODE" = probe ]; then
    # A script calling another one: a test run only when the one it calls is.
    while IFS= read -r pdir; do
      [ -n "$pdir" ] || continue
      _trd_read_rec "$(_trd_body_probe "$pdir" "$script")"
      case $R_KIND in
        missing | none) ;;
        unknown) _trd_testlike "$script" && anytest=1 ;;
        *) anytest=1 ;;
      esac
    done <<EOF
$pkgs
EOF
    if [ "$anytest" = 1 ]; then _PB_K[_PB_I]=pm; fi
    return 0
  fi
  while IFS= read -r pdir; do
    [ -n "$pdir" ] || continue
    cnt=$((cnt + 1))
    _trd_read_rec "$(_trd_body_probe "$pdir" "$script")"
    case $R_KIND in
      missing | none) ;;
      unknown)
        if _trd_testlike "$script"; then
          anytest=1
          if [ -z "$unp" ]; then unp=$R_WHY unpalt=''; fi
        fi ;;
      runner)
        anytest=1
        case " $fams " in *" $R_FAM "*) ;; *) fams="${fams:+$fams }$R_FAM" ;; esac
        case $R_LIM in
          none) needflag=1 ;;
          ok) [ "$R_N" -gt "$nmax" ] && nmax=$R_N ;;
          band)
            nb=$(_trd_band_workers "$R_FAM")
            [ "$nb" -gt "$nmax" ] && nmax=$nb ;;
        esac ;;
      orch)
        anytest=1 orch=1 opre=$R_PRE opost=$R_POST olayer=$R_LAYER ;;
      over)
        anytest=1
        if [ -z "$bad" ]; then bad=$R_WHY badalt=$R_ALT; fi ;;
      *)
        anytest=1
        if [ -z "$unp" ]; then unp=$R_WHY unpalt=$R_ALT; fi ;;
    esac
  done <<EOF
$pkgs
EOF
  [ "$cnt" -gt 1 ] && multi=1
  [ "$anytest" = 1 ] || return 0
  if [ -n "$bad" ]; then
    if [ -n "$badalt" ]; then
      _trd_block "$bad; lower it in the script, or run its commands directly with the limit: $badalt"
    else
      _trd_block "$bad; lower it in the script"
    fi
    return 0
  fi
  if [ "$multi" = 1 ] && [ "$pm" = pnpm ]; then
    case $wsc_n in
      0 | 1) ;;
      *)
        if [ "$wsc_k" -lt 0 ]; then
          _trd_insert_after "$pmpos" ' --workspace-concurrency=1'
        else
          case ${v[wsc_k]} in
            --workspace-concurrency=* | --workspace-concurrency) _trd_replace "$wsc_k" '--workspace-concurrency=1' ;;
            *) _trd_replace "$wsc_k" 1 ;;
          esac
        fi ;;
    esac
  fi
  if [ -n "$unp" ] || { [ "$orch" = 1 ] && [ "$multi" = 1 ]; }; then
    _trd_unprov "${unp:-several packages run the orchestrator script \"$script\"}" \
      "${unpalt:+Run its commands directly with the limit: $unpalt}"
    return 0
  fi
  if [ "$orch" = 1 ]; then
    _trd_fit 1 "$_B"
    _trd_pm_append "${opre//@W@/$_FW}" "${opost//@W@/$_FW}"
    if [ "$olayer" = 1 ]; then
      _trd_need_layer "$_FW" "script \"$script\" runs an orchestrator over the tests and other tasks, so a worker flag would reach them all, and the CPU-cap preload is not available" ''
    fi
    return 0
  fi
  case $fams in
    *' '*)
      case $fams in
        *playwright* | *go*)
          _trd_unprov "the selected packages run different test runners for \"$script\" ($fams), so no single worker flag fits them all" ''
          return 0 ;;
      esac ;;
  esac
  _trd_pm_flags "${fams%% *}" "$fams" "$needflag" "$nmax"
}

# _trd_pm_flags <family> <families> <needflag> <largest written limit> — the
# runner flag through the package manager's passthrough.
_trd_pm_flags() {
  local fam=$1 fams=$2 need=$3 nmax=$4 ustart scanfam wk q
  case $fams in *' '*) scanfam=vitest ;; *) scanfam=$fam ;; esac
  ustart=$((sk + 1))
  if [ "$pm" = npm ]; then
    ustart=$nw
    q=$((sk + 1))
    while [ "$q" -lt "$nw" ]; do
      if [ "${v[q]}" = -- ]; then
        ustart=$((q + 1))
        break
      fi
      q=$((q + 1))
    done
  fi
  _trd_limit_scan "$scanfam" "$ustart"
  if [ "$need" = 0 ] || [ "$_LS_STATE" = ok ] || [ "$_LS_STATE" = band ]; then
    # Every script carries its own limit, or the caller passed one in.
    wk=$nmax
    if [ "$_LS_STATE" = ok ] && [ "$_LS_N" -gt "$wk" ]; then wk=$_LS_N; fi
    if [ "$_LS_STATE" = band ] && [ "$wk" -lt 0 ]; then wk=$(_trd_band_workers "$scanfam"); fi
    [ "$wk" -lt 0 ] && wk=$_B
    _trd_fit 1 "$wk"
    if [ "$_FW" -lt "$wk" ]; then
      if [ "$_LS_STATE" = ok ]; then
        _trd_replace "$_LS_K" "$_LS_KEEP$_FW"
      else
        _trd_pm_append "$(_trd_flag "$fam")$_FW" ''
      fi
    fi
    return 0
  fi
  _trd_fit 1 "$_B"
  if [ "$_LS_STATE" = over ]; then
    _trd_replace "$_LS_K" "$_LS_KEEP$_FW"
  else
    _trd_pm_append "$(_trd_flag "$fam")$_FW" ''
  fi
}

# _trd_pm_append <pre> <post> — appends arguments for the script through the
# package manager: <pre> right after the script's own arguments (before a `--`
# the caller wrote), <post> after a `--` (the runner arguments of an
# orchestrator script). Reads pm, sk.
_trd_pm_append() {
  local pre=$1 post=$2 n0=-1 q=-1 k
  k=$((sk + 1))
  if [ "$pm" = npm ]; then
    while [ "$k" -lt "$nw" ]; do
      if [ "${v[k]}" = -- ]; then
        n0=$k
        k=$((k + 1))
        break
      fi
      k=$((k + 1))
    done
  fi
  while [ "$k" -lt "$nw" ]; do
    if [ "${v[k]}" = -- ]; then
      q=$k
      break
    fi
    k=$((k + 1))
  done
  if [ "$pm" = npm ] && [ "$n0" -lt 0 ]; then
    if [ -n "$post" ]; then
      _trd_insert_after $((nw - 1)) " -- ${pre:+$pre }-- $post"
    else
      _trd_insert_after $((nw - 1)) " -- $pre"
    fi
    return 0
  fi
  if [ "$q" -ge 0 ]; then
    [ -n "$pre" ] && _trd_insert_before "$q" "$pre "
    [ -n "$post" ] && _trd_insert_after $((nw - 1)) " $post"
  else
    [ -n "$pre" ] && _trd_insert_after $((nw - 1)) " $pre"
    [ -n "$post" ] && _trd_insert_after $((nw - 1)) " -- $post"
  fi
  return 0
}

# ── orchestrators ─────────────────────────────────────────────────────────────

_trd_orch() { # <turbo|nx> <first word after it>
  local tool=$1 k=$2 j a sub runpos=-1 dd=-1 ck=-1 ckeep='' cval='' park=-1
  local -a tasks=() taskpos=()
  case $tool in
    turbo)
      case ${v[k]-} in
        run) runpos=$k k=$((k + 1)) ;;
        '' | prune | login | logout | link | unlink | daemon | gen | generate | bin | telemetry | info | ls | \
        query | boundaries | scan | completion | docs | devtools | config | -v | --version | -h | --help)
          return 0 ;;
      esac
      j=$k
      while [ "$j" -lt "$nw" ]; do
        a=${v[j]}
        case $a in
          --) dd=$j; break ;;
          --concurrency=*) ck=$j ckeep='--concurrency=' cval=${a#*=} ;;
          --concurrency)
            if [ $((j + 1)) -ge "$nw" ] || [ "${v[j+1]}" = -- ]; then
              ck=$j ckeep='--concurrency ' cval=''
            else
              ck=$((j + 1)) ckeep='' cval=${v[j+1]} j=$((j + 1))
            fi ;;
          --parallel) park=$j ;;
          -F | --filter | --cache-dir | --output-logs | --log-order | --log-prefix | --env-mode | --ui | \
          --profile | --cache | --remote-cache-timeout | --cwd | --token | --team | --api | --heap | --anon-profile)
            j=$((j + 1)) ;;
          -*) ;;
          *)
            tasks[${#tasks[@]}]=${a##*#}
            taskpos[${#taskpos[@]}]=$j ;;
        esac
        j=$((j + 1))
      done ;;
    nx)
      sub=${v[k]-}
      case $sub in
        run-many | affected) j=$((k + 1)) ;;
        run)
          a=${v[k+1]-}
          case $a in *:*) ;; *) return 0 ;; esac
          a=${a#*:}
          tasks[0]=${a%%:*} taskpos[0]=$((k + 1))
          j=$((k + 2)) ;;
        '' | graph | show | reset | list | generate | g | migrate | init | add | report | daemon | connect | \
        connect-to-nx-cloud | format | format:check | format:write | release | sync | sync:check | watch | \
        print-affected | repair | view-logs | exec | import | login | logout | register | mcp | -*)
          return 0 ;;
        *)
          tasks[0]=$sub taskpos[0]=$k
          j=$((k + 1)) ;;
      esac
      while [ "$j" -lt "$nw" ]; do
        a=${v[j]}
        case $a in
          --) dd=$j; break ;;
          -t | --target | --targets)
            j=$((j + 1))
            while [ "$j" -lt "$nw" ]; do
              case ${v[j]} in -*) break ;; esac
              _trd_nx_targets "${v[j]}" "$j"
              j=$((j + 1))
            done
            continue ;;
          -t=* | --target=* | --targets=*) _trd_nx_targets "${a#*=}" "$j" ;;
          --parallel=* | --maxParallel=* | --max-parallel=*) ck=$j ckeep="${a%%=*}=" cval=${a#*=} ;;
          --parallel)
            case ${v[j+1]-} in
              '' | *[!0-9]*) park=$j ;;
              *) ck=$((j + 1)) ckeep='' cval=${v[j+1]} j=$((j + 1)) ;;
            esac ;;
          -p | --projects | --exclude | -c | --configuration | --base | --head | --files | --output-style | --runner)
            j=$((j + 1)) ;;
        esac
        j=$((j + 1))
      done ;;
  esac
  [ "${#tasks[@]}" -gt 0 ] || return 0
  _trd_orch_decide
}

_trd_nx_targets() { # <word> <position> — appends its comma-separated targets
  local list=$1 t
  while [ -n "$list" ]; do
    t=${list%%,*}
    if [ -n "$t" ]; then
      tasks[${#tasks[@]}]=$t
      taskpos[${#taskpos[@]}]=$2
    fi
    case $list in *,*) list=${list#*,} ;; *) list='' ;; esac
  done
}

# _trd_orch_decide — reads tool, tasks, taskpos, runpos, dd, ck, ckeep, cval,
# park from _trd_orch.
_trd_orch_decide() {
  local root='' pkgs='' t pdir istest defined nmax=-1 nb flag scanfam conc cflag
  local -a testtasks=() othertasks=()
  local fams='' famok=1 bad=''
  case $tool in
    turbo) root=$(_trd_up_find "$_cwd" _trd_is_turbo_root) || root='' ;;
    nx) root=$(_trd_up_find "$_cwd" _trd_is_nx_root) || root='' ;;
  esac
  [ -n "$root" ] && pkgs=$(_trd_ws_pkgs "$root")
  for t in "${tasks[@]}"; do
    istest=0 defined=0
    while IFS= read -r pdir; do
      [ -n "$pdir" ] || continue
      [ "$pdir" = "$root" ] && continue
      _trd_read_rec "$(_trd_body_probe "$pdir" "$t")"
      case $R_KIND in
        missing) ;;
        none) defined=1 ;;
        runner)
          defined=1 istest=1
          case " $fams " in *" $R_FAM "*) ;; *) fams="${fams:+$fams }$R_FAM" ;; esac
          case $R_LIM in
            ok) [ "$R_N" -gt "$nmax" ] && nmax=$R_N ;;
            band)
              nb=$(_trd_band_workers "$R_FAM")
              [ "$nb" -gt "$nmax" ] && nmax=$nb ;;
          esac ;;
        over)
          defined=1 istest=1
          [ -n "$bad" ] || bad=$R_WHY ;;
        unknown)
          defined=1
          if _trd_testlike "$t"; then istest=1 famok=0; fi ;;
        *) defined=1 istest=1 famok=0 ;;
      esac
    done <<EOF
$pkgs
EOF
    if [ "$defined" = 0 ] && _trd_testlike "$t"; then
      istest=1 famok=0
    fi
    if [ "$istest" = 1 ]; then
      testtasks[${#testtasks[@]}]=$t
    else
      othertasks[${#othertasks[@]}]=$t
    fi
  done
  [ "${#testtasks[@]}" -gt 0 ] || return 0
  if [ -n "$bad" ]; then
    _trd_block "$bad; lower it in the script"
    return 0
  fi
  case $fams in
    '' | *playwright*' '* | *' '*playwright* | *go*' '* | *' '*go*) famok=0 ;;
  esac
  flag=$(_trd_flag "${fams%% *}")
  case $fams in *' '*) scanfam=vitest ;; *) scanfam=${fams%% *} ;; esac
  case $tool in
    turbo) cflag='--concurrency=' ;;
    nx) cflag='--parallel=' ;;
  esac
  # Task concurrency → 1 (whole-tree budget: concurrency × workers ≤ B).
  conc=keep
  if [ "$park" -ge 0 ]; then
    conc=replace-park
  elif [ "$ck" -ge 0 ]; then
    case $cval in 0 | 1 | false) ;; *) conc=replace ;; esac
  else
    conc=insert
  fi
  if [ "$_MODE" = probe ]; then
    _trd_orch_probe
    return 0
  fi
  case $conc in
    replace-park) _trd_replace "$park" "${cflag}1" ;;
    replace) _trd_replace "$ck" "${ckeep}1" ;;
    insert)
      if [ "$runpos" -ge 0 ]; then
        _trd_insert_after "$runpos" " ${cflag}1"
      elif [ "$dd" -ge 0 ]; then
        _trd_insert_before "$dd" "${cflag}1 "
      else
        _trd_insert_after $((nw - 1)) " ${cflag}1"
      fi ;;
  esac
  if [ "${#othertasks[@]}" -eq 0 ] && [ "$famok" = 1 ]; then
    _trd_orch_flags
    return 0
  fi
  _trd_fit 1 "$_B"
  _trd_need_layer "$_FW" "\"$tool ${tasks[*]}\" runs test workers next to other tasks (or tasks whose runner could not be read), so a worker flag passed through $tool would reach them all, and the CPU-cap preload is not available" ''
  if [ "$tool" = turbo ] && [ "$famok" = 1 ] && [ "${#othertasks[@]}" -gt 0 ]; then
    _trd_orch_split
  fi
  return 0
}

# _trd_orch_flags — every task is a test task with one runner flag: pass it
# through (turbo after `--`, nx directly).
_trd_orch_flags() {
  local wk=$_B
  if [ "$tool" = turbo ]; then
    if [ "$dd" -ge 0 ]; then _trd_limit_scan "$scanfam" $((dd + 1)); else _LS_STATE=none; fi
  else
    _trd_limit_scan "$scanfam" "${taskpos[0]}"
  fi
  case $_LS_STATE in
    ok) wk=$_LS_N ;;
    band) wk=$(_trd_band_workers "$scanfam") ;;
  esac
  _trd_fit 1 "$wk"
  case $_LS_STATE in
    ok) [ "$_FW" -lt "$_LS_N" ] && _trd_replace "$_LS_K" "$_LS_KEEP$_FW" ;;
    over) _trd_replace "$_LS_K" "$_LS_KEEP$_FW" ;;
    band) ;;
    none)
      if [ "$tool" = turbo ]; then
        if [ "$dd" -ge 0 ]; then
          _trd_insert_after $((nw - 1)) " $flag$_FW"
        else
          _trd_insert_after $((nw - 1)) " -- $flag$_FW"
        fi
      elif [ "$dd" -ge 0 ]; then
        _trd_insert_before "$dd" "$flag$_FW "
      else
        _trd_insert_after $((nw - 1)) " $flag$_FW"
      fi ;;
  esac
  return 0
}

# _trd_orch_split — the split form for a turbo command that runs test and
# other tasks when no layer is available: the same command twice, once with
# the other tasks only, once with the tests only at concurrency 1 and the
# runner flag after `--`. Skipped when a redirection sits between the words.
_trd_orch_split() {
  local k t a='' b='' first=${w[0]} lastw=${w[nw-1]} r=0
  while [ "$r" -lt "$_TK_N" ]; do
    if [ "${_TK_K[r]}" = R ] && [ "${_TK_S[r]}" -gt "${_TK_S[first]}" ] && [ "${_TK_S[r]}" -lt "${_TK_E[lastw]}" ]; then
      return 0
    fi
    r=$((r + 1))
  done
  k=0
  while [ "$k" -lt "$nw" ]; do
    t=${_TRD_CMD:${_TK_S[${w[k]}]}:${_TK_E[${w[k]}]}-${_TK_S[${w[k]}]}}
    if [ "$k" = "$park" ]; then
      a="$a $t" b="$b ${cflag}1"
    elif [ "$k" = "$ck" ]; then
      a="$a $t"
      if [ -n "$ckeep" ]; then b="$b ${ckeep}1"; else b="$b 1"; fi
    elif _trd_is_task_pos "$k"; then
      case " ${testtasks[*]} " in
        *" ${v[k]##*#} "*) b="$b $t" ;;
        *) a="$a $t" ;;
      esac
    else
      a="$a $t" b="$b $t"
    fi
    if [ "$k" = "$runpos" ] && [ "$conc" = insert ]; then b="$b ${cflag}1"; fi
    k=$((k + 1))
  done
  if [ "$dd" -ge 0 ]; then b="$b $flag$_FW"; else b="$b -- $flag$_FW"; fi
  _SPLIT=1 _SPLIT_S=${_TK_S[first]} _SPLIT_E=${_TK_E[lastw]} _SPLIT_A=${a# } _SPLIT_B=${b# }
}

_trd_is_task_pos() {
  local q
  for q in "${taskpos[@]}"; do [ "$q" = "$1" ] && return 0; done
  return 1
}

# _trd_orch_probe — an orchestrator as a script's last command: the arguments
# to append to it (concurrency, then the runner flag after `--`).
_trd_orch_probe() {
  local pre='' post='' layer=0
  case $conc in
    replace | replace-park)
      _PB_K[_PB_I]=unprov
      _PB_WHY[_PB_I]="it sets its own task concurrency ($tool)"
      return 0 ;;
    insert) pre="${cflag}1" ;;
  esac
  if [ "$dd" -ge 0 ]; then
    _PB_K[_PB_I]=unprov
    _PB_WHY[_PB_I]="it passes arguments after \`--\` to $tool tasks"
    return 0
  fi
  if [ "${#othertasks[@]}" -eq 0 ] && [ "$famok" = 1 ]; then
    if [ "$tool" = turbo ]; then
      post="$flag@W@"
    else
      pre="${pre:+$pre }$flag@W@"
    fi
  else
    layer=1
  fi
  _PB_K[_PB_I]=orch _PB_PRE[_PB_I]=$pre _PB_POST[_PB_I]=$post _PB_LAYER[_PB_I]=$layer
}
