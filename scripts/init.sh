#!/bin/bash
# swarmery init — bootstrap a new consumer project in one command.
#
#   bash <swarmery-repo>/scripts/init.sh <project-slug> [pack ...]
#
#   # or fetch-and-run from anywhere, once the repo is on GitHub. PREFER the
#   # download-then-inspect form so you read what you execute (piping a remote
#   # script straight into a shell runs whatever the server returns, unseen):
#   url=https://raw.githubusercontent.com/atretyak1985/swarmery/main/scripts/init.sh
#   curl -fsSL "$url" -o init.sh && less init.sh && bash init.sh my-project web-pack
#   # The one-liner equivalent (only if you already trust the source):
#   #   bash <(curl -sL "$url") my-project web-pack
#
# Run it FROM THE PROJECT ROOT. Creates:
#   .claude/settings.json   — marketplace + enabled plugins + env (skipped if it exists)
#   .claude/project.json    — flavor config skeleton to fill in (skipped if it exists)
#   .swarmery/workspace/…   — the project's service data dir (gitignored)
# The statusline is NOT installed here — it is opt-in (see docs/ONBOARDING.md
# "Statusline"), so re-running init never re-adds wiring you removed.
# Then: start a fresh Claude Code session and accept the marketplace trust prompt.
set -euo pipefail

SLUG="${1:-}"
shift || true
PACKS=("$@")   # e.g. web-pack iot-pack uav-pack (core is always on)

MARKETPLACE_REPO="atretyak1985/swarmery"
WS_ROOT="${SWARMERY_WORKSPACE_ROOT:-$HOME/swarmery-workspace}"

if [ -z "$SLUG" ]; then
  echo "usage: init.sh <project-slug> [pack ...]        packs: uav-pack | iot-pack | web-pack | infra-pack | lsp-pack | claude-eng-pack | graft-pack | graphify-pack | architecture-pack | jira-pack | accounts-pack | design-pack | review-pack | swarmery-link | guard-pack"
  exit 1
fi
case "$SLUG" in
  *[!a-z0-9-]*) echo "✗ slug must be kebab-case ([a-z0-9-]): $SLUG"; exit 1;;
esac
for p in "${PACKS[@]:-}"; do
  case "$p" in uav-pack|iot-pack|web-pack|lsp-pack|infra-pack|claude-eng-pack|graft-pack|graphify-pack|architecture-pack|jira-pack|accounts-pack|design-pack|review-pack|swarmery-link|guard-pack|"") ;; *) echo "✗ unknown pack: $p"; exit 1;; esac
done

# ── delegate to the control-plane binary when present ──────────────
# `swarmery onboard` is the Go port of everything below; it is the single
# source of truth shared with the control-plane onboarding endpoint. When the
# binary is on PATH we hand off to it and skip the inline bash fallback, which
# stays only for machines that haven't installed the control plane yet.
# WS_ROOT is only that binary's --workspace-root; the fallback below keeps all
# service data inside the project at .swarmery/workspace.
if command -v swarmery >/dev/null 2>&1; then
  exec swarmery onboard "$SLUG" "${PACKS[@]:-}" \
    --dir "$(pwd)" \
    --workspace-root "$WS_ROOT"
fi

PROJECT_DIR="$(pwd)"
mkdir -p .claude

# ── settings.json ──────────────────────────────────────────────────
if [ -f .claude/settings.json ]; then
  echo "• .claude/settings.json exists — not touching it (merge manually if needed)"
else
  plugins="    \"core@swarmery\": true"
  for p in "${PACKS[@]:-}"; do
    [ -n "$p" ] && plugins="${plugins},
    \"${p}@swarmery\": true"
  done
  cat > .claude/settings.json <<EOF
{
  "extraKnownMarketplaces": {
    "swarmery": {
      "source": { "source": "github", "repo": "${MARKETPLACE_REPO}" }
    }
  },
  "enabledPlugins": {
${plugins}
  },
  "env": {
    "AGENT_PROJECT": "${SLUG}"
  },
  "permissions": {
    "deny": [
      "Read(./.env)", "Read(./.env.*)", "Read(./secrets/**)",
      "Edit(./.env)", "Edit(./.env.*)"
    ]
  }
}
EOF
  echo "✓ .claude/settings.json (core${PACKS:+ + ${PACKS[*]}})"
fi

# ── project.json skeleton ──────────────────────────────────────────
if [ -f .claude/project.json ]; then
  echo "• .claude/project.json exists — not touching it"
else
  packs_json=""
  for p in "${PACKS[@]:-}"; do
    [ -n "$p" ] && packs_json="${packs_json:+${packs_json}, }\"${p}\""
  done
  cat > .claude/project.json <<EOF
{
  "name": "${SLUG}",
  "displayName": "${SLUG}",
  "codePath": "${PROJECT_DIR}",
  "mainApp": "TODO-main-app",
  "apps": [],
  "repos": [],
  "domainTerms": { "product": "TODO: one line about the product" },
  "stack": {},
  "commitScopes": [],
  "enabledPacks": [${packs_json}],
  "quality": { "level": "auto" }
}
EOF
  echo "✓ .claude/project.json — FILL IN the TODO fields (agents read this at runtime)"
fi

# ── service data dir ───────────────────────────────────────────────
# Service data lives inside the project, never in a separate tree; in a git
# repo the dir is ignored so it never lands in a commit.
mkdir -p .swarmery/workspace/{working,archive,sessions,logs,metrics}
echo "✓ service data: ${PROJECT_DIR}/.swarmery/workspace/"
if git rev-parse --is-inside-work-tree >/dev/null 2>&1 \
   && ! git check-ignore -q .swarmery/ 2>/dev/null; then
  if [ -s .gitignore ] && [ -n "$(tail -c 1 .gitignore)" ]; then
    printf '\n' >> .gitignore
  fi
  printf '.swarmery/\n' >> .gitignore
  echo "✓ .gitignore: added .swarmery/"
fi

# ── validate if node is around ─────────────────────────────────────
if command -v node >/dev/null 2>&1; then
  node -e "JSON.parse(require('fs').readFileSync('.claude/settings.json'));JSON.parse(require('fs').readFileSync('.claude/project.json'))" \
    && echo "✓ JSON valid"
fi

# ── lsp-pack prerequisite reminder ─────────────────────────────────
for p in "${PACKS[@]:-}"; do
  if [ "$p" = "lsp-pack" ] && ! command -v serena >/dev/null 2>&1; then
    echo ""
    echo "⚠️  lsp-pack enabled, but the 'serena' binary is NOT on PATH."
    echo "   Install it first or every session will log a failed MCP launch:"
    echo "     uv tool install serena-agent"
  fi
done

echo ""
echo "Next: open a FRESH Claude Code session in ${PROJECT_DIR}"
echo "      → accept the 'swarmery' marketplace trust prompt → plugins install."
echo "      Fill in .claude/project.json TODOs so agents know your repos/stack."
