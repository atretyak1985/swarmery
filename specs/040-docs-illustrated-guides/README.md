# Illustrated docs guides in the dashboard — plan

**Started:** 2026-08-11 · **Status:** archived

> **For agentic workers:** execute phase docs in dependency order; each phase doc is self-contained (copy-paste agent prompt inside). Tick acceptance-criteria checkboxes as you go; fill the `## Completion Report` stub when the last criterion is ticked.

## Objective

Turn the dashboard's Docs section (`/docs`, `tools/swarmery/web/src/pages/Docs.tsx`) from eight flat markdown files into a proper documentation surface: a **Guides** group of four new illustrated English guides (getting started, board, plans, sessions/observability) in the `Temp/board-guide.html` spirit — diagrams, stat strips, callouts, canonical mockups — plus the existing eight docs regrouped under **Reference**. Illustrations are delivered by extending the existing hand-rolled markdown renderer, not by embedding raw HTML.

## Key architecture decisions (grounded in the codebase)

1. **Extend `web/src/lib/markdown.tsx` (382 lines), preserving its XSS-safe-by-construction design** — it never builds HTML strings; every new block renders React nodes only. Four extensions:
   - **Fence info-string dispatch** — the existing fenced-code branch (`markdown.tsx:286–306`) ignores the info string today; it learns three: ` ```mermaid ` → lazy-loaded mermaid diagram, ` ```stats ` → stat-tile strip, ` ```figure <name> ` → canonical illustration from a registry. Unknown info strings keep rendering as plain `<pre>` (and degrade to code blocks on GitHub — an acceptable fallback).
   - **Blockquote branch (new)** — `> ` lines are currently swallowed into paragraphs; a new branch renders plain blockquotes, and GitHub-style admonitions (`> [!NOTE]`, `[!TIP]`, `[!WARNING]`, `[!IMPORTANT]`) become styled callouts. GitHub renders the same syntax natively, so shared root docs may use it too.
2. **Canonical figures are React components in a registry** (`web/src/lib/docFigures.tsx`): `board-lanes`, `card-lifecycle`, `dispatch-gates`, `plan-dag` — built once in the SPA's Tailwind tokens (`surface2`, `ink`, `brand`, `font-display` from `web/src/index.css`), reused across guides by name. Unknown figure name → visible inline notice, never a crash.
3. **mermaid is a real dependency, lazily chunked**: `import('mermaid')` inside the block component so the main bundle stays flat; the chunk loads only when a doc containing a mermaid fence is opened.
4. **Guides live in `tools/swarmery/docs/guides/guide-*.md`** and ride the existing snapshot pipeline: `Makefile copy-docs` → `internal/docsfs/content/` → go:embed → `/api/docs`. The API's frozen contract (`{slug,title,file}`, `internal/api/docs.go`) is untouched; the **rail grouping is client-side by slug prefix** (`guide-*` → Guides, rest → Reference), and ordering extends the existing `docOrder` map.
5. **Compatibility rule for shared docs**: the eight existing root docs also render on GitHub, so their restyle may use only GitHub-compatible enrichment (admonitions, mermaid fences, tables). ` ```stats `/` ```figure ` fences are allowed **only** in `docs/guides/` (dashboard-only surface; on GitHub they'd show as code blocks).

## Phase sequencing

| # | Phase | Doc | Depends on | Parallelizable |
|---|-------|-----|------------|----------------|
| 1 | Renderer blocks (mermaid, callouts, stats, figures) | `phase-1-renderer-blocks.md` | — | with 2 |
| 2 | Guides plumbing (dir, Makefile, docOrder, rail groups) | `phase-2-guides-plumbing.md` | — | with 1 |
| 3 | Guides: getting-started + board | `phase-3-guides-board-getting-started.md` | 1, 2 | with 4 |
| 4 | Guides: plans + sessions; Reference restyle | `phase-4-guides-plans-sessions-restyle.md` | 1, 2 | with 3 |

**Critical path:** (1 ∥ 2) → 3/4. Phases 1 and 2 touch disjoint files and can run in parallel worktrees; 3 and 4 are content-only and parallel to each other.

## Cross-cutting risks

- **Bundle size**: mermaid is heavy (~500 KB min). The dynamic-import chunking is mandatory, and `npm run build` output must be checked — the *initial* JS payload must not grow by more than a few KB (only the loader shim).
- **Parity contract**: `/api/docs` response shapes are FROZEN (`docs.go` header comment). Grouping must not add fields; it derives from `slug` client-side.
- **`make test` local hang**: `TestHealStale` in planrun hangs locally (pre-existing, known) — verify Go changes with targeted `go test ./internal/api -run TestDocs` instead of the full suite.
- **Shared checkout**: other agents commit in this repo mid-task — work in isolated worktrees per phase, stage explicit paths only.
- **Content drift**: guides state concrete behavior (gate order, TTLs, verdicts). Each guide doc lists the source files its claims are checked against; executors must verify against code at write time, not trust this plan.

## Definition of Done

- `/docs` shows two rail groups — Guides (4 new) and Reference (8 existing) — in pinned order.
- All four guides render with at least one mermaid diagram or figure, one stats strip, and one callout each; no rendering errors in console.
- `cd tools/swarmery/web && npm run build` passes (tsc strict + vite); initial bundle growth ≤ 10 KB gzip; mermaid ships as a lazy chunk.
- `go test ./internal/api -run TestDocs ./internal/docsfs/...` green; dev-only vitest suite for the new renderer blocks passes via `npx vitest run src/lib/markdown.test.tsx`.
- Existing eight docs still render on GitHub without broken syntax.
