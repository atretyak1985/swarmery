# Docs tab for System items — plan

**Started:** 2026-08-06 · **Status:** archived

Task-id: `2026-08-06-system-docs-tab` · repo: `/Volumes/Work/swarmery` (control plane: `tools/swarmery/`)

## 1. Objective

Every agent, skill and command the fleet ships gets a plain-language usage guide,
authored once in its own `.md`, indexed by the scanner, and surfaced as a **Docs**
section in the item detail panel on `/system` and as a **Docs** tab in the Agent Hub.
Coverage is machine-measured (lint rules + a CI gate), so "we went through every
item" is a number, not a claim. Help text is English, matching the rest of the UI
and the agent frontmatter.

Denominator (counted on disk, 2026-08-06): **134 items** — 54 agents
(`plugins/*/agents/*.md`), 60 skills (`plugins/*/skills/*/SKILL.md`), 20 commands
(`plugins/*/commands/*.md`) across 10 plugins. `plugins/lsp-pack` ships none. The
global tier (`~/.claude/agents|skills|commands`) and this repo's `.claude/` are
empty, so the marketplace tree is the whole corpus.

## 2. Key architecture decisions

**D1 — Help text lives in the item's own `.md`, as a `# How to use` section.**
Rejected: sidecar doc files, and a SQLite `docs` table.
Evidence: `internal/api/system.go:506-515` already loads the current version's full
content and splits it with `sysscan.SplitFrontmatter`, so a docs section is a pure
derivation of bytes already in flight — no table, no migration, no sync path, no
delete-sweep. `internal/sysscan/registry.go:71,309` versions content wholesale, so
docs inherit version history, `/diff`, rollback and the `base_hash` conflict
protection (`web/src/pages/system/ItemDetail.tsx:590-700`) for free. A DB-only doc
would silently survive a rollback that reverted its subject — that breaks the
"md on disk is truth" invariant the entire write surface rests on. Sidecars need
new walk/version/sweep logic per kind and drift from their subject. Docs inside
`plugins/**` are also covered by `scripts/scan-flavor.sh` automatically (it greps
the whole `plugins/` tree), and they travel with the file under the graduation
rule. Accepted cost: a docs wave bumps `plugin.json` semver — one bump per plugin,
not per file, and consumers adopt via `/plugin update`, which is the desired path.

**D2 — Heading level is H1, not H2.** The corpus uses `#` for top-level body
sections (`# Role`, `# Examples`, `# Purpose`, `# When to use`), verified in
`plugins/core/agents/tech-lead.md`, `plugins/core/skills/testing/SKILL.md`,
`plugins/jira-pack/skills/jira-triage/SKILL.md`. An H2 block would render as a
subsection of whatever H1 precedes it. Canonical shape: `# How to use` with fixed
H2 subsections (§ schema in `phase-1-docs-contract.md`). The namespace is free —
zero `How to use` headings exist across all 134 items today.

**D3 — Provenance in frontmatter, not an HTML comment.** A `docs:` key carrying
`status` (`generated` | `reviewed`), `source_sha` and `updated`. Frontmatter is
already parsed (`internal/sysscan/frontmatter.go:30`), renderer-safe, diffable, and
additive to the marketplace CI frontmatter check (`.github/workflows/ci.yml`, the
"Agent frontmatter" step reads only `name:`/`description:` in the first 15 lines).

**D4 — Generator lives at repo root `scripts/docgen/`, not in `tools/swarmery/`.**
It operates on `plugins/**`, which is marketplace territory; `tools/swarmery` is a
separate Go module and must not grow a shell/LLM doc pipeline. Sibling of
`scripts/scan-flavor.sh`, `scripts/check-plugin-requirements.sh`; picked up by the
existing `bash -n` + `shellcheck -S error` CI steps for free.

**D5 — Two doc tiers.** Tier 1 (authored, gated, in the 134 denominator): agents,
skills, commands — all `.md`-backed and all *invoked* by a user. Tier 2 (derived,
never authored, excluded from the gate): hooks are settings.json entries with no
`.md` (`internal/sysscan/registry.go:405-460`), and the `/system` "Templates" tab
actually renders **overlays** (`web/src/pages/system/TemplatesTab.tsx:71`), i.e.
project.json config. Both get a short derived reference panel, not per-item prose.

**D6 — Commands need a detail panel, and it already has a backend.** Commands are
list-only today (`web/src/pages/System.tsx:588`, `selectable={false}`), but
`GET /api/system/commands/{id}/hub` already serves redacted frontmatter + content
(`internal/api/system_hub.go:417-450`, routed at `routes.go:383`). The new command
detail panel is read-only and reuses that endpoint — no new backend route.

**D7 — Deep links.** `/system` already spends `?tab=` on the page tab bar, so the
detail section uses **`?sec=docs|definition`**. Agent Hub spends `?tab=` on profile
tabs, so there it is a real **`?tab=docs`**.

> **Superseded by what shipped (2026-08-06).** `?sec=` was never implemented. The
> shipped shell uses `?tab=` throughout, including for the detail section, and the
> deep link survives reload — confirmed as phase-7 browser observation #3. The text
> above records the intent, not the code; use `?tab=` when deep-linking.

## 3. Phase sequencing & dependencies

| # | Phase | Doc | Depends on | Repo(s) | Parallel |
|---|-------|-----|------------|---------|----------|
| 1 | Docs contract, schema & fixtures | `phase-1-docs-contract.md` | — | swarmery | — |
| 2 | Scanner + API: parse & serve docs | `phase-2-backend-parse-serve.md` | 1 | swarmery | A |
| 3 | Lint rules & coverage metric | `phase-3-lint-coverage.md` | 2 | swarmery | B |
| 4 | Docs tab UI (System + Agent Hub) | `phase-4-docs-tab-ui.md` | 2 | swarmery | B |
| 5 | Generation pipeline (`scripts/docgen/`) | `phase-5-docgen-pipeline.md` | 1 | swarmery | A |
| 6 | Backfill all 134 items + review | `phase-6-backfill-review.md` | 5 | swarmery | — |
| 7 | Quality gate & CI ratchet | `phase-7-quality-gate.md` | 3, 4, 6 | swarmery | — |

Parallel group A: phases 2 and 5 (Go/TS vs shell — disjoint files).
Parallel group B: phases 3 and 4 (Go vs `web/src` — disjoint files).

**Critical path: 1 → 5 → 6 → 7** (0.5d + 1.5d + 3d + 1d = **6d**). The UI/API branch
(1 → 2 → 3‖4 → 7) is 4.5d and finishes inside the backfill window. Total ≈ 10
person-days across ~6 elapsed days with parallelism.

## 4. Cross-cutting risks

| Risk | Mitigation |
|---|---|
| `make test` hangs locally on `planrun TestHealStale` (pre-existing on `dev`, not caused by this work) | Never run bare `make test` locally. Use `go vet ./...` plus `go test ./internal/sysscan/... ./internal/api/...`; the full suite runs in CI only. Recorded in every phase's verification block. |
| Shared checkout — other sessions commit into `/Volumes/Work/swarmery` mid-task | Every phase runs in its own `git worktree` off a phase branch, and stages **explicit paths** only (never `git add -A`). |
| New `testdata/sysconfig/` fixtures shift counts asserted in `internal/sysscan/sysscan_test.go` | Phase 2 must update those assertions in the same commit; acceptance criteria name the check. |
| A `# comment` at column 0 inside a fenced bash block false-matches the docs heading | The section parser skips fenced regions; a fixture with a `#`-comment fence is a phase-2 acceptance criterion. |
| 134 new prose blocks are 134 new chances to leak a brand token past `docs/NEUTRALITY.md` | `bash scripts/scan-flavor.sh` must report `✓ clean` in phases 6 and 7; it greps the whole `plugins/` tree, so the new prose is covered automatically. |
| LLM invents invocation syntax that does not exist | The extractor computes the invocation string deterministically from kind + frontmatter `name` and passes it as fixed text the rewriter may not alter; human review re-checks it. |
| Gated Go coverage floor (70%, `swarmery-ci.yml`) drops when new Go code lands | Phases 2 and 3 ship their tests in the same commit; the floor is re-measured as an acceptance criterion. |
| 10 `plugin.json` semver bumps + marketplace `metadata.version` tracking core | Phase 6 owns the bumps as an explicit checklist item, one per plugin touched. |
| Secrets in a docs block reaching the wire | Docs markdown goes through `redact()` exactly like `Body` does (`internal/api/system.go:553-559`). |

## 5. Definition of Done

- [ ] `# How to use` schema is specified in `tools/swarmery/docs/system-docs-format.md` and machine-validated (phase 1, 3)
- [ ] `sysscan` parses the block, fence-safe, and the detail DTOs of agents, skills and commands carry a `docs` object (phase 2)
- [ ] Five lint rules (`docs_missing`, `docs_incomplete`, `docs_stale`, `docs_unreviewed`, `docs_duplicate_block`) fire through the existing `findings.Sync` lifecycle; `/api/system/summary` reports `docs: {documented, reviewed, total}` (phase 3)
- [ ] A **Docs** section exists in the `/system` item detail for agents, skills and commands, plus a **Docs** tab in the Agent Hub; keyboard-navigable tablist, light/dark, empty state, `?sec=` / `?tab=` deep links, no new npm dependency (phase 4)
- [ ] `scripts/docgen/{extract,generate,check-coverage}.sh` are idempotent, shellcheck-clean at `-S error`, and covered by `scripts/tests/docgen.test.sh` (phase 5)
- [ ] All **134** items carry a `# How to use` block with all four required subsections and `docs.status: reviewed`; 10 `plugin.json` semvers bumped; `scripts/scan-flavor.sh` reports `✓ clean` (phase 6)
- [ ] Marketplace CI fails on any tier-1 item without valid docs; gated Go coverage ≥ 70%; `npm run build` (incl. `tsc --noEmit`) green; browser-verified on `:7777` (phase 7)

## 6. Files Analyzed

Read in full: `tools/swarmery/web/src/pages/System.tsx`,
`tools/swarmery/web/src/pages/system/ItemDetail.tsx`,
`tools/swarmery/web/src/pages/system/TemplatesTab.tsx`,
`tools/swarmery/web/src/pages/agent-hub/Tabs.tsx`,
`tools/swarmery/web/src/api/system.ts`,
`tools/swarmery/internal/sysscan/{sysscan.go,registry.go,frontmatter.go,lint.go,templates.go}`,
`tools/swarmery/internal/api/system.go`, `tools/swarmery/Makefile`,
`.github/workflows/{ci.yml,swarmery-ci.yml}`, `.claude/project.json`.
Read in part: `tools/swarmery/internal/api/{routes.go:180-230,357-386, system_hub.go}`,
`tools/swarmery/web/src/pages/{AgentHub.tsx,system/HooksTab.tsx}`,
`tools/swarmery/web/src/lib/markdown.tsx`,
`tools/swarmery/internal/sysscan/sysscan_test.go`,
`tools/swarmery/web/src/components/{PluginConfigModal.test.ts,PlanRunCard.test.tsx}`,
`tools/swarmery/web/package.json`.
Inventoried (counts only): `plugins/*/agents/*.md` (54), `plugins/*/skills/*/SKILL.md` (60),
`plugins/*/commands/*.md` (20), `plugins/core/hooks/*` (17), `plugins/*/templates/*` (38),
`tools/swarmery/testdata/sysconfig/**` (19), `docs/NEUTRALITY.md`, `scripts/scan-flavor.sh`.

**Estimate basis.** Phases 1–4 and 7 are measured against analogous shipped work in
this repo (`sysscan/templates.go` + `system_hub.go` for a new read surface;
`lint.go` rule additions; the step-12 editor for a panel change). Phase 5 is an
analogous-task estimate (`scripts/check-plugin-requirements.sh` shape + a headless
`claude -p` leg). Phase 6 is **[LOW-CONFIDENCE]** — an expert guess: 134 items ×
~2 min of human review ≈ 4.5h of pure reading, padded to 3d for generation reruns,
neutrality fixes and semver bumps.

**Alternatives considered for phase ordering.** (a) UI first, backend last — rejected:
the panel would need mock data and would be rewritten once the DTO landed. (b) Backfill
before the lint gate — rejected: without `docs_incomplete` the review pass has no
mechanical checklist and "100% coverage" stays an eyeball claim. (c) One combined
backend phase (parse + lint + coverage) — rejected: it would block the UI phase behind
lint work it does not need, collapsing parallel group B.
