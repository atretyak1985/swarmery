# Phase 1 — Landing page (HTML/CSS + copy)

- **Repo:** `/Volumes/Work/swarmery` (branch: `feat/landing-site` off fresh `main`)
- **Depends on:** —
- **Estimate:** 0.5–1 day

## Objective

Create `site/index.html` — a single self-contained English landing page for swarmery in the board-guide visual identity, with all copy final (no lorem ipsum) and all illustrations built as CSS/HTML mockups.

## Design

### Files

- Create: `site/index.html` — the entire page (inline `<style>`, no JS beyond an optional 10-line theme toggle).
- Create: `site/favicon.svg` — a simple mono "hive/hexagon" mark using `--accent` (`#A8721F` light / `#E3A44A` dark via `prefers-color-scheme` inside the SVG).
- No shared CSS file, no bundler. One HTML file is the deliverable.

### Design tokens (copy verbatim from `Temp/board-guide.html:10–39`)

```css
:root{
  --bg:#F7F6F2; --panel:#FFFFFF; --panel2:#F0EEE8;
  --ink:#23252B; --ink-dim:#6E6C66; --line:#E2E0D8; --line-strong:#C9C6BC;
  --accent:#A8721F; --accent-soft:#F3E4C8;
  --good:#2F8F4E; --bad:#C24040; --info:#3D74AD; --warn:#B07818;
  --code-bg:#F0EEE8;
}
@media (prefers-color-scheme: dark){
  :root{
    --bg:#0F1013; --panel:#16181D; --panel2:#1C1F25;
    --ink:#E9E7E1; --ink-dim:#96938B; --line:#262930; --line-strong:#3A3E48;
    --accent:#E3A44A; --accent-soft:#2C2417;
    --good:#5FBF77; --bad:#E06868; --info:#7FADDC; --warn:#D9A03F;
    --code-bg:#1C1F25;
  }
}
```

Typography: `h1/h2/h3 { font-family: Fraunces, Georgia, serif }`, body `Inter, -apple-system, system-ui, sans-serif`, code/chips/eyebrows `"JetBrains Mono", ui-monospace, monospace`. Load webfonts from Google Fonts with `<link rel="preconnect">`; keep the full fallback stacks so the page reads fine if the CDN is unreachable:

```html
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Fraunces:opsz,wght@9..144,500;9..144,600&family=Inter:wght@400;500;600&family=JetBrains+Mono:wght@400;500&display=swap" rel="stylesheet">
```

### Page sections, in order, with final copy direction

1. **Header** — mono wordmark `swarmery`, nav anchors (Why · How it works · Control plane · Plugins · Docs), GitHub link. Sticky, hairline `--line` bottom border.
2. **Hero** — eyebrow `vendor-neutral · claude code · open source`; H1: **"The craft of agent swarms."**; sub: *"A vendor-neutral agent framework for Claude Code: one shared core, opt-in domain packs, and a local control plane that watches every session, cost, and verdict."* Two CTAs: `View on GitHub` (primary, accent) and `Read the docs` (ghost, links to repo `docs/`).
3. **Quick start** — three mono code cards with copy buttons (clipboard JS is the one allowed script; degrade to plain `<pre>` without JS):
   - `/plugin marketplace add atretyak1985/swarmery` + `/plugin install core@swarmery` — "Install the marketplace in Claude Code"
   - `bash scripts/init.sh` — "Bootstrap a consumer project (settings.json + project.json + workspace)"
   - `cd tools/swarmery && make build && ./swarmery` — "Run the control plane on :7777"
4. **Why swarmery — six differentiators** (2×3 card grid, each card: mono eyebrow + serif title + 2 sentences):
   1. *Vendor-neutral core* — brand tokens are forbidden in `plugins/**` by a CI ratchet; flavor lives in each project's `project.json`.
   2. *Graduation rule* — components are born project-local, promoted to a domain pack, then to core; flow goes up only.
   3. *Worktree isolation* — every dispatched task runs on its own `swarm/<T-id>` branch in an isolated git worktree.
   4. *Honest verification* — a read-only verifier diffs against the persisted `start_point` and issues PASS / FAIL / INCONCLUSIVE; FAIL births a fix card with a bounded retry budget.
   5. *Plans with a phase DAG* — an idea becomes a phased plan with acceptance criteria and completion reports; runs execute the DAG with per-phase review.
   6. *Full observability* — the control plane indexes every session transcript into SQLite: tokens, cost, approvals, accounts, retro insights.
5. **How it works** — adapt the three-lane board mockup from `Temp/board-guide.html:141–180` (Inbox / Working / Review lanes with `.mcard` cards and action chips, translated to EN) + beneath it a static CSS flow strip: `captured → queued → running → review → landed` (five pills joined by arrows, mono labels, `--accent` current-state highlight). No mermaid runtime.
6. **Control plane** — two-column: copy left (sessions, cost & usage, approvals from the phone, plans, board, retro loop — one line each), right a simplified CSS mockup of the dashboard sidebar + a stat strip reusing the `.stats/.stat` pattern (`board-guide.html:100–105`), e.g. `167 REST routes · 47 modules · 14 named flows · :7777` (numbers from the architecture map; re-verify at execution time).
7. **Plugins grid** — 12 cards from `.claude-plugin/marketplace.json`: core, uav-pack, iot-pack, web-pack, infra-pack, lsp-pack, claude-eng-pack, graphify-pack, architecture-pack, jira-pack, accounts-pack, design-pack. Card = mono name + first sentence of its manifest description. `core` card is visually distinct (accent border).
8. **Open source + footer** — MIT license callout, `View on GitHub` repeat CTA, footer: GitHub · Docs · © 2026 swarmery.

### Layout rules

- `max-width: 1080px` centered wrap; sections separated by `1px solid var(--line)` top borders (board-guide `h2` pattern scaled up).
- Responsive: card grids `repeat(auto-fit, minmax(280px, 1fr))`; the board mockup gets `overflow-x: auto` on its own container; body never scrolls horizontally at 360 px.
- Accessibility: semantic landmarks (`header/main/footer/nav`), one `h1`, focus-visible rings on links/buttons, contrast ≥ 4.5:1 for body text in both themes (the token set already passes).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery  Branch: feat/landing-site (create off fresh main; git checkout main && git pull && git checkout -b feat/landing-site)

Read first:
- Temp/board-guide.html            — the visual identity you are replicating (tokens, type, mockup patterns)
- .claude-plugin/marketplace.json  — source of the plugins grid content (names + descriptions)
- CLAUDE.md                        — repo rules (neutrality covers plugins/** only; site/ is legal)

Tasks:
1. Create site/index.html: a single self-contained English landing page with sections in this order — header, hero, quick start, six differentiators, how-it-works (three-lane board mockup + five-state CSS flow strip), control plane, plugins grid (all 12 packs from marketplace.json), open-source/footer. Use the exact CSS custom-property token block and font stacks specified in the phase doc (copied from Temp/board-guide.html lines 10–39). Final copy per the section spec in the phase doc — no placeholders.
2. Create site/favicon.svg (hexagon mark, accent color, dark-scheme aware) and reference it from index.html.
3. Keep JS to at most: clipboard copy buttons on quick-start cards. Page must be fully functional with JS disabled.
4. Verify locally: python3 -m http.server 8000 --directory site, then open http://localhost:8000 — check both themes (OS toggle or DevTools emulation), 360px width, no horizontal body scroll, all anchors work.
5. Run repo gates: bash scripts/scan-flavor.sh (must print "✓ clean"); node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))" (unchanged, sanity).
6. Commit ONLY site/ (shared checkout — never git add -A): git add site && git commit -m "feat(site): ✨ public landing page for swarmery"

Report back: files created, the section list as rendered, both-theme screenshots if a browser is available, and the scan-flavor output line.
```

## Acceptance criteria

- [x] `site/index.html` exists, is valid HTML (passes `npx html-validate site/index.html` or W3C check with zero errors), and contains all 8 sections with final English copy.
- [x] Plugins grid lists exactly the packs present in `.claude-plugin/marketplace.json` at execution time (12 as of plan date) with descriptions derived from the manifest.
- [x] Both light and dark themes render correctly via `prefers-color-scheme` (token block matches `Temp/board-guide.html`).
- [x] Page is readable and free of horizontal body scroll at 360 px, 768 px, and 1280 px; the board mockup scrolls inside its own container.
- [x] Page works with JavaScript disabled (copy buttons degrade silently).
- [x] `bash scripts/scan-flavor.sh` reports "✓ clean"; no files outside `site/` are touched.
- [x] Committed on `feat/landing-site` with only `site/` staged. *(landed on `swarm/plan-357` — see deviation 1.)*

## Completion Report

**Status:** COMPLETE — 7/7 criteria. Commit `3a3962c` *feat(site): ✨ public landing page for swarmery* on `swarm/plan-357` (worktree isolate), 2 files / 551 insertions.

### What shipped

| File | Lines | What it is |
|---|---|---|
| `site/index.html` | 538 | The whole landing page — inline `<style>`, one inline `<script>` |
| `site/favicon.svg` | 13 | Hexagon mark, `--accent` fill, `prefers-color-scheme` override inside the SVG |

Eight sections in the specified order: **header** (sticky, mono wordmark, nav, GitHub button) → **hero** (`vendor-neutral · claude code · source-available`, "The craft of agent swarms.", two CTAs, stat strip `12 packs · 54 agents · 60 skills · :7777`) → **quick start** (3 code cards with clipboard buttons) → **why swarmery** (6 differentiator cards: neutrality, graduation, isolation, verification, plans, observability) → **how it works** (three-lane Inbox/Working/Review board mockup + `captured → queued → running → review → landed` flow strip) → **control plane** (six one-liners + sidebar mockup + `61 Go packages · 189 REST routes · :7777 · 127.0.0.1`) → **plugins** (all 12 packs, `core` accent-bordered) → **license + footer** (PolyForm Noncommercial 1.0.0).

The token block is copied verbatim from the board-guide reference; dark mode confirmed at runtime as `--bg:#0F1013 --ink:#E9E7E1 --accent:#E3A44A`.

### Verification output

Deterministic gates, re-run by the controller in the run worktree:

```
bash scripts/scan-flavor.sh      → ✓ clean — no project/domain tokens remain
npx html-validate site/index.html → exit 0, zero output
grep -nE 'href="/|src="/'         → no matches (exit 1)
grep -ciE 'lorem|TBD|TODO|\bMIT\b'→ 0
curl localhost/ , /favicon.svg    → 200 , 200
git status --untracked-files=all  → only the two site/ paths
```

Browser-measured via Playwright MCP against `python3 -m http.server` (this leg was
planned as DEFERRED but proved cheap enough to run, so four criteria are measured
rather than CSS-reasoned):

| Viewport | `documentElement.scrollWidth` | Horizontal body scroll | Grid columns |
|---|---|---|---|
| 360 px | 360 | **none** | 1 / 1 / 1 |
| 768 px | 768 | **none** | why 2, plugins 2 |
| 1280 px | 1280 | **none** | why 3, plugins 3, split `500px 500px 0px` |

Elements wider than the 360 px viewport are all inside their own scroll containers
(`.board`, `pre`, `.nav-links`) exactly as designed — the body itself never scrolls.
`.split` uses `auto-fit`, so at 1280 px the empty third track collapses to 0 and the
control-plane section renders as the intended two 500 px columns.

Other measured facts: 1 `<h1>`, 6 in-page anchors with **0 broken**, 12 plugin cards,
1 script. **JS disabled** (fresh context with `javaScriptEnabled: false`): page renders
fully, all 3 copy buttons stay `hidden`, all three code blocks present and selectable,
no horizontal scroll.

Screenshots in `../screenshots/`: `01-phase1-desktop-light`, `02-phase1-tablet-light`,
`03-phase1-mobile-light`, `04-phase1-desktop-dark`, `05-phase1-mobile-dark`,
`06-phase1-nojs-desktop`.

### Deviations

1. **Branch.** The doc says `feat/landing-site` off fresh `main`. This was a headless run in a pre-created worktree isolate, and the run's constraints forbid branch creation and pulling the base — phase 1 landed on `swarm/plan-357` instead. No behavioural difference to the deliverable.
2. **License copy — the doc was wrong.** The design section says "MIT license callout"; the repo's actual `LICENSE` is **PolyForm Noncommercial 1.0.0**. Section 8 was written honestly against the real license and links it on GitHub. The string "MIT" appears nowhere in the file.
3. **Hero eyebrow follows the license.** `open source` → `source-available`, so the top of the page doesn't contradict the bottom (PolyForm is not an OSI open-source license). Controller decision, carried over from a prior run's `[VERIFY]` flag.
4. **Stat numbers re-verified at execution time.** The doc's draft figures (`167 REST routes · 47 modules · 14 named flows`) were stale. Counted fresh: 12 packs, 54 agents, 60 skills, 21 commands, 61 Go packages, 189 REST routes. Only these appear on the page; the board mockup's invented counts (`237 archived`, `idle 9d`) were dropped rather than fabricated.
5. **Executor worktree.** The dispatched executor was harness-isolated into its own worktree and wrote there; the controller copied both files into the run worktree before committing. This is also why the previous run's phase-1 output vanished — worth knowing for future runs.
6. **`.split` / grid overflow fix.** The executor's own self-review caught `minmax(320px, 1fr)` exceeding the 312 px content box at 360 px and switched all three grids to the `minmax(min(320px,100%),1fr)` idiom. Confirmed by the 360 px measurement above.

### Flagged for a human

- **`[VERIFY]` accent-on-background contrast for small text in light mode.** Mono eyebrows compute to ~3.83:1 and footer links to ~3.57:1 — below the 4.5:1 AA threshold for normal text, though above 3:1 for large/non-text. This is inherited from the board-guide token set the doc said to copy verbatim, so it was reproduced rather than redesigned. All real body copy passes comfortably (14.2:1 light; `--ink-dim` 4.93:1). Primary-button text uses a fixed `#12100B` giving 4.60:1 on the light accent and 8.73:1 on the dark one.
- A transient Google Fonts 404 on a Fraunces subset was investigated and traced to a **stale cache in the MCP browser profile**, not a page defect — with the cache cleared, Fraunces loads and renders. No change made.
