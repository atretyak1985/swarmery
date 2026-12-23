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
  "pr checks") case "$*" in *bucket*) echo "${BUCKETS:-pass}" ;; *) [ -z "${FAIL_CHECKS:-}" ] ;; esac ;;
  "pr merge") git push -q origin "$(git branch --list 'release/*' --format '%(refname)'):refs/heads/main" ;;
  "pr view") case "$*" in *mergeCommit*) git ls-remote origin refs/heads/main | cut -f1 ;; *) echo 3 ;; esac ;;
  "run watch") [ -z "${WATCH_FAILS:-}" ] ;;
  "run view")
    if [ -e "$GH_LOG.offline" ]; then rm "$GH_LOG.offline"; echo "error connecting" >&2; exit 1; fi
    case "$*" in *conclusion*) echo "completed ${CONCLUSION:-success}" ;; *) echo completed ;; esac ;;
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

fresh 0.1.0 KEY
touch "$work/gh.log.offline"
WATCH_FAILS=1 run y app
dropped() { [ "$rc" = 0 ] && [ ! -e "$work/gh.log.offline" ] && grep -q "^Released: " "$work/out"; }
check "a lost connection is not reported as a failed release" dropped
fresh 0.1.0 KEY
WATCH_FAILS=1 CONCLUSION=failure run y app
broken() { [ "$rc" != 0 ] && grep -q "the release failed" "$work/out"; }
check "a failed release is reported" broken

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

# --local: the build tools and Keychain are fakes; publish-macos.sh is the real one.
for tool in cargo rustup node npm xcrun spctl npx uname make; do
  printf '#!/usr/bin/env bash\necho "%s $*" >> "$GH_LOG"\n' "$tool" > "$work/bin/$tool"
done
echo 'echo Darwin' >> "$work/bin/uname"
echo '[ -z "${FAIL_STAPLE:-}" ]' >> "$work/bin/xcrun"
cat >> "$work/bin/make" << 'FAKE'
[ "$3" = universal-local ] || exit 0
[ -z "${TAURI_SIGNING_PRIVATE_KEY:-}" ] || exit 1
[ -n "$APPLE_CERTIFICATE" ] && [ "$APPLE_CERTIFICATE_PASSWORD" = right ] && [ -f "$APPLE_API_KEY_PATH" ] || exit 1
[ "$APPLE_API_KEY" = ABC123 ] || exit 1
bundle="$2/target/universal-apple-darwin/release/bundle"
mkdir -p "$bundle/dmg" "$bundle/macos"
touch "$bundle/dmg/a.dmg" "$bundle/macos/Swarmery.app.tar.gz"
FAKE
cat > "$work/bin/security" << 'FAKE'
#!/usr/bin/env bash
echo "security $*" >> "$GH_LOG"
if [ "$1" = -i ]; then read -r _ _ _ _ _ account _ hex; printf '%s' "$hex" | xxd -r -p > "$KEYCHAIN/$account"
else cat "$KEYCHAIN/$5"; fi
FAKE
chmod +x "$work/bin/"*
mkdir "$work/keychain"
export KEYCHAIN="$work/keychain" RELEASE_LOCAL_DIR="$work/local" UPDATER_KEY="$work/no-such-key"
fresh_local() { # fresh_local <version> <pubkey>
  fresh "$1" "$2"
  mkdir -p tools/desktop/scripts
  cp "$ROOT/tools/desktop/scripts/publish-macos.sh" tools/desktop/scripts/
  git add -A
  git commit -q -m scripts
  git push -q origin main
}
unpublished() { [ "$rc" != 0 ] && ! grep -q "^release create" "$work/gh.log"; }
untouched() { unpublished && no_merge && ! grep -q "^pr create" "$work/gh.log"; }
created() { grep -q "^release create $1 --target $2 .*SHA256SUMS .*macos-universal.app.tar.gz .*macos-universal.dmg" "$work/gh.log" && ! grep -q "tar.gz.sig" "$work/gh.log"; }
main_sha() { git ls-remote origin refs/heads/main | cut -f1; }

fresh_local 0.1.2 KEY
run y app --local
not_set_up() { untouched && grep -q "local-setup" "$work/out"; }
check "--local without the setup says how to set it up" not_set_up

setup_args=(local-setup "$work/cert.p12" "$work/AuthKey_ABC123.p8" "$issuer")
run wrong "${setup_args[@]}"
nothing_kept() { [ "$rc" != 0 ] && [ -z "$(ls "$KEYCHAIN")" ] && [ ! -e "$RELEASE_LOCAL_DIR" ]; }
check "local-setup keeps nothing when the password is wrong" nothing_kept
run right "${setup_args[@]}"
kept() { [ "$rc" = 0 ] && [ "$(cat "$KEYCHAIN/certificate")" = right ] && [ -f "$RELEASE_LOCAL_DIR/AuthKey_ABC123.p8" ]; }
check "local-setup keeps the files and the password, without the updater key" kept
hidden() { ! grep -qE "right|$(printf right | xxd -p)" "$work/gh.log"; }
check "local-setup does not pass the password as an argument" hidden

: > "$work/gh.log"
run "" app --local --yes
unreleased() { [ "$rc" = 0 ] && created desktop-v0.1.2 "$(main_sha)" && ! grep -q "^pr create" "$work/gh.log" && grep -q "^spctl" "$work/gh.log"; }
check "--local builds a version that is in main and not released" unreleased
check "--local leaves the checkout as it was" clean

git push -q origin HEAD:refs/tags/desktop-v0.1.2
: > "$work/gh.log"
run "" app --local --yes
whole() {
  [ "$rc" = 0 ] && grep -q "^pr merge .*--squash" "$work/gh.log" && grep -q "^run cancel 42" "$work/gh.log" &&
    created desktop-v0.1.3 "$(main_sha)" && git fetch -q origin && git show origin/main:tools/desktop/src-tauri/tauri.conf.json | grep -q '"version": "0.1.3"'
}
check "--local raises the version, merges, cancels GitHub's build and publishes" whole
check "the whole --local release leaves the checkout as it was" clean

fresh_local 0.1.2 KEY
git push -q origin HEAD:refs/tags/desktop-v0.1.2
BUCKETS=$'pass\nfail' run "" app --local --yes
check "--local merges nothing when a check failed" no_merge

fresh_local 0.1.2 KEY
ACTIVE_RUN=77 run "" app --local --yes
active() { untouched && grep -q "gh run cancel 77" "$work/out"; }
check "--local refuses while GitHub is releasing" active

: > "$work/gh.log"
FAIL_STAPLE=1 run "" app --local --yes
check "a build that is not notarized is not published" unpublished

: > "$work/gh.log"
run "" daemon --local --yes
check "the daemon has no local build" untouched

echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
