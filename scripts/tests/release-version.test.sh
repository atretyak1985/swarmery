#!/usr/bin/env bash
# release-version.test.sh — a merge into main releases only when it raises the
# version (scripts/release-version.sh). Runs in a throwaway repository with a
# fake `gh`.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SCRIPT="$ROOT/scripts/release-version.sh"

pass=0; fail=0
ok()  { echo "ok   $1"; pass=$((pass + 1)); }
bad() { echo "FAIL $1"; sed 's/^/     /' "$work/out"; fail=$((fail + 1)); }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin"
cat > "$work/bin/gh" <<'FAKE'
#!/usr/bin/env bash
[ -z "${GH_FAIL:-}" ] || exit 1
printf '%s\n' ${FAKE_RELEASES:-}
FAKE
chmod +x "$work/bin/gh"

repo="$work/repo"
conf="$repo/tools/desktop/src-tauri/tauri.conf.json"
gofile="$repo/tools/swarmery/internal/version/version.go"
mkdir -p "$(dirname "$conf")" "$(dirname "$gofile")"
git init -q "$repo"
git -C "$repo" config user.email test@example.com
git -C "$repo" config user.name test

commit() { # commit <desktop version> <daemon version> → sha
  printf '{\n  "productName": "X",\n  "version": "%s",\n  "app": {\n    "version": "9.9.9"\n  }\n}\n' "$1" > "$conf"
  printf 'package version\n\nvar Version = "%s"\n' "$2" > "$gofile"
  git -C "$repo" add -A
  git -C "$repo" commit -q --allow-empty -m x
  git -C "$repo" rev-parse HEAD
}

run() { # run <tool> [VAR=value …] → exit code; output in $work/out, outputs in $work/gh_out
  local tool="$1"; shift
  : > "$work/gh_out"
  local rc=0
  ( cd "$repo" && env PATH="$work/bin:$PATH" GITHUB_OUTPUT="$work/gh_out" "$@" bash "$SCRIPT" "$tool" ) > "$work/out" 2>&1 || rc=$?
  echo "$rc"
}

says() { grep -qxF "$1" "$work/gh_out"; }

base="$(commit 0.1.0 0.2.3)"
commit 0.1.0 0.2.3 > /dev/null
rc="$(run desktop GITHUB_REF_TYPE=branch BEFORE_SHA="$base")"
if [ "$rc" = 0 ] && says release=false; then ok "a merge that keeps the version releases nothing"; else bad "unchanged version"; fi

commit 0.2.0 0.2.3 > /dev/null
rc="$(run desktop GITHUB_REF_TYPE=branch BEFORE_SHA="$base" FAKE_RELEASES="desktop-v0.1.0 swarmery-v0.2.0")"
if [ "$rc" = 0 ] && says release=true && says tag=desktop-v0.2.0 && says version=0.2.0; then
  ok "a raised app version releases it"; else bad "raised app version"; fi
rc="$(run daemon GITHUB_REF_TYPE=branch BEFORE_SHA="$base")"
if [ "$rc" = 0 ] && says release=false; then ok "and leaves the daemon alone"; else bad "daemon untouched"; fi

rc="$(run desktop GITHUB_REF_TYPE=branch BEFORE_SHA="$base" FAKE_RELEASES="desktop-v0.2.0")"
if [ "$rc" = 0 ] && says release=false; then ok "an existing release is not cut again"; else bad "existing release"; fi

rc="$(run desktop GITHUB_REF_TYPE=branch BEFORE_SHA="$base" GH_FAIL=1)"
if [ "$rc" != 0 ] && ! says release=true; then ok "a failed release lookup stops the run"; else bad "failed lookup"; fi

rc="$(run desktop GITHUB_REF_TYPE=branch BEFORE_SHA=0000000000000000000000000000000000000000)"
if [ "$rc" != 0 ] && ! says release=true; then ok "an unknown previous commit stops the run"; else bad "unknown before"; fi

commit 0.2.0 0.2.4 > /dev/null
rc="$(run daemon GITHUB_REF_TYPE=branch BEFORE_SHA="$base")"
if [ "$rc" = 0 ] && says release=true && says tag=swarmery-v0.2.4; then ok "a raised daemon version releases it"; else bad "raised daemon version"; fi

rc="$(run daemon GITHUB_REF_TYPE=tag GITHUB_REF_NAME=swarmery-v0.2.4)"
if [ "$rc" = 0 ] && says release=true; then ok "a matching tag releases"; else bad "matching tag"; fi
rc="$(run daemon GITHUB_REF_TYPE=tag GITHUB_REF_NAME=swarmery-v0.9.0)"
if [ "$rc" = 1 ] && ! says release=true; then ok "a tag that differs from the version file is refused"; else bad "mismatched tag"; fi

commit 0.2.0-rc1 0.2.4 > /dev/null
rc="$(run desktop GITHUB_REF_TYPE=branch BEFORE_SHA="$base")"
if [ "$rc" = 1 ]; then ok "a version that is not X.Y.Z is refused"; else bad "pre-release version"; fi

# The real files are readable by the script's patterns.
for f in 's/^  "version": "\([0-9.]*\)".*/\1/p|tools/desktop/src-tauri/tauri.conf.json' 's/^var Version = "\([0-9.]*\)".*/\1/p|tools/swarmery/internal/version/version.go'; do
  sed -n "${f%%|tools*}" "$ROOT/tools${f##*|tools}" > "$work/out"
  if [ "$(grep -cE '^[0-9]+\.[0-9]+\.[0-9]+$' "$work/out")" = 1 ]; then ok "version found in tools${f##*|tools}"; else bad "version in tools${f##*|tools}"; fi
done

echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
