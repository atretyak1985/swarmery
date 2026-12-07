#!/usr/bin/env bash
# stub-gh.sh — the `gh` a scratch dev daemon finds first on its PATH during the
# operator-criterion live check (scripts/live-phase-block.sh installs it as
# <scratch>/bin/gh). It answers the calls the daemon's GitHub provider makes
# (internal/repoprovider/github) without a network or a login:
#
#   auth token --hostname H      a placeholder token (never a real one)
#   api user --hostname H        {"login":"live-check"}
#   pr list --head B …           [] until a PR was created, then that PR
#   pr create --head B …         records an open PR, prints its URL
#   pr view N …                  the recorded PR as OPEN with no checks
#
# State lives in $STUB_GH_STATE (default: <dir of this file>/gh-state); every
# call is appended to $STUB_GH_LOG when set. The push itself is real: git pushes
# to the bare repo remote.origin.pushurl names.
set -euo pipefail

state="${STUB_GH_STATE:-$(cd "$(dirname "$0")" && pwd)/gh-state}"
mkdir -p "$state"
if [ -n "${STUB_GH_LOG:-}" ]; then
  printf '%s cwd=%s argv=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$PWD" "$*" >>"$STUB_GH_LOG"
fi

url="https://github.com/swarmery-live/operator-criterion/pull/1"

case "${1:-} ${2:-}" in
  "auth token") echo "stub-token-not-real" ;;
  "auth status") echo "github.com: logged in as live-check (stub)" ;;
  "api user") echo '{"login":"live-check"}' ;;
  "pr list")
    if [ -f "$state/pr" ]; then
      jq -nc --arg u "$url" '[{number: 1, url: $u, state: "OPEN", mergedAt: ""}]'
    else
      echo '[]'
    fi
    ;;
  "pr create")
    head=""
    prev=""
    for a in "$@"; do
      [ "$prev" = "--head" ] && head="$a"
      prev="$a"
    done
    printf '%s\n' "$head" >"$state/pr"
    echo "$url"
    ;;
  "pr view")
    jq -nc --arg u "$url" '{state: "OPEN", isDraft: false, mergedAt: "", reviewDecision: "", statusCheckRollup: [], url: $u}'
    ;;
  "--version ") echo "gh version 2.80.0 (stub)" ;;
  *)
    echo "stub-gh: unsupported call: $*" >&2
    exit 1
    ;;
esac
