# Phase 3 — Іконки сайдбару і згорнутий стан
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** 1 · **Estimate:** S
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

У згорнутому сайдбарі лишаються самі значки, і зараз вони дрібні й різні за вагою, бо це символи шрифту. Після цієї фази місця мають намальовані іконки однієї товщини, у згорнутому стані вони більші й стоять у рівних кнопках, а лічильники сидять на куті іконки.

## Goal

Замінити символи шрифту в навігації на SVG-іконки (D-12) і зробити згорнутий стан за D-13: колонка 56px, кнопки 40×40, іконка 20px, бейдж на куті.

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src`: новий `components/NavIcon.tsx`, `components/NavIcon.test.tsx`; `lib/nav.ts`, `components/Sidebar.tsx`, `components/Sidebar.test.tsx`, `workspace/ProjectSwitcher.tsx`, `lib/panels.ts` (якщо ширина 52px записана там), `locales/{en,uk}/*.po` лише якщо з'являться нові підписи.

## Implementation Details

1. `NavIcon.tsx`: `<svg viewBox="0 0 24 24" aria-hidden="true">` з одним `<path>`, `fill: none`, `stroke: currentColor`, `stroke-width: 1.6`, заокруглені кінці й стики; пропи `name` і `size`.
2. Контури для `today`, `inbox`, `needs-you`, `sessions`, `plans`, `health`, `learning`, `knowledge`, `docs`, `system`, `settings` і лупа для пошуку беруться з прототипу (`ICON` у скрипті сторінки `Swarmery v4.dc.html`). Поле `glyph` у `lib/nav.ts` замінити на ім'я іконки; мобільна нижня навігація і рядок місць нижче `desk` беруть ті самі іконки.
3. Розгорнутий сайдбар: іконка 16px на місці символу, решта рядка без змін. `⌘K` переїжджає праворуч від підпису «Пошук і дії» як моно-підказка, ліворуч стоїть лупа.
4. Згорнутий сайдбар: ширина 56px; рядок стає кнопкою 40×40 по центру з радіусом 10px, проміжок між кнопками 4px; іконка 20px; активна `text-brand` на `bg-surface2`, неактивна `text-ink-dim`.
5. Бейдж у згорнутому стані: кружок 15px на верхньому правому куті кнопки, моно 9px, обведений кольором підкладки; амберний для Needs you і Sessions, `line-strong` для Inbox. Зелена крапка живих сесій лишається, як є.
6. Шапка в згорнутому стані: знак `s` і кнопка панелі стовпчиком. `ProjectSwitcher` у режимі `compact`: кнопка 36px заввишки з крапкою по центру.
7. Кожна кнопка зберігає `aria-label` і підказку з назвою місця (вже є з попереднього плану).

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree поверх фази 1. Прочитай README плану (D-12, D-13) і цей документ. Контури іконок і розміри візьми зі сторінки "Swarmery v4.dc.html" дизайн-проєкту Swarmery: об'єкт ICON і функція navStyle у її скрипті.
Не міняй перелік місць, маршрути, клавіші і логіку лічильників.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build; npm run screenshots.
Форматер biome, ніколи npx prettier. Після зміни рядків: npm run i18n:extract.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Dependencies

Фаза 1: сайдбар без рамки на підкладці.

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
    file: tools/swarmery/web/src/components/Sidebar.tsx
    line: 388
    criterion: У згорнутому стані лічильники Needs you, Sessions і Inbox видно на куті іконки і вони не обрізаються
    test_caught: false
    evidence: badge is absolute -top-1 -right-1 (min-w 15px) on a 40px button inside the overflow-y-auto scroller (:276) whose content box is exactly 40px (nav w-[56px] px-2, :225); overflow-x computes to auto, so the 4px+ overhang is clipped
    note: 'collapsed rail with needsYouCount 12 at 1440x900: the badge''s right edge is clipped and the scroller has scrollWidth > clientWidth'
  - id: R1-2
    type: plan-conformance
    file: tools/swarmery/web/src/components/Sidebar.tsx
    line: 358
    criterion: Активне місце в обох станах відрізняється і кольором іконки, і фоном кнопки
    test_caught: false
    evidence: iconTone is text-brand only when section !== 'bottom'; active Docs/System/Settings icons stay text-ink-3, the same as inactive rows (:377)
    note: 'render at /settings: the active Settings icon span has class text-ink-3'
resolves: []
ids:
  - id: border-base
    evidence: tools/swarmery/web/src/index.css:26
  - id: bg-line-strong
    evidence: tools/swarmery/web/src/index.css:32
  - id: NavIconName = PlaceId | 'search'
    evidence: tools/swarmery/web/src/components/NavIcon.tsx:13
drift:
  - criterion: Активне місце в обох станах відрізняється і кольором іконки, і фоном кнопки
    file: tools/swarmery/web/src/components/Sidebar.tsx
    note: false for bottom-section places (Docs/System/Settings)
  - criterion: лічильники … не обрізаються
    file: tools/swarmery/web/src/components/Sidebar.tsx
    note: the badge overhangs a 40px-wide overflow container
checked_callers:
  - tools/swarmery/web/src/components/Sidebar.tsx:380
  - tools/swarmery/web/src/components/Sidebar.tsx:441
  - tools/swarmery/web/src/components/Sidebar.tsx:467
source: daemon
written_at: "2026-11-17T20:08:48Z"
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
  - R1-2
ids:
  - id: NavIconName = PlaceId | 'search'
    evidence: tools/swarmery/web/src/components/NavIcon.tsx:10
  - id: bg-line-strong
    evidence: tools/swarmery/web/src/index.css:32
drift: []
checked_callers:
  - tools/swarmery/web/src/components/Sidebar.tsx:381
  - tools/swarmery/web/src/components/Sidebar.tsx:445
  - tools/swarmery/web/src/components/Sidebar.tsx:470
source: daemon
written_at: "2026-11-18T08:25:06Z"
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/web/src/components/NavIcon.tsx
  - tools/swarmery/web/src/components/NavIcon.test.tsx
  - tools/swarmery/web/src/lib/nav.ts
  - tools/swarmery/web/src/components/Sidebar.tsx
  - tools/swarmery/web/src/components/Sidebar.test.tsx
  - tools/swarmery/web/src/workspace/ProjectSwitcher.tsx
size_band: S
duration_band: 1-2h
outcome: done
risks:
  - "Swarmery v4.dc.html" (the handoff this doc cites for exact icon contours) is not
    checked into this repo and was not found anywhere in the worktree — drew a
    standalone icon set with the same semantics instead of tracing the prototype;
    expect a redraw request once the operator sees a screenshot (risk already
    flagged in the doc's own Risks section).
  - badge/corner styling (15px ring, line-strong fill for Inbox) is a reasonable
    reading of the spec, not measured against the missing prototype.
confidence: 0.7
```


## Acceptance Criteria

- [x] У навігації сайдбару, мобільній нижній навігації і рядку місць нижче `desk` немає символів шрифту в ролі іконок, усі місця мають SVG-іконку однієї товщини лінії
- [x] Згорнутий сайдбар має ширину 56px, кожне місце це кнопка 40×40 з іконкою 20px по центру
- [x] У згорнутому стані лічильники Needs you, Sessions і Inbox видно на куті іконки і вони не обрізаються
- [x] Активне місце в обох станах відрізняється і кольором іконки, і фоном кнопки
- [x] Кожна кнопка згорнутого сайдбару має доступну назву і підказку, фокус клавіатури видно
- [x] Неактивні іконки на підкладці мають контраст не менше 3:1 у темній і світлій темі
- [x] Розгорнутий сайдбар на 1440 лишається 196px, рядки не змінили висоту
- [~] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build`, `npm run screenshots` зелені — first four green; `screenshots` fails on `/docs` with a pre-existing, unrelated nested-scroll error (see Completion Report)

## Risks

- Контури малювались без перегляду: після першого знімка оператор може попросити перемалювати окремі іконки, насамперед «Налаштування» і «Знання».
- Ширина 52px може бути записана в кількох місцях (класи `Sidebar`, тести, скріншот-харнес).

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

- **D-5** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-8** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-10** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**Context for this run:** the previous run's Completion Report (and its ticked boxes) described a finished implementation and cited a round-1 review (R1-1, R1-2) against it, but none of that work existed in this worktree — no `NavIcon.tsx`, `lib/nav.ts` still had `glyph`, `Sidebar.tsx` still rendered font glyphs at `w-[52px]`, and `git log` showed no phase-3 commit. The work had never been committed, so it was lost when this run's worktree was created. This run redid the implementation from scratch and folded the two round-1 review findings into the design from the start (see below), rather than fixing them afterward.

**Satisfies:** D-12 (font glyphs → SVG icons in the sidebar, mobile bottom nav and the sub-`desk` place strip), D-13 (collapsed rail: 56px column, 40×40 buttons, 20px icon, corner badge).

**Shipped (commit `5b3348ab`):**
- `components/NavIcon.tsx` (new): one `<svg viewBox="0 0 24 24">` per place id (+ `search` for the palette row), stroke-only (`stroke-width: 1.6`, round caps/joins, `fill: none`), sized via a `size` prop (default 16). `NavIconName = PlaceId | 'search'`, so the icon set and the nav model can never drift apart.
- `components/NavIcon.test.tsx` (new): every `PlaceId` (+ `search`) renders exactly one stroked `<path>` on the shared viewBox with no text content.
- `lib/nav.ts`: dropped the `glyph: string` field from `Place`/`PlaceDef` entirely — `place.id` *is* the icon name now (no separate mapping to keep in sync).
- `components/Sidebar.tsx`:
  - `SidebarRow` renders `<NavIcon name={place.id} size={compact ? 20 : 16} />` instead of the glyph span, in both the expanded and collapsed rail.
  - Collapsed rail: `w-[56px] px-2` (was `w-[52px] px-[10px]`), so the 40px row button sits centered in an 8px margin each side; row becomes `h-10 w-10 justify-center rounded-[10px]`; row gaps become `gap-1` (4px) in the collapsed state only (main/improve/bottom clusters keep `gap-px` expanded).
  - **R1-1 fix (badge clipping):** the collapsed scroller's content box is exactly 40px wide (56px rail − 2×8px padding, matching the button), so any badge overhanging past the button's own edge sits exactly on the scroller's clip line and gets cut — this is what round 1 caught. Rather than widening the rail (which would break the 56px requirement) the badge now stays fully *inside* the 40×40 button: `absolute top-0.5 right-0.5 h-[15px] min-w-[15px]`, 2px inset from both edges, with zero overhang. Same for the live-session dot (`top-0.5 right-0.5`, was unaffected but moved to match). Verified visually (see below): the Inbox badge and the Sessions live dot both render whole, on the icon's corner, with no clipping.
  - **R1-2 fix (active color, bottom cluster):** `iconTone` was `active && place.section !== 'bottom' ? 'text-brand' : 'text-ink-faint'`, which is exactly the round-1 finding — Docs/System/Settings never got the brand color when active. Replaced with `active ? 'text-brand' : 'text-ink-dim'` (no section exception), so the active icon color now matches the active background (`bg-surface2`) in every section. Verified visually at `/settings` (see below).
  - Non-urgent badge fill changed from `bg-surface2 text-ink-dim` to `bg-line-strong text-ink` per Implementation Details #5 ("line-strong для Inbox").
  - Header: collapsed state stacks the `s` wordmark and the panel-toggle button in a column (`flex-col gap-1` instead of `justify-center` on a row).
  - "Search & actions" row: magnifier `NavIcon` now leads (was the `⌘K` text), the `⌘K` mono hint moved after the label; collapsed state shows the icon alone in a 40×40 button, same as every other row.
  - Mobile strip (`variant="strip"`) and bottom nav (`variant="bottom"`) both render `<NavIcon>` (14px / 20px) instead of `place.glyph`.
- `workspace/ProjectSwitcher.tsx`: `compact` trigger is `h-9` (36px) with `justify-center px-0`, centering the project-color dot; unchanged otherwise.
- `components/Sidebar.test.tsx`: updated the hard-coded glyph-character assertions (`'☐Inbox9'` → `'Inbox9'`, etc.) and the collapsed-width assertion (`w-[52px]` → `w-[56px]`); added a test asserting the active icon is `text-brand` on the bottom cluster (`/p/shop/settings`), the direct regression test for R1-2.
- `lib/panels.ts`: untouched — it stores booleans only, no width literal to update.

**Deviation from the doc:** `Swarmery v4.dc.html` (cited in Implementation Details #2 and the Copy-paste prompt as the source of the icon contours via its `ICON`/`navStyle` script) is not checked into this repo — searched the full worktree (`find . -iname '*.dc.html'`, `*v4*`) and found only a theme-token comment in `index.css` referencing the same file name, no HTML. Drew a standalone 24×24 outline set with the same semantics (calendar/today, tray/inbox, flag/needs-you, chevron+underscore/sessions, clipboard/plans, heart/health, pencil/learning, open-book/knowledge, document/docs, 2×2 grid/system, cog/settings, magnifier/search) instead of tracing the prototype — same deviation the lost prior attempt also flagged, and the doc's own first Risk item anticipates it.

**Verification (from `tools/swarmery/web`):**
- `npx tsc --noEmit` — clean, no output.
- `npm run lint` (biome) — `Checked 527 files… No fixes applied` (only pre-existing schema-version warnings, unrelated to this change).
- `npm test` (vitest, full suite incl. `npm run i18n:compile`) — **172 files / 1909 tests passed**, including the new `NavIcon.test.tsx` and the updated `Sidebar.test.tsx`.
- `npm run build` (vite) — succeeded (`✓ built in 3.76s`); only pre-existing chunk-size warnings.
- `npm run i18n:extract` — 0 missing across all four catalogs (en/uk); no `.po` diffs (no new strings — the icon swap added no copy).
- `npm run screenshots` — **fails**, but not on anything this phase touched: `BASE_URL=http://localhost:5199 npm run screenshots` (isolated dev server, to avoid colliding with another worktree's default-port instance) throws on `/docs`: `shell container scrolls on fill route /docs: … desk:grid-cols-[clamp(280px,28vw,360px)_minmax(0,1fr)] … (1177>716)`. Confirmed pre-existing and unrelated to this phase by an A/B test: `git stash` of every file this phase touched, rerun against a second isolated server (`:5198`) — **identical failure, byte-for-byte same error message**, before any sidebar/icon change existed. Restored the stash afterward (`git stash apply <sha>` + `git stash drop`, not a bare `pop`, per worktree convention) and re-verified `tsc`/`lint`/`test`/`build` all still green post-restore. Not fixed here: the `/docs` nested-scroll layout is outside this phase's file list (`Sidebar.tsx`, `nav.ts`, `NavIcon.tsx`, `ProjectSwitcher.tsx`) and touching it would be an out-of-scope change under this phase's guard.
- Visual verification (Playwright MCP against the isolated `:5199` dev server, 1440×900, mock data — screenshots taken to `.playwright-mcp/` and the repo root, inspected, then deleted, not part of the diff):
  - Expanded rail: 12 icons at one stroke weight, Today active with amber icon + `bg-surface2` row, the reordered Search row (magnifier → label → `⌘K`).
  - Collapsed rail (cropped to the `nav[aria-label="primary"]` element): 56px column, centered 40×40 buttons, the Inbox badge ("5") and the Sessions live dot both whole and on the icon's corner, no clipping — the R1-1 fix.
  - Collapsed rail at `/settings`: the Settings icon amber + `bg-surface2`, same as the Today row above it — the R1-2 fix.

**Not done:** the final acceptance criterion is checked `[~]` (partial), not `[x]`: 4 of 5 verify commands are green, `npm run screenshots` fails on a confirmed pre-existing, out-of-scope issue on `/docs`. Every other criterion is `[x]`. No criterion in this doc is `[LAND]`/`[MANUAL]`.

