#!/usr/bin/env bash
# publish-macos.sh <tag> <version> <commit> — create the GitHub release from the
# finished `make universal-release` build: the dmg, the signed update and
# SHA256SUMS. Used by desktop-release.yml and by `scripts/release.sh app --local`,
# so both publish the same files. Creates the tag at <commit> when it is missing.
set -euo pipefail

[ $# -eq 3 ] || { echo "usage: publish-macos.sh <tag> <version> <commit>" >&2; exit 2; }
tag="$1"; version="$2"; commit="$3"

cd "$(dirname "${BASH_SOURCE[0]}")/.."
bundle="target/universal-apple-darwin/release/bundle"
name="Swarmery-${version}-macos-universal"

mkdir -p dist-release
cp "$(ls "$bundle"/dmg/*.dmg | head -n1)" "dist-release/${name}.dmg"
cp "$bundle/macos/Swarmery.app.tar.gz" "dist-release/${name}.app.tar.gz"
cp "$bundle/macos/Swarmery.app.tar.gz.sig" "dist-release/${name}.app.tar.gz.sig"
( cd dist-release && shasum -a 256 "${name}.dmg" "${name}.app.tar.gz" > SHA256SUMS )
# gh uploads to a draft and publishes last, so the tag never precedes the files.
gh release create "$tag" \
  --target "$commit" \
  --title "Swarmery desktop ${version}" \
  --generate-notes \
  --latest=false \
  dist-release/*
