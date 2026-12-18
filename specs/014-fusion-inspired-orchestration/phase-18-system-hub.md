# Phase 18 — System Hub (Skills / Hooks / Commands / Templates / Insights)

**Repo:** `/Volumes/Work/swarmery` (daemon aggregation + web)
**Branch:** `feat/system-hub` (from fresh `main`, after Phase 17 — shares the hub layout/components)
**Depends on:** Phase 17 (split-pane hub shell + profile idioms), Phase 4 (IA)
**Estimate:** 1.5 d

## Objective

Extend the Agent Hub pattern (Phase 17) to the rest of the System catalog: every component type gets a roster with count badges (Fusion nav pattern: `Insights 142`) and a per-item profile that joins **definition** (existing sysscan/write surface) with **live usage telemetry** (existing stats). System stops being a config catalog and becomes the "how is my toolkit actually performing" surface.

## Design

### Daemon (`internal/api/system_hub.go` — aggregation only, no new tables, no new write paths)

- `GET /api/system/hub/summary?projectId=` → counts per type `{agents, skills, hooks, commands, templates, insights, lintFindings}` (nav badges).
- `GET /api/system/skills/{id}/hub` → profile bundle: definition meta (existing), usage rollup 30d from `events` (type=skill_use → invocations, distinct sessions/projects, error count) + cost attribution where linkable via the attributionSkill ingest, last 20 invoking sessions.
- `GET /api/system/hooks/{id}/hub` → settings entry (event, matcher, timeout, scope) + related `config_lint_findings`. (We do NOT track hook firings — the profile says so honestly instead of showing fake zeros; firing telemetry is a follow-up.)
- `GET /api/system/commands/{id}/hub` → frontmatter + content + invocation rollup where derivable from `events`/`turns` (slash-command text match is best-effort; mark `approximate: true` in the response).
- `GET /api/system/templates` (new scan in `internal/sysscan`: `${CLAUDE_PLUGIN_ROOT}/templates/` of installed packs + `<project>/.claude/templates/`) → list with **resolution badge**: `core` / `project override` (mirrors the documented template-resolution rule). `GET .../templates/{id}` → content (read-only v1).
- Insights: existing `/api/system/insights` + lint endpoints unchanged — the Hub renders them with counts.

### IA (normative — components grouped by ROLE, not file type)

```
Fleet mode sidebar                     Project mode (/p/{slug}) sidebar
├─ Agents        (Phase 17 hub)        ├─ Agents    (scoped roster: effective agents here)
├─ Toolkit                             ├─ Toolkit   (EFFECTIVE view: what THIS project resolves —
│    tabs: Skills · Commands ·         │    enabled packs only + project-local overrides,
│          Templates                   │    override badges "project shadows core")
├─ Hooks         (wiring + lint)       │    (hooks folded into Toolkit as a 4th tab here)
└─ Insights 142  (action inbox)        └─ Insights  (scoped — extends the Phase 12 card)
```

Rationale: **Agents** = who works; **Toolkit** = what they work with (Skills/Commands/Templates are all invocable capabilities — one section, three tabs); **Hooks** = how it's wired into the runtime (config + lint, its own fleet entry); **Insights** = what to do about all of it — an action INBOX (advisor recommendations + promotion/drift + lint findings merged into one filterable list with the existing status lifecycle), not a catalog. Count badges on every nav entry (`Skills 34 · Hooks 12 · Insights 142`). The old System page redirects into these.

### Web (extend `web/src/pages/agent-hub/` shell into a generic `SystemHub`)

- Implement the IA above; rosters per type reuse the Phase 17 card list (name, scope badge, usage-30d, health/lint dot). Project-mode Toolkit adds the **effective-resolution badge** per item: `core` / `pack:<name>` / `project override` — computed from enabledPlugins + local file presence (sysscan already knows both).
- Profiles per type:
  - **Skill**: tabs Overview (invocations 30d sparkline, cost, projects-using, errors) / Usage (recent sessions) / Definition (existing SKILL.md editor + versions/diff/rollback embedded) / Insights (recommendations with `target_kind` matching).
  - **Hook**: single profile page — config card (event/matcher/timeout/scope), enable-disable + edit (existing endpoints), lint findings list, honest "firing telemetry not tracked yet" note.
  - **Command**: Overview (frontmatter, approximate usage) / Content (read-only markdown).
  - **Template**: Content viewer + resolution badge + **"Copy to project"** action (`POST /api/system/templates/{id}/copy?projectId=` writing to `<project>/.claude/templates/` with O_EXCL, 409 if exists — the one new write path, mirroring the documented project-override mechanism).
  - **Insights**: existing insights + lint views re-homed under the Hub with the count badge.
- System page becomes a thin redirect into the Hub; create/delete flows keep their existing homes/endpoints.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/system-hub off fresh main (Phase 17 merged). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-18-system-hub.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (honesty rules are normative: no fake hook-firing counts, command usage marked approximate).
- tools/swarmery/internal/sysscan/ (scan model to extend with templates), internal/api/ system handlers + stats/skills handler (rollup SQL to share), web/src/pages/agent-hub/ (Phase 17 shell to generalize), docs on template resolution in the repo CLAUDE.md.

Tasks:
1. system_hub.go endpoints per spec (aggregation; the only write = template copy with O_EXCL/409). Unit tests: summary counts, skill rollup on fixtures, hook profile with lint join, command approximate flag, template resolution badge (core vs project override), copy conflict.
2. sysscan templates scan (both roots, mtime-tolerant) + tests.
3. Generalize the hub shell; implement the five profiles per spec; System page redirect; mocks (incl. a project-override template and a lint-flagged hook).
4. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean. Manual: skill profile numbers must match /api/stats/skills for the same window; template copy appears in <project>/.claude/templates/ and its badge flips to "project override".

Report back: endpoint shapes, scan details, parity checks, deviations.
```

## Acceptance criteria

- [ ] Fleet nav shows Agents · Toolkit · Hooks · Insights with real count badges; project mode shows the scoped Toolkit with correct effective-resolution badges (a project-local skill shadowing a core one displays "project override"; a disabled pack's skills don't appear).
- [ ] Insights is one merged, filterable inbox (advisor + drift/promotion + lint) reusing the existing status lifecycle; its badge equals the open-items count.
- [ ] Skill profile usage matches the Analytics skills stats for the same window (spot-check in PR).
- [ ] Hook profile shows config + lint + the honest no-firing-telemetry note; toggle/edit still work through existing endpoints.
- [ ] Command usage flagged approximate; Template list distinguishes core vs project override; Copy-to-project writes once, 409 on repeat, badge updates.
- [ ] Skill Definition tab edits/rolls back through the existing versioned surface (no forked editor).
- [ ] No new tables; the only new write path is template copy (review-verified); `make test` + `npm run build` green; scan-flavor ✓ clean.
