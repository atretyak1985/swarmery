#!/usr/bin/env bash
# release.test.sh — scripts/release.sh against a throwaway origin and a fake gh.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
pass=0; fail=0
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
check() { # check <name> <command…>
  local name="$1"; shift
  if "$@"; then echo "ok   $name"; pass=$((pass + 1))
  else echo "FAIL $name"; sed 's/^/     /' "$work/out" "$work/gh.log"; fail=$((fail + 1)); fi
}

mkdir -p "$work/bin"
cat > "$work/bin/gh" << 'FAKE'
#!/usr/bin/env bash
echo "$*" >> "$GH_LOG"
case "$1 $2" in
  "secret list") echo TAURI_SIGNING_PRIVATE_KEY ;;
  "secret set") cat > /dev/null ;;
  "pr create") echo https://example.test/pr/1 ;;
  "pr checks") [ -z "${FAIL_CHECKS:-}" ] ;;
  "pr view") case "$*" in *mergeCommit*) echo abc ;; *) echo 3 ;; esac ;;
  "run list") echo 42 ;;
  "release view") echo https://example.test/release ;;
esac
FAKE
chmod +x "$work/bin/gh"

fresh() { # fresh <app version> <pubkey>: a new origin and clone
  rm -rf "$work/origin" "$work/repo"
  : > "$work/gh.log"
  git init -q --bare "$work/origin"
  git init -q "$work/repo"
  cd "$work/repo"
  git symbolic-ref HEAD refs/heads/main
  git config user.email test@example.com
  git config user.name test
  mkdir -p tools/desktop/src-tauri tools/swarmery/internal/version
  printf '{\n  "version": "%s",\n  "plugins": {\n    "updater": {\n      "pubkey": "%s"\n    }\n  }\n}\n' "$1" "$2" > tools/desktop/src-tauri/tauri.conf.json
  printf 'package version\n\nvar Version = "0.2.3"\n' > tools/swarmery/internal/version/version.go
  git add -A
  git commit -q -m base
  git remote add origin "$work/origin"
  git push -q origin main
}
run() { # run <answer> <args…> → $rc, $work/out
  local answer="$1"; shift
  rc=0
  printf '%s\n' "$answer" | env PATH="$work/bin:$PATH" GH_LOG="$work/gh.log" RELEASE_POLL=0 bash "$ROOT/scripts/release.sh" "$@" > "$work/out" 2>&1 || rc=$?
}
remote_has() { git ls-remote origin | grep -q "$1"; }
no_merge() { [ "$rc" != 0 ] && ! grep -q "^pr merge" "$work/gh.log"; }

fresh 0.1.0 KEY
run y app
first() { [ "$rc" = 0 ] && remote_has 'refs/tags/desktop-v0.1.0$' && ! grep -q "^pr create" "$work/gh.log"; }
check "a version never released is tagged as it is" first

run y app
bumped() { [ "$rc" = 0 ] && grep -q "title chore(release): desktop-v0.1.1" "$work/gh.log" && grep -q "^pr merge .*--squash" "$work/gh.log"; }
check "the next release raises the patch version in a PR and merges it" bumped
clean() { [ "$(git worktree list | wc -l)" -eq 1 ] && [ -z "$(git status --porcelain)" ] && [ "$(git branch --list | wc -l)" -eq 1 ]; }
check "the checkout is left as it was" clean

: > "$work/gh.log"
export FAIL_CHECKS=1
run y daemon 0.3.0
unset FAIL_CHECKS
check "failed checks merge nothing" no_merge
raised() { git show "origin/release/swarmery-v0.3.0:tools/swarmery/internal/version/version.go" | grep -qx 'var Version = "0.3.0"'; }
git fetch -q origin
check "the PR branch carries the asked daemon version" raised

run y daemon 0.3.0
leftover() { no_merge && grep -q "left over" "$work/out"; }
check "a branch left by a failed release is reported" leftover

run n app 0.5.0
refused() { [ "$rc" != 0 ] && ! remote_has desktop-v0.5.0; }
check "without a yes nothing is pushed" refused
run y app 0.0.9
check "a lower version is refused" no_merge
run y app 0.1.0
check "a released version is refused" no_merge
run y app v1
check "a version that is not X.Y.Z is refused" no_merge

fresh 0.1.0 ""
run y app
nokey() { [ "$rc" != 0 ] && grep -q "no updater key" "$work/out" && ! remote_has refs/tags; }
check "the app is not released without the updater key" nokey

# A self-signed stand-in for Apple's certificate.
p12() { # p12 <common name>
  /usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -keyout "$work/k.pem" -out "$work/c.pem" -days 2 -subj "/CN=$1" 2> /dev/null
  /usr/bin/openssl pkcs12 -export -inkey "$work/k.pem" -in "$work/c.pem" -out "$work/cert.p12" -passout pass:right 2> /dev/null
}
echo key > "$work/AuthKey_ABC123.p8"
issuer="00000000-0000-4000-8000-000000000000"
: > "$work/gh.log"
p12 "Developer ID Application: Example (TEAM000000)"
run wrong apple "$work/cert.p12" "$work/AuthKey_ABC123.p8" "$issuer"
no_secret() { [ "$rc" != 0 ] && ! grep -q "^secret set" "$work/gh.log"; }
check "a wrong certificate password sets no secret" no_secret
p12 "Apple Distribution: Example (TEAM000000)"
run right apple "$work/cert.p12" "$work/AuthKey_ABC123.p8" "$issuer"
check "an App Store certificate is refused" no_secret
p12 "Developer ID Application: Example (TEAM000000)"
run right apple "$work/cert.p12" "$work/AuthKey_ABC123.p8" "$issuer"
five() { [ "$rc" = 0 ] && [ "$(grep -c "^secret set APPLE_" "$work/gh.log")" -eq 5 ]; }
check "a Developer ID certificate sets the five secrets" five

echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
