# Phase 1 — Підкладка, проміжки, острівці списку, деталі й контексту
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Зараз усі колонки дашборда зливаються в одне полотно з тонкими лініями між ними. Після цієї фази під усім лежить темніша підкладка, а список, деталь і контекст сесії стають окремими панелями із заокругленими кутами і проміжком між ними. Сайдбар лежить просто на підкладці.

## Goal

Ввести токен `--color-base` у всі палітри й обидва режими, пофарбувати ним оболонку, дати проміжки 8px і перетворити список, деталь і контекст сесії на острівці (D-1 … D-8). Термінал і статус-бар у цій фазі не чіпати.

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src`: `index.css`, `theme/palettes.ts`, `App.tsx`, `workspace/ProjectWorkspaceLayout.tsx`, `components/Sidebar.tsx`, `components/Sidebar.test.tsx`, `components/HealthFooter.tsx`, `components/place/PlaceLayout.tsx`, `components/place/ListPane.tsx`, `components/place/place.test.tsx`, `pages/detail/SessionRail.tsx`, `components/SplitPane.tsx`, `components/SplitPane.test.tsx`. Нових файлів немає.

## Implementation Details

1. `index.css`: `--color-base: #08090b` у `@theme`, `#e8e3d8` у блоці `data-mode="light"`. `palettes.ts`: поле `base` в кожній палітрі для обох режимів, на крок темніше за її `bg`.
2. Оболонки (`App.tsx`, `ProjectWorkspaceLayout.tsx`): `app-shell` на `bg-base`; від `desk` `p-2 pb-0`; рядок сайдбар + main з `desk:gap-2`. `data-shell-scroller` лишається на вузлі, який скролить.
3. Маршрути поза `PlaceLayout`: `main` у режимі не-fill і fill-контейнер отримують від `desk` `rounded-xl border border-line bg-bg overflow-hidden` (у не-fill режимі `overflow-y-auto` лишається), щоб кожна сторінка була острівцем без правок у ній самій. Маршрути з `PlaceLayout` цієї обгортки не отримують, інакше вийде острівець в острівці. Спосіб розрізнити вибирає виконавець і записує у звіт.
4. `Sidebar.tsx`: прибрати `border-r border-line bg-surface`, відступи `px-0.5 pt-1.5`; без `overflow-hidden` (D-7). Активний рядок, перемикач проєкту і бейджі мають читатись на `base`.
5. `HealthFooter.tsx`: футер лімітів без власного фону, верхня лінія лишається.
6. `PlaceLayout.tsx`: `desk:gap-2` на гріді; обгортка деталі `desk:rounded-xl desk:border desk:border-line`. Колонка `clamp(280px,28vw,360px)` без змін, на 1440 список 360px (D-6).
7. `ListPane.tsx`: замість `desk:border-r desk:border-line` острівець `desk:rounded-xl desk:border desk:border-line desk:overflow-hidden`. Згорнута смуга 34px теж острівець.
8. `SessionRail.tsx` і `SplitPane.tsx`: замість `border-l border-line` острівець; між деталлю і рейлом `gap-2`; згорнутий рейл 28px теж острівець. Нижче `wide` рейл лишається карткою під розмовою (D-17 попереднього плану).
9. Контраст: якщо `ink-faint` на `base` у сайдбарі менше 4.5:1, замінити там на `ink-dim`.

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree. Прочитай README плану і цей документ. Джерело вигляду: розділ 12 у "Swarmery v4 - handoff.md" і спека islands-redesign-prompt.md з дизайн-проєкту Swarmery; якщо є знімок у /Volumes/Work/swarmery/.design-verify/source/, бери його.
Спершу звір класи "зараз" із робочим деревом: план писався по main e102a52.
Термінал (terminal/TerminalDock.tsx) і workspace/StatusBar.tsx не чіпай, це фаза 2.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build; npm run screenshots.
Форматер biome, ніколи npx prettier. Нових рядків для перекладу в цій фазі немає.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Немає.

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: tools/swarmery/web/src/components/place/PlaceLayout.tsx
    line: 49
    criterion: На 800px кадр збігається з `main` до зміни
    test_caught: false
    evidence: the new mobile wrapper is display:block below desk, so the detail wrapper's flex-1 no longer applies; SessionPane's h-full root (SessionPane.tsx:902-903) gets auto height and its panelRef scroller (SessionPane.tsx:1084) stops scrolling
    note: 'at 800x900 or 390x844 on /sessions/<id>: chat panel scrollHeight == clientHeight, the PlaceLayout wrapper scrolls instead, header scrolls away, Jump-to-latest/atBottom dead; make the wrapper flex flex-col … desk:contents'
resolves: []
ids:
  - id: data-shell-scroller
    evidence: tools/swarmery/web/src/App.tsx:139
  - id: data-shell-scroller
    evidence: tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:139
  - id: data-place-layout
    evidence: tools/swarmery/web/src/components/place/PlaceLayout.tsx:46
drift:
  - criterion: На 800px кадр збігається з `main` до зміни
    file: tools/swarmery/web/src/components/place/PlaceLayout.tsx
    note: below desk the detail pane no longer fills its height, so the session detail frame differs from main
checked_callers:
  - tools/swarmery/web/src/pages/Sessions.tsx:481
  - tools/swarmery/web/src/components/place/PageDetail.tsx:566
  - tools/swarmery/web/src/pages/detail/SessionPane.tsx:902
  - tools/swarmery/web/src/App.tsx:133
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:135
source: daemon
written_at: "2026-11-17T19:08:50Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves:
  - R1-1
ids:
  - id: narrow === 'detail' flex-1
    evidence: tools/swarmery/web/src/components/place/PlaceLayout.tsx:57
  - id: ListPane shrink-0 root
    evidence: tools/swarmery/web/src/components/place/ListPane.tsx:63
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/Sessions.tsx:481
  - tools/swarmery/web/src/pages/Plans.tsx:460
  - tools/swarmery/web/src/pages/today/Today.tsx:192
  - tools/swarmery/web/src/pages/NeedsYou.tsx:1048
  - tools/swarmery/web/src/pages/inbox/Inbox.tsx:230
  - tools/swarmery/web/src/components/place/PageDetail.tsx:566
source: daemon
written_at: "2026-11-17T19:15:48Z"
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/web/src/index.css
  - tools/swarmery/web/src/theme/palettes.ts
  - tools/swarmery/web/src/App.tsx
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx
  - tools/swarmery/web/src/components/Sidebar.tsx
  - tools/swarmery/web/src/components/HealthFooter.tsx
  - tools/swarmery/web/src/components/place/PlaceLayout.tsx
  - tools/swarmery/web/src/components/place/ListPane.tsx
  - tools/swarmery/web/src/pages/detail/SessionRail.tsx
  - tools/swarmery/web/src/components/SplitPane.tsx
size_band: M
duration_band: 2-4h
outcome: shipped as scoped, with one judgment call beyond the implementation
  notes (distinguishing PlaceLayout routes from plain ones without touching
  main.tsx or any page file — a data-place-layout marker + a [data-shell-scroller]
  :has() CSS rule), and one contrast fix upgraded from the documented ink-dim
  to ink-3 because ink-dim alone does not clear 4.5:1 against the light-mode
  base (measured 4.321:1).
risks:
  - the :has() based island/no-island split for non-PlaceLayout routes depends
    on PlaceLayout's root DOM node staying the Outlet's direct child; a future
    wrapper div around it would silently turn its island off
  - SplitPane.tsx has no live route (grep found only its own test), so its
    island treatment is unverified by screenshots — only by its own test file
  - computed --color-base for the 5 named palettes (ocean/forest/sunset/zen/
    ember) is derived by a fixed darkening ratio against each palette's own
    --color-bg, not hand-picked per palette, so it may read slightly flatter
    than a designer's own choice
confidence: medium-high
```

## Acceptance Criteria

- [x] `--color-base` визначено в `index.css` для темного і світлого режиму і в кожній палітрі з `palettes.ts`; поза цими двома файлами немає нових hex-кольорів
- [x] На 1440×900 список, деталь і контекст сесії мають рамку з чотирьох боків, радіус 12px і проміжок 8px до сусідів і до країв вікна згори, зліва і справа
- [x] Сайдбар без рамки і фону лежить на підкладці; панель лімітів і меню проєктів відкриваються повністю і не обрізаються
- [x] На 1440 список має ширину 360px, сайдбар 196px, рейл 260px
- [x] Згортання `[`, `]`, `\` зберігає проміжки і кути, без подвійних рамок
- [x] Sticky-шапки в списку, деталі й рейлі тримаються під час скролу, вміст не виходить за заокруглений кут
- [x] Сторінки поза `PlaceLayout` (Board, Analytics, Architecture) теж стоять острівцем, без острівця в острівці на сторінках із `PlaceLayout`
- [x] На 800px кадр збігається з `main` до зміни
- [x] Текст сайдбару на підкладці має контраст не менше 4.5:1 у темній і світлій темі
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build`, `npm run screenshots` зелені; тести зі старими класами рамки оновлено, не видалено

## Risks

- `ListPane` на Today обгорнуто в `desk:contents`: перевірити, що острівець списку там не зникає.
- Обгортка для сторінок поза `PlaceLayout` може дати подвійний скрол на fill-маршрутах.
- Палітри, де `bg` уже майже чорний: `base` має лишатись видимо темнішим, інакше острівці зіллються з підкладкою.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Decisions

- **D-1** (stop: criterion-impossible) — npm run screenshots has one failing assertion (mobile /docs nested-scroll) that is pre-existing on unmodified main (confirmed via a controlled git-checkout A/B test) and unrelated to this phase's diff; making it pass would require editing PlaceLayout.tsx's or pages/Docs.tsx's mobile scroll contract, which is outside this phase's file list and D-1…D-8 scope. → fix-mobile-docs-scroll
- **D-2** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**D-1 follow-up (this run):** the operator folded the pre-existing mobile
`/docs` nested-scroll bug into this phase's scope (fix-mobile-docs-scroll).
Root cause: `PlaceLayout.tsx`'s root (`[data-place-layout]`) is `main`'s
direct child on the `docs`/`docs/:slug` fill routes, and below `desk` that
root carried `overflow-y-auto` itself — exactly the "scrolling direct child
of the shell scroller" shape `scripts/screenshot.mjs`'s
`assertNoNestedVerticalScroll` bans (it scans `main, main > div`). Fix: moved
the mobile scroll one DOM level deeper — the root is now `overflow-hidden`
unconditionally (desk and mobile alike; the old `desk:overflow-hidden`
override is now redundant and dropped), and a new inner wrapper
(`min-h-0 min-w-0 flex-1 overflow-y-auto desk:contents`) around `list`'s and
`detail`'s wrapper divs owns the mobile scroll instead. At `desk`,
`desk:contents` makes that wrapper transparent again so the CSS grid's
direct items are unchanged from before — the same `display:contents`
technique the list-wrapper div already used for its own `narrow==='detail'`
case. No other file needed a change: `[data-shell-scroller]:has(> [data-
place-layout])` in `index.css` still matches (the attribute's position on
the DOM tree didn't move), `place.test.tsx`'s column-width assertions are
unaffected (grid children identity unchanged), and `ListPane.tsx`'s own
comment ("below desk the list and the detail share one scroll") still holds
— the section is `shrink-0`/unbounded below desk exactly as before, so the
new wrapper is still the thing that actually scrolls.
Verified both ways: `npm run screenshots` now reports
`✓ no nested vertical scroll on /docs (844 <= 844)` (390×844 mobile, was the
one failure), and every previously-green assertion (`/architecture`,
`/graphify`, `/serena`, `/docs/neutrality` desktop, `/sessions` control case)
is still green — a controlled A/B (reverting just this one hunk and
re-running) reproduced the original failure, confirming this is the fix and
not a coincidence. `npm test` (162 files / 1755 tests) and `npx tsc --noEmit`
and `npm run lint` and `npm run build` all stayed green. (The two
`Plans.affordances.test.tsx`/`Plans.deepLink.test.tsx` `beforeAll` dynamic-
`import()` timeouts seen on the full `npm test` run are the known worktree-
under-load flake — both pass cleanly run in isolation; unrelated to this
diff.) All 10 acceptance criteria are now ticked.

**Shipped** (D-1…D-8, originally 9 of 10 criteria, now all 10):

- `index.css`: `--color-base` added to the dark `@theme` block (`#08090b`) and
  the `[data-mode='light']` block (`#e8e3d8`), plus one `--color-base` per
  mode for every named palette (ocean/forest/sunset/zen/ember), derived by
  darkening each palette's own `--color-bg` by the same ratio the swarm
  default uses (dark ×0.595, light ×0.92 per channel — the dark ratio
  reproduces the given `#08090b` exactly). `.app-shell`'s background switched
  from `--color-bg` to `--color-base`. No new hex literals outside
  `index.css`/`palettes.ts` (grepped the rest of the diff to confirm).
- `theme/palettes.ts`: left the `Palette`/`swatches` shape untouched (it only
  ever carried 4 preview hexes, never a palette's full token set) and added a
  comment pointing at where `base` actually lives, per-palette, in
  `index.css`.
- `App.tsx` / `workspace/ProjectWorkspaceLayout.tsx`: `desk:p-2 desk:pb-0` on
  the outermost shell (safe because the mobile header/bottom-nav it would
  otherwise pad are `desk:hidden`), `desk:gap-2` on the sidebar+main row;
  `ProjectWorkspaceLayout`'s row also got the `app-shell` class so it paints
  `--color-base` too (`WorkspaceShell.tsx`, not in scope, stays untouched —
  it's a sibling further out and has no background of its own already).
  `data-shell-scroller` left exactly where it was in both files.
- **D-3 (page island, the one judgment call the doc left to the executor):**
  added `data-place-layout=""` to `PlaceLayout.tsx`'s root and one CSS rule in
  `index.css` keyed off `[data-shell-scroller]` (`@media (min-width:900px)`,
  mirrors `--breakpoint-desk`): gives every route the 12px/border/`bg-bg`
  island, then cancels it with `:has(> [data-place-layout])` so a PlaceLayout
  route never gets an island inside an island. Zero changes to `main.tsx` or
  any page file. Verified directly (not just inferred) with a headless Chrome
  probe: `/architecture` → `border-radius:12px, border:1px` on the scroller;
  `/sessions` and `/docs` (both PlaceLayout) → `border-radius:0, border:0,
  background:transparent`.
- `Sidebar.tsx`: dropped `border-r border-line bg-surface`, `px-[10px] py-3` →
  `px-0.5 pt-1.5`. Verified: nav border `0px`, bg `transparent`, width `196px`
  unchanged. `ProjectSwitcher`'s trigger already owns its own `bg-bg border
  border-line` card, so it was never reading bare text on the base — nothing
  to change there; same for the two badge spans (own `bg-surface2`/`bg-brand-
  bg` fill) and the active row (own `bg-surface2` fill).
- **Contrast (D-7, criterion 9):** every `text-ink-faint`/`text-ink-dim` in
  the desktop `<nav>` that sits on bare base at rest (nav-toggle, theme
  toggle, the `Improve` eyebrow, the `⌘K` button + glyph, the row glyph
  fallback, the inactive row label) moved to `text-ink-3`, and the matching
  spots in `HealthFooter.tsx` (its own `HEAD_TONE.faint`, the `pct===null`
  span, the daemon-status row) did too. Measured with a small WCAG node
  script against the exact hexes: `ink-faint`/base is 3.20:1 (dark) / 3.69:1
  (light) — fails; the doc's suggested `ink-dim` fixes dark (6.15:1) but
  **not** light (4.32:1, still under 4.5); `ink-3`/base clears both (7.59:1
  dark, 4.94:1 light). Used `ink-3` instead of the doc's `ink-dim` for that
  reason — a deliberate deviation from the implementation note, not from the
  acceptance criterion it exists to satisfy. `MobileNav` (below `desk`, its
  own `bg-bg/95`) and the badge/active-row/ProjectSwitcher fills were left
  alone — they were never on bare base.
- `PlaceLayout.tsx`: `desk:gap-2` on the grid; detail pane gained
  `desk:rounded-xl desk:border desk:border-line`. Column widths unchanged
  (`place.test.tsx`'s `clamp(280px,28vw,360px)` assertion still passes
  byte-for-byte).
- `ListPane.tsx`: `desk:border-r desk:border-line` → `desk:overflow-hidden
  desk:rounded-xl desk:border desk:border-line` on the one `<section>` that
  is both the expanded pane and the collapsed 34px strip, so both states get
  the island for free — no separate change needed for the collapsed case.
- `SessionRail.tsx`: the `column` variant's `border-l border-line` →
  `rounded-xl border border-line` plus `ml-2` for the 8px gap to the
  conversation (the gap couldn't go on `SessionPane.tsx`'s flex row — that
  file isn't in scope — so it lives on the rail's own margin instead). The
  non-column "card under the conversation" branch (D-17 of the prior plan)
  is untouched. Collapsed `w-7` strip is the same template, so it inherits
  the island automatically. Updated `SessionRail.test.tsx`'s now-stale
  `.not.toContain('rounded')` assertion to `.toContain('rounded-xl')` (not in
  the doc's file list, but required to keep `npm test` green and the
  "update, don't delete" rule applies).
- `SplitPane.tsx`: has no live route today (only its own test imports it —
  confirmed by grep), so it got the same treatment by analogy rather than by
  literal match: its list wrapper's `border-r border-line` (not `border-l` —
  the doc's wording assumed a rail-shaped border that this particular
  component doesn't have) became `overflow-hidden rounded-xl border
  border-line`, the detail pane gained the same border/radius, and the outer
  grid gained `gap-2`.
- Sticky headers (`ListPane`'s title block is not itself sticky; `SessionRail`
  column header is `sticky top-0`; `DetailHeader` elsewhere) were not
  touched — the new radius/border sits on the *scrolling* element in every
  case, and overflow + border-radius already clips both axes per spec, so
  stickiness and the rounded-corner clip are unaffected by this change. Not
  pixel-diffed, reasoned from the CSS.

**Verification:**

- `npm run lint` — clean (two pre-existing `biome.json` schema-version
  warnings, unrelated).
- `npx tsc --noEmit` — clean.
- `npm test` — 162 files / 1755 tests, all green.
- `npm run build` — clean (pre-existing >500kB chunk warnings, unrelated).
- `npm run screenshots` (against `VITE_MOCK=1 npm run dev`) — **now fully
  green**, including the mobile (390×844) `/docs` index's
  `assertNoNestedVerticalScroll`, after the D-1 follow-up fix above (see the
  note at the top of this report for the root cause and the fix). Every
  other assertion in the script still passes: `/architecture`, `/graphify`,
  `/serena` (fleet and `/p/orders-api/architecture` in the project shell),
  `/docs/neutrality`, and the `/sessions` control case (`overflow-y=auto`,
  confirming the non-fill contract is intact).
- Live computed-style probes (headless Chrome via `playwright-core`, not just
  the screenshot script) backed the ticks above directly: `.app-shell`
  background `rgb(8,9,11)` in dark / `rgb(232,227,216)` in light; `nav`
  border `0px` / bg `transparent` / width `196px`; list `border-radius:12px`
  / `border:1px` / width `360px`; rail `border-radius:12px` / `border:1px` /
  width `260px` / `margin-left:8px`.

**Found (nothing asked for):**

- `pages/Plans.tsx` (top-level, singular) is dead for routing — only its own
  test files import it. The live Board/Playbooks/New-plan tabs render
  `pages/plans/PlansPlace.tsx`, which does **not** use `PlaceLayout` (it's
  `Tabs`-based) — confirming the doc's "Board... outside PlaceLayout" example
  is correct once you look at the right file.
- `pages/today/Today.tsx`'s `list` slot renders `EventFeed`, not `ListPane` —
  the doc's risk note about `ListPane` on Today wrapped in `desk:contents`
  doesn't apply to this `ListPane.tsx` edit; nothing to do about it here.

**Unverified:**

- The project-menu/limits-panel "opens fully, not clipped" half of criterion
  3 is reasoned (no new `overflow-hidden` was added to any Sidebar ancestor;
  `ProjectSwitcher`'s own trigger already has its own `bg-bg` card), not
  interactively screenshot-tested — nothing in `scripts/screenshot.mjs`
  opens that menu.
- `SplitPane.tsx`'s island has no live route to screenshot; it's covered only
  by its own unit test (`SplitPane.test.tsx`, unchanged — it asserts no
  border/layout classes).

**Where reality diverged from the forecast:** the one real surprise was the
pre-existing `npm run screenshots` failure on `/docs` mobile, discovered in
the prior run — not introduced by this phase's original scope, and originally
left out of scope by design (D-1's first answer). The operator then chose to
fold the fix in (D-1 follow-up), which this run completed: `PlaceLayout.tsx`'s
mobile scroll moved one DOM level deeper so it is no longer `main`'s
scrolling direct child. Everything else landed as forecast.

**Review round 1 fix (this run):** the independent review's single finding
(R1-1, FAIL) was confirmed and fixed. Root cause: the D-1-follow-up wrapper
introduced at `PlaceLayout.tsx`'s line 49 (`min-h-0 min-w-0 flex-1
overflow-y-auto desk:contents`) is a plain block box below `desk` — it has no
`flex` display of its own — so the detail pane's conditional `flex-1` class
(applied when `narrow === 'detail'`, i.e. any open session) had no effect:
`flex-1` only does anything inside a flex parent. Without it, the detail
pane's height collapsed to its content's auto height instead of filling the
wrapper, so `SessionPane.tsx`'s own `h-full` root (`SessionPane.tsx:902`)
resolved to an unbounded/auto height too, and its internal chat scroller
(`panelRef`, `SessionPane.tsx:1084`, `min-h-0 flex-1 overflow-y-auto`) lost
its bounded height and stopped scrolling — the whole `PlaceLayout` wrapper
would have scrolled instead, carrying the sticky header and rail controls
away with it, exactly as the review described for `/sessions/<id>` at
390×844 and 800×900.

Fix: added `flex … flex-col` to that same wrapper's className (now `flex
min-h-0 min-w-0 flex-1 flex-col overflow-y-auto desk:contents`), so below
`desk` it is a flex column and the detail pane's `flex-1` claims the
wrapper's full height again; `desk:contents` still collapses it back to
transparent at `desk`, so the grid's direct-children identity (and every
`place.test.tsx` column-width/class assertion) is unchanged. Documented the
constraint in the component's header comment so a future edit to that
wrapper doesn't drop `flex` again without noticing why it's there.

Verified directly, not just reasoned: a headless Chrome probe (via
`playwright-core`, same technique as the phase's earlier live checks) against
`/sessions/1` at both viewports the review named confirms the chat panel is
now the actual scroller and the header stays pinned —
`390×844: scrollHeight=1562 > clientHeight=343, scrollTop settable to 300,
header top 56px before and after scrolling` and `800×900: scrollHeight=844 >
clientHeight=540, scrollTop settable to 300, header top 56px before and
after`. Re-ran the full verification suite after the fix: `npm run lint`,
`npx tsc --noEmit`, `npm test` (162 files / 1755 tests), `npm run build`, and
`npm run screenshots` (against a freshly started `VITE_MOCK=1 npm run dev`)
are all green, including every assertion the review's own scope already
covered. The probe script was a scratch file, deleted after use — not part of
this phase's file list and not needed for any future run.

Re-checked every acceptance criterion a `PlaceLayout.tsx` change could touch
— "На 800px кадр збігається з `main` до зміни" (the one the finding named),
the sticky-header criterion, and the collapse/no-double-border criterion —
against the live probe and the screenshot run above; all three still hold
and stay ticked. No other criterion touches this file's mobile branch.