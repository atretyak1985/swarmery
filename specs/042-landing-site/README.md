# swarmery landing site — plan

**Started:** 2026-08-11 · **Status:** archived

> **For agentic workers:** execute phase docs in dependency order; each phase doc is self-contained (copy-paste agent prompt inside). Tick acceptance-criteria checkboxes as you go; fill the `## Completion Report` stub when the last criterion is ticked.

## Objective

Ship a public one-page landing site for swarmery — structure inspired by runfusion.ai (hero → quick start → differentiators → how-it-works → control plane → plugins → open source), visual identity inherited from the swarmery dashboard / `Temp/board-guide.html` aesthetic (warm paper light theme + dark theme, Fraunces display serif, Inter body, JetBrains Mono accents). Hosted on GitHub Pages from this repo, deployed by a dedicated Actions workflow. Language: English.

## Key architecture decisions (grounded in the codebase)

1. **Static hand-crafted HTML/CSS in `site/` at the repo root** (`/Volumes/Work/swarmery/site/`). No framework, no build step — consistent with the repo's "no build step for the marketplace" principle (`CLAUDE.md`). The neutrality ratchet (`scripts/scan-flavor.sh`) covers `plugins/**` only, so a branded marketing page at the root is legal.
2. **Clone runfusion's structure, not its skin.** The dashboard already owns a distinctive identity — `tools/swarmery/web/src/index.css` defines `--font-display: 'Fraunces', ui-serif, …` and the warm palette; `Temp/board-guide.html` lines 10–39 carry the exact light/dark token set to reuse. The landing adopts those tokens verbatim.
3. **CSS mockups instead of screenshots.** The board mockup pattern from `Temp/board-guide.html` (`.board`/`.lane`/`.mcard`/`.chip` classes, lines 69–98) is adapted for the "How it works" section; the lifecycle diagram is a static hand-built HTML/CSS flow strip (no mermaid.js runtime on the landing — zero JS dependencies).
4. **Deploy via `actions/deploy-pages`** in `.github/workflows/pages.yml`, triggered on pushes to `main` touching `site/**` (shipped in PR #223, merge `cf5121f`; `path: site`, actions SHA-pinned per repo convention). Marketplace CI (`.github/workflows/ci.yml`) and swarmery CI are untouched.
5. **The landing is the canonical public page.** Because the workflow uploads only `site/`, switching Pages to the workflow build necessarily removes the pre-existing `docs/index.html` "technical manual" page (and `docs/screenshots/`) from the Pages root. This is an accepted operator decision, not a regression: those files remain in the repo and browsable on GitHub, and the landing's docs CTA already points at the GitHub tree URL rather than the Pages URL.
6. **Content is sourced from real manifests**: the plugins grid enumerates the 12 packs of `.claude-plugin/marketplace.json`; the quick-start commands are the documented consumer path (`/plugin marketplace add atretyak1985/swarmery`, `scripts/init.sh`, `tools/swarmery` → `make build` → `:7777`).

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Landing page (HTML/CSS + copy) | `phase-1-landing-page.md` | — |
| 2 | Pages go-live (flip build type + verify) | `phase-2-pages-deploy.md` | 1 |

**Critical path:** 1 → 2. No parallelism available (2 publishes what 1 builds).

Phase 2 is **split-execution**: its two repo-config mutations (`gh api -X PUT …/pages -f build_type=workflow`, `gh repo edit --homepage`) are operator-only — headless sessions are refused by the permission classifier — while the workflow re-dispatch and live verification are dispatchable. The agent prompt opens with a `build_type` precondition gate: on `legacy` it stops with `WAITING-ON-OPERATOR` and changes nothing, so a premature dispatch costs one API read instead of another blocked investigation.

## Cross-cutting risks

- **GitHub Pages build type**: Pages is **already enabled** on this repo with `build_type: legacy` serving `main:/docs` — it is not an unconfigured repo. Therefore: the enable call is `PUT`, never `POST` (`POST` 409s on an enabled site), and the flip must happen **after** the workflow is merged to `main`, never before — flipping first would point Pages at a build that does not exist and take the live site down.
- **Verification must prove *which* page is live**: the old technical-manual page also answers `HTTP/2 200` with `content-type: text/html`, and both pages' `<title>` starts with "swarmery — the craft of agent swarms" (the manual adds a ` · technical manual` suffix). Status codes and substring greps therefore cannot distinguish them; phase 2 byte-diffs the served page against `origin/main:site/index.html` at execution time, with `favicon.svg` returning 200 as secondary confirmation.
- **Pages CDN caching**: responses carry `cache-control: max-age=600` behind a proxy cache, so verification uses a bounded retry (5 attempts, 30 s apart) rather than a single request — and treats a persistent mismatch as a real failure, not a caching excuse.
- **Font loading**: Google Fonts is an external dependency; if it's down the page must still be readable — every `font-family` declaration keeps full system fallbacks (as `board-guide.html` already does).
- **Claim drift**: the landing states concrete product claims (verification verdicts, dispatcher gates, pack count). Copy in phase 1 is written against today's code; the plugins grid count (12) must be re-checked against `marketplace.json` at execution time.
- **Shared checkout**: other agents commit in `/Volumes/Work/swarmery` mid-task — stage explicit paths only (`site/`, `.github/workflows/pages.yml`), never `git add -A`. (Phase 2 as revised commits nothing at all.)

## Definition of Done

- `site/index.html` renders all eight sections, valid HTML, both themes, responsive down to 360 px, no horizontal body scroll.
- `gh api repos/atretyak1985/swarmery/pages --jq .build_type` returns `workflow`.
- `https://atretyak1985.github.io/swarmery/` serves content **byte-identical to `origin/main:site/index.html`** (not the technical-manual page), and `/favicon.svg` returns 200; repo `homepage` field points at that URL.
- Deploy re-runs automatically on any `site/**` push to `main`.
- Marketplace CI still green; `scripts/scan-flavor.sh` still reports "✓ clean".
