# Agent memory layers — close the gaps between what swarmery remembers and what it uses

**Started:** 2026-09-18 · **Status:** archived

Task-id: `2026-09-18-agent-memory-layers` (derived from the path). Repo: `/Volumes/Work/swarmery`.

## Objective

Map swarmery onto the five-layer agent-memory model (working / episodic / semantic /
procedural / forgetting) and fix the measured gaps, in priority order:

1. Episodic memory never reaches working memory: `plugins/core/hooks/session-start.sh:111-116,153`
   prints only the *path* of the newest `NEXT.md`; the daemon's handoff brief
   (`tools/swarmery/internal/handoff/handoff.go`, `~/.swarmery/handoffs/<uuid>.md`) is never
   injected into the successor session.
2. Forgetting is manual: `swarmery prune` has no default and no scheduler
   (`tools/swarmery/cmd/swarmery/main.go:647-655`), while revision pruning runs daily
   (`main.go:1630-1645`). `agent-work.sh cleanup` has no caller; `/tmp/claude-session-*.jsonl`
   is never rotated.
3. Semantic memory has no consolidation: the auto-memory index for this project is 53 lines /
   8 KB with 28 lines carrying a closed marker, and every session pays for all of it.
4. Procedural closure is narrow: `tools/swarmery/internal/improve/apply.go:271-288,416-418`
   lets the improve loop touch exactly one `plugins/*/agents/*.md`; retro lessons are
   DELETE+reinsert per retro (`internal/wsingest/artifacts.go:286-296`) with no cross-task dedup.
5. Headless plan/phase runs execute in worktrees (`internal/worktree`), whose cwd slug differs
   from the canonical project, so they may start with an empty auto-memory. Unverified.

Attribution note: the "Anthropic 13-page memory PDF" circulating on social media is not an
Anthropic document; the taxonomy is CoALA (Princeton 2023) and the numbers are Mem0's and
Snowflake's. Anthropic's own guidance (context management: memory tool + context editing;
effective context engineering: compaction, structured notes, JIT retrieval; Managed Agents
memory scopes with audit + rollback; Dreams consolidation) is what this plan aligns to.

## Architecture decisions

- **D1 — Bridge, don't dump.** A new SessionStart hook `plugins/core/hooks/session-context-bridge.sh`
  injects a bounded slice (≤40 lines / ≤2 KB) of the active task's `NEXT.md` plus the newest
  handoff brief for this project, fetched from a new daemon route `GET /api/handoffs/latest?cwd=`.
  Total budget ≤3 KB. Kill switch `SWARMERY_CONTEXT_BRIDGE=0`. `session-start.sh` is not modified
  beyond reuse of its NEXT.md lookup.
- **D2 — Retention lives in the daemon.** A daily ticker next to `prune.PruneRevisions`
  (`main.go:1630`) calls `prune.Run` with `SWARMERY_RETENTION_DAYS` (default 60, `0` disables,
  values <14 clamp to 14 because `internal/api/project_health.go:12-14` assumes ≥14). VACUUM is
  skipped inside the daemon (new `prune.Options{Vacuum:false}`); the CLI keeps VACUUM.
- **D3 — Consolidation is deterministic and gated.** No LLM merges memory files. Advisor rule
  R10 (`internal/advisor/rules.go`) measures the auto-memory index; `swarmery memory consolidate`
  moves closed entries into `memory/closed/` + `closed/INDEX.md`, always via the existing backup
  path in `internal/api/memory.go:364-407`, dry-run first, applied only on operator confirmation.
- **D4 — Lessons get an identity.** `retro_lessons.norm_title` (migration 0069) makes lessons
  comparable across tasks; R11 fires when one normalized lesson recurs in ≥3 tasks, as a
  `kind: skill` recommendation.
- **D5 — Improve loop scope widens by one shape.** `isSkillFile` (`plugins/*/skills/*/SKILL.md`)
  joins `isAgentFile`; `agent_change_proposals` gains `target_kind`/`target_path` (migration
  0070); all existing gates (120 lines, path scope, scan-flavor, frontmatter, one-open) apply.
- **D6 — Worktree memory is measured before it is fixed.** Phase 6 probes whether a headless
  run in a worktree sees the canonical project's `~/.claude/projects/<slug>/memory/`; only if
  not, `internal/worktree` links the worktree slug's memory dir to the canonical one.

## Phase sequencing

| # | Phase | Doc | Depends on | Repo | Parallel |
|---|-------|-----|------------|------|----------|
| 1 | Session context bridge | `phase-1-session-context-bridge.md` | — | swarmery (core + daemon) | A |
| 2 | Retention on a schedule | `phase-2-retention-schedule.md` | — | swarmery (daemon + core) | A |
| 3 | Memory consolidation | `phase-3-memory-consolidation.md` | 2 | swarmery (daemon + core) | — |
| 4 | Lesson dedup and R11 | `phase-4-lesson-dedup.md` | — | swarmery (daemon) | A |
| 5 | Improve loop skill scope | `phase-5-improve-skill-scope.md` | 4 | swarmery (daemon) | — |
| 6 | Worktree memory parity | `phase-6-worktree-memory.md` | — | swarmery (daemon) | A |
| 7 | Quality gate | `phase-7-quality-gate.md` | 1,2,3,4,5,6 | swarmery | — |

Critical path: 2 → 3 → 7 (both touch `cmd/swarmery/main.go` and `internal/prune`). Phases 1, 4, 6
run in parallel with 2 in separate worktrees off `main`.

## Cross-cutting risks

- **Shared checkout.** Other agents commit in `/Volumes/Work/swarmery` mid-task. Every phase
  works in its own worktree and stages explicit paths only.
- **Plugin semver.** Phases 1, 2 and 3 touch `plugins/core`; each bumps `plugins/core/.claude-plugin/plugin.json`
  minor from whatever `main` carries at merge time (currently 3.2.3) and mirrors it in
  `.claude-plugin/marketplace.json` `metadata.version`.
- **Neutrality ratchet.** `bash scripts/scan-flavor.sh` must stay `✓ clean`; new hook prose uses
  neutral placeholders.
- **Migrations.** Two new migrations (0069, 0070). Phases 4 and 5 are sequential to avoid slot
  collisions (see the 0052→0053 renumbering precedent).
- **Go coverage floor 70%** is gated in `swarmery-ci.yml` for PRs into `main`; every Go change
  ships with tests. `make test` hangs locally on `planrun TestHealStale`; run packages directly.
- **Deferred:** the two dated `graphify-out/2026-07-*/` snapshot dirs (20 MB) have no documented
  owner; they are reported by Phase 2's dry-run inventory, not deleted.

## Definition of Done

- All SC-1…SC-9 in `spec.md` ticked; each phase doc's Completion Report filled.
- A fresh session in this repo shows the NEXT.md slice and (when one exists) the handoff brief.
- Daemon log shows a daily `retention prune:` line; `swarmery prune --dry-run` after 24h reports 0.
- Dashboard Memory page offers "Consolidate (dry-run)" and R10/R11 appear on the Retro page.
- One improve-loop proposal targeting a `SKILL.md` passes all gates end to end (test fixture).
- `plan/SUMMARY.md` written by the quality-gate phase.
