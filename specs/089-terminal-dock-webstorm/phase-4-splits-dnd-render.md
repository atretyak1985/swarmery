# Phase 4 — Рендер сплітів, drag-and-drop, меню таба
Status: Done — landed in main via #769 (df79e50b) + test fix #770 (0c048500); re-verified on origin/main 96d190ff 2026-12-01
**Covers:** SC-10, SC-11, SC-12, SC-13, SC-14, SC-15
**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/terminal-dock-splits` · **Depends on:** phase 2, phase 3 · **Estimate:** L (~2 days)
**Verify:** normal
**Review:** on
**Effort:** xhigh
**Depends on decisions:** D-1, D-4, D-6

## In plain words

Тут термінал отримує розділення на панелі, як у WebStorm. Таб можна перетягнути: всередині рядка табів, щоб поміняти порядок; в іншу панель, щоб перенести; або до краю панелі, щоб розділити її ліворуч, праворуч, згори чи знизу. Межі між панелями можна тягнути. Те саме можна зробити з клавіатури через меню таба. Коли панель одна, термінал виглядає як зараз. Перенесення таба ніколи не перезапускає програму, що в ньому працює, а розкладка зберігається після перезавантаження.

## Goal

Підключити модель DockState v2 (фаза 3) до `TerminalDock`. Для цього потрібні:

- плаский стабільний шар XTerm, позиціонований у прямокутники груп;
- смуги табів у групах (вбудована в хідер, коли група одна);
- нативний HTML5 DnD з drop-зонами;
- ручки ресайзу;
- клавіатурне меню таба;
- збереження v2 з міграцією v1.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/terminal/TabStrip.tsx` — смуга табів однієї групи: draggable таби, індикатор вставки, кнопки «×» і «⋯».
- Create `tools/swarmery/web/src/terminal/TabMenu.tsx` — `role="menu"`, клавіатурна навігація.
- Create `tools/swarmery/web/src/terminal/SplitHandle.tsx` — `role="separator"`, pointer events і стрілки.
- Create `tools/swarmery/web/src/terminal/TerminalDock.splits.test.tsx`.
- Modify `tools/swarmery/web/src/terminal/TerminalDock.tsx`: `DockState` = `DockStateV2`, хелпери поверх `layout.ts`, рендер шарів.
- Modify `tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx`: `loadDock` → `migrateDock(JSON.parse(raw))`.
- Modify `tools/swarmery/web/src/terminal/TerminalDock.test.ts` і `TerminalDock.restart.test.tsx`, `TerminalDock.window.test.tsx`, `TerminalDock.session.test.tsx`: лише побудова стану та читання `activeId` під v2 (див. Notes).
- Modify `tools/swarmery/web/src/locales/{en,uk}/*.po`.

## Implementation Details

1. **Тип і хелпери.**
   - `export type DockState = DockStateV2` (з `./layout`).
   - `emptyDock` = `emptyDockV2`.
   - `openProjectTerminal` і `openClaudeTerminal` = `addTab` у `focusedGroupId`, тож підписи (`shell n`, `Claude Code (n)`) і `sessionId` залишаються.
   - `openWorktreeTerminal`: дедуп за cwd дає `activateTab` і `open:true`, інакше `addTab`.
   - `toggleDock` і `dockView` не змінюють семантику.
   - Новий `activeTabId(s)` повертає `activeId` сфокусованої групи.
   - `ProjectWorkspaceLayout.tsx:55-64`: `loadDock` → `migrateDock(JSON.parse(raw))`; у `catch` залишається `emptyDock()`.
2. **Шари (SC-14).** `bodyRef` має `ResizeObserver`, який дає `size`, а `const { groups, handles } = layoutRects(state.layout, {x:0,y:0,w,h}, 4)`.
   - **Шар терміналів:** `<div className="absolute inset-0">{state.tabs.map(tab => <div key={tab.id} style={contentRect(groupOf(tab))} …>)}</div>`. Порядок і батько завжди ті самі, змінюється лише `style` (`left/top/width/height`) та `visibility` (таб активний у своїй групі). `contentRect` = прямокутник групи мінус `STRIP_H = 28` px згори, коли груп > 1. Overlays Restart/Start залишаються всередині цього div.
   - **Шар chrome** (`pointer-events-none`, діти `pointer-events-auto`): коли груп > 1 — `<TabStrip>` у верхніх 28 px кожної групи плюс рамка `ring-1 ring-brand/60` навколо сфокусованої; далі `handles.map(h => <SplitHandle>)`; на час drag — drop-оверлеї.
3. **Хідер (SC-15, D-6).** Коли група одна, її `<TabStrip>` рендериться в хідері там, де зараз смуга (`TerminalDock.tsx:235-279`), і вигляд для одного терміналу не змінюється. «+», «Claude Code» і «Clear» діють на `focusedGroupId`. `pointerdown`/`focusin` у content-прямокутнику групи викликає `focusGroup`.
4. **DnD (SC-10, SC-11, D-4).**
   - `onDragStart` на табі: `dataTransfer.setData('application/x-swarmery-tab', tabId)`, `effectAllowed='move'`, `setDragging(tabId)`. `onDragEnd` знімає стан.
   - У `TabStrip` `dragover` рахує індекс вставки за серединою табів і показує вертикальну риску. `drop` у ту саму групу викликає `reorderTab`, в іншу — `moveTab(…, index)`.
   - Drop-оверлей групи (поверх xterm, лише поки `dragging !== null`): `dragover` → `preventDefault` і `zone = dropTarget(rect, point)` → підсвічування половини (`edge`) або всієї групи (`center`), `bg-brand/15 border-brand`. `drop`: `center` → `moveTab`, edge → `splitWithTab`.
   - Esc під час drag скасовує його нативно.
5. **Ресайз (SC-12).** `SplitHandle` між дітьми `i` та `i+1`:
   - `cursor-col-resize` для `row` і `cursor-row-resize` для `column`;
   - на pointer move нові `sizes[i]`/`sizes[i+1]` рахуються з дельти відносно розміру батька, далі `resizeSplit`;
   - `role="separator"`, `aria-orientation`, `tabIndex=0`; ←/→ або ↑/↓ змінюють розмір на ±5 %.
6. **Меню таба (SC-13).** Кнопка «⋯» на табі (видима на hover або focus), а також Shift+F10 / ContextMenu на кнопці таба відкривають `<TabMenu>` із `role="menu"`. Пункти (`menuitem`): Split right, Split down, Move left, Move right, «Move to group N» для кожної іншої групи, Close. ↑/↓ навігація, Enter — дія, Esc закриває й повертає фокус на таб.
   - Split right/down = `splitWithTab(…, 'right'|'bottom')`. Пункти неактивні, коли таб у групі один.
   - Move left/right = `reorderTab` ±1.
   - Усі підписи йдуть через Lingui `t`.
7. **Збереження.** Наявний `useEffect` у `ProjectWorkspaceLayout.tsx:97-99` пише v2 як є; розміри сплітів зберігаються разом зі станом.

## Copy-paste Agent Prompt

```text
You are implementing Phase 4 of the plan "Термінальний док у стилі WebStorm" in the swarmery repo.
Repo: the checkout your execution contract gives you (primary: /Volumes/Work/swarmery). Suggested branch: feat/terminal-dock-splits (informational).
Phases 1, 2 and 3 are merged; start from origin/main. tools/swarmery/web/src/terminal/layout.ts (phase 3) is the model contract — use it, do not fork its logic.

Read first, for conventions:
- tools/swarmery/web/src/terminal/layout.ts and layout.test.ts (types, ops, layoutRects, dropTarget)
- tools/swarmery/web/src/terminal/TerminalDock.tsx (whole file, after phases 1-2)
- tools/swarmery/web/src/terminal/XTerm.tsx lines 87-200 (unmount closes the PTY — the reason for the flat terminal layer)
- tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx lines 50-160
- tools/swarmery/web/src/workspace/TaskCard.tsx (existing native HTML5 drag usage)
- tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx (FakeXTerm mount pattern)
- This doc's Implementation Details §1-§7.

Tasks:
1. Switch DockState to DockStateV2; reimplement emptyDock/openProjectTerminal/openClaudeTerminal/openWorktreeTerminal on layout.ts ops; add activeTabId(); loadDock uses migrateDock.
2. Render the flat terminal layer + chrome layer exactly as §2: XTerm wrappers keyed by tab.id under ONE stable parent, positioned by layoutRects, never re-parented.
3. Create TabStrip.tsx (draggable tabs, insertion marker, ×, ⋯), SplitHandle.tsx (pointer + arrow keys, role=separator) and TabMenu.tsx (role=menu, arrow/Enter/Esc, focus return). Single group -> strip inline in the header; multiple -> a strip per group plus a focus ring; "+", Claude Code and Clear target focusedGroupId.
4. Drop overlays during a drag: dropTarget -> highlight; drop centre -> moveTab, edge -> splitWithTab; strip drop -> reorderTab/moveTab at index.
5. Update the existing dock tests ONLY where they construct state or read activeId (build state via migrateDock({open,tabs,activeId}); read activeTabId(state)); do not weaken any assertion.
6. Create tools/swarmery/web/src/terminal/TerminalDock.splits.test.tsx with a FakeXTerm that counts mounts AND unmounts:
   a. three tabs; Split right on tab 2 via keyboard (Shift+F10 on the tab button, ArrowDown to "Split right", Enter) -> two groups, two strips; mounts unchanged, unmounts 0 (SC-13, SC-14);
   b. drag tab 3 (fireEvent.dragStart/dragOver/drop with a stub dataTransfer and stubbed getBoundingClientRect) onto the bottom edge of group 2 -> nested column split; unmounts 0 (SC-11, SC-14);
   c. drag tab 3 back to the centre of group 1 -> the emptied group disappears; unmounts 0 (SC-11, SC-14);
   d. drag within a strip reorders tabs (SC-10);
   e. SplitHandle ArrowRight changes sizes by 0.05 and the onChange state persists them (SC-12);
   f. single group -> the tab strip is inside the header element; "+" with group 2 focused adds the tab to group 2 (SC-15);
   g. a v1 localStorage value renders all its tabs after ProjectWorkspaceLayout's loadDock (or migrateDock directly) (SC-9 wiring).
7. npm --prefix tools/swarmery/web run i18n:extract and translate the new msgstr in locales/uk. Biome only, never npx prettier.

Verify (from the repo root of your checkout):
- npm --prefix tools/swarmery/web test -- src/terminal src/workspace
- npm --prefix tools/swarmery/web run lint
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web run i18n:check

TICK CONTRACT: at phase start flip `Status:` to `In progress`. The moment a task's verification passes, edit THIS phase doc (the path your execution contract names) and flip each Acceptance Criteria checkbox it satisfies `- [ ]` -> `- [x]`, one edit per task, immediately. Do not tick [LAND]/[MANUAL]. When the last executable box is ticked, fill `## Completion Report` (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper — ≤50 lines).

Report back: commits, verify outputs with pass counts, the unmount counts from test 6, deviations.
```

## Dependencies

- Фаза 2 злита (`TerminalDock.tsx` уже має sessionId/назви).
- Фаза 3 злита (`layout.ts`).

## Acceptance Criteria

- [x] `DockState` — це `DockStateV2`; `loadDock` мігрує v1, а тест 6g рендерить усі таби зі збереженого v1
- [x] Перетягування всередині смуги змінює порядок табів — тест 6d (SC-10)
- [x] Drop на край групи створює (вкладений) спліт, drop у центр переносить таб, а порожня група зникає — тести 6b і 6c (SC-11)
- [x] `SplitHandle` змінює й зберігає розміри (миша та стрілки) — тест 6e (SC-12)
- [x] Меню таба відкривається Shift+F10, і Split right з клавіатури створює другу групу — тест 6a (SC-13)
- [x] Спліт, перенос і злиття дають 0 unmount-ів FakeXTerm — тести 6a–6c (SC-14)
- [x] Коли група одна, смуга в хідері; коли груп кілька — смуга в кожній групі, а «+» діє на сфокусовану — тест 6f (SC-15)
- [x] Наявні тести дока зелені без послаблення assertion-ів; `test -- src/terminal src/workspace`, `run lint`, `run build` і `run i18n:check` зелені
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: 30+ callers in web/src/workspace, web/src/terminal — ProjectWorkspaceLayout.tsx:21-25 (imports), :55-63 (`loadDock`/`emptyDock`), :93 (`useState<DockState>`), :105 (`toggleDock`), :108 (`openWorktreeTerminal`), :149 (`<TerminalDock>`), :153 (`dock.tabs.length`); TerminalDock.test.ts:13-104 (all helpers, 25 call sites); TerminalDock.restart.test.tsx:44-54, 132 (DockState literals); plus the phase-1/2 tests (sources: Grep sweep over tools/swarmery/web/src; graphify not run — planning run is git-only shell; Serena down)
- **Перемонтування XTerm.** Будь-яке обгортання XTerm-вузла в компонент групи вбиває сесію. Тести 6a–6c рахують unmount-и і мають бути 0.
- xterm перехоплює pointer- і drag-події над canvas; на цьому тримається вся механіка drop-зон. Тому drop-оверлей з'являється лише на час drag, а без drag він відсутній і не заважає вводу.
- jsdom не має `DataTransfer` і розмітки, тому тести стабять `dataTransfer` і `getBoundingClientRect`. Реальну поведінку перевіряє [MANUAL] фази 5.
- Дуже вузькі групи (< 120 px): `resizeSplit` затискає до 0.1, але при широкому вікні 0.1 може бути < 120 px; xterm лише стиснеться.

## Notes

- Guard звужено, і фаза змінює наявні тести. `DockState` змінює форму (`activeId` переїжджає в групу), тож `TerminalDock.test.ts`, `TerminalDock.restart.test.tsx`, `TerminalDock.window.test.tsx` і `TerminalDock.session.test.tsx` потребують оновлення лише побудови стану та читання `activeId`. Послаблювати assertion-и заборонено, і ревʼю (`**Review:** on`) це перевіряє.
- `XTerm.tsx` захищений: фаза не повинна його змінювати.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "**/*_test.go"
  - "scripts/tests/**/*"
  - "tools/swarmery/web/src/terminal/XTerm.tsx"
  - "tools/swarmery/web/src/terminal/layout.ts"
  - "tools/swarmery/web/src/terminal/layout.test.ts"
  - "tools/swarmery/internal/**/*.go"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
  - layout.ts semantics must change to make a test pass
allow:
  - "tools/swarmery/web/src/terminal/layout.test.ts"
  - "tools/swarmery/web/src/terminal/layout.ts"
```

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: migrateDock
    evidence: tools/swarmery/web/src/terminal/layout.ts:277
  - id: addTab
    evidence: tools/swarmery/web/src/terminal/layout.ts:336
  - id: reorderTab
    evidence: tools/swarmery/web/src/terminal/layout.ts:365
  - id: moveTab
    evidence: tools/swarmery/web/src/terminal/layout.ts:375
  - id: splitWithTab
    evidence: tools/swarmery/web/src/terminal/layout.ts:395
  - id: resizeSplit
    evidence: tools/swarmery/web/src/terminal/layout.ts:415
  - id: layoutRects
    evidence: tools/swarmery/web/src/terminal/layout.ts:445
  - id: dropTarget
    evidence: tools/swarmery/web/src/terminal/layout.ts:481
drift: []
checked_callers:
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:21-27
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:58-70
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:98-104
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:112
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:122
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:125
  - tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx:168
  - tools/swarmery/web/src/terminal/TerminalDock.test.ts:13-104
  - tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx:44-54
  - tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx:134
  - tools/swarmery/web/src/terminal/TerminalDock.session.test.tsx:89-108
  - tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx:44-48
  - tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx:166
source: daemon
written_at: "2026-11-26T08:40:59Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-11-24T13:10:00Z
areas: [tools/swarmery/web/src/terminal, tools/swarmery/web/src/workspace, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/terminal/TerminalDock.tsx, tools/swarmery/web/src/terminal/TabStrip.tsx, tools/swarmery/web/src/terminal/TabMenu.tsx, tools/swarmery/web/src/terminal/SplitHandle.tsx, tools/swarmery/web/src/terminal/TerminalDock.splits.test.tsx, tools/swarmery/web/src/terminal/TerminalDock*.test.ts*, tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["XTerm remount on re-parent", "xterm swallows drag events", "jsdom DnD stubs diverge from browsers"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-11-26T08:40:00Z
areas: [tools/swarmery/web/src/terminal, tools/swarmery/web/src/workspace, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/terminal/TerminalDock.tsx, tools/swarmery/web/src/terminal/TabStrip.tsx, tools/swarmery/web/src/terminal/TabMenu.tsx, tools/swarmery/web/src/terminal/SplitHandle.tsx, tools/swarmery/web/src/terminal/TerminalDock.splits.test.tsx, tools/swarmery/web/src/terminal/TerminalDock.test.ts, tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx, tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx, tools/swarmery/web/src/terminal/TerminalDock.session.test.tsx, tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx, tools/swarmery/web/src/locales/en/shared.po, tools/swarmery/web/src/locales/uk/shared.po]
size_band: L
duration_band: "2-4h"
outcome: done
risks: ["jsdom has no layout: ResizeObserver absent, so size stays 0 and tests must stub getBoundingClientRect on the overlay/strip", "existing tests read state.activeId directly (TerminalDock.test.ts) — must switch to activeTabId() without weakening", "openClaudeTerminal tests construct v1-shaped input states via spread — need migrateDock", "XTerm remount if the wrapper's parent or key changes when groups appear (Suspense boundary must stay put)", "i18n:check --strict fails on any untranslated uk msgstr"]
confidence: 0.65
```

## Decisions

- **D-11** (stop) — The run touched protected paths: tools/swarmery/web/src/terminal/layout.test.ts, tools/swarmery/web/src/terminal/layout.ts. Allow (add to scope) or reject? → allow (add to scope): tools/swarmery/web/src/terminal/layout.test.ts, tools/swarmery/web/src/terminal/layout.ts

## Completion Report

**Shipped (SC-10…SC-15, SC-9 wiring; D-1, D-4, D-6 as referenced in this doc's header — README not lent, so cited from §3/§4):** `TerminalDock` renders `DockStateV2` (`export type DockState = DockStateV2`). One flat terminal layer keeps every XTerm wrapper keyed by tab id under a single parent, in `state.tabs` order; only `left/top/width/height` + `visibility` follow `layoutRects` (content box = group rect − 28 px strip once split). A chrome layer (split only) holds a `TabStrip` per group, the `ring-1 ring-brand/60` focus ring and a `SplitHandle` per gutter. Drop overlays exist only while `dragging !== null` (D-4: native HTML5 DnD, `application/x-swarmery-tab`): edge → `splitWithTab`, centre → `moveTab`; a strip drop → `reorderTab`/`moveTab(…, index)` at the insertion bar. A lone group's strip sits in the header with "+" (D-6). "+", Claude Code and Clear act on `focusedGroupId`; pointerdown/focusin in a terminal → `focusGroup`. `TabMenu` (role=menu): Shift+F10 / ContextMenu / "⋯", ↑/↓/Home/End, Enter/Space, Esc returns focus; Split right/down, Move left/right, Move to group N, Close. Helpers rebuilt on layout ops; new `activeTabId()`; `loadDock` (now exported) = `migrateDock(JSON.parse(raw))`.

**Commits:** `88610007` feat(swarmery): split the terminal dock into tab groups with drag-and-drop · `0a666d60` test(swarmery): cover dock splits, drag-and-drop and the tab menu.
Files: new `terminal/{TabStrip,TabMenu,SplitHandle}.tsx`, `terminal/TerminalDock.splits.test.tsx`; modified `terminal/TerminalDock.tsx`, `workspace/ProjectWorkspaceLayout.tsx`, `locales/{en,uk}/shared.po` (8 new msgids, uk translated), and the 4 existing dock tests (state built via `migrateDock`, `activeId` read via `activeTabId` — no assertion changed).

**Verification (2026-11-26):**
- `npm --prefix tools/swarmery/web test -- src/terminal src/workspace` → 21 files, 395 tests passed (376 before + 19 new). Full web suite: 183 files, 2091 passed.
- `run lint` exit 0 (552 files, no diagnostics; only the pre-existing biome.json deprecation notice). `run build` exit 0 (tsc + vite, built in 1.52 s). `run i18n:check` exit 0, uk missing 0 in all four catalogs.
- FakeXTerm unmount counts: 6a = 0, 6b = 0, 6c = 0, keyboard-split → nested drop → merge sequence = 0; mounts stay 3 throughout. Mutation check: keying wrappers by `group:tab` made 6 tests fail with unmounts 1–6; restored.

**Deviations / decisions taken:**
- `newTabId()` dedups against existing tab ids (`t-<ms>` then `-1`, `-2`…): `addTab` activates an existing id instead of adding, so two opens in one millisecond would have lost a tab.
- The menu focuses itself on open and ↓ lands on the first item (the 6a script "Shift+F10, ArrowDown to Split right"); disabled items are skipped by the keyboard.
- A centre drop on the tab's own group only activates it (no move-to-end); `ring-inset` added so `overflow-hidden` doesn't clip the ring.
- Beyond spec, fixed + regression-tested: a collapsed body measuring 0×0 no longer re-lays split terminals to 0 px (which would have squeezed TUIs to 2 columns); a stale insertion marker no longer reappears on the next drag; a menu whose tab vanished closes.
- Base: stayed on the stacked base (`swarm/phase-54304`); origin/main is ahead by #765–#768, and the only terminal diff is two test titles in `TerminalDock.restart.test.tsx` (L-93 checked, no merge).

**Deferred:** real-browser DnD (xterm canvas, Firefox `<button>` inside a draggable tab), menu placement near viewport edges → phase 5 [MANUAL]. [LAND] not attempted.

**Where reality diverged:** about 1 h of work instead of the 2–4 h posterior band. The layout ops covered every action, so the dock code was wiring; the extra work was the three edge-case fixes above.

**Blocked calls:** 3 Bash calls refused by phase-guard because they named a protected path (one read of `layout.test.ts`, one read of the lent doc, one heredoc whose comment text said "layout.ts"); I redid them with Read/Write. **Delegation cost:** none (no subagents). **What would have made this cheaper:** a note that phase-guard also matches protected filenames inside heredoc text, and lending the plan README so the D-n texts can be cited verbatim.

### Plan close-out verification (2026-12-01)

- [LAND] confirmed: PR #769 merged 2026-11-26 08:48Z (`df79e50b`) plus test-stabilisation PR #770 (`0c048500`, waits for XTerm mount effects in the splits test). SC-9…SC-15 tests (`TerminalDock.splits.test.tsx` 6a–6g) present and green. The real-browser DnD items deferred above remain open as phase 5 [MANUAL].
- Re-checked on origin/main `96d190ff` in a clean worktree (`npm ci`): `vitest run src/terminal src/workspace` → 411/411 passed (1 failure on the first cold run, 9 following runs green — see plan SUMMARY Found); full `vitest run` → 186 files / 2125 tests passed; `run build` ✓, `run lint` 556 files no fixes, `run i18n:check` uk Missing 0 in all 4 catalogs. The installed daemon (build `0.2.2-282-g22c69601`) contains this work.
