# Phase 0 — Feasibility spike (headless commands)

**Repo:** `/Volumes/Work/swarmery` | **Branch:** `feat/auto-provision-on-toggle` (fresh main) | **Depends on:** — | **Estimate:** 0.25 d

**Objective:** Before writing any code, confirm the three subprocesses the pipeline depends on run **non-interactively** (no TTY, no confirmation prompt, no hang) and that headless `claude -p` actually invokes the `architecture-map` skill. This is a GATE: the build phases assume the exact command forms this spike records. If any command hangs or prompts, the plan pivots to the fallback (auto-install-only + explicit Generate button) — stop and report before proceeding.

**Read first:** `internal/improve/runner.go` (uses bare `claude` on PATH). Note: the daemon's launchd PATH already contains `claude` (added for the serena/graphify tool dashboards); these spikes run from a normal shell, which is a strictly easier environment — so if a command hangs in the shell it will certainly hang under launchd.

This phase is investigative — run commands, record outputs, no TDD.

## Task 1: Confirm the CLI subcommands are non-interactive

- [ ] **Step 1: marketplace update.** Time-box each command to 120s so a hang is visible, not fatal:

```bash
timeout 120 claude plugin marketplace update swarmery; echo "exit=$?"
```
Record: does it exit cleanly (exit 0) without waiting on input? Capture stdout/stderr. Then verify the index now knows the pack + new versions:
```bash
claude plugin list 2>&1 | grep -A2 "architecture-pack@swarmery" || echo "architecture-pack STILL not listed"
```

- [ ] **Step 2: plugin install (idempotent).**

```bash
timeout 120 claude plugin install architecture-pack@swarmery; echo "exit=$?"
ls ~/.claude/plugins/cache/swarmery/architecture-pack 2>&1   # expect a version dir now
timeout 120 claude plugin install architecture-pack@swarmery; echo "second run exit=$?"  # must be a clean no-op, not a prompt
```
Record whether either run blocks on a "confirm?" prompt. If it does, find the non-interactive flag: `claude plugin install --help 2>&1` (look for `--yes`/`-y`/`--force`/`--non-interactive`); if none exists, note it — this drives the pivot decision.

## Task 2: Confirm headless `claude -p` runs the skill

- [ ] **Step 1: Tiny-repo probe (cheap first).** In a throwaway git repo with the pack enabled, check the skill is even visible headless before paying for a full run:

```bash
mkdir -p /tmp/am-spike && cd /tmp/am-spike && git init -q && git commit -q --allow-empty -m init
mkdir -p .claude && printf '{"enabledPlugins":{"core@swarmery":true,"architecture-pack@swarmery":true}}' > .claude/settings.json
timeout 120 bash -c 'printf "List the skills available to you whose name contains \"architecture\". Output only the skill names, nothing else." | claude -p --output-format text'; echo "exit=$?"
```
Record: does the output name `architecture-map`? If not, headless is not loading the pack skill — pivot signal.

- [ ] **Step 2: Real generate probe (the actual prompt, real cost — do this once).** On the swarmery repo itself (its map is currently stale, so this is a genuine incremental run and doubles as deploy-checklist item 5):

```bash
cd /Volumes/Work/swarmery
timeout 2700 bash -c 'printf "Use the architecture-map skill to generate or refresh this repository'\''s architecture map (architecture-out/architecture-map.json and .html). Run non-interactively and do not ask for confirmation." | claude -p --output-format text'; echo "exit=$?"
ls -la architecture-out/architecture-map.json architecture-out/architecture-map.html
node plugins/architecture-pack/skills/architecture-map/scripts/validate.mjs architecture-out/architecture-map.json
git -C /Volumes/Work/swarmery rev-parse HEAD
node -e "console.log('analyzedAtCommit:', JSON.parse(require('fs').readFileSync('architecture-out/architecture-map.json')).analyzedAtCommit)"
```
Record: exit code, whether the artifact was (re)written, validator verdict, and whether `analyzedAtCommit` now equals HEAD (proves the skill ran end-to-end headless).

## Task 3: Record findings + go/no-go

- [ ] **Step 1:** Write a short findings block into `../DESIGN.md` under a new `## Spike results (2026-07-24)` heading: the exact confirmed command strings (incl. any non-interactive flag discovered), each exit code, whether the skill ran, and the go/no-go verdict.
- [ ] **Step 2: Decision.**
  - **GO** (all three commands non-interactive AND the real prompt produced a valid map) → proceed to Phase 1 using the recorded command forms.
  - **NO-GO on generate only** (install works, but `-p` won't reliably run the skill) → proceed with Phase 1–3 install half, and change the generate step to a **manual Generate button** (Phase 4 gains a `POST /api/projects/{id}/provision/generate` the button calls; the toggle enqueues install-only). Report this pivot to the user before continuing.
  - **NO-GO on install** (a command hangs with no non-interactive flag) → stop entirely and report; the whole feature is blocked on a CLI capability.

## Acceptance criteria

- [ ] The three command forms are recorded with exit codes and interactivity notes in `DESIGN.md`.
- [ ] Headless skill invocation is confirmed (or the pivot is chosen and reported).
- [ ] `architecture-pack` appears in `claude plugin list` after `marketplace update` (proving the index-refresh step is real and necessary).
- [ ] No code committed in this phase (spike only); `git status` clean apart from the (gitignored) `architecture-out/` the real probe may write.
