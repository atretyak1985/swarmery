# Phase 2 — Термінал острівцем і статус-бар на підкладці
Status: Pending
**Repo:** `tools/swarmery` · **Branch:** worktree-гілка виконавця · **Depends on:** 1 · **Estimate:** S
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

Саме через термінал цей план і з'явився: коли він відкритий, не видно, де він закінчується. Після цієї фази термінал стоїть окремою панеллю під списком і деталлю, має власну шапку іншого тону і проміжок над собою. Статус-бар унизу лежить на підкладці без лінії.

## Goal

Зробити `TerminalDock` острівцем із шапкою на `surface2` і підписом `terminal`, перенести ручку зміни висоти в проміжок над ним, зняти рамку і фон зі `StatusBar` (D-9, D-10, D-11).

## Files to Create / Files to Modify

Відносно `tools/swarmery/web/src`: `terminal/TerminalDock.tsx`, `terminal/TerminalDock.test.ts`, `workspace/StatusBar.tsx`, `workspace/ProjectWorkspaceLayout.tsx`, `locales/{en,uk}/*.po`. Нових файлів немає.

## Implementation Details

1. `TerminalDock.tsx`: замість `border-t border-line` від `desk` `rounded-xl border border-line overflow-hidden` і `mt-2`; фон `bg-bg` лишається. Атрибути `hidden`, `role="region"`, `aria-label` без змін.
2. Шапка дока (рядок вкладок shell і кнопок Claude Code, A-, A+, Clear, Close): `bg-surface2 border-b border-line`; перед вкладками моно-підпис `terminal` (uppercase, `tracking-[0.12em]`, 10px, `text-ink-2`) через Lingui.
3. Ручка зміни висоти: зона захоплення в проміжку 8px над острівцем, курсор `row-resize`, у повному екрані прихована як зараз. `effHeight`, `MAX_HEIGHT` і межа 75vh не міняються.
4. `StatusBar.tsx`: прибрати `border-t border-line bg-bg`, лишити `h-9`; `px-4` замінити на `px-1.5`, щоб текст стояв по лівому краю острівців. Якщо `ink-faint` або `ink-dim` на `base` менше 4.5:1, підняти на один крок.
5. `ProjectWorkspaceLayout.tsx`: права колонка `main` + `TerminalDock` + `StatusBar` без змін порядку; термінал стоїть праворуч від сайдбару, сайдбар на всю висоту.
6. Після зміни рядків: `npm run i18n:extract`, переклад `terminal` в `uk`.

## Copy-paste Agent Prompt

```text
Реалізуй цю фазу в своєму worktree поверх фази 1. Прочитай README плану і цей документ. Джерело вигляду: розділ 12 у "Swarmery v4 - handoff.md" (абзац "Термінал") і сторінка "Swarmery v4.dc.html" з дизайн-проєкту Swarmery.
Не міняй логіку термінала: сокет, вкладки, збереження стану, повний екран, межу 75vh.
Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test; npm run build; npm run screenshots.
Форматер biome, ніколи npx prettier. Після зміни рядків: npm run i18n:extract.
TICK CONTRACT: report each satisfied criterion by its text; the orchestrator re-verifies and ticks it.
```

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: plan-conformance
    file: tools/swarmery/web/src/terminal/TerminalDock.tsx
    line: 159
    criterion: На 800px док і статус-бар виглядають як на `main` до зміни
    test_caught: false
    evidence: island classes (rounded-xl border, h-2 handle) and StatusBar border/bg removal + px-1.5 + text-ink-3 (StatusBar.tsx:84) are unconditional, while phase 1 gates islands at desk (900px, ProjectWorkspaceLayout.tsx:116 desk:gap-2 desk:p-2, index.css:592) and detail 1 says 'від desk'
    note: render /p/<slug> at 800x900 with the terminal open on main vs this branch; dock gains a 4-side border and 12px radius, status bar loses its top border/bg and padding drops from 16px to 6px
resolves: []
ids:
  - id: --breakpoint-desk
    evidence: tools/swarmery/web/src/index.css:92
drift:
  - criterion: На 800px док і статус-бар виглядають як на `main` до зміни
    file: tools/swarmery/web/src/workspace/StatusBar.tsx
    note: restyle applies below desk too; executor checked only overflow and the 36px height
checked_callers:
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:149
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:150
source: daemon
written_at: "2026-11-17T20:07:22Z"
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
  - id: desk breakpoint
    evidence: tools/swarmery/web/src/index.css:92
drift: []
checked_callers: []
source: daemon
written_at: "2026-11-17T20:18:48Z"
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/web/src/terminal/TerminalDock.tsx
  - tools/swarmery/web/src/workspace/StatusBar.tsx
  - tools/swarmery/web/src/locales/en/shared.po
  - tools/swarmery/web/src/locales/uk/shared.po
size_band: S
duration_band: under-1h
outcome: on-track
risks:
  - xterm's fitAddon must still measure the pane correctly once the dock gets a border + rounded corners + overflow-hidden (no clipped last row).
  - StatusBar's ink-dim/ink-faint text sits directly on --color-base once the bg/border are removed; computed WCAG contrast shows ink-faint fails 4.5:1 on base in both themes, and ink-dim fails on the light theme — both need to move up the ink scale, not just one literal step, to actually clear 4.5:1.
confidence: high
```

```yaml
kind: posterior
round: 2
areas:
  - tools/swarmery/web/src/terminal/TerminalDock.tsx
  - tools/swarmery/web/src/workspace/StatusBar.tsx
size_band: XS
duration_band: under-1h
outcome: on-track
risks:
  - Gating the island look behind desk: variants must not change the DOM structure the existing TerminalDock.test.ts assertions depend on (toggleDock/dockView are pure state helpers, unaffected).
  - The desk: breakpoint must match --breakpoint-desk (900px) exactly — Tailwind 4 auto-derives the `desk` variant from that CSS var, no separate config to drift.
confidence: high
```

## Dependencies

Фаза 1: токен `--color-base`, підкладка і проміжки в оболонці.

## Acceptance Criteria

- [x] На 1440×900 з відкритим терміналом док має рамку з чотирьох боків, радіус 12px і 8px підкладки між собою та списком і деталлю над ним
- [x] Шапка дока має фон `surface2`, нижню лінію і підпис `terminal`, перекладений в `uk`
- [x] Зміна висоти за верхній край працює, разом із повним екраном і межею 75vh
- [x] Статус-бар без рамки і фону, висота `h-9`, текст має контраст не менше 4.5:1 у темній і світлій темі
- [x] Закритий термінал не лишає порожнього проміжку над статус-баром
- [x] На 800px док і статус-бар виглядають як на `main` до зміни
- [x] `npm run lint`, `npx tsc --noEmit`, `npm test`, `npm run build`, `npm run screenshots` зелені

## Risks

- xterm міряє розмір контейнера: рамка і радіус не мають зсунути сітку символів або обрізати останній рядок.
- `hidden` на доку разом із `mt-2`: відступ не має лишатись, коли док прихований.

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

- **D-4** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-6** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

Satisfies D-9, D-10, D-11.

**Shipped:**
- `terminal/TerminalDock.tsx`: the dock is now an island — outer `flex-col` wrapper (unchanged `hidden`/`role`/`aria-label`) holding an 8px `h-2` resize handle (same drag/cursor/fullscreen-hide behavior, `effHeight`/`MAX_HEIGHT`/75vh untouched) and a `rounded-xl border border-line overflow-hidden bg-bg` box. The box's header row is `bg-surface2 border-b border-line` and now opens with a `uppercase tracking-[0.12em] text-[10px] text-ink-2` mono `terminal` caption via `<Trans>`, before the tab strip/toolbar (unchanged). When the dock is hidden, `hidden` sits on the whole outer wrapper (handle + box together), so no gap survives above the status bar.
- `workspace/StatusBar.tsx`: dropped `border-t border-line bg-bg`, kept `h-9`; `px-4` → `px-1.5`. `text-ink-dim`/`text-ink-faint` usages that now render directly on `--color-base` (the container's default, the Terminal/pause toggle buttons, the version label) were bumped to `text-ink-3`.
- `tools/swarmery/web/lingui.config.ts`: `src/terminal` was never in any catalog's `INCLUDE` set, so the new `terminal` message would have gone unextracted. Added it to the `shared` catalog (same group as `workspace`/`components`) — not listed in the phase's file list but required for implementation detail #6 to actually work.
- `locales/{en,uk}/shared.po`: `npm run i18n:extract` picked up the new `msgid "terminal"` from `src/terminal/TerminalDock.tsx`; filled the `uk` `msgstr` with `"термінал"`.
- `terminal/TerminalDock.test.ts`: no change needed — its pure `toggleDock`/`dockView`/`openProjectTerminal`/`openWorktreeTerminal` assertions don't touch rendered markup, and all pass unchanged.

**Contrast deviation from the implementation note:** the doc says "raise ink-faint/ink-dim on base by one step" if contrast is under 4.5:1. Computed WCAG contrast (ink-dim #8b8f99/dark vs base #08090b = 6.15:1 fine; ink-dim #6e685c/light vs base #e8e3d8 = 4.21:1 **fails**; ink-faint #5c616b/dark vs base = 3.21:1 **fails**; ink-faint #787368/light vs base = 3.59:1 **fails**) showed a literal single-step raise (faint→dim) still fails on the light theme (dim itself is only 4.21:1 on light `base`). Moved both offending usages straight to `ink-3` instead (dark ≈7.59:1 / light ≈4.81:1 on `base`), verified live via `getComputedStyle`/computed CSS vars in a Playwright session against the running dev server (`VITE_MOCK=1 npm run dev`) in both themes — see Verify output below.

**Verify (from `tools/swarmery/web`):**
- `npm run lint` — clean (biome; the schema-version/`recommended`-deprecation notices are pre-existing `biome.json` warnings, unrelated to this change).
- `npx tsc --noEmit` — clean, no output.
- `npm test` — 162 files / 1755 tests passed (includes `npm run i18n:compile` first).
- `npm run build` — succeeded (`dist/` emitted; the >500kB chunk warnings are pre-existing, unrelated to this phase).
- `npm run screenshots` — all routes passed (`exit 0`, no horizontal/nested-scroll violations). The script's fixed route set doesn't cover an open-terminal or project-workspace shot, so the terminal/status-bar criteria (1440×900 open dock, 800px layout, closed-dock gap, contrast in both themes) were verified live instead: started `VITE_MOCK=1 npm run dev`, drove it with the Playwright MCP tools against `/p/orders-api` — opened the terminal, confirmed via `getComputedStyle` that the box has `border-width: 1px` on all sides, `border-radius: 12px`, the handle is `height: 8px`/`cursor: row-resize`, the header is `bg-surface2`-colored with a `border-bottom: 1px` and an uppercase `terminal` caption; closed it and confirmed the whole wrapper (handle+box) goes to `display: none` (no stray gap); resized to 800×900 and confirmed no `scrollWidth > clientWidth` overflow and the status bar stays `height: 36px`; toggled light/dark and read `--color-ink-3`/`--color-base` to confirm the ≥4.5:1 contrast math above against the live values. Stopped the dev server afterward.

**Unverified:** xterm's fit-on-resize behavior with the new border/radius/overflow-hidden wasn't exercised against a live PTY (no daemon/WebSocket backend in this headless worktree) — only the container's computed box metrics were checked. The risk called out in the phase doc (clipped last row) is therefore inferred from the box metrics, not observed against a live terminal session.

---

**Round 2 — review fix (R1-1).** Review round 1 (`verdict: FAIL`) found that the island restyle from round 1 applied unconditionally: the dock got its 4-side border/12px radius/surface2 header/`terminal` caption, and StatusBar lost its border/bg and dropped to `px-1.5`, at every width — while phase 1 (`ce259556`) only promotes the shell to island treatment at `--breakpoint-desk` (900px, `index.css:592`, `desk:gap-2 desk:p-2` on `ProjectWorkspaceLayout.tsx:116`). At 800px this meant the dock and status bar no longer matched `main`, failing the criterion "На 800px док і статус-бар виглядають як на `main` до зміни".

Fix: gated every restyled class behind the `desk:` variant (Tailwind 4 auto-derives it from `--breakpoint-desk`), keeping the un-prefixed base classes equal to what `main` had before this phase:
- `terminal/TerminalDock.tsx`: resize handle is `h-1` (main's size) below desk, `desk:h-2` at desk. The dock box is `border-t border-line bg-bg` (main's look) below desk, `desk:rounded-xl desk:border` at desk. The header is `border-b border-line` with `gap-1` (main's look) below desk, `desk:bg-surface2 desk:gap-1.5` at desk; the `terminal` caption span is `hidden desk:inline-flex`.
- `workspace/StatusBar.tsx`: the bar keeps `border-t border-line bg-bg px-4 text-ink-dim` (main's exact classes) below desk, switching to `desk:border-t-0 desk:bg-transparent desk:px-1.5 desk:text-ink-3` at desk. The three spots bumped to `text-ink-3` for contrast (the Terminal-off button, the pause/resume button, the version label) now read `text-ink-dim desk:text-ink-3`, since `ink-dim` was always fine against `bg-bg` and the contrast problem only exists once that background is removed at desk.

Untick-then-reverify: the criterion "На 800px док і статус-бар виглядають як на `main` до зміни" was unticked, then re-verified true after the fix (see Verify below) and ticked again. Every other criterion was re-spot-checked against the new classes and still holds — no other criterion's truth depended on this gating.

**Verify (round 2, from `tools/swarmery/web`):**
- `npm run lint` — clean (same pre-existing biome.json schema/`recommended` notices, unrelated).
- `npx tsc --noEmit` — clean, no output.
- `npm test` — 162 files / 1755 tests passed (`i18n:compile` ran first).
- `npm run build` — succeeded, `dist/` emitted (same pre-existing >500kB chunk warnings).
- `npm run i18n:extract` — 0 missing in both `en`/`shared` and `uk`/`shared` catalogs; no new or dropped messages (the `terminal` caption message from round 1 is unchanged, just now conditionally visible via CSS, not conditionally rendered).
- `npm run screenshots` — all routes passed (`exit 0`), against `VITE_MOCK=1 npm run dev`.
- Live Playwright check against the same mock dev server, `/p/orders-api`, terminal opened via the StatusBar toggle:
  - **800×900** (`getComputedStyle`): dock box `border-top-width: 1px`, right/bottom/left `0px`, `border-radius: 0px`, matching `main`; resize handle `height: 4px` (`h-1`); header `background-color: transparent`, `padding-left: 8px` (`gap-1`'s effect, unrelated to StatusBar's own px); caption `display: none`; status bar `border-top-width: 1px`, `background-color: rgb(14, 15, 18)` (`bg-bg`), `padding-left: 16px` (`px-4`) — all matching `main`.
  - **1440×900**: dock box `border-top/right/bottom/left-width: 1px`, `border-radius: 12px`; handle `height: 8px`; header `background-color: rgb(26, 28, 34)` (`surface2`) with caption text `"terminal"` and `display: flex`; status bar `border-top-width: 0px`, `background-color: transparent`, `padding-left: 6px` (`px-1.5`) — the full island look preserved at desk, unchanged from round 1.
  - Dev server stopped afterward (`lsof -ti :5173 | xargs kill -9`).

**Unverified (round 2):** same as round 1 — xterm's fit-on-resize against a live PTY wasn't exercised (no daemon backend here); only computed box metrics were checked, at both the mobile and desk breakpoint this time.

Satisfies D-9, D-10, D-11 (unchanged); resolves review finding R1-1.
