#!/bin/bash
# service-root.sh — print the directory that holds this project's service data
# (working/, archive/, sessions/, logs/, metrics/), one absolute path, exit 0.
#
#   bash service-root.sh              # call it
#   . service-root.sh; swarmery_service_root   # or source it for the function
#
# Every script and hook in core asks here; none of them reads the legacy
# workspace variables on its own. Resolution, first match wins:
#   1. SWARMERY_SERVICE_ROOT is set → it (tests, non-standard layouts).
#   2. The project root is the primary checkout behind CLAUDE_PROJECT_DIR (or
#      the current directory): inside a linked git worktree that is the parent
#      of the shared .git, so an agent's worktree writes where the operator's
#      checkout reads; otherwise the directory itself. The candidate is
#      <project root>/.swarmery/workspace — returned when it exists.
#   3. AGENT_WORKSPACE_ROOT and AGENT_PROJECT are set and
#      $AGENT_WORKSPACE_ROOT/$AGENT_PROJECT/workspace exists → that legacy dir,
#      so a project whose data has not been moved yet keeps using it.
#   4. Otherwise the step-2 candidate; whoever writes first creates it.
# Nothing is created here. bash 3.2 compatible.

# _swarmery_project_root <dir> — the primary checkout owning <dir>, or <dir>.
_swarmery_project_root() {
  local dir="$1" common gitdir
  common=$(cd "$dir" 2>/dev/null && GIT_OPTIONAL_LOCKS=0 git rev-parse --git-common-dir 2>/dev/null) || common=""
  gitdir=$(cd "$dir" 2>/dev/null && GIT_OPTIONAL_LOCKS=0 git rev-parse --git-dir 2>/dev/null) || gitdir=""
  if [ -n "$common" ] && [ -n "$gitdir" ]; then
    # Both may come back relative to <dir>; compare them physically.
    common=$(cd "$dir" && cd "$common" 2>/dev/null && pwd -P) || common=""
    gitdir=$(cd "$dir" && cd "$gitdir" 2>/dev/null && pwd -P) || gitdir=""
    if [ -n "$common" ] && [ -n "$gitdir" ] && [ "$common" != "$gitdir" ]; then
      dirname "$common"
      return 0
    fi
  fi
  printf '%s\n' "$dir"
}

swarmery_service_root() {
  if [ -n "${SWARMERY_SERVICE_ROOT:-}" ]; then
    printf '%s\n' "$SWARMERY_SERVICE_ROOT"
    return 0
  fi

  local dir root candidate legacy
  dir="${CLAUDE_PROJECT_DIR:-}"
  [ -n "$dir" ] || dir="$PWD"
  # Absolute, without a trailing slash; an unreachable dir stays as given.
  dir=$(cd "$dir" 2>/dev/null && pwd) || dir="${dir%/}"

  root=$(_swarmery_project_root "$dir")
  candidate="${root%/}/.swarmery/workspace"
  if [ -d "$candidate" ]; then
    printf '%s\n' "$candidate"
    return 0
  fi

  if [ -n "${AGENT_WORKSPACE_ROOT:-}" ] && [ -n "${AGENT_PROJECT:-}" ]; then
    legacy="${AGENT_WORKSPACE_ROOT%/}/${AGENT_PROJECT}/workspace"
    if [ -d "$legacy" ]; then
      printf '%s\n' "$legacy"
      return 0
    fi
  fi

  printf '%s\n' "$candidate"
  return 0
}

# Called (not sourced): print the answer.
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  swarmery_service_root
fi
