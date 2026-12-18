# Spec — agent memory layers

## Problem

swarmery records a great deal (SQLite telemetry, delegation ledgers, handoff briefs, retro
lessons, knowledge graphs) but three links are missing: what happened last session is not
handed to the next one; nothing forgets on a schedule; and learned lessons never become
procedures except through a one-file agent rewrite. The always-loaded context on this repo is
≈34 KB per session start (two CLAUDE.md files, MEMORY.md, architecture digest, banner), and the
MEMORY.md index is more than half closed items.

## User stories

- As an operator starting a session, I see the active task's next step and the last handoff
  brief without opening files.
- As an operator, I never run `swarmery prune` by hand; the daemon keeps the DB bounded.
- As an operator, I can consolidate closed memory entries with one confirmed action and a backup.
- As a tech-lead agent, a lesson that recurred across tasks reaches me as a recommendation.
- As the improve loop, I can propose a change to a skill, not only an agent.
- As a headless executor in a worktree, I start with the project's memory, not an empty one.

## Acceptance criteria

- [x] **SC-1** — SessionStart injects ≤40 lines of the active task's `NEXT.md` and the newest handoff brief for the project, ≤3 KB total, disabled by `SWARMERY_CONTEXT_BRIDGE=0`, silent when the daemon is down.
- [x] **SC-2** — The daemon runs `prune.Run` daily with `SWARMERY_RETENTION_DAYS` (default 60, 0 disables, <14 clamps to 14), without VACUUM, and logs per-table stats.
- [x] **SC-3** — SessionEnd rotates `<workspace>/metrics/*.jsonl` and `<workspace>/logs/trace-*.jsonl` older than 30 days and `/tmp/claude-session-*.jsonl` older than 7 days.
- [x] **SC-4** — Advisor rule R10 fires when a project's auto-memory `MEMORY.md` exceeds 6 KB or more than 50% of its index lines carry a closed marker, with the measured values in `detail`.
- [x] **SC-5** — `swarmery memory consolidate --project <path> [--dry-run]` moves closed entries to `memory/closed/`, rewrites the index, backs up first, and the dashboard Memory page exposes dry-run then apply.
- [x] **SC-6** — `retro_lessons` carry a `norm_title`; `GET /api/retro/lessons?group=1` groups by it with task counts; R11 fires for a lesson present in ≥3 tasks.
- [x] **SC-7** — The improve loop accepts a `plugins/*/skills/*/SKILL.md` target under the same gates as agents, and a fixture proposal against a skill applies end to end in tests.
- [x] **SC-8** — A headless run inside a daemon-managed worktree reads the same auto-memory directory as the canonical project, verified by a probe and a unit test.
- [x] **SC-9** — `go test` (all touched packages), `shellcheck -S error`, hook tests under `scripts/tests/`, and `scripts/scan-flavor.sh` are green; core semver and marketplace version bumped.

## Evidence (filled by phase 7, 2026-09-20)

- **SC-1** — `scripts/tests/session-context-bridge.test.sh` green (newest NEXT.md wins, stub
  200/204, daemon down, kill switch, ≤3072 B). Live end-to-end: running
  `plugins/core/hooks/session-context-bridge.sh` against the live daemon on `:7777` emitted a real
  `### Handoff brief (…)` block for this very run. **Caveat:** the `### NEXT.md` half has never been
  observed with real data — zero `NEXT.md` files exist anywhere under the workspace — and a *fresh
  session* does not yet show the block at all, because the installed plugin cache's newest core is
  `3.2.3` while the hook ships in `3.5.0` (see Follow-ups in `SUMMARY.md`).
- **SC-2** — `cmd/swarmery/main.go:1828-1857` (daily ticker, `window=%dd (SWARMERY_RETENTION_DAYS)`,
  `disabled`, per-table stats). Live daemon log carries real lines, e.g.
  `retention prune: sessions=209 turns=35923 events=45698 file_changes=4762 rollups=99` and
  `retention prune: window=60d (SWARMERY_RETENTION_DAYS), first pass in 5m0s`.
- **SC-3** — `plugins/core/hooks/session-summary.sh:327` (`/tmp/claude-session-*.jsonl -mtime +7`)
  and `:357-358` (`metrics/session-*.jsonl`, `logs/trace-*.jsonl`, both `-mtime +30`).
  `scripts/tests/session-summary-rotation.test.sh` green. Deliberate narrowing from the spec's
  `metrics/*.jsonl`: the directory also holds single append-only audit logs
  (`bash-shape-guard.jsonl`, `gate-bypasses.jsonl`) that an mtime sweep would delete entirely 30
  days after their last write.
- **SC-4** — `internal/advisor/advisor.go:150` registers R10; `:958` renders it; `selfCheckingRules`
  includes R10. Package tests green.
- **SC-5** — `swarmery memory consolidate --project <path> [--yes] [--dry-run] [--claude-dir <dir>]`
  (`cmd/swarmery/main.go:681-708`), `internal/memconsolidate` tests green, dashboard Memory page
  dry-run → apply.
- **SC-6** — `retro_lessons.norm_title` (migration `0070`); `GET /api/retro/lessons?group=1`
  (`internal/api/retro.go:808-824`, folded by `norm_title`, `Count` is DISTINCT tasks); R11
  registered at `advisor.go:151`.
- **SC-7** — phase 5: migration `0074`, `internal/improve/{skill,target}.go`, fixture skill proposal
  applies end to end and the `SKILL.md + resources/` diff is rejected with gate `path scope`
  through the production gate on a real git repo. `-run 'Skill'` 11/11.
- **SC-8** — phase 6: probe `MATCH` (canonical `-Volumes-Work-swarmery`, worktree
  `-Users-dev--swarmery-worktrees--Volumes-Work-swarmery-plan-530`), plus
  `TestProjectSlugMatchesRealClaudeProjectDirs` re-deriving 39/39 real slug directories.
- **SC-9** — marketplace gates: 20 manifests parse, `bash -n` over 81 scripts silent,
  `shellcheck -S error` silent, 24/24 `scripts/tests/*.test.sh` pass, `scan-flavor.sh` `✓ clean`.
  Control plane: `go vet ./...` clean, the 9 named packages all `ok`, `go build ./cmd/swarmery/`,
  `npx tsc --noEmit`, `npm run build` all green, gated coverage **82.3%** vs the 70.0% floor.
  Versions: `plugins/core/.claude-plugin/plugin.json` == `.claude-plugin/marketplace.json`
  `metadata.version` throughout — `3.5.0` when the gates ran, `3.5.1` after the post-review
  statusline fix (`aaeb4af`), which is the only change under `plugins/**` in this branch and
  therefore the only one owing a bump.
