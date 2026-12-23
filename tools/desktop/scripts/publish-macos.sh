#!/usr/bin/env bash
# publish-macos.sh <tag> <version> <commit> [sign-later] — create the GitHub
# release from the finished build: the dmg, the update, its signature and
# SHA256SUMS. Used by desktop-release.yml (`make universal-release`) and by
# `scripts/release.sh app --local` (`make universal-local`), which passes
# sign-later: the workflow then adds the signature. Creates the tag at <commit>
# when it is missing.
set -euo pipefail

usage() { echo "usage: publish-macos.sh <tag> <version> <commit> [sign-later]" >&2; exit 2; }
[ $# -eq 3 ] || { [ $# -eq 4 ] && [ "$4" = sign-later ]; } || usage
tag="$1"; version="$2"; commit="$3"

cd "$(dirname "${BASH_SOURCE[0]}")/.."
bundle="target/universal-apple-darwin/release/bundle"
name="Swarmery-${version}-macos-universal"

mkdir -p dist-release
cp "$(ls "$bundle"/dmg/*.dmg | head -n1)" "dist-release/${name}.dmg"
cp "$bundle/macos/Swarmery.app.tar.gz" "dist-release/${name}.app.tar.gz"
[ $# -eq 4 ] || cp "$bundle/macos/Swarmery.app.tar.gz.sig" "dist-release/${name}.app.tar.gz.sig"
( cd dist-release && shasum -a 256 "${name}.dmg" "${name}.app.tar.gz" > SHA256SUMS )
# gh uploads to a draft and publishes last, so the tag never precedes the files.
gh release create "$tag" \
  --target "$commit" \
  --title "Swarmery desktop ${version}" \
  --generate-notes \
  --latest=false \
  dist-release/*
