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
  "run list") case "$*" in *databaseId,status*) echo "${ACTIVE_RUN:-}" ;; *) echo 42 ;; esac ;;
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

# app-local: the build tools are fakes; publish-macos.sh is the real one.
for tool in cargo rustup node npm xcrun spctl npx uname make; do
  printf '#!/usr/bin/env bash\necho "%s $*" >> "$GH_LOG"\n' "$tool" > "$work/bin/$tool"
  chmod +x "$work/bin/$tool"
done
echo 'echo Darwin' >> "$work/bin/uname"
echo '[ "$TAURI_SIGNING_PRIVATE_KEY_PASSWORD" = updater ]' >> "$work/bin/npx"
echo '[ -z "${FAIL_STAPLE:-}" ]' >> "$work/bin/xcrun"
cat >> "$work/bin/make" << 'FAKE'
[ "$3" = universal-release ] || exit 0
[ -n "$APPLE_CERTIFICATE" ] && [ "$APPLE_CERTIFICATE_PASSWORD" = right ] && [ -f "$APPLE_API_KEY_PATH" ] || exit 1
bundle="$2/target/universal-apple-darwin/release/bundle"
mkdir -p "$bundle/dmg" "$bundle/macos"
touch "$bundle/dmg/a.dmg" "$bundle/macos/Swarmery.app.tar.gz" "$bundle/macos/Swarmery.app.tar.gz.sig"
FAKE
echo private > "$work/updater.key"
echo KEY > "$work/updater.key.pub"
export UPDATER_KEY="$work/updater.key"
fresh_local() { # fresh_local <pubkey>
  fresh 0.1.2 "$1"
  mkdir -p tools/desktop/scripts
  cp "$ROOT/tools/desktop/scripts/publish-macos.sh" tools/desktop/scripts/
  git add -A
  git commit -q -m scripts
  git push -q origin main
}
local_run() { run "$1" app-local "$work/cert.p12" "$work/AuthKey_ABC123.p8" "$issuer"; }
answers=$'y\nright\nupdater'
unpublished() { [ "$rc" != 0 ] && ! grep -q "^release create" "$work/gh.log"; }

fresh_local KEY
local_run "$answers"
published() {
  [ "$rc" = 0 ] && grep -q "^release create desktop-v0.1.2 --target $(git rev-parse HEAD) .*SHA256SUMS .*macos-universal.app.tar.gz .*app.tar.gz.sig .*macos-universal.dmg" "$work/gh.log" &&
    grep -q "^cargo test" "$work/gh.log" && grep -q "^spctl" "$work/gh.log"
}
check "app-local builds main's version and publishes the macOS files" published
check "app-local leaves the checkout as it was" clean

: > "$work/gh.log"
export ACTIVE_RUN=77
local_run "$answers"
unset ACTIVE_RUN
active() { unpublished && grep -q "gh run cancel 77" "$work/out" && ! grep -q "^make" "$work/gh.log"; }
check "app-local refuses while GitHub is releasing" active

: > "$work/gh.log"
local_run $'y\nright\nwrong'
badpass() { unpublished && ! grep -q "universal-release" "$work/gh.log"; }
check "a wrong updater password stops before the build" badpass

: > "$work/gh.log"
export FAIL_STAPLE=1
local_run "$answers"
unset FAIL_STAPLE
check "a build that is not notarized is not published" unpublished

git push -q origin HEAD:refs/tags/desktop-v0.1.2
: > "$work/gh.log"
local_run "$answers"
check "app-local refuses a version that has a tag" unpublished

fresh_local OTHER
local_run "$answers"
check "app-local refuses a key the app does not trust" unpublished

echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
