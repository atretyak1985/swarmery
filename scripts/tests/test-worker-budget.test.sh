#!/bin/bash
# Behavioral tests for plugins/core/hooks/lib/test-runner-detect.sh — the
# test-command detector behind the test-worker-budget hook.
#
# Framework-free, same style as search-scope-guard.test.sh: source the library,
# feed trd_decide a command, a fixture cwd and the budget, and assert the exact
# record it prints (REWRITE commands byte for byte). Run it with /bin/bash: on
# macOS that is bash 3.2, the interpreter the hook runs under.
#
# jq is stubbed on PATH with a wrapper that logs every call, so the suite can
# prove that a command which runs no tests is decided without reading any
# package.json (the cheap path), while a package-manager script is resolved
# through it (the positive control that keeps the stub honest).
#
# TRD_LIB overrides the library path (default: the plugin's lib).
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LIB="${TRD_LIB:-$ROOT/plugins/core/hooks/lib/test-runner-detect.sh}"
FX="$ROOT/scripts/tests/fixtures/test-worker-budget"
B=3

TESTDIR=$(mktemp -d)
trap 'rm -rf "$TESTDIR"' EXIT

pass=0
fail=0

ok() { pass=$((pass + 1)); }
bad() {
  fail=$((fail + 1))
  printf '  ✗ %s\n' "$1"
  shift
  local line
  for line in "$@"; do printf '      %s\n' "$line"; done
}

if [ ! -f "$LIB" ]; then
  printf 'test-worker-budget: library not found at %s\n' "$LIB"
  exit 1
fi

# ── jq stub: log, then run the real one ──────────────────────────────────────
REAL_JQ=$(command -v jq) || { printf 'test-worker-budget: jq is required\n'; exit 1; }
JQLOG="$TESTDIR/jq.calls"
mkdir -p "$TESTDIR/bin"
cat > "$TESTDIR/bin/jq" <<EOF
#!/bin/sh
printf '%s\n' "\$*" >> "$JQLOG"
exec "$REAL_JQ" "\$@"
EOF
chmod +x "$TESTDIR/bin/jq"
PATH="$TESTDIR/bin:$PATH"
export PATH

# A deterministic environment: nothing from the operator's shell decides a case.
unset TRD_CPU_CAP_FILE SWARMERY_CPU_CAP TRD_DAEMON_NODE_OPTIONS TRD_MEM_MB NODE_OPTIONS

# shellcheck source=/dev/null  # the path is chosen at run time (TRD_LIB)
. "$LIB"

R() { printf 'REWRITE\t%s' "$1"; }
K() { printf 'BLOCK\ttest-worker-budget: %s' "$1"; }

# The preload prefix exactly as the library writes it for B=3 — the `$` are
# literal text of the expected command, not expansions here.
# shellcheck disable=SC2016
PFX='export NODE_OPTIONS="${NODE_OPTIONS:+$NODE_OPTIONS }--require=/x/cpu-cap-4.cjs"; '

# decide <fixture> <command> [VAR=value…] — the record, with the variables set.
decide() {
  local dir="$FX/$1" cmd="$2" kv
  shift 2
  (
    for kv in "$@"; do export "${kv?}"; done
    trd_decide "$cmd" "$dir" "$B"
  )
}

# expect <fixture> <expected record> <command> [VAR=value…]
expect() {
  local fx="$1" expected="$2" cmd="$3" actual
  shift 3
  actual=$(decide "$fx" "$cmd" "$@")
  if [ "$actual" = "$expected" ]; then
    ok
  else
    bad "$cmd${1:+   [$*]}" "fixture:  $fx" "expected: $expected" "got:      $actual"
  fi
}

# expect_pass_nojq <fixture> <command> — PASS, and not one jq call on the way.
expect_pass_nojq() {
  local fx="$1" cmd="$2" actual
  rm -f "$JQLOG"
  actual=$(decide "$fx" "$cmd")
  if [ "$actual" != PASS ]; then
    bad "$cmd" "expected: PASS" "got:      $actual"
  elif [ -s "$JQLOG" ]; then
    bad "$cmd (PASS, but jq ran)" "calls: $(tr '\n' ';' < "$JQLOG")"
  else
    ok
  fi
}

# expect_has <description> <record> <needle> — the record contains <needle>.
expect_has() {
  case "$2" in
    *"$3"*) ok ;;
    *) bad "$1" "missing:  $3" "record:   $2" ;;
  esac
}

# ── the library itself ───────────────────────────────────────────────────────
if [ -x "$LIB" ]; then bad "the library is executable; it is sourced only"; else ok; fi
if grep -nE '\bnode\b' "$LIB" | grep -vqE '^[0-9]+:[[:space:]]*#'; then
  bad "the library names node outside a comment" "$(grep -nE '\bnode\b' "$LIB" | grep -vE '^[0-9]+:[[:space:]]*#')"
else
  ok
fi

# ── direct runners ───────────────────────────────────────────────────────────
expect npm-jest "$(R 'jest --maxWorkers=3')"                               'jest'
expect npm-jest "$(R 'npx jest --maxWorkers=3')"                           'npx jest'
expect npm-jest "$(R 'npx --yes jest --ci --maxWorkers=3')"                'npx --yes jest --ci'
expect npm-jest "$(R 'pnpm exec jest --maxWorkers=3')"                     'pnpm exec jest'
expect npm-jest "$(R 'pnpm jest --maxWorkers=3')"                          'pnpm jest'
expect npm-jest "$(R 'yarn jest --maxWorkers=3')"                          'yarn jest'
expect npm-jest "$(R './node_modules/.bin/jest --ci --maxWorkers=3')"      './node_modules/.bin/jest --ci'
expect npm-jest "$(R 'time npx jest@29.7.0 --ci --maxWorkers=3')"          'time npx jest@29.7.0 --ci'
expect npm-jest "$(R 'vitest run --maxWorkers=3')"                         'vitest run'
expect npm-jest "$(R 'vitest --maxWorkers=3')"                             'vitest'
expect npm-jest "$(R 'playwright test --workers=3')"                       'playwright test'
expect npm-jest "$(R 'npx playwright test --project=chromium --workers=3')" 'npx playwright test --project=chromium'
expect npm-jest "$(R 'go test -p 3 ./...')"                                'go test ./...'
expect npm-jest "$(R 'go test -p 3 ./... -run TestX')"                     'go test ./... -run TestX'
expect npm-jest "$(R 'jest --maxWorkers=3 -- some/path')"                  'jest -- some/path'
expect npm-jest "$(R 'cross-env CI=1 jest --maxWorkers=3')"                'cross-env CI=1 jest'
expect npm-jest "$(R '(cd sub && jest --maxWorkers=3)')"                   '(cd sub && jest)'
expect npm-jest "$(R 'jest --ci --maxWorkers=3 # npm test')"               'jest --ci # npm test'

# ── an existing limit: kept when within the budget, else that token only ─────
expect npm-jest PASS                                                       'jest --maxWorkers=2'
expect npm-jest PASS                                                       'jest --maxWorkers=3'
expect npm-jest PASS                                                       'jest --maxWorkers 2 --ci'
expect npm-jest PASS                                                       'jest -i'
expect npm-jest PASS                                                       'jest --runInBand --ci'
expect npm-jest PASS                                                       'vitest run --no-file-parallelism'
expect npm-jest PASS                                                       'vitest run --maxWorkers=1'
expect npm-jest PASS                                                       'playwright test --workers=1'
expect npm-jest PASS                                                       'npx playwright test -j 2'
expect npm-jest PASS                                                       'go test -p 2 ./...'
expect npm-jest "$(R 'jest --maxWorkers=3')"                               'jest --maxWorkers=8'
expect npm-jest "$(R 'jest --maxWorkers 3 --ci')"                          'jest --maxWorkers 8 --ci'
expect npm-jest "$(R 'jest -w 3 --ci')"                                    'jest -w 6 --ci'
expect npm-jest "$(R 'jest --maxWorkers=3 --ci')"                          'jest --maxWorkers=50% --ci'
expect npm-jest "$(R 'vitest run --max-workers=3')"                        'vitest run --max-workers=12'
expect npm-jest "$(R 'playwright test --workers=3')"                       'playwright test --workers=4'
expect npm-jest "$(R 'playwright test -j 3 --project=x')"                  'playwright test -j 9 --project=x'
expect npm-jest "$(R 'go test -p=3 ./...')"                                'go test -p=8 ./...'

# ── redirections and chains: the flag goes before the redirection, the tail stays
expect npm-jest "$(R 'jest --ci --maxWorkers=3 > out.log 2>&1; echo done')" 'jest --ci > out.log 2>&1; echo done'
expect npm-jest "$(R 'jest > out.log --ci --maxWorkers=3')"                 'jest > out.log --ci'
expect npm-jest "$(R 'npm ci && jest --maxWorkers=3 | tee t.log')"          'npm ci && jest | tee t.log'
expect npm-jest "$(R "cat <<EOF > notes.txt
jest
EOF
jest --maxWorkers=3")" "cat <<EOF > notes.txt
jest
EOF
jest"

# ── package-manager scripts ──────────────────────────────────────────────────
expect npm-jest "$(R 'npm test -- --maxWorkers=3')"                        'npm test'
expect npm-jest "$(R 'npm t -- --maxWorkers=3')"                           'npm t'
expect npm-jest "$(R 'npm run test -- --maxWorkers=3')"                    'npm run test'
expect npm-jest "$(R 'npm test --silent -- --maxWorkers=3')"               'npm test --silent'
expect npm-jest "$(R 'npm test -- --ci --maxWorkers=3')"                   'npm test -- --ci'
expect npm-jest "$(R 'pnpm test --maxWorkers=3')"                          'pnpm test'
expect npm-jest "$(R 'pnpm run test --maxWorkers=3')"                      'pnpm run test'
expect npm-jest "$(R 'pnpm test --maxWorkers=3 -- --ci')"                  'pnpm test -- --ci'
expect npm-jest "$(R 'yarn test --maxWorkers=3')"                          'yarn test'
expect npm-jest "$(R 'yarn run test --maxWorkers=3')"                      'yarn run test'
expect npm-jest "$(R 'bun run test --maxWorkers=3')"                       'bun run test'
expect npm-jest PASS                                                       'pnpm test --maxWorkers=2'
expect npm-jest PASS                                                       'npm test -- -i'
expect npm-jest "$(R 'pnpm test --maxWorkers=3')"                          'pnpm test --maxWorkers=8'
expect npm-jest "$(R 'npm test -- --maxWorkers=3')"                        'npm test -- --maxWorkers=8'
expect npm-jest PASS                                                       'npm run build'
expect npm-jest PASS                                                       'pnpm lint'
expect pnpm-ws  "$(R 'pnpm --filter a test --maxWorkers=3')"               'pnpm --filter a test'
expect pnpm-ws  "$(R 'pnpm -F b test --maxWorkers=3')"                     'pnpm -F b test'
expect pnpm-ws  "$(R 'pnpm --filter=./packages/a test --maxWorkers=3')"    'pnpm --filter=./packages/a test'
expect pnpm-ws  "$(R 'yarn workspace a test --maxWorkers=3')"              'yarn workspace a test'
expect pnpm-ws  "$(R 'npm test -w b -- --maxWorkers=3')"                   'npm test -w b'
expect pnpm-ws  "$(R 'cd packages/a && pnpm test --maxWorkers=3')"         'cd packages/a && pnpm test'
expect pnpm-ws/packages/a "$(R 'pnpm test --maxWorkers=3 > out.log 2>&1; echo done')" 'pnpm test > out.log 2>&1; echo done'
expect pnpm-ws  "$(R 'pnpm --workspace-concurrency=1 -r test --maxWorkers=3')" 'pnpm -r test'
expect pnpm-ws  "$(R 'pnpm -r --workspace-concurrency=1 test --maxWorkers=3')" 'pnpm -r --workspace-concurrency=4 test'
expect pw       "$(R 'pnpm test --workers=3')"                             'pnpm test'
expect chain    "$(R 'pnpm test --maxWorkers=3')"                          'pnpm test'
expect chain    "$(R 'pnpm test:env --maxWorkers=3')"                      'pnpm test:env'
expect chain    PASS                                                       'pnpm test:limited'
# The runner is not the script's last command: no passthrough can reach it.
expect chain "$(K "script \"test:first\" in $FX/chain/package.json runs \"jest && tsc\": a test runner is not its last command, so a flag passed to the script would not reach it. Run its commands directly with the limit: jest --maxWorkers=3 && tsc")" \
  'pnpm test:first'
expect chain "$(R "${PFX}pnpm test:first")" \
  'pnpm test:first' TRD_CPU_CAP_FILE=/x/cpu-cap.cjs
expect chain PASS 'pnpm test:first' SWARMERY_CPU_CAP=4
expect chain "$(K "script \"test:wide\" in $FX/chain/package.json runs \"jest --maxWorkers=8\", a worker limit above the budget 3; lower it in the script, or run its commands directly with the limit: jest --maxWorkers=3")" \
  'pnpm test:wide'

# ── orchestrators: concurrency 1 × workers B, never more ─────────────────────
expect turbo "$(R 'pnpm turbo run --concurrency=1 test -- --maxWorkers=3')" 'pnpm turbo run test'
expect turbo "$(R 'turbo test --concurrency=1 -- --maxWorkers=3')"          'turbo test'
expect turbo "$(R 'npx turbo run --concurrency=1 test --filter=api -- --maxWorkers=3')" 'npx turbo run test --filter=api'
expect turbo "$(R 'pnpm turbo run test --concurrency=1 -- --maxWorkers=3')" 'pnpm turbo run test --concurrency=2'
expect turbo "$(R 'pnpm turbo run test --concurrency=1 -- --maxWorkers=3')" 'pnpm turbo run test --parallel'
expect turbo PASS                                                           'pnpm turbo run test --concurrency=1 -- --maxWorkers=2'
expect turbo "$(R 'pnpm test --concurrency=1 -- --maxWorkers=3')"           'pnpm test'
expect turbo "$(R 'npm test -- --concurrency=1 -- --maxWorkers=3')"         'npm test'
expect turbo PASS                                                           'pnpm turbo run build lint'
expect nx    "$(R 'nx run-many -t test --parallel=1 --maxWorkers=3')"       'nx run-many -t test'
expect nx    "$(R 'npx nx test core --parallel=1 --maxWorkers=3')"          'npx nx test core'
expect nx    "$(R 'nx run-many -t test --parallel=1 --maxWorkers=3')"       'nx run-many -t test --parallel=5'
expect nx    "$(R "${PFX}nx run-many -t lint test --parallel=1")" \
  'nx run-many -t lint test' TRD_CPU_CAP_FILE=/x/cpu-cap.cjs
expect nx    PASS                                                           'nx graph'

# ── the Dec 1 shape: test and other tasks in one turbo run, logged ───────────
DEC1_SHAPE='pnpm turbo run typecheck lint test --continue > x.log 2>&1; echo done'
expect turbo "$(R "${PFX}pnpm turbo run --concurrency=1 typecheck lint test --continue > x.log 2>&1; echo done")" \
  "$DEC1_SHAPE" TRD_CPU_CAP_FILE=/x/cpu-cap.cjs
expect turbo "$(R 'pnpm turbo run --concurrency=1 typecheck lint test --continue > x.log 2>&1; echo done')" \
  "$DEC1_SHAPE" SWARMERY_CPU_CAP=4
expect turbo "$(K '"turbo typecheck lint test" runs test workers next to other tasks (or tasks whose runner could not be read), so a worker flag passed through turbo would reach them all, and the CPU-cap preload is not available. Run the other tasks and the tests as two commands: pnpm turbo run typecheck lint --continue > x.log 2>&1; echo done  then: pnpm turbo run --concurrency=1 test --continue -- --maxWorkers=3 > x.log 2>&1; echo done')" \
  "$DEC1_SHAPE"
for env_case in TRD_CPU_CAP_FILE=/x/cpu-cap.cjs SWARMERY_CPU_CAP=4 NONE=1; do
  rec=$(decide turbo "$DEC1_SHAPE" "$env_case")
  case "$rec" in
    PASS) bad "Dec 1 shape returned PASS [$env_case]" ;;
    *) ok ;;
  esac
  expect_has "Dec 1 shape keeps its tail [$env_case]" "$rec" ' > x.log 2>&1; echo done'
done

# ── inline NODE_OPTIONS (D-10): the daemon's entries are merged in ───────────
D=TRD_DAEMON_NODE_OPTIONS=--require=/x/cpu-cap.cjs
expect npm-jest "$(R 'NODE_OPTIONS="--max-old-space-size=4096 --require=/x/cpu-cap.cjs" jest --maxWorkers=2')" \
  'NODE_OPTIONS=--max-old-space-size=4096 jest --maxWorkers=2' "$D"
expect npm-jest "$(R "NODE_OPTIONS='--inspect --require=/x/cpu-cap.cjs' npx jest -i")" \
  "NODE_OPTIONS='--inspect' npx jest -i" "$D"
expect npm-jest "$(R 'NODE_OPTIONS="--inspect --require=/x/cpu-cap.cjs" jest -i')" \
  'NODE_OPTIONS="--inspect" jest -i' "$D"
expect npm-jest "$(R 'NODE_OPTIONS="--require=/x/cpu-cap.cjs" jest -i')" \
  'NODE_OPTIONS= jest -i' "$D"
expect npm-jest "$(R 'export NODE_OPTIONS="--max-old-space-size=4096 --require=/x/cpu-cap.cjs" && npm test -- --maxWorkers=3')" \
  'export NODE_OPTIONS="--max-old-space-size=4096" && npm test' "$D"
expect npm-jest "$(R 'NODE_OPTIONS="--inspect --require=/x/cpu-cap.cjs"; jest -i')" \
  'NODE_OPTIONS=--inspect; jest -i' "$D"
expect npm-jest "$(R 'env -u FOO NODE_OPTIONS="--inspect --require=/x/cpu-cap.cjs" jest --maxWorkers=2')" \
  'env -u FOO NODE_OPTIONS=--inspect jest --maxWorkers=2' "$D"
expect npm-jest "$(R 'NODE_OPTIONS="--inspect --require=/x/a.cjs --require=/x/cpu-cap.cjs" jest -i')" \
  'NODE_OPTIONS="--inspect --require=/x/a.cjs" jest -i' "TRD_DAEMON_NODE_OPTIONS=--require=/x/a.cjs --require=/x/cpu-cap.cjs"
expect npm-jest PASS 'NODE_OPTIONS="--require=/x/cpu-cap.cjs --inspect" jest --maxWorkers=2' "$D"
expect npm-jest PASS 'NODE_OPTIONS=--inspect jest --maxWorkers=2'
expect npm-jest PASS 'NODE_OPTIONS=--inspect go test -p 2 ./...' "$D"

# ── heap (D-9): parallelism goes down first; the heap value never changes ────
expect npm-jest "$(R 'NODE_OPTIONS=--max-old-space-size=2048 jest --maxWorkers=3')" \
  'NODE_OPTIONS=--max-old-space-size=2048 jest' TRD_MEM_MB=9216
expect npm-jest "$(R 'NODE_OPTIONS=--max-old-space-size=4096 jest --maxWorkers=1')" \
  'NODE_OPTIONS=--max-old-space-size=4096 jest' TRD_MEM_MB=9216
expect npm-jest "$(R 'NODE_OPTIONS="--max-old-space-size 3000" jest --maxWorkers=2')" \
  'NODE_OPTIONS="--max-old-space-size 3000" jest --maxWorkers=3' TRD_MEM_MB=9216
expect npm-jest "$(R 'jest --maxWorkers=1')" 'jest' TRD_MEM_MB=9216 NODE_OPTIONS=--max-old-space-size=4096
expect npm-jest "$(R 'export NODE_OPTIONS=--max-old-space-size=4096; pnpm test --maxWorkers=1')" \
  'export NODE_OPTIONS=--max-old-space-size=4096; pnpm test' TRD_MEM_MB=9216
expect npm-jest "$(K 'requested 8192 MB × 2 processes exceeds the session memory budget 9216 MB; largest heap that fits: 4608 MB. Lower the heap or raise SWARMERY_SESSION_MEM_MB; at the lowest parallelism with a 4608 MB heap the command is: NODE_OPTIONS=--max-old-space-size=4608 jest --maxWorkers=1')" \
  'NODE_OPTIONS=--max-old-space-size=8192 jest --maxWorkers=2' TRD_MEM_MB=9216
expect npm-jest PASS 'NODE_OPTIONS=--max-old-space-size=8192 jest --maxWorkers=3' TRD_MEM_MB=off
expect npm-jest PASS 'NODE_OPTIONS=--max-old-space-size=8192 jest -i' TRD_MEM_MB=9216
# A value that extends the session's ($NODE_OPTIONS, ${NODE_OPTIONS},
# ${NODE_OPTIONS:+…}) keeps the session heap: the same decision as plain jest.
HEAP8K='requested 8192 MB × 2 processes exceeds the session memory budget 9216 MB; largest heap that fits: 4608 MB. Lower the heap or raise SWARMERY_SESSION_MEM_MB; at the lowest parallelism with a 4608 MB heap the command is'
SESS8K=NODE_OPTIONS=--max-old-space-size=8192
# shellcheck disable=SC2016  # the $NODE_OPTIONS are literal text of the command
expect npm-jest "$(K "$HEAP8K: export NODE_OPTIONS=\"\${NODE_OPTIONS:+\$NODE_OPTIONS }--max-old-space-size=4608\"; jest --maxWorkers=1")" 'jest' TRD_MEM_MB=9216 "$SESS8K"
# shellcheck disable=SC2016  # the $NODE_OPTIONS are literal text of the command
expect npm-jest "$(K "$HEAP8K: NODE_OPTIONS=\"\$NODE_OPTIONS --enable-source-maps --max-old-space-size=4608\" jest --maxWorkers=1")" \
  'NODE_OPTIONS="$NODE_OPTIONS --enable-source-maps" jest' TRD_MEM_MB=9216 "$SESS8K"
# shellcheck disable=SC2016
expect npm-jest "$(K "$HEAP8K: NODE_OPTIONS=\"\${NODE_OPTIONS} --enable-source-maps --max-old-space-size=4608\" jest --maxWorkers=1")" \
  'NODE_OPTIONS="${NODE_OPTIONS} --enable-source-maps" jest' TRD_MEM_MB=9216 "$SESS8K"
# shellcheck disable=SC2016
expect npm-jest "$(K "$HEAP8K: export NODE_OPTIONS=\"\${NODE_OPTIONS:+\$NODE_OPTIONS }--enable-source-maps --max-old-space-size=4608\"; jest --maxWorkers=1")" \
  'export NODE_OPTIONS="${NODE_OPTIONS:+$NODE_OPTIONS }--enable-source-maps"; jest' TRD_MEM_MB=9216 "$SESS8K"
# An earlier export in the same command is the value in effect, not the session's.
# shellcheck disable=SC2016
expect npm-jest "$(R 'export NODE_OPTIONS=--max-old-space-size=2048; NODE_OPTIONS="$NODE_OPTIONS --enable-source-maps" jest --maxWorkers=3')" \
  'export NODE_OPTIONS=--max-old-space-size=2048; NODE_OPTIONS="$NODE_OPTIONS --enable-source-maps" jest' TRD_MEM_MB=9216 "$SESS8K"
# Single-quoted, the text is literal: no session heap is read through it.
# shellcheck disable=SC2016
expect npm-jest "$(R "NODE_OPTIONS='\$NODE_OPTIONS' jest --maxWorkers=3")" \
  "NODE_OPTIONS='\$NODE_OPTIONS' jest" TRD_MEM_MB=9216 "$SESS8K"

# ── the exact Dec 1 command (Addendum) ───────────────────────────────────────
# B=3, TRD_MEM_MB=9216, the daemon's preload entry carrying its cap in its name
# (/x/cpu-cap-4.cjs). At the floor (concurrency 1, one worker) 2 × 6144 MB =
# 12288 MB > 9216 MB, so D-9 makes it a BLOCK naming the heap, the process
# count, the budget and the largest heap that fits (4608 MB). The command it
# offers must be one this file accepts: floor parallelism, the 4608 MB heap,
# the daemon's --require merged, and the cap the floor needs (2) carried in a
# preload FILE NAME — turbo's strict env mode strips SWARMERY_CPU_CAP, so an
# env-only cap never reached jest (Phase 7 live check, cases 6/7).
DEC1='NODE_OPTIONS=--max-old-space-size=6144 pnpm turbo run typecheck lint test --concurrency=2 --continue'
# shellcheck disable=SC2016  # the $NODE_OPTIONS are literal text of the command
CAP2='export NODE_OPTIONS="${NODE_OPTIONS:+$NODE_OPTIONS }--require=/x/cpu-cap-2.cjs"; '
DEC1_OFFER="${CAP2}NODE_OPTIONS=\"--max-old-space-size=4608 --require=/x/cpu-cap-4.cjs --require=/x/cpu-cap-2.cjs\" pnpm turbo run typecheck lint test --concurrency=1 --continue"
DEC1_ENV="TRD_DAEMON_NODE_OPTIONS=--require=/x/cpu-cap-4.cjs SWARMERY_CPU_CAP=4 TRD_CPU_CAP_FILE=/x/cpu-cap.cjs"
# shellcheck disable=SC2086  # DEC1_ENV is a list of VAR=value words on purpose
expect turbo "$(K "requested 6144 MB × 2 processes exceeds the session memory budget 9216 MB; largest heap that fits: 4608 MB. Lower the heap or raise SWARMERY_SESSION_MEM_MB; at the lowest parallelism with a 4608 MB heap the command is: $DEC1_OFFER")" \
  "$DEC1" $DEC1_ENV TRD_MEM_MB=9216
# shellcheck disable=SC2086
rec=$(decide turbo "$DEC1" $DEC1_ENV TRD_MEM_MB=9216)
for needle in 'pnpm turbo run typecheck lint test --concurrency=1 --continue' '--max-old-space-size=4608 --require=/x/cpu-cap-4.cjs' \
  'requested 6144 MB' '9216 MB' '4608 MB' '--require=/x/cpu-cap-2.cjs'; do
  expect_has "Dec 1 command decision has: $needle" "$rec" "$needle"
done
# The offered command is accepted as it is: no second BLOCK, no second prefix.
# shellcheck disable=SC2086
expect turbo PASS "$DEC1_OFFER" $DEC1_ENV TRD_MEM_MB=9216
# The same command with the budget off: the daemon's named cap (4) already
# bounds the floor workers (3), so only the merge happens.
DEC1_KEEP='NODE_OPTIONS="--max-old-space-size=6144 --require=/x/cpu-cap-4.cjs" pnpm turbo run typecheck lint test --concurrency=1 --continue'
# shellcheck disable=SC2086
expect turbo "$(R "$DEC1_KEEP")" "$DEC1" $DEC1_ENV TRD_MEM_MB=off
# shellcheck disable=SC2086
expect turbo PASS "$DEC1_KEEP" $DEC1_ENV TRD_MEM_MB=off
# Room for one worker at the requested heap: the heap is kept (D-9), the cap 2
# rides in the file name, and the rewrite is a fixed point.
DEC1_REW="${CAP2}NODE_OPTIONS=\"--max-old-space-size=6144 --require=/x/cpu-cap-4.cjs --require=/x/cpu-cap-2.cjs\" pnpm turbo run typecheck lint test --concurrency=1 --continue"
# shellcheck disable=SC2086
expect turbo "$(R "$DEC1_REW")" "$DEC1" $DEC1_ENV TRD_MEM_MB=16384
# shellcheck disable=SC2086
expect turbo PASS "$DEC1_REW" $DEC1_ENV TRD_MEM_MB=16384
# An older daemon whose entry carries no cap in its name: the env cap would be
# stripped under turbo, so the named copy is added even at the session cap.
expect turbo "$(R "${PFX}NODE_OPTIONS=\"--max-old-space-size=6144 --require=/x/cpu-cap.cjs --require=/x/cpu-cap-4.cjs\" pnpm turbo run typecheck lint test --concurrency=1 --continue")" \
  "$DEC1" TRD_DAEMON_NODE_OPTIONS=--require=/x/cpu-cap.cjs SWARMERY_CPU_CAP=4 TRD_CPU_CAP_FILE=/x/cpu-cap.cjs TRD_MEM_MB=off
# Without a preload file the env-only fallback is written once, never twice.
expect turbo PASS "export SWARMERY_CPU_CAP=2; NODE_OPTIONS=--max-old-space-size=6144 pnpm turbo run typecheck lint test --concurrency=1 --continue" \
  SWARMERY_CPU_CAP=4 TRD_MEM_MB=16384
# Outside a daemon session (no session cap): the full preload prefix.
expect turbo "$(R "${PFX}NODE_OPTIONS=\"--max-old-space-size=6144 --require=/x/cpu-cap-4.cjs\" pnpm turbo run typecheck lint test --concurrency=1 --continue")" \
  "$DEC1" TRD_CPU_CAP_FILE=/x/cpu-cap.cjs TRD_MEM_MB=off
# A lower named cap already in the command is enough; a higher one is not.
expect turbo PASS "NODE_OPTIONS=--require=/x/cpu-cap-2.cjs pnpm turbo run typecheck lint test --concurrency=1 --continue" \
  TRD_CPU_CAP_FILE=/x/cpu-cap.cjs TRD_MEM_MB=off
expect turbo "$(R "${PFX}NODE_OPTIONS=\"--require=/x/cpu-cap-9.cjs --require=/x/cpu-cap-4.cjs\" pnpm turbo run typecheck lint test --concurrency=1 --continue")" \
  "NODE_OPTIONS=--require=/x/cpu-cap-9.cjs pnpm turbo run typecheck lint test --concurrency=1 --continue" \
  TRD_CPU_CAP_FILE=/x/cpu-cap.cjs TRD_MEM_MB=off

# ── within every budget: PASS, byte for byte ─────────────────────────────────
expect turbo PASS 'NODE_OPTIONS="--max-old-space-size=1024 --require=/x/cpu-cap.cjs" pnpm turbo run test --concurrency=1 -- --maxWorkers=2' \
  "$D" TRD_MEM_MB=9216
expect npm-jest PASS 'NODE_OPTIONS=--max-old-space-size=1024 jest --maxWorkers=2' TRD_MEM_MB=9216
expect npm-jest PASS 'npm test -- --ci --maxWorkers=1 > out.log 2>&1' TRD_MEM_MB=9216
# pnpm ≥ 7 hands `--` itself to the script, so a limit after it is a jest
# positional pattern, not a limit: the flag still goes before the `--`.
expect npm-jest "$(R 'pnpm test --maxWorkers=3 -- --ci --maxWorkers=1')" 'pnpm test -- --ci --maxWorkers=1'

# ── the safe side: what cannot be classified is never a guessed REWRITE ─────
expect npm-jest "$(K 'the command could not be parsed, so the test runners in it could not be checked. Give the runner an explicit limit (jest/vitest --maxWorkers=3, playwright --workers=3) where it is invoked')" \
  'echo "unterminated jest'
expect npm-jest "$(R "${PFX}echo \"unterminated jest")" \
  'echo "unterminated jest' TRD_CPU_CAP_FILE=/x/cpu-cap.cjs
expect npm-jest "$(K 'the tests run inside a shell string, where no limit can be added in place; run them directly: jest --ci --maxWorkers=3')" \
  'bash -c "jest --ci"'
expect npm-jest PASS 'bash -c "ls -la"'

# ── scripts that call other scripts: followed, a test run only if one runs ───
DG="$FX/delegate"
for env_case in NONE=1 TRD_CPU_CAP_FILE=/x/cpu-cap.cjs SWARMERY_CPU_CAP=4; do
  expect delegate PASS 'npm run build' "$env_case"        # tsc && npm run copy-assets
  expect delegate PASS 'npm run clean' "$env_case"        # sh -c 'rm -rf dist'
  expect delegate PASS 'npm run bundle' "$env_case"       # pnpm copy-assets && yarn copy-assets
  expect delegate PASS 'npm run loop' "$env_case"         # calls itself: bounded, not a test name
  expect delegate PASS 'turbo run build' "$env_case"      # every package's build delegates
  expect delegate PASS 'turbo run clean lint' "$env_case"
  expect delegate PASS 'pnpm -r build' "$env_case"
  expect delegate PASS 'pnpm --filter b build' "$env_case"
  expect delegate PASS 'pnpm -r clean' "$env_case"
done
# Delegating to jest is still a test run, decided as before the fix.
expect delegate "$(K "script \"test\" in $DG/package.json runs another package script (\"tsc && npm run test:unit\"). Give the runner an explicit limit (jest/vitest --maxWorkers=3, playwright --workers=3) where it is invoked")" \
  'npm test'
expect delegate "$(R "${PFX}npm test")" 'npm test' TRD_CPU_CAP_FILE=/x/cpu-cap.cjs
expect delegate "$(K "script \"test:sh\" in $DG/package.json: it runs a shell string. Give the runner an explicit limit (jest/vitest --maxWorkers=3, playwright --workers=3) where it is invoked")" \
  'npm run test:sh'
# A delegated test run that is not the last command is now caught (it was PASS).
expect delegate "$(K "script \"check\" in $DG/package.json runs \"npm run test:unit && tsc\": a test runner is not its last command, so a flag passed to the script would not reach it. Run its commands directly with the limit: npm run test:unit -- --maxWorkers=3 && tsc")" \
  'npm run check'
# Build next to a real test task: concurrency 1 for the test run, split form without a layer.
expect delegate "$(R 'turbo run --concurrency=1 build test')" 'turbo run build test' SWARMERY_CPU_CAP=4
expect delegate "$(K '"turbo build test" runs test workers next to other tasks (or tasks whose runner could not be read), so a worker flag passed through turbo would reach them all, and the CPU-cap preload is not available. Run the other tasks and the tests as two commands: turbo run build  then: turbo run --concurrency=1 test -- --maxWorkers=3')" \
  'turbo run build test'

# ── no jq on PATH: decided by the script or task name alone ─────────────────
mkdir -p "$TESTDIR/nojq"
ln -s "$(type -P grep)" "$TESTDIR/nojq/grep"
ln -s "$(type -P sed)" "$TESTDIR/nojq/sed"
NOJQ="PATH=$TESTDIR/nojq"
if PATH="$TESTDIR/nojq" /bin/bash -c 'command -v jq' >/dev/null 2>&1; then bad "jq is still reachable on the no-jq PATH"; else ok; fi
expect npm-jest PASS 'npm run build' "$NOJQ"
expect npm-jest PASS 'npm run lint' "$NOJQ"
expect npm-jest PASS 'pnpm lint' "$NOJQ"
expect turbo    PASS 'turbo run build lint' "$NOJQ"
expect npm-jest "$(K "cannot read $FX/npm-jest/package.json. Give the runner an explicit limit (jest/vitest --maxWorkers=3, playwright --workers=3) where it is invoked")" \
  'npm test' "$NOJQ"
expect npm-jest "$(R "${PFX}npm test")" 'npm test' "$NOJQ" TRD_CPU_CAP_FILE=/x/cpu-cap.cjs
expect turbo "$(R 'turbo run --concurrency=1 test')" 'turbo run test' "$NOJQ" SWARMERY_CPU_CAP=4
expect npm-jest "$(R 'jest --maxWorkers=3')" 'jest' "$NOJQ"

# ── a value flag with no value: a decision, never a crash under set -u ───────
expect npm-jest "$(R 'jest --maxWorkers 3')"                     'jest --maxWorkers'
expect npm-jest "$(R 'jest -w 3 -- some/path')"                  'jest -w -- some/path'
expect npm-jest "$(R 'playwright test -j 3')"                    'playwright test -j'
expect npm-jest "$(R 'go test -p 3')"                            'go test -p'
expect turbo    "$(R 'turbo run test --concurrency 1 -- --maxWorkers=3')" 'turbo run test --concurrency'
# After the script name pnpm hands the flag to the script, so its own goes first.
expect pnpm-ws  "$(R 'pnpm --workspace-concurrency=1 -r test --workspace-concurrency --maxWorkers=3')" 'pnpm -r test --workspace-concurrency'
expect pnpm-ws  PASS                                             'pnpm -r --workspace-concurrency'

# ── no tests run: PASS, byte for byte, and no jq on the way ─────────────────
expect_pass_nojq npm-jest 'ls'
expect_pass_nojq npm-jest 'git status'
expect_pass_nojq npm-jest 'grep jest README.md'
expect_pass_nojq npm-jest 'echo "pnpm test"'
expect_pass_nojq npm-jest 'cat package.json'
expect_pass_nojq npm-jest 'rg -n "vitest|playwright" src'
expect_pass_nojq npm-jest 'pnpm install'
expect_pass_nojq npm-jest 'npm ci'
expect_pass_nojq npm-jest 'yarn add -D jest'
expect_pass_nojq npm-jest 'bun test'
expect_pass_nojq npm-jest 'git log --oneline | grep -i jest'
expect_pass_nojq npm-jest '# npm test'
expect_pass_nojq npm-jest 'go vet ./...'
expect_pass_nojq npm-jest 'playwright install chromium'
expect_pass_nojq npm-jest "git commit -F - <<'EOF'
fix: make jest faster
run npm test && jest --ci
EOF"
expect_pass_nojq npm-jest "git commit -m \"\$(cat <<'EOF'
fix jest's (flaky) npm test
EOF
)\""

# Positive control: a package script IS resolved through jq, so the stub works.
rm -f "$JQLOG"
decide npm-jest 'npm test' >/dev/null
if [ -s "$JQLOG" ]; then ok; else bad "jq stub saw no call for 'npm test' — the no-jq assertions above prove nothing"; fi

# ══ the hook: payload in, JSON / exit code out ═══════════════════════════════
# HOOK overrides the hook path (default: the plugin's hook). Each case runs the
# hook as Claude Code does — executed through its shebang, the payload on stdin — with an
# environment built from nothing but what the case names, so the operator's
# SWARMERY_* / NODE_OPTIONS never decide a case.
HOOK="${HOOK:-$ROOT/plugins/core/hooks/test-worker-budget.sh}"
CAPJS="$(cd "$(dirname "$HOOK")" && pwd)/lib/cpu-cap.cjs"
HOUT="$TESTDIR/hook.out"
HERR="$TESTDIR/hook.err"
# Where the hook writes its cpu-cap-<n>.cjs copies: never the operator's home.
CAPDIR="$TESTDIR/caps"

if [ -x "$HOOK" ]; then ok; else bad "the hook is missing or not executable: $HOOK"; fi
if grep -q 'lib/test-runner-detect.sh' "$HOOK"; then ok; else bad "the hook does not source lib/test-runner-detect.sh"; fi
if grep -q 'permissionDecision' "$HOOK" && grep -vE '^[[:space:]]*#' "$HOOK" | grep -q 'permissionDecision'; then
  bad "the hook emits a permissionDecision (D-2: updatedInput only)"
else
  ok
fi

# CPU-count stubs for the unset-budget default.
mkdir -p "$TESTDIR/ncpu16" "$TESTDIR/ncpu4" "$TESTDIR/ncpuget10"
printf '#!/bin/sh\necho 16\n' > "$TESTDIR/ncpu16/sysctl"
printf '#!/bin/sh\necho 4\n' > "$TESTDIR/ncpu4/sysctl"
printf '#!/bin/sh\nexit 1\n' > "$TESTDIR/ncpuget10/sysctl"
printf '#!/bin/sh\necho 10\n' > "$TESTDIR/ncpuget10/getconf"
chmod +x "$TESTDIR"/ncpu16/* "$TESTDIR"/ncpu4/* "$TESTDIR"/ncpuget10/*

# payload <command> [cwd] [agent_id] — a PreToolUse Bash payload.
payload() {
  jq -nc --arg c "$1" --arg d "${2:-$FX/npm-jest}" --arg a "${3-}" \
    '{session_id:"s", hook_event_name:"PreToolUse", tool_name:"Bash", permission_mode:"default",
      tool_input:{command:$c, description:"run it", timeout:60000}, cwd:$d}
     + (if $a == "" then {} else {agent_id:$a, agent_type:"general-purpose"} end)'
}

# hook_run <payload> [VAR=value…] — runs the hook; HRC, $HOUT, $HERR hold the result.
hook_run() {
  local p="$1"
  shift
  printf '%s' "$p" | env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" SWARMERY_CPU_CAP_DIR="$CAPDIR" "$@" "$HOOK" >"$HOUT" 2>"$HERR"
  HRC=$?
}

# expect_rewrite <description> <expected command> <payload> [VAR=value…]
expect_rewrite() {
  local desc="$1" want="$2" p="$3" got extra
  shift 3
  hook_run "$p" "$@"
  got=$(jq -r '.hookSpecificOutput.updatedInput.command // "<none>"' "$HOUT" 2>/dev/null)
  extra=$(jq -r '[.hookSpecificOutput.hookEventName, (.hookSpecificOutput | has("permissionDecision")),
                  .hookSpecificOutput.updatedInput.description, .hookSpecificOutput.updatedInput.timeout] | @tsv' "$HOUT" 2>/dev/null)
  if [ "$HRC" -ne 0 ]; then
    bad "$desc" "exit $HRC (want 0)" "stderr: $(cat "$HERR")"
  elif [ "$got" != "$want" ]; then
    bad "$desc" "expected: $want" "got:      $got" "stderr:   $(cat "$HERR")"
  elif [ "$extra" != "$(printf 'PreToolUse\tfalse\trun it\t60000')" ]; then
    bad "$desc (output shape)" "got: $extra" "out: $(cat "$HOUT")"
  elif ! grep -q "^test-worker-budget: worker budget" "$HERR"; then
    bad "$desc (no stderr note)" "stderr: $(cat "$HERR")"
  else
    ok
  fi
}

# expect_silent <description> <payload> [VAR=value…] — exit 0, empty stdout.
expect_silent() {
  local desc="$1" p="$2"
  shift 2
  hook_run "$p" "$@"
  if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ]; then
    ok
  else
    bad "$desc" "exit $HRC, stdout: $(cat "$HOUT")" "stderr: $(cat "$HERR")"
  fi
}

# expect_block <description> <stderr needle> <payload> [VAR=value…] — exit 2,
# empty stdout, the message on stderr.
expect_block() {
  local desc="$1" needle="$2" p="$3"
  shift 3
  hook_run "$p" "$@"
  if [ "$HRC" -ne 2 ] || [ -s "$HOUT" ]; then
    bad "$desc" "exit $HRC (want 2), stdout: $(cat "$HOUT")" "stderr: $(cat "$HERR")"
  elif ! grep -qF -- "$needle" "$HERR"; then
    bad "$desc" "missing: $needle" "stderr:  $(cat "$HERR")"
  else
    ok
  fi
}

# ── budget resolution (D-1, D-5) ─────────────────────────────────────────────
expect_rewrite "explicit budget" 'jest --maxWorkers=2' "$(payload jest)" SWARMERY_TEST_WORKERS=2
expect_rewrite "explicit budget through a package script" 'pnpm test --maxWorkers=2' "$(payload 'pnpm test')" SWARMERY_TEST_WORKERS=2
expect_rewrite "explicit budget, npm passthrough" 'npm test -- --maxWorkers=5' "$(payload 'npm test')" SWARMERY_TEST_WORKERS=5
expect_silent "off disables the hook" "$(payload jest)" SWARMERY_TEST_WORKERS=off
expect_silent "within the budget: PASS, no output" "$(payload 'jest --maxWorkers=2')" SWARMERY_TEST_WORKERS=2
PATH_SAVE=$PATH
PATH="$TESTDIR/ncpu16:$PATH_SAVE"
expect_rewrite "unset: 16 CPUs → (16−2)/4 = 3" 'jest --maxWorkers=3' "$(payload jest)"
expect_rewrite "invalid value falls back to the default" 'jest --maxWorkers=3' "$(payload jest)" SWARMERY_TEST_WORKERS=many
expect_rewrite "zero falls back to the default" 'jest --maxWorkers=3' "$(payload jest)" SWARMERY_TEST_WORKERS=0
PATH="$TESTDIR/ncpu4:$PATH_SAVE"
expect_rewrite "unset: 4 CPUs → max(1, 0) = 1" 'jest --maxWorkers=1' "$(payload jest)"
PATH="$TESTDIR/ncpuget10:$PATH_SAVE"
expect_rewrite "unset: no sysctl → getconf 10 → 2" 'jest --maxWorkers=2' "$(payload jest)"
PATH=$PATH_SAVE

# ── the cheap path: no jq, no detector for a command naming no runner ───────
p_ls=$(payload 'ls -la')
p_git=$(payload 'git status')
rm -f "$JQLOG"
expect_silent "ls: PASS" "$p_ls" SWARMERY_TEST_WORKERS=2
expect_silent "git status: PASS" "$p_git" SWARMERY_TEST_WORKERS=2
if [ -s "$JQLOG" ]; then bad "the hook ran jq for a command naming no runner" "calls: $(tr '\n' ';' < "$JQLOG")"; else ok; fi

# ── payload details ──────────────────────────────────────────────────────────
expect_rewrite "a newline in the JSON payload is a word boundary" "$(printf 'echo hi\njest --maxWorkers=2')" \
  "$(payload "$(printf 'echo hi\njest')")" SWARMERY_TEST_WORKERS=2
expect_rewrite "an isolated-worktree subagent's payload (agent_id + its own cwd)" 'pnpm test --maxWorkers=2' \
  "$(payload 'pnpm test' "$FX/npm-jest" a0123456789abcdef)" SWARMERY_TEST_WORKERS=2
hook_run "$(jq -nc '{tool_name:"Bash", tool_input:{command:"jest", run_in_background:true}, cwd:"/"}')" SWARMERY_TEST_WORKERS=2
if [ "$(jq -c '.hookSpecificOutput.updatedInput' "$HOUT" 2>/dev/null)" = '{"command":"jest --maxWorkers=2","run_in_background":true}' ]; then
  ok
else
  bad "updatedInput keeps every other tool_input field" "out: $(cat "$HOUT")"
fi

# ── BLOCK shape ──────────────────────────────────────────────────────────────
expect_block "a heap over the memory budget is refused with the fix" \
  'test-worker-budget: requested 8192 MB × 2 processes exceeds the session memory budget 9216 MB; largest heap that fits: 4608 MB' \
  "$(payload 'NODE_OPTIONS=--max-old-space-size=8192 jest --maxWorkers=2')" SWARMERY_TEST_WORKERS=3 SWARMERY_SESSION_MEM_MB=9216
expect_rewrite "SWARMERY_SESSION_MEM_MB=off skips the heap check" 'NODE_OPTIONS=--max-old-space-size=8192 jest --maxWorkers=2' \
  "$(payload 'NODE_OPTIONS=--max-old-space-size=8192 jest --maxWorkers=9')" SWARMERY_TEST_WORKERS=2 SWARMERY_SESSION_MEM_MB=off
expect_rewrite "no SWARMERY_SESSION_MEM_MB: no heap check" 'NODE_OPTIONS=--max-old-space-size=8192 jest --maxWorkers=2' \
  "$(payload 'NODE_OPTIONS=--max-old-space-size=8192 jest --maxWorkers=9')" SWARMERY_TEST_WORKERS=2

# ── inline NODE_OPTIONS (D-10): the daemon's preload is merged back in ──────
expect_rewrite "daemon session: inline NODE_OPTIONS keeps the daemon --require" \
  'NODE_OPTIONS="--max-old-space-size=1024 --require=/x/cpu-cap.cjs" pnpm test --maxWorkers=2' \
  "$(payload 'NODE_OPTIONS=--max-old-space-size=1024 pnpm test')" \
  SWARMERY_TEST_WORKERS=2 SWARMERY_CPU_CAP=3 NODE_OPTIONS='--inspect --require=/x/cpu-cap.cjs'
expect_rewrite "daemon session: export NODE_OPTIONS form merged too" \
  'export NODE_OPTIONS="--inspect --require=/x/cpu-cap.cjs"; jest --maxWorkers=2' \
  "$(payload 'export NODE_OPTIONS=--inspect; jest')" \
  SWARMERY_TEST_WORKERS=2 SWARMERY_CPU_CAP=3 NODE_OPTIONS='--require=/x/cpu-cap.cjs'
expect_rewrite "no daemon env (no SWARMERY_CPU_CAP): nothing merged" \
  'NODE_OPTIONS=--max-old-space-size=1024 pnpm test --maxWorkers=2' \
  "$(payload 'NODE_OPTIONS=--max-old-space-size=1024 pnpm test')" \
  SWARMERY_TEST_WORKERS=2 NODE_OPTIONS='--require=/x/cpu-cap.cjs'
expect_rewrite "daemon session: only the cpu-cap entry is the daemon's" \
  'NODE_OPTIONS="--trace-warnings --require=/x/cpu-cap.cjs" jest --maxWorkers=2' \
  "$(payload 'NODE_OPTIONS=--trace-warnings jest')" \
  SWARMERY_TEST_WORKERS=2 SWARMERY_CPU_CAP=3 NODE_OPTIONS='--require=/x/other.cjs --require=/x/cpu-cap.cjs'

# ── the preload layer (D-3): the shipped cpu-cap.cjs ─────────────────────────
# A command the detector cannot parse can only be bounded by the preload; the
# prefix names a copy of the shipped file that carries the cap (w+1 = 3) in its
# name, and the hook writes that copy before the command runs.
hook_run "$(payload 'jest "unterminated')" SWARMERY_TEST_WORKERS=2
case "$(jq -r '.hookSpecificOutput.updatedInput.command' "$HOUT" 2>/dev/null)" in
  "export NODE_OPTIONS=\"\${NODE_OPTIONS:+\$NODE_OPTIONS }--require=$CAPDIR/cpu-cap-3.cjs\"; jest \"unterminated") ok ;;
  *) bad "an unparseable command gets the capped preload prefix" "out: $(cat "$HOUT")" "err: $(cat "$HERR")" ;;
esac
if cmp -s "$CAPJS" "$CAPDIR/cpu-cap-3.cjs"; then ok; else bad "the hook did not write $CAPDIR/cpu-cap-3.cjs as a copy of $CAPJS"; fi
# An existing copy is never overwritten.
printf '// kept\n' > "$CAPDIR/cpu-cap-3.cjs"
hook_run "$(payload 'jest "unterminated')" SWARMERY_TEST_WORKERS=2
if [ "$(cat "$CAPDIR/cpu-cap-3.cjs")" = '// kept' ]; then ok; else bad "an existing cpu-cap-3.cjs was overwritten"; fi
rm -f "$CAPDIR/cpu-cap-3.cjs"
# In a daemon session the copies go beside the daemon's own preload.
DDIR="$TESTDIR/daemonlib"
mkdir -p "$DDIR"
expect_rewrite "daemon session: the capped copy goes beside the daemon's preload" \
  "export NODE_OPTIONS=\"\${NODE_OPTIONS:+\$NODE_OPTIONS }--require=$DDIR/cpu-cap-3.cjs\"; jest \"unterminated" \
  "$(payload 'jest "unterminated')" SWARMERY_TEST_WORKERS=2 SWARMERY_CPU_CAP=9 SWARMERY_CPU_CAP_DIR= NODE_OPTIONS="--require=$DDIR/cpu-cap-9.cjs"
if [ -f "$DDIR/cpu-cap-3.cjs" ]; then ok; else bad "no cpu-cap-3.cjs beside the daemon preload in $DDIR"; fi
# A directory the hook cannot write: the command is left as it is.
expect_silent "unwritable cap dir: fail open" "$(payload 'jest "unterminated')" SWARMERY_TEST_WORKERS=2 SWARMERY_CPU_CAP_DIR=/dev/null/caps
# 100, not 60: the heavy-command lease block (control plane Phase 4) has to stay
# byte-identical with the control plane's copy (cpucap_test.go
# TestScriptMatchesHookCopy), so the hook copy carries it too.
if [ -f "$CAPJS" ] && [ "$(wc -l < "$CAPJS" | tr -d ' ')" -le 100 ]; then ok; else bad "cpu-cap.cjs missing or over 100 lines: $CAPJS"; fi
if command -v node >/dev/null 2>&1; then
  NE='const os=require("os");console.log(os.cpus().length<=2&&os.availableParallelism()<=2)'
  capped=$(env -u NODE_OPTIONS SWARMERY_CPU_CAP=2 node --require="$CAPJS" -e "$NE" 2>&1)
  plain=$(env -u NODE_OPTIONS -u SWARMERY_CPU_CAP node --require="$CAPJS" -e 'const os=require("os");console.log(os.availableParallelism()===os.cpus().length)' 2>&1)
  if [ "$capped" = true ] && [ "$plain" = true ]; then ok; else bad "cpu-cap.cjs: cap=2 → $capped, no cap untouched → $plain"; fi
  # The cap in the file name alone reaches a child that inherits NODE_OPTIONS
  # and nothing else — what turbo's strict env mode leaves a jest process.
  cp "$CAPJS" "$CAPDIR/cpu-cap-2.cjs"
  cp "$CAPJS" "$CAPDIR/cpu-cap-5.cjs"
  for opts in "--require=$CAPDIR/cpu-cap-2.cjs" "--require=$CAPDIR/cpu-cap-5.cjs --require=$CAPDIR/cpu-cap-2.cjs" "--require=$CAPDIR/cpu-cap-2.cjs --require=$CAPDIR/cpu-cap-5.cjs"; do
    child=$(env -i PATH="$PATH" NODE_OPTIONS="$opts" node -e 'process.stdout.write(require("child_process").execFileSync(process.execPath,["-e",process.argv[1]],{env:{NODE_OPTIONS:process.env.NODE_OPTIONS}}).toString().trim())' "$NE" 2>&1)
    if [ "$child" = true ]; then ok; else bad "cpu-cap-<n>.cjs name cap under a stripped env [$opts] → $child"; fi
  done
fi

# ── fail-open: an internal error never blocks ────────────────────────────────
mkdir -p "$TESTDIR/nojq"
for t in cat grep; do ln -sf "$(command -v "$t")" "$TESTDIR/nojq/$t"; done
printf '%s' "$(payload jest)" | env -i HOME="$HOME" PATH="$TESTDIR/nojq" SWARMERY_TEST_WORKERS=2 "$HOOK" >"$HOUT" 2>"$HERR"
HRC=$?
if [ "$HRC" -eq 0 ] && [ ! -s "$HOUT" ] && grep -q 'jq not found' "$HERR"; then ok; else bad "no jq: fail open" "exit $HRC" "err: $(cat "$HERR")"; fi
expect_silent "a payload that is not JSON: fail open" 'jest {not json' SWARMERY_TEST_WORKERS=2
FAKE="$TESTDIR/fakehook"
mkdir -p "$FAKE/lib"
cp "$HOOK" "$FAKE/test-worker-budget.sh"
HOOK_SAVE=$HOOK
HOOK="$FAKE/test-worker-budget.sh"
expect_silent "detector library missing: fail open" "$(payload jest)" SWARMERY_TEST_WORKERS=2
printf 'trd_decide() { exit 3; }\n' > "$FAKE/lib/test-runner-detect.sh"
expect_silent "detector crashes: fail open" "$(payload jest)" SWARMERY_TEST_WORKERS=2
if grep -q 'detector failed' "$HERR"; then ok; else bad "detector crash: no stderr note" "err: $(cat "$HERR")"; fi
printf 'trd_decide() { printf "WHAT\\n"; }\n' > "$FAKE/lib/test-runner-detect.sh"
expect_silent "detector answers nonsense: fail open" "$(payload jest)" SWARMERY_TEST_WORKERS=2
printf 'this is not bash (\n' > "$FAKE/lib/test-runner-detect.sh"
expect_silent "detector does not parse: fail open" "$(payload jest)" SWARMERY_TEST_WORKERS=2
HOOK=$HOOK_SAVE

printf 'test-worker-budget: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
