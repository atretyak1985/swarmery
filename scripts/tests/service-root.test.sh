#!/bin/bash
# Behavioral tests for plugins/core/bin/service-root.sh — the one place every
# core script and hook asks where the project's service data lives.
#
# The resolver's four steps, in order:
#   1. SWARMERY_SERVICE_ROOT set                  → it
#   2. <primary checkout>/.swarmery/workspace exists → it (a linked git
#      worktree resolves to the checkout that owns the shared .git)
#   3. $AGENT_WORKSPACE_ROOT/$AGENT_PROJECT/workspace exists → that legacy dir
#   4. otherwise                                  → the step-2 candidate
# plus: called and sourced give the same answer, and agent-work.sh list runs
# with no AGENT_WORKSPACE_ROOT in its environment.
#
# Hermetic: every directory is a mktemp dir; no real workspace is read or written.
# Run: bash scripts/tests/service-root.test.sh   (VERBOSE=1 prints passing cases)
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RESOLVER="$ROOT/plugins/core/bin/service-root.sh"
AW="$ROOT/plugins/core/bin/agent-work.sh"

pass=0
fail=0

# check <description> <expected> <actual> — tally one case; the result line is
# always printed, so the run shows each step it covered.
check() {
  local desc="$1" expected="$2" actual="$3"
  if [ "$expected" = "$actual" ]; then
    pass=$((pass + 1))
    printf '  ✓ %s\n' "$desc"
  else
    fail=$((fail + 1))
    printf '  ✗ %s\n      expected: %s\n      got:      %s\n' "$desc" "$expected" "$actual"
  fi
}

T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
T=$(cd "$T" && pwd -P)

# resolve [VAR=value ...] — run the resolver with a clean environment plus the
# given assignments; prints what it printed, or "exit <rc>" when it failed.
resolve() {
  local out rc
  out=$(env -u SWARMERY_SERVICE_ROOT -u AGENT_WORKSPACE_ROOT -u AGENT_PROJECT -u CLAUDE_PROJECT_DIR \
    HOME="$T/home" "$@" bash "$RESOLVER" 2>/dev/null)
  rc=$?
  if [ "$rc" -ne 0 ]; then printf 'exit %s' "$rc"; else printf '%s' "$out"; fi
}

git_quiet() { git -c user.name=t -c user.email=t@example.invalid -c init.defaultBranch=main "$@" >/dev/null 2>&1; }

# A primary checkout with one linked worktree, a plain directory, and a legacy
# workspace root.
PRIMARY="$T/primary"
mkdir -p "$PRIMARY"
git_quiet -C "$PRIMARY" init
git_quiet -C "$PRIMARY" commit --allow-empty -m init
WORKTREE="$T/linked"
git_quiet -C "$PRIMARY" worktree add -b side "$WORKTREE"
PLAIN="$T/plain"
mkdir -p "$PLAIN"
LEGACY="$T/legacy"
mkdir -p "$LEGACY/proj/workspace"

echo "service-root:"

# ── Step 1: the explicit override wins over everything ────────────
mkdir -p "$PRIMARY/.swarmery/workspace"
check "step 1: SWARMERY_SERVICE_ROOT is returned as is" \
  "$T/override" \
  "$(resolve SWARMERY_SERVICE_ROOT="$T/override" CLAUDE_PROJECT_DIR="$PRIMARY" \
     AGENT_WORKSPACE_ROOT="$LEGACY" AGENT_PROJECT=proj)"

# ── Step 2: an existing .swarmery/workspace beats the legacy dir ──
check "step 2: existing <project>/.swarmery/workspace wins over the legacy dir" \
  "$PRIMARY/.swarmery/workspace" \
  "$(resolve CLAUDE_PROJECT_DIR="$PRIMARY" AGENT_WORKSPACE_ROOT="$LEGACY" AGENT_PROJECT=proj)"

# ── Step 2 from a linked worktree: the PRIMARY checkout's dir ─────
check "worktree: a linked git worktree resolves to the primary checkout's .swarmery/workspace" \
  "$PRIMARY/.swarmery/workspace" \
  "$(resolve CLAUDE_PROJECT_DIR="$WORKTREE" AGENT_WORKSPACE_ROOT="$LEGACY" AGENT_PROJECT=proj)"
check "worktree: no CLAUDE_PROJECT_DIR — the current directory inside the worktree is used" \
  "$PRIMARY/.swarmery/workspace" \
  "$(cd "$WORKTREE" && resolve)"

# ── Step 3: no .swarmery/workspace yet, the legacy dir exists ─────
check "step 3: the existing legacy \$AGENT_WORKSPACE_ROOT/\$AGENT_PROJECT/workspace is kept" \
  "$LEGACY/proj/workspace" \
  "$(resolve CLAUDE_PROJECT_DIR="$PLAIN" AGENT_WORKSPACE_ROOT="$LEGACY" AGENT_PROJECT=proj)"

# ── Step 4: nothing exists — the step-2 candidate ─────────────────
check "step 4: legacy dir missing — <project>/.swarmery/workspace" \
  "$PLAIN/.swarmery/workspace" \
  "$(resolve CLAUDE_PROJECT_DIR="$PLAIN" AGENT_WORKSPACE_ROOT="$T/nowhere" AGENT_PROJECT=proj)"
check "step 4: no legacy variables at all — <project>/.swarmery/workspace" \
  "$PLAIN/.swarmery/workspace" \
  "$(resolve CLAUDE_PROJECT_DIR="$PLAIN")"
rm -rf "$PRIMARY/.swarmery"
check "step 4 from a worktree: the primary checkout's candidate, not the worktree's" \
  "$PRIMARY/.swarmery/workspace" \
  "$(resolve CLAUDE_PROJECT_DIR="$WORKTREE")"
if [ -e "$PLAIN/.swarmery" ] || [ -e "$PRIMARY/.swarmery" ]; then
  check "the resolver creates nothing" "no dir" "created"
else
  check "the resolver creates nothing" "no dir" "no dir"
fi

# ── Sourced: the function gives the same answer ───────────────────
sourced=$(env -u SWARMERY_SERVICE_ROOT -u AGENT_WORKSPACE_ROOT -u AGENT_PROJECT \
  CLAUDE_PROJECT_DIR="$PLAIN" bash -c '. "$1"; swarmery_service_root' _ "$RESOLVER" 2>/dev/null)
check "sourced: swarmery_service_root prints the same path" "$PLAIN/.swarmery/workspace" "$sourced"

# ── agent-work.sh list without AGENT_WORKSPACE_ROOT ───────────────
mkdir -p "$PLAIN/.swarmery/workspace/working/2026/12/17/demo"
printf -- '- **Status**: active\n' > "$PLAIN/.swarmery/workspace/working/2026/12/17/demo/README.md"
list_out=$(env -u SWARMERY_SERVICE_ROOT -u AGENT_WORKSPACE_ROOT -u AGENT_PROJECT \
  HOME="$T/home" CLAUDE_PROJECT_DIR="$PLAIN" bash "$AW" list 2>&1)
list_rc=$?
check "agent-work.sh list: exit 0 with AGENT_WORKSPACE_ROOT unset" "0" "$list_rc"
case "$list_out" in
  *demo*) check "agent-work.sh list: reads tasks from <project>/.swarmery/workspace" "listed" "listed" ;;
  *)      check "agent-work.sh list: reads tasks from <project>/.swarmery/workspace" "listed" "$list_out" ;;
esac

printf 'service-root: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
