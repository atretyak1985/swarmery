# Plugin drift visibility — Implementation Plan

**Started:** 2026-07-28 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: use `superpowers:subagent-driven-development` (recommended) or `superpowers:executing-plans`. Each phase doc carries a self-contained copy-paste agent prompt; a phase's Steps are its acceptance-criteria checkboxes.

**Spec:** [`design.md`](design.md) — read it first; it holds the incident timeline and the rationale for every decision below.

**Goal:** Surface plugins that are enabled but not actually loadable — in the dashboard, in the health line, over webhook, and inside the session itself — with a one-click repair.

**Architecture:** A new `internal/plugindrift` package detects drift from `claude plugin list --json` (a supported contract) rather than from Claude Code's internal cache markers, and writes findings into the **existing** `config_lint_findings` table via a lifecycle helper extracted from `internal/sysscan`. No schema migration. Every consumer — plugins card, `/api/health`, System insights, webhook, SessionStart hook — reads that one table.

**Tech stack:** Go 1.x (`tools/swarmery`, module `github.com/atretyak1985/swarmery/tools/swarmery`), SQLite, React 19 + Vite 8 + Tailwind 4.

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/plugin-drift-visibility` off `dev` · all work is inside `tools/swarmery/` (no `plugins/**` changes, so the neutrality scan is not in play).

---

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Extract the findings lifecycle into `internal/findings` | `phase-1-findings-lifecycle-extraction.md` | — |
| 2 | Drift detector package (`internal/plugindrift`) | `phase-2-drift-detector.md` | — |
| 3 | Daemon wiring: ticker, `--claude-bin`, persistence | `phase-3-daemon-wiring.md` | 1, 2 |
| 4 | API surfaces: plugin status, health counts, repair | `phase-4-api-surfaces.md` | 3 |
| 5 | Web surfaces: chip, health badge, insights, repair button | `phase-5-web-surfaces.md` | 4 |
| 6 | Webhook event + SessionStart injection | `phase-6-notify-and-sessionstart.md` | 3 |

**Critical path:** 2 → 3 → 4 → 5.

Phase 1 is independent of phase 2 and can run in parallel with it. Phase 6 is independent of 4 and 5 once 3 has landed — it only needs findings in the table.

## Key architecture decisions

**Detect through the CLI, not the cache directory.** `claude plugin list --json` (~300 ms) is a supported interface and already ships partial diagnostics in `notes[]`. Scraping `~/.claude/plugins/cache/**/.orphaned_at` would bind us to undocumented internals that can be renamed without notice — and a scraper that silently stops matching reports "no drift", reproducing the very failure this feature exists to prevent. See `design.md` §4.1.

**Reuse `config_lint_findings`.** The table (`tools/swarmery/internal/store/migrations/0001_init.sql:86-94`) is already a generic findings store with an active/resolved lifecycle, and its sync is **per rule** (`internal/sysscan/lint.go:142-157`), so a second writer with disjoint rule names cannot resolve the first writer's rows. No schema migration is needed. Note that findings do **not** render anywhere for free: every existing consumer joins the table on a kind-specific target expression that a `plugin:` target cannot match, so the System view gets an explicit section in phase 5 (`design.md` §7.3).

**Absence of evidence is an `error`, never silence.** If `claude` cannot be executed or its JSON cannot be parsed, the detector emits `plugin_detector_unavailable` at severity `error`. This is the single most important behavioural rule in the plan (`design.md` §8.1).

**Path canonicalisation is load-bearing.** The resolution rule compares `installed[].projectPath` against the project path; on macOS these differ by symlinks (`/Volumes` vs `/private/var`). `ingest.CanonicalProjectPath` (`internal/ingest/ingest.go:1211`) is the existing normaliser and is reused. Without it every project-scoped plugin falsely reports as missing.

## Cross-cutting risks

| Risk | Mitigation | Phase |
|---|---|---|
| `claude` absent from the launchd-stripped PATH of the daemon | `--claude-bin` flag; fallback chain PATH → `~/.local/bin/claude` → `/opt/homebrew/bin/claude`; failure emits `plugin_detector_unavailable` | 3 |
| `claude plugin list --json` output shape changes | Decode tolerantly for unknown fields, strictly for the fields rules depend on; a decode failure raises `plugin_detector_unavailable` | 2 |
| Session-start hook has a 2 s budget (`internal/hookshim/shim.go:41`) | The endpoint never scans inline — it answers from the last persisted pass and kicks an async refresh | 6 |
| Injecting context into every session costs tokens | Only `error` findings inject, capped at a few lines | 6 |
| Extraction of the lifecycle helper silently changes lint behaviour | `internal/sysscan/lint_test.go` is the regression net and must pass untouched | 1 |

## Definition of Done

Verified on this machine, in `/Volumes/Work/swarmery`, **before** running any repair:

- [x] The plugins card shows `core · missing` with the foreign-`projectPath` detail.
- [x] `/api/health` reports `pluginDrift: {"error": 24, "warn": 9}`.
- [x] Starting a Claude Code session prints the drift warning as session context. (Needed one unplanned change: `hookcfg` had to start managing the `SessionStart` event — see the verification note in `phase-6-notify-and-sessionstart.md`.)
- [x] A configured webhook receives exactly one `plugin_drift` event per new finding (24 on tick 1), and **zero** on the next two ticks.

**After** repair:

- [x] The repair button installs `core@swarmery` for this project; the card returns to `ok`; a new session offers `@agent-tech-lead` in autocomplete.

  Ran `POST /api/projects/11/plugins/core@swarmery/repair` → `action: install`, `✔ Successfully installed plugin: core@swarmery (scope: project)`. `claude plugin list --json` now carries `core@swarmery 2.7.0 · scope project · /Volumes/Work/swarmery`; within one 5-minute scan the card went `missing → ok`; a fresh headless session offers `core:tech-lead, core:implementation-agent, core:implementation-planner`.

  **`pluginDrift.error` went 24 → 23, not to 0** — and that is the correct outcome, not a miss. The plan was written expecting this project's `core` to be the only error finding; the first real scan found the same class of drift in **8 other projects** (`core`, `infra-pack`, `uav-pack`, `web-pack`, `graphify-pack`). One repair clears exactly one finding. Repairing the rest is a separate decision, not part of this plan.

Plus, at every phase: `cd tools/swarmery && make test` green, `cd tools/swarmery/web && npm run build` green (includes `tsc --noEmit`), and the gated 70% Go coverage floor in `.github/workflows/swarmery-ci.yml` holding.
