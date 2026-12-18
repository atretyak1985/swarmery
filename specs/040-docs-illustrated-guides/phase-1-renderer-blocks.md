# Phase 1 — Renderer blocks: mermaid, callouts, stats, figures

- **Repo:** `/Volumes/Work/swarmery/tools/swarmery` (branch: `feat/docs-renderer-blocks` off fresh `main`, isolated worktree)
- **Depends on:** —
- **Estimate:** 1 day

## Objective

Teach the hand-rolled markdown renderer (`web/src/lib/markdown.tsx`) four new constructs — ` ```mermaid `, ` ```stats `, ` ```figure <name> ` fences and `>` blockquotes with GitHub-style admonitions — while preserving its XSS-safe-by-construction property (React nodes only, never HTML strings).

## Design

### Files

- Modify: `web/src/lib/markdown.tsx` — fence info-string dispatch + blockquote branch.
- Create: `web/src/lib/docBlocks.tsx` — `MermaidBlock`, `StatsStrip`, `Callout` components.
- Create: `web/src/lib/docFigures.tsx` — figure registry + 4 canonical figures.
- Create: `web/src/lib/markdown.test.tsx` — dev-only vitest suite (repo pattern: vitest is NOT a committed dep; see header of `web/src/pages/system/docsSection.test.ts`).
- Modify: `web/package.json` — add `"mermaid": "^11"` to dependencies (the one real dep; lazily chunked).

### 1. Fence info-string dispatch (`markdown.tsx`, fenced-code branch at lines 286–306)

The branch currently discards everything after ` ``` `. Capture it:

```tsx
if (line.trimStart().startsWith('```')) {
  flushParagraph(para, `${key}-p`, out);
  const info = line.trimStart().slice(3).trim().toLowerCase(); // '' | 'go' | 'mermaid' | 'stats' | 'figure board-lanes'
  const code: string[] = [];
  i += 1;
  while (i < lines.length && !(lines[i] ?? '').trimStart().startsWith('```')) {
    code.push(lines[i] ?? '');
    i += 1;
  }
  i += 1;
  const body = code.join('\n');
  if (info === 'mermaid') out.push(<MermaidBlock key={key} code={body} />);
  else if (info === 'stats') out.push(<StatsStrip key={key} source={body} />);
  else if (info.startsWith('figure')) out.push(<DocFigure key={key} name={info.slice(6).trim()} />);
  else out.push(/* existing <pre> exactly as today */);
  continue;
}
```

### 2. `docBlocks.tsx` — the three components

**MermaidBlock** — dynamic import keeps mermaid out of the main bundle; render into a ref, theme follows the app:

```tsx
export function MermaidBlock({ code }: { code: string }): JSX.Element {
  const ref = useRef<HTMLDivElement>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    let alive = true;
    const dark = document.documentElement.classList.contains('dark'); // match the SPA's theme mechanism — check index.css/App.tsx for the actual class/attribute at implementation time
    void import('mermaid').then(async ({ default: mermaid }) => {
      mermaid.initialize({ startOnLoad: false, theme: dark ? 'dark' : 'neutral', securityLevel: 'strict' });
      try {
        const { svg } = await mermaid.render(`mmd-${Math.random().toString(36).slice(2)}`, code);
        if (alive && ref.current) ref.current.innerHTML = svg; // mermaid output with securityLevel 'strict'; the ONLY innerHTML in the doc surface — justify in a comment
      } catch (e) { if (alive) setError(String(e)); }
    });
    return () => { alive = false; };
  }, [code]);
  if (error !== null) return <pre className="…existing pre classes…">{code}</pre>; // broken diagram degrades to source
  return <div ref={ref} className="my-3 overflow-x-auto rounded-lg border border-line bg-surface p-3" />;
}
```

**StatsStrip** — source line format `value | label` with optional trailing `| hot`:

```
```stats
253 | cards total
248 | stuck in triage forever
12  | in triage after amnesty | hot
```
```

```tsx
export function StatsStrip({ source }: { source: string }): JSX.Element {
  const rows = source.split('\n').map(l => l.split('|').map(c => c.trim())).filter(r => (r[0] ?? '') !== '');
  return (
    <div className="my-3 flex flex-wrap gap-3">
      {rows.map(([n, label, flag], idx) => (
        <div key={idx} className="min-w-[140px] flex-1 rounded-lg border border-line bg-surface px-4 py-3">
          <div className={`font-display text-[24px] font-medium tabular-nums ${flag === 'hot' ? 'text-brand' : 'text-ink'}`}>{n}</div>
          <div className="text-[11px] text-ink-dim">{label}</div>
        </div>
      ))}
    </div>
  );
}
```

**Callout** — type → accent color + label; used by the blockquote branch:

```tsx
const CALLOUT: Record<string, { label: string; cls: string }> = {
  note: { label: 'Note', cls: 'border-info' }, tip: { label: 'Tip', cls: 'border-ok' },
  warning: { label: 'Warning', cls: 'border-warn' }, important: { label: 'Important', cls: 'border-brand' },
};
```
(match the actual Tailwind color token names in `web/src/index.css` — `--info`/`--good` equivalents — at implementation time; render children through the existing `renderInline`).

### 3. Blockquote branch (`markdown.tsx`, new branch before the paragraph fallback)

```tsx
if (line.trimStart().startsWith('>')) {
  flushParagraph(para, `${key}-p`, out);
  const quote: string[] = [];
  while (i < lines.length && (lines[i] ?? '').trimStart().startsWith('>')) {
    quote.push((lines[i] ?? '').replace(/^\s*>\s?/, ''));
    i += 1;
  }
  const m = /^\[!(NOTE|TIP|WARNING|IMPORTANT)\]\s*$/.exec(quote[0] ?? '');
  if (m !== null) out.push(<Callout key={key} type={(m[1] ?? 'NOTE').toLowerCase()} body={quote.slice(1).join('\n')} />);
  else out.push(<blockquote key={key} className="my-2 border-l-2 border-line-strong pl-3 text-ink-dim">{renderInline(quote.join('\n'), key)}</blockquote>);
  continue;
}
```

### 4. `docFigures.tsx` — registry + four canonical figures

```tsx
const FIGURES: Record<string, () => JSX.Element> = {
  'board-lanes': BoardLanesFigure,      // three-lane Inbox/Working/Review mockup — port of Temp/board-guide.html .board/.lane/.mcard in Tailwind tokens
  'card-lifecycle': CardLifecycleFigure, // horizontal flow strip: captured → queued → running → review → landed (+ archive/done branches)
  'dispatch-gates': DispatchGatesFigure, // numbered gate list (01–09) in the ol.gates style of board-guide
  'plan-dag': PlanDagFigure,             // README → phase-1..N boxes with depends-on arrows
};
export function DocFigure({ name }: { name: string }): JSX.Element {
  const F = FIGURES[name];
  if (F === undefined) return <div className="my-2 rounded border border-warn/40 px-3 py-2 font-mono text-[11px] text-ink-dim">unknown figure: {name}</div>;
  return <F />;
}
```

Each figure is static JSX (no props, no state) styled with the SPA's Tailwind tokens; content mirrors `Temp/board-guide.html` mockups translated to English.

### 5. Tests (`markdown.test.tsx`, dev-only vitest)

Test through rendered output using `react-dom/server`'s `renderToStaticMarkup` (no DOM env needed for stats/callout/figure; mermaid's effect doesn't run under static render, so assert its container/fallback only):

- ` ```stats ` block with 3 rows → markup contains 3 tile values and the `hot` row carries the brand class.
- `> [!WARNING]` + body → markup contains the Warning label; plain `> quote` → a `<blockquote>`.
- ` ```figure board-lanes ` → markup contains the Inbox lane title; ` ```figure nope ` → "unknown figure: nope".
- ` ```go ` fence still renders a plain `<pre>` (info string doesn't leak into output).
- Regression: headings/tables/lists/links snapshots unchanged for a fixture that uses no new syntax.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery  Branch: feat/docs-renderer-blocks (create off fresh main, use an isolated git worktree — shared checkout has parallel agents)

Read first:
- web/src/lib/markdown.tsx                       — the renderer you are extending; preserve its XSS-safe design (React nodes only)
- web/src/pages/system/docsSection.test.ts:1-11  — the dev-only vitest pattern (vitest NOT a committed dep)
- web/src/index.css                              — Tailwind token names (surface, ink, brand, line, font-display)
- /Volumes/Work/swarmery/Temp/board-guide.html   — visual reference for figures (board mockup, gates, stats)

Tasks:
1. npm i mermaid@^11 --save (web/). Confirm package-lock diff is mermaid-only.
2. Implement fence info-string dispatch in markdown.tsx per the phase doc: 'mermaid' | 'stats' | 'figure <name>' route to new components; any other info string keeps today's <pre> path byte-identical.
3. Create web/src/lib/docBlocks.tsx (MermaidBlock with dynamic import('mermaid'), securityLevel 'strict', error → source fallback; StatsStrip parsing 'value | label [| hot]' lines; Callout for NOTE/TIP/WARNING/IMPORTANT).
4. Add the blockquote branch to markdown.tsx (plain quotes + admonition detection on the first quote line).
5. Create web/src/lib/docFigures.tsx with the registry and four static figures (board-lanes, card-lifecycle, dispatch-gates, plan-dag) per the phase doc; unknown name renders the inline notice.
6. Write web/src/lib/markdown.test.tsx (renderToStaticMarkup-based, cases listed in the phase doc). Run: cd web && npx vitest run src/lib/markdown.test.tsx — all green.
7. Verify build + chunking: cd web && npm run build — passes; confirm the output lists a separate mermaid chunk and the main bundle grew ≤ 10 KB gzip vs main (run the build on main first to capture the baseline number).
8. Manual check via make dev: open /docs, paste a test doc if needed — mermaid fence renders a diagram themed to light AND dark, stats strip and callouts render, ```go fences unchanged.
9. Commit only your files (git add web/src/lib/ web/package.json web/package-lock.json), conventional message: feat(swarmery): ✨ docs renderer blocks — mermaid, stats, callouts, figures

Report back: vitest output, build output (chunk list + main bundle delta), and screenshots/description of the four constructs rendering in both themes.
```

## Acceptance criteria

- [x] `npx vitest run src/lib/markdown.test.tsx` passes with the cases listed above (≥ 8 assertions).
- [x] `npm run build` (tsc strict + vite) passes; mermaid is a separate lazy chunk; initial bundle delta ≤ 10 KB gzip vs `main` baseline.
- [x] ` ```mermaid ` renders an SVG diagram in both themes; a syntactically broken diagram degrades to its source in a `<pre>`, no crash. *(Browser half closed 2026-08-11 ~17:00 — see the re-run note in the Completion Report.)*
- [x] ` ```stats `, ` ```figure <name> `, `> [!NOTE]`-family, and plain blockquotes render per spec; unknown figure names produce the inline notice.
- [x] Fences with other info strings (` ```go `, ` ``` `) render byte-identically to before (regression fixture proves it).
- [x] No `dangerouslySetInnerHTML` and no HTML-string construction anywhere except the single justified mermaid-SVG injection with `securityLevel: 'strict'`.

## Completion Report

**Status: DONE (1 of 6 criteria half-met — the browser half of criterion 3 is DEFERRED, see below).**
Commit `323c053` on `swarm/plan-356`.

### What shipped

The renderer now dispatches on a fence's info string and understands blockquotes,
without giving up its XSS-safe-by-construction design (React nodes only, never HTML
strings). ` ```go ` and bare fences keep the exact `<pre>` they always produced — the
regression test asserts literal string equality against it, so the three new dialects
cost existing docs nothing and degrade to plain code blocks on GitHub.

| File | LOC | Change |
|---|---|---|
| `web/src/lib/docBlocks.tsx` | 240 | **new** — `CodeBlock`/`CODE_PRE_CLASS`, `MermaidBlock`/`MermaidView`/`mermaidTheme`, `StatsStrip`/`parseStats`, `Callout`/`calloutType` |
| `web/src/lib/docFigures.tsx` | 356 | **new** — name-addressed registry + 4 canonical figures; unknown name → inline notice |
| `web/src/lib/markdown.test.tsx` | 166 | **new** — dev-only vitest suite, 18 tests |
| `web/src/lib/markdown.tsx` | +73/−11 | fence info-string dispatch, blockquote + admonition branch, `<pre>` extracted to `CodeBlock` |
| `web/package.json` + lock | +792 | `mermaid@^11.16.1`; lock is purely additive (0 removed lines), mermaid tree only |

### Verification

- `npx vitest run src/lib/markdown.test.tsx` → **18 passed (18)**.
- `npm run build` (tsc --noEmit + vite) → **passes**.
- Main bundle `index-*.js` 137.92 → 142.23 kB gzip (**+4.31 kB**), css +0.13 kB — budget was ≤10 kB.
- mermaid ships lazily: `mermaid.core-*.js` (27.64 kB gzip) plus per-diagram-type chunks, none in the entry bundle.
- Two independent reviews (spec compliance, code quality). Three findings, all fixed before commit:
  1. *Important* — a palette-only theme swap never re-rendered a diagram: the observer derived state via `setMode(currentMode())`, which returns the identical string when only `data-palette` changed, so React's `Object.is` bailout killed the re-render. Replaced with a mutation-generation counter; the effect reads the live mode itself.
  2. *Minor* — `role="img"` on the `<figure>` flattened the whole subtree, hiding `<figcaption>` (and each figure's explanatory prose) from screen readers. The role now scopes the drawing only; prose moved to a `note` slot outside it.
  3. *Minor* — mermaid's render id was stable across passes, so two overlapping renders could collide on it. It is now per-pass.

### Deviations from the doc's design sketch (all deliberate; the doc asked for the real values to be checked at implementation time)

- **Theme detection** is `document.documentElement.dataset.mode` + a `MutationObserver`, not `classList.contains('dark')` — `src/lib/theme.tsx` publishes the resolved mode on `<html data-mode>`; no `dark` class exists.
- **Callout tokens** are `blue/green/amber/brand`, not `info/ok/warn` — `index.css` declares no `--color-ok`/`--color-warn`.
- **`Callout` takes rendered `children`**, not a `body` string, so `docBlocks.tsx` never imports `markdown.tsx` (which imports it) — avoids a circular import.
- **Render id** comes from `useId()` (sanitised), not `Math.random()`.
- **`plan-dag`** uses generic phase names (schema / API / UI / docs) rather than this plan's own, since guides reuse the figure.

### Deferred

- **Task 8, the live two-theme browser check** — no browser and no human in this run. Nothing here claims a diagram was seen rendering. What stays genuinely unproven: that mermaid v11.16.1 emits an SVG in this app in light and dark. Everything statically provable was substituted (pure `mermaidTheme` under test; the failure path asserted byte-identical to a plain fence). Criterion 3 is left unticked for this reason.
- **Prettier** was not run: the committed tree is not clean under `npx prettier` (the pinned config/version disagrees with the fetched one), so formatting these files would have produced churn inconsistent with the repo. CI is `npm run build` only.

### Re-run 2026-08-11 ~17:00 — deferred browser check DONE, phase closed

The branch was built (`make build` at `bc6cdad`) and served on `:7799`; verified live
via Playwright against the real embedded SPA:

- **Mermaid emits a real SVG**: `guide-plans` renders `svg#mmd-r0-0` with
  `aria-roledescription="stateDiagram"`, 456×412 px, in light mode.
- **Both themes, via the MutationObserver path**: flipping `<html data-mode>` to
  `dark` re-rendered the diagram (new render id `mmd-r0-1`, fills changed
  `rgb(0,0,0)` → `rgb(211,211,211)`) — the exact code path of review finding 1.
- All 12 docs × both themes: **0 console errors, 0 warnings** for the whole session.

Criterion 3 is now ticked; **all 6 criteria met, phase 1 fully DONE.**
Shipped to `main` via PR #222 (merged 2026-08-11 13:58 UTC, all checks green).
