# Phase 16 — Themes (Mode + Curated Palettes)

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/web/`)
**Branch:** `feat/themes` (from fresh `main`)
**Depends on:** — (touches global styles; rebase after UI-heavy phases 4/14 land to avoid conflicts)
**Estimate:** 0.5 d

## Objective

Fusion's theme UX (screenshot: Light/Dark/System segmented control + filterable color-theme list with live preview swatches) at 1/10 the surface: mode switch + **6 curated palettes** built on Tailwind 4 CSS-variable tokens. Explicitly NOT 70 themes — every palette we ship must look intentional on every page.

## Design

1. **Tokens.** In `web/src/index.css` (Tailwind 4 CSS-first config): define semantic tokens once — `--color-bg`, `--color-bg-raised`, `--color-border`, `--color-text`, `--color-text-muted`, `--color-accent`, `--color-accent-muted`, `--color-ok`, `--color-warn`, `--color-err`. Palettes = `[data-palette="ocean"] { … }` blocks overriding accents/backgrounds; mode = `[data-mode="dark"]` / light values on `:root`. Palettes: `swarm` (current look — default), `ocean`, `forest`, `sunset`, `zen` (neutral light-first), `ember`.
2. **Sweep.** Replace hard-coded Tailwind color classes on the shared shells (layouts, sidebar, cards, buttons, badges, StatusBar, chart palette source) with token-backed utilities. Do NOT chase every one-off tint in a single pass — the acceptance bar is: all main surfaces coherent in every palette×mode; stragglers tracked in a `THEMING-TODO` note in the PR.
3. **Charts** read series colors from a `useChartPalette()` hook resolving CSS vars at render (recompute on theme change event).
4. **`ThemeProvider`** (`web/src/theme/ThemeProvider.tsx`): `{mode: light|dark|system, palette}` in localStorage (`swarmery.theme`), `system` follows `prefers-color-scheme` live; applies `data-mode`/`data-palette` on `<html>` pre-paint (inline snippet in `index.html` to avoid flash).
5. **Picker UI** (`web/src/theme/ThemePicker.tsx`): Fusion-style — segmented Light/Dark/System, filterable palette list with 4-swatch preview tiles, check on active, live apply on hover-preview/click-commit. Mounted in the global header gear popover AND `/p/:slug/settings`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/themes off fresh main (after phases 4/14 if merged). Work only inside tools/swarmery/web/.

Read first:
- Phase doc phase-16-themes.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (token list + palette set are normative; scope discipline in step 2 is a hard rule — shells first, no repo-wide class churn).
- web/src/index.css (Tailwind 4 setup), the main layout/sidebar/card components, the charts' current color source, index.html.

Tasks:
1. Tokens + 6 palettes + dark/light values per the doc; pre-paint snippet in index.html.
2. ThemeProvider + ThemePicker (segmented mode control, filter input, swatch tiles, hover-preview/click-commit) mounted in header gear + project settings.
3. Shell sweep to tokens + useChartPalette hook; list leftover hard-coded spots in a THEMING-TODO section of the PR description.
4. cd tools/swarmery/web && npm run build green. Manual: cycle all 6 palettes × dark/light on Overview, Board, Sessions, Analytics, Approvals — screenshot each palette once for the PR.

Report back: token diff summary, leftover list size, screenshots attached, deviations.
```

## Acceptance criteria

- [ ] Light/Dark/System modes work; System follows OS changes live; no flash-of-wrong-theme on load.
- [ ] All 6 palettes render coherently on Overview, Board, Sessions, Analytics, Approvals (charts included); default look unchanged under `swarm`+dark.
- [ ] Choice persists across reloads and applies in both global and workspace shells.
- [ ] `npm run build` green; no Go changes.
