#!/usr/bin/env bash
# release.sh — the operator's one command for releases.
#
#   scripts/release.sh setup              once: create the key that signs app
#                                         updates and put it into GitHub secrets
#   scripts/release.sh apple <certificate.p12> <AuthKey_ID.p8> <issuer id>
#                                         once: let releases be signed and
#                                         notarized by Apple (GitHub secrets)
#   scripts/release.sh app    [X.Y.Z]     release the desktop app
#   scripts/release.sh daemon [X.Y.Z]     release the daemon and its dashboard
#   scripts/release.sh app-local <certificate.p12> <AuthKey_ID.p8> <issuer id>
#                                         when GitHub has no free macOS runner:
#                                         build the app version that is in main
#                                         on this Mac and publish it; GitHub then
#                                         adds the Windows installer
#
# Without X.Y.Z: the version in main when it was never released, otherwise the
# next patch version. After one confirmation it raises the version in a PR,
# waits for the checks, merges, and waits for the release workflow. A version
# that is already in main is released by pushing its tag. Works from origin/main
# in a temporary worktree, so your checkout is not touched ("setup" is the
# exception: it writes the public key into the current branch).
set -euo pipefail

die() { echo "release: $*" >&2; exit 1; }
usage() { echo "usage: release.sh setup | apple <certificate.p12> <AuthKey_ID.p8> <issuer id> | app [X.Y.Z] | daemon [X.Y.Z] | app-local <certificate.p12> <AuthKey_ID.p8> <issuer id>" >&2; exit 2; }

cd "$(git rev-parse --show-toplevel)"
APP_FILE="tools/desktop/src-tauri/tauri.conf.json"
KEY="${UPDATER_KEY:-$HOME/.tauri/swarmery-updater.key}"

confirm() {
  local answer=""
  read -r -p "$1 [y/N] " answer || true
  case "$answer" in y | Y | yes) ;; *) die "cancelled" ;; esac
}

pubkey_of() { sed -n 's/.*"pubkey": "\([^"]*\)".*/\1/p'; }

key_opens() { # key_opens <desktop dir> <password>: does the password open $KEY?
  local probe rc=0
  probe="$(mktemp -d)"
  echo probe > "$probe/file"
  (cd "$1" && TAURI_SIGNING_PRIVATE_KEY="$(cat "$KEY")" TAURI_SIGNING_PRIVATE_KEY_PASSWORD="$2" \
    npx tauri signer sign "$probe/file") > /dev/null 2>&1 || rc=1
  rm -rf "$probe"
  return "$rc"
}

setup() {
  local branch password
  branch="$(git symbolic-ref --short HEAD)" || die "check out a branch first"
  [ "$branch" != main ] || die "run setup on a branch, not on main: it commits the public key"
  git diff --cached --quiet || die "there are staged changes; commit or unstage them first"

  if [ -e "$KEY" ]; then
    echo "Using the existing key $KEY"
    [ "$(pubkey_of < "$APP_FILE")" = "$(cat "$KEY.pub")" ] ||
      node tools/desktop/scripts/set-updater-pubkey.mjs "$KEY.pub"
  else
    echo "Choose a password for the new key."
    make -C tools/desktop updater-key UPDATER_KEY="$KEY"
  fi

  read -r -s -p "The key's password, once more (for GitHub): " password
  echo
  # A wrong password would only show up in the release build.
  key_opens tools/desktop "$password" || die "this password does not open $KEY; run setup again"

  gh secret set TAURI_SIGNING_PRIVATE_KEY < "$KEY"
  printf '%s' "$password" | gh secret set TAURI_SIGNING_PRIVATE_KEY_PASSWORD

  if ! git diff --quiet -- "$APP_FILE"; then
    git commit -m "chore(desktop): add the updater's public key" -- "$APP_FILE"
  fi
  git push -u origin "$branch"
  echo
  echo "Done. Back up $KEY and its password: without them installed apps cannot update."
}

# Checks the three Apple credentials and asks for the certificate's password.
# Sets p12, p8, issuer, id and password.
read_apple() {
  local subject
  p12="$1"; p8="$2"; issuer="$3"
  [ -f "$p12" ] || die "no such file: $p12"
  [ -f "$p8" ] || die "no such file: $p8"
  id="$(basename "$p8" | sed -n 's/^AuthKey_\([A-Z0-9]*\)\.p8$/\1/p')"
  [ -n "$id" ] || die "keep the name Apple gave the key file: AuthKey_<ID>.p8"
  [[ "$issuer" =~ ^[0-9a-fA-F-]{36}$ ]] || die "'$issuer' is not an issuer id"

  read -r -s -p "The password you gave the .p12 file: " password
  echo
  # /usr/bin/openssl: Keychain Access exports a format newer OpenSSL refuses.
  subject="$(P12_PASSWORD="$password" /usr/bin/openssl pkcs12 -in "$p12" -passin env:P12_PASSWORD -nokeys -clcerts 2> /dev/null |
    /usr/bin/openssl x509 -noout -subject 2> /dev/null)" || die "this password does not open $p12"
  case "$subject" in
    *"Developer ID Application"*) ;;
    *) die "this is not a 'Developer ID Application' certificate: $subject" ;;
  esac
}

apple() {
  local p12 p8 issuer id password
  read_apple "$@"
  base64 < "$p12" | tr -d '\n' | gh secret set APPLE_CERTIFICATE
  printf '%s' "$password" | gh secret set APPLE_CERTIFICATE_PASSWORD
  printf '%s' "$issuer" | gh secret set APPLE_API_ISSUER
  printf '%s' "$id" | gh secret set APPLE_API_KEY
  gh secret set APPLE_API_KEY_P8 < "$p8"
  echo "Done. The next app release is signed and notarized: scripts/release.sh app"
}

tag_exists() { [ -n "$(git ls-remote --tags origin "refs/tags/$1")" ]; }

newer() { # newer A B: is A a higher version than B?
  local a b i
  IFS=. read -r -a a <<< "$1"
  IFS=. read -r -a b <<< "$2"
  for i in 0 1 2; do
    [ "${a[$i]}" -eq "${b[$i]}" ] || { [ "${a[$i]}" -gt "${b[$i]}" ]; return; }
  done
  return 1
}

watch_release() { # watch_release <branch or tag> <commit>
  local id="" i
  echo "Waiting for the release workflow…"
  for i in $(seq 1 30); do
    id="$(gh run list --workflow "$workflow" --branch "$1" --commit "$2" --limit 1 --json databaseId --jq '.[].databaseId')"
    [ -z "$id" ] || break
    sleep "${RELEASE_POLL:-10}"
  done
  [ -n "$id" ] || die "the workflow did not start; look at: gh run list --workflow $workflow"
  gh run watch "$id" --exit-status > /dev/null || die "the release failed: gh run view $id --log-failed"
  echo "Released: $(gh release view "$tag" --json url --jq .url)"
}

work=""
branch=""
cleanup() {
  [ -n "$work" ] || return 0
  git worktree remove --force "$work/tree" 2> /dev/null || true
  git branch -D "$branch" > /dev/null 2>&1 || true
  rm -rf "$work"
}

release() {
  local want="$1" current sha pr i
  if [ -n "$want" ] && ! [[ "$want" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then die "'$want' is not an X.Y.Z version"; fi
  git fetch --quiet origin main
  sha="$(git rev-parse FETCH_HEAD)"
  current="$(git show "$sha:$file" | sed -n "s/$pattern/\\2/p")"
  [[ "$current" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "no X.Y.Z version in $file on main"

  if [ "$prefix" = "desktop-v" ]; then
    [ -n "$(git show "$sha:$APP_FILE" | pubkey_of)" ] ||
      die "main has no updater key yet: run 'scripts/release.sh setup' and merge that branch"
    gh secret list --json name --jq '.[].name' | grep -qx TAURI_SIGNING_PRIVATE_KEY ||
      die "the GitHub secret TAURI_SIGNING_PRIVATE_KEY is missing: run 'scripts/release.sh setup'"
  fi

  if [ -z "$want" ]; then
    if tag_exists "$prefix$current"; then want="${current%.*}.$((${current##*.} + 1))"; else want="$current"; fi
  fi
  tag="$prefix$want"
  if tag_exists "$tag"; then die "$tag is already released"; fi

  if [ "$want" = "$current" ]; then
    confirm "Release $tag from main (push the tag)?"
    git push --quiet origin "$sha:refs/tags/$tag"
    watch_release "$tag" "$sha"
    return
  fi
  newer "$want" "$current" || die "$want is lower than $current, the version in main"

  confirm "Release $tag (main has $current)? This opens a PR and, once its checks pass, merges it with your admin rights, without a review."
  branch="release/$tag"
  [ -z "$(git ls-remote --heads origin "refs/heads/$branch")" ] ||
    die "$branch is left over from an earlier attempt: merge its PR, or close it and delete the branch"
  work="$(mktemp -d)"
  trap cleanup EXIT
  git worktree add --quiet -b "$branch" "$work/tree" "$sha"
  sed "s/$pattern/\\1$want\\3/" "$work/tree/$file" > "$work/new"
  cat "$work/new" > "$work/tree/$file"
  git -C "$work/tree" commit --quiet -m "chore(release): $tag" -- "$file"
  git -C "$work/tree" push --quiet origin "$branch"
  printf '# What changed\n\nRaises the version from %s to %s. Merging this releases %s.\n\n## Risk notes\n\n- Rollback: release a higher version with the fix.\n' \
    "$current" "$want" "$tag" > "$work/body"
  pr="$(gh pr create --base main --head "$branch" --title "chore(release): $tag" --body-file "$work/body")"
  echo "$pr"

  # Right after the PR opens GitHub reports no checks at all, which is not a pass.
  for i in $(seq 1 30); do
    [ "$(gh pr view "$pr" --json statusCheckRollup --jq '.statusCheckRollup | length')" = 0 ] || break
    [ "$i" -lt 30 ] || die "no checks started on $pr"
    sleep "${RELEASE_POLL:-10}"
  done
  sleep "${RELEASE_POLL:-10}"
  gh pr checks "$pr" --watch --fail-fast > /dev/null || die "the checks failed, nothing is merged: $pr"
  gh pr merge "$pr" --squash --admin
  git push --quiet origin --delete "$branch" || true
  watch_release main "$(gh pr view "$pr" --json mergeCommit --jq .mergeCommit.oid)"
}

# Two builds of one version would race for the same release.
no_active_run() {
  local ids
  ids="$(gh run list --workflow "$workflow" --limit 20 --json databaseId,status --jq '.[] | select(.status != "completed") | .databaseId')"
  [ -z "$ids" ] || die "GitHub is already running a release; wait for it, or cancel it first: gh run cancel $(echo "$ids" | head -n1)"
}

app_local() {
  local p12 p8 issuer id password updater_password sha version desktop app tool
  [ "$(uname -s)" = Darwin ] || die "app-local needs a Mac"
  for tool in cargo rustup node npm xcrun; do
    command -v "$tool" > /dev/null || die "$tool is not installed"
  done
  [ -f "$KEY" ] || die "no updater key at $KEY"

  git fetch --quiet origin main
  sha="$(git rev-parse FETCH_HEAD)"
  version="$(git show "$sha:$file" | sed -n "s/$pattern/\\2/p")"
  [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "no X.Y.Z version in $file on main"
  # Installed apps would refuse an update signed with any other key.
  [ "$(git show "$sha:$APP_FILE" | pubkey_of)" = "$(cat "$KEY.pub")" ] || die "$KEY is not the key main's app trusts"
  tag="$prefix$version"
  if tag_exists "$tag"; then die "the tag $tag already exists: re-run its workflow, or raise the version first"; fi
  no_active_run

  confirm "Build $tag from main (${sha:0:8}) on this Mac and publish it?"
  read_apple "$@"
  p8="$(cd "$(dirname "$p8")" && pwd)/$(basename "$p8")"
  read -r -s -p "The updater key's password: " updater_password
  echo

  work="$(mktemp -d)"
  trap cleanup EXIT
  git worktree add --quiet --detach "$work/tree" "$sha"
  desktop="$work/tree/tools/desktop"
  make -C "$desktop" deps
  key_opens "$desktop" "$updater_password" || die "this password does not open $KEY"
  (cd "$desktop" && cargo test --manifest-path core/Cargo.toml)
  # Tauri imports the certificate, signs, notarizes and staples the app.
  TAURI_SIGNING_PRIVATE_KEY="$(cat "$KEY")" TAURI_SIGNING_PRIVATE_KEY_PASSWORD="$updater_password" \
    APPLE_CERTIFICATE="$(base64 < "$p12" | tr -d '\n')" APPLE_CERTIFICATE_PASSWORD="$password" \
    APPLE_API_ISSUER="$issuer" APPLE_API_KEY="$id" APPLE_API_KEY_PATH="$p8" \
    make -C "$desktop" universal-release
  # A build Gatekeeper would refuse must not be published.
  app="$desktop/target/universal-apple-darwin/release/bundle/macos/Swarmery.app"
  xcrun stapler validate "$app"
  spctl --assess --type execute --verbose=2 "$app"

  # The build takes minutes; somebody may have released meanwhile.
  if tag_exists "$tag"; then die "$tag was released while this Mac was building"; fi
  no_active_run
  (cd "$desktop" && bash scripts/publish-macos.sh "$tag" "$version" "$sha")
  echo "The macOS files are published; GitHub now adds the Windows installer and latest.json."
  watch_release "$tag" "$sha"
}

[ $# -ge 1 ] || usage
[ "$1" = apple ] || [ "$1" = app-local ] || [ $# -le 2 ] || usage
case "$1" in
  apple) [ $# -eq 4 ] || usage; apple "$2" "$3" "$4" ;;
  setup) [ $# -eq 1 ] || usage; setup ;;
  app)
    prefix="desktop-v"; workflow="desktop-release.yml"; file="$APP_FILE"
    pattern='^\(  "version": "\)\([^"]*\)\(".*\)'
    release "${2:-}" ;;
  app-local)
    [ $# -eq 4 ] || usage
    prefix="desktop-v"; workflow="desktop-release.yml"; file="$APP_FILE"
    pattern='^\(  "version": "\)\([^"]*\)\(".*\)'
    app_local "$2" "$3" "$4" ;;
  daemon)
    prefix="swarmery-v"; workflow="swarmery-release.yml"; file="tools/swarmery/internal/version/version.go"
    pattern='^\(var Version = "\)\([^"]*\)\(".*\)'
    release "${2:-}" ;;
  *) usage ;;
esac
