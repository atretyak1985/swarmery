# Phase 12 — Memory Tab + Per-Project Insights

**Repo:** `/Volumes/Work/swarmery` (daemon + web)
**Branch:** `feat/memory-insights` (from fresh `main`)
**Depends on:** Phase 4 (workspace IA slot)
**Estimate:** 1 d

## Objective

Fusion's Memory page adapted: our projects carry MORE memory than Fusion (project `CLAUDE.md`, Claude Code auto-memory `MEMORY.md` + memory files, serena memories) but none of it is visible in the dashboard. Add a Memory page in the project workspace with a versioned editor. Plus per-project Insights: scope the existing advisor to one project and surface it on the project Overview.

## Design

### Daemon

| File | Responsibility |
|---|---|
| `internal/api/memory.go` | `GET /api/projects/{id}/memory` → list of memory files: `{kind, path, name, sizeBytes, updatedAt}` where kind ∈ `claude-md` (`<project>/CLAUDE.md`), `auto-memory` (`~/.claude/projects/<transcript-slug>/memory/MEMORY.md` + siblings — resolve the slug the same way ingest maps project dirs), `serena` (`<project>/.serena/memories/*.md`, if present). `GET /api/projects/{id}/memory/file?path=` → content (path MUST resolve inside one of the three roots — reject traversal). `PUT` same → write with backup: copy the previous version to the config-backups location used by the System write surface (same idiom as agent/skill edits: backup file + O_EXCL safety), then write. |
| `internal/api/retro.go` (modify) | `POST /api/retro/advise` accepts `?projectId=` → advisor run restricted to that project's sessions/tasks; `GET /api/retro/recommendations?projectId=` filter (verify: recommendations rows carry target/evidence — filter by the project of the evidence sessions; if the current schema can't scope cleanly, add `project_id TEXT` to `recommendations` via migration `0030_recommendations_project.sql` populated best-effort). |

### Web

| Component | Content |
|---|---|
| `web/src/pages/Memory.tsx` (route `/p/:slug/memory`, sidebar entry "Memory") | Left: grouped file list (Project instructions / Auto-memory / Serena) with size + updated-at. Right: markdown editor — reuse the System page's editor component (edit/preview toggle, save with toast, unsaved-changes guard). Read-only badge for files the daemon reports unwritable. |
| Project Overview Insights card (extend the Phase 4 Overview) | "Insights" card: latest project-scoped recommendations (top 3, status chips from the existing lifecycle proposed→accepted→adopted→verified) + **Generate insights** button → `POST /api/retro/advise?projectId=` (202, settle-poll the list). Links into `/p/{slug}/retro`. |

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/memory-insights off fresh main (Phase 4 merged). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-12-memory-insights.md in …/2026/07/24/fusion-inspired-orchestration/plan/.
- tools/swarmery/internal/api/ system write-surface handlers (agent/skill PUT + backup idiom — mirror it exactly), the ingest code that maps project path → ~/.claude/projects slug, internal/advisor/ (advise entry point to scope), web/src/pages/System editor components.

Tasks:
1. memory.go endpoints with the three roots, traversal rejection (filepath.Clean + prefix check against EvalSymlinks'd roots — test with ../ and symlink escapes), versioned PUT via the existing backup idiom. Unit tests: list across fixture dirs, missing roots tolerated, traversal cases, backup created on write.
2. Advisor project scoping (querystring through to the run + recommendations filter; add migration 0030 only if scoping requires it — document the decision either way).
3. Memory.tsx reusing the System editor; Insights card on project Overview with generate + settle-poll; mocks for both.
4. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean. Manual: edit this repo's CLAUDE.md via the page, verify backup file exists and content saved.

Report back: roots resolution details, scoping decision (migration or not), traversal test list, deviations.
```

## Acceptance criteria

- [ ] Memory page lists CLAUDE.md + auto-memory + serena files for a project that has all three; a project with none shows a friendly empty state.
- [ ] Editing + saving writes the file AND leaves a backup copy (verified on disk); `../`/symlink paths → 400.
- [ ] Generate insights runs the advisor for that project only and the card updates without reload; recommendations elsewhere (other projects) unchanged.
- [ ] `make test` + `npm run build` green; scan-flavor ✓ clean.
