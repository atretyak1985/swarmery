#!/usr/bin/env bash
# Behavioural test for plugins/design-pack/scripts/slop-scan.mjs.
#
# Runs the scanner on two fixtures: one that stacks the default habits the
# design-studio skill exists to refuse, and one that makes deliberate choices.
# No browser, no network, no model. Dependencies: node.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCAN="$ROOT/plugins/design-pack/scripts/slop-scan.mjs"
FIX="$ROOT/scripts/tests/fixtures/design-slop"

pass=0
fail=0
ok()  { pass=$((pass + 1)); printf '  ok   - %s\n' "$1"; }
bad() { fail=$((fail + 1)); printf '  FAIL - %s\n' "$1"; }

if ! command -v node >/dev/null 2>&1; then
  echo "SKIP: node not installed"
  exit 0
fi

# 1. sloppy fixture fails (floor findings present) and names every expected rule
set +e
out="$(node "$SCAN" "$FIX/sloppy.html" --json)"
code=$?
set -e
if [ "$code" -eq 1 ]; then ok "sloppy fixture exits 1"; else bad "sloppy fixture exited $code, want 1"; fi
for id in SL-GRAD-PURPLE SL-GRAD-TEXT SL-DEFAULT-ACCENT SL-EYEBROW SL-TRANSITION-ALL SL-GLOW-BLOB \
          SL-COPY SL-CLAIM SL-OUTLINE-NONE SL-FONT-DEFAULT SL-CARD-RECIPE SL-EMOJI-ICON SL-NO-REDUCED-MOTION; do
  if printf '%s' "$out" | grep -q "\"id\": \"$id\""; then ok "sloppy fixture flags $id"; else bad "sloppy fixture does not flag $id"; fi
done

# 2. clean fixture passes even with --strict
set +e
node "$SCAN" "$FIX/clean.html" --strict >/dev/null
code=$?
set -e
if [ "$code" -eq 0 ]; then ok "clean fixture passes --strict"; else bad "clean fixture exited $code under --strict, want 0"; fi

# 3. a focus-visible rule in the same file suppresses SL-OUTLINE-NONE
if node "$SCAN" "$FIX/clean.html" --json | grep -q 'SL-OUTLINE-NONE'; then
  bad "SL-OUTLINE-NONE fired despite a :focus-visible style"
else
  ok "SL-OUTLINE-NONE respects a :focus-visible style"
fi

# 4. usage errors exit 2
set +e
node "$SCAN" >/dev/null 2>&1; c1=$?
node "$SCAN" "$FIX/does-not-exist.html" >/dev/null 2>&1; c2=$?
set -e
if [ "$c1" -eq 2 ] && [ "$c2" -eq 2 ]; then ok "missing/unreadable target exits 2"; else bad "usage errors exited $c1/$c2, want 2/2"; fi

printf '\n%d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
