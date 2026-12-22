#!/usr/bin/env bash
# release-version.sh <desktop|daemon> — decide whether this workflow run cuts a
# release, and which. Called first by desktop-release.yml and swarmery-release.yml.
#
#   tag push   the tag is the release; its version must equal the version file.
#   main push  a release only when the push CHANGED the version in the version
#              file and that version has no release yet. Every other merge into
#              main releases nothing.
#
# Reads GITHUB_REF_TYPE, GITHUB_REF_NAME, BEFORE_SHA (github.event.before) and
# asks `gh` for existing releases. Prints, and appends to $GITHUB_OUTPUT:
#   release=true|false
#   tag=<prefix>X.Y.Z
#   version=X.Y.Z
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

case "${1:-}" in
  desktop) prefix="desktop-v"; file="tools/desktop/src-tauri/tauri.conf.json" ;;
  daemon)  prefix="swarmery-v"; file="tools/swarmery/internal/version/version.go" ;;
  *) echo "usage: release-version.sh <desktop|daemon>" >&2; exit 2 ;;
esac

# The version in the version file read from stdin; empty when there is none.
read_version() {
  if [ "$prefix" = "desktop-v" ]; then
    sed -n 's/^  "version": "\([^"]*\)".*/\1/p'
  else
    sed -n 's/^var Version = "\([^"]*\)".*/\1/p'
  fi
}

emit() {
  printf 'release=%s\ntag=%s\nversion=%s\n' "$1" "${prefix}${version}" "$version" | tee -a "${GITHUB_OUTPUT:-/dev/null}"
}

version="$(read_version < "$file")"
if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "${file}: '${version}' is not an X.Y.Z version" >&2
  exit 1
fi

if [ "${GITHUB_REF_TYPE:-}" = "tag" ]; then
  if [ "$GITHUB_REF_NAME" != "${prefix}${version}" ]; then
    echo "tag ${GITHUB_REF_NAME} does not match ${file} version ${version}" >&2
    exit 1
  fi
  emit true
  exit 0
fi

if ! before="$(git show "${BEFORE_SHA:?}:${file}" | read_version)"; then
  echo "cannot read ${file} at ${BEFORE_SHA}" >&2
  exit 1
fi
if [ "$before" = "$version" ]; then
  echo "version unchanged (${version}): nothing to release" >&2
  emit false
  exit 0
fi

# A failed lookup must not read as "no such release".
tags="$(gh release list --limit 200 --json tagName --jq '.[].tagName')"
if grep -qxF "${prefix}${version}" <<< "$tags"; then
  echo "${prefix}${version} is already released" >&2
  emit false
  exit 0
fi
emit true
