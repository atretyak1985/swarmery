# Phase 1 — Хідер і керування вікном (згорнути, максимізувати, fullscreen)
Status: Done — landed in main via #763 (428fdb05) + #764 (96d20964); re-verified on origin/main 96d190ff 2026-12-01
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5
**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/terminal-dock-window-controls` · **Depends on:** — · **Estimate:** M (~0.5–1 day)
**Verify:** normal
**Review:** off
**Effort:** high
**Depends on decisions:** D-3, D-5, D-6

## In plain words

Хідер термінала стане трохи вищим, а справа з'являться три кнопки, як у WebStorm. Перша розгортає термінал на всю колонку, друга — на весь екран, третя («—») ховає його. Сховати не означає закрити: запущена програма продовжує працювати, а кнопка «Terminal» унизу повертає термінал таким, яким він був. На цій кнопці також буде видно, скільки терміналів відкрито.

## Goal

Вищий хідер дока і три кнопки справа в кінці: «максимізувати», «на весь екран», «—». Жодна з них не перемонтовує XTerm, тож кожен PTY залишається живим.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/terminal/DockIcons.tsx`: inline-SVG іконки `MaximizeIcon`, `RestoreIcon`, `FullscreenIcon`, `ExitFullscreenIcon`, `MinimizeIcon` (16×16, `stroke="currentColor"`, `aria-hidden`).
- Create `tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx`.
- Modify `tools/swarmery/web/src/terminal/TerminalDock.tsx`: хідер, кнопки, пропси `maximized`/`onMaximizedChange`, fullscreen.
- Modify `tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx`: стан `maximized`, `<main hidden>`, `terminalCount` для StatusBar.
- Modify `tools/swarmery/web/src/workspace/StatusBar.tsx`: новий проп `terminalCount?: number`.
- Modify `tools/swarmery/web/src/locales/{en,uk}/*.po`: через `npm run i18n:extract`; uk-переклади вписуються вручну.

## Implementation Details

1. **Хідер (SC-1).** Рядок хідера (`TerminalDock.tsx:231`, зараз `px-2 py-1`) стає `h-9 desk:h-10` з `items-center`. Таби отримують `py-1`. Праворуч після тулбара йде новий `<div role="group" aria-label={t`window controls`}>`, а в ньому в такому порядку: maximize/restore, fullscreen/exit-fullscreen, minimize «—». Кожна кнопка має `aria-label` і `title` через Lingui `t`.
2. **Згорнути (SC-2, D-5).** `minimize = () => { exitFullscreenIfAny(); onMaximizedChange(false); onChange({ ...state, open: false }); }`. Логіка та сама, що в `toggleDock` (`TerminalDock.tsx:427-433`): таби не чіпаємо, і `dockView` ховає регіон атрибутом `hidden`.
3. **StatusBar (SC-3).** `StatusBar` отримує `terminalCount?: number`. Коли значення більше нуля, після «Terminal» рендериться `<span className="tabular-nums">{n}</span>`, а aria-label стає ``t`show terminal (${n} open)` `` або ``t`hide terminal (${n} open)` ``. `ProjectWorkspaceLayout.tsx:150-155` передає `terminalCount={dock.tabs.length}`.
4. **Максимізувати (SC-4, D-3).** У `ProjectWorkspaceLayout` додається `const [maximized, setMaximized] = useState(false)` (не зберігається). Також додаються `<main … hidden={maximized && dock.open}>` (рядок 126) і пропси `maximized`/`onMaximizedChange` у `TerminalDock`. Коли `maximized`, корінь дока стає `flex min-h-0 flex-1 flex-col`, handle ресайзу ховається, а внутрішній острів отримує `flex-1` замість `style={{height: effHeight}}`. Вихід — кнопка або `keydown` Escape на `document`, але **лише** коли `document.activeElement` не всередині `.xterm`: Esc потрібен Claude Code. Перемикання slug проєкту скидає `maximized`.
5. **Fullscreen (SC-5, D-3).** `const rootRef = useRef<HTMLDivElement>(null)`. Enter: `rootRef.current?.requestFullscreen()`, після чого виконується `lockEscape()`, якщо `'keyboard' in navigator` і там є `lock`. Це локальний type guard без `any`, обгорнутий у try/catch. Exit: `document.exitFullscreen()`. `useEffect` слухає `fullscreenchange` і ставить `isFullscreen = document.fullscreenElement === rootRef.current`. У fullscreen острів отримує `h-full` (весь екран). Підказка кнопки: «Hold Esc to exit full screen».
6. **XTerm refit** уже працює через `ResizeObserver` (`XTerm.tsx:165-173`), тож нічого не потрібно.

## Copy-paste Agent Prompt

```text
You are implementing Phase 1 of the plan "Термінальний док у стилі WebStorm" in the swarmery repo.
Repo: the checkout your execution contract gives you (primary: /Volumes/Work/swarmery). Suggested branch: feat/terminal-dock-window-controls (informational; a daemon run lands swarm/phase-<id>).

PRECONDITION: run `git log origin/main -S "Restored after a reload" --oneline -- tools/swarmery/web/src/terminal/TerminalDock.tsx`.
If it prints nothing, the parallel "armed/Start strip" change has not landed yet — STOP and report blocked (do not reimplement it).

Read first, for conventions:
- tools/swarmery/web/src/terminal/TerminalDock.tsx (whole file; note dockView/toggleDock and the XTerm keep-mounted rule)
- tools/swarmery/web/src/terminal/XTerm.tsx (lines 87-200: the unmount cleanup closes the PTY)
- tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx (lines 50-160)
- tools/swarmery/web/src/workspace/StatusBar.tsx (lines 23-116)
- tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx (the FakeXTerm mount-count pattern)

Tasks:
1. Create tools/swarmery/web/src/terminal/DockIcons.tsx with inline-SVG MaximizeIcon, RestoreIcon, FullscreenIcon, ExitFullscreenIcon, MinimizeIcon (16x16, currentColor, aria-hidden).
2. Raise the header row (TerminalDock.tsx header div) to h-9 desk:h-10, items-center; tabs py-1. Append, after the toolbar, a role="group" with three buttons in this order: maximize/restore, fullscreen/exit, minimize "—". Every label/title via Lingui t``.
3. Minimize: exit fullscreen if active, clear maximized, onChange({...state, open:false}). Never touch tabs.
4. StatusBar: add terminalCount?: number; render the count after "Terminal" when > 0, include it in aria-label. Pass dock.tabs.length from ProjectWorkspaceLayout.
5. Maximize: maximized state in ProjectWorkspaceLayout (not persisted, reset on slug change); <main hidden={maximized && dock.open}>; TerminalDock props maximized/onMaximizedChange; maximized dock = flex-1, no resize handle, island flex-1. Exit on the button or a document Escape keydown ONLY when document.activeElement is not inside an element matching .xterm.
6. Fullscreen: requestFullscreen on the dock root ref; sync via fullscreenchange; Keyboard Lock navigator.keyboard.lock(['Escape']) behind a typed feature guard (no any), errors swallowed; exit via document.exitFullscreen().
7. Write tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx (FakeXTerm mount counter as in TerminalDock.restart.test.tsx):
   a. minimize sets open=false and the FakeXTerm mount count is unchanged after minimize + reopen;
   b. maximize calls onMaximizedChange(true); Escape with focus on document.body calls onMaximizedChange(false); Escape with focus inside a .xterm element does not;
   c. fullscreen button calls HTMLElement.prototype.requestFullscreen (stub it with vi.fn) and dispatching fullscreenchange flips the button label;
   d. window-control buttons appear after the toolbar in the order maximize, fullscreen, minimize.
   Also add a StatusBar count assertion in the same file (render StatusBar with terminalCount=3, expect "3" and the aria-label).
8. npm --prefix tools/swarmery/web run i18n:extract, then fill every new msgstr in tools/swarmery/web/src/locales/uk/*.po with Ukrainian text. Format with biome only (never npx prettier).

Verify (run from the repo root of your checkout):
- npm --prefix tools/swarmery/web test -- src/terminal src/workspace
- npm --prefix tools/swarmery/web run lint
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web run i18n:check

TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip `Status:` to `In progress`. The moment a task's verification passes, edit THIS phase doc (the path your execution contract names — never hard-code a path outside your root) and flip each Acceptance Criteria checkbox it satisfies from `- [ ]` to `- [x]`, one edit per task, immediately. Do not tick [LAND]/[MANUAL] criteria. When the last executable box is ticked, fill `## Completion Report` (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper — ≤50 lines).

Report back: commits, the four verify outputs (pass counts), and any deviation from this doc.
```

## Dependencies

- Незакомічена зміна «armed/Start strip» (`TerminalDock.tsx`, `XTerm.tsx`, `TerminalDock.restart.test.tsx`, `locales/*/shared.po`) уже в `origin/main`.

## Acceptance Criteria

- [x] Хідер має `h-9 desk:h-10`, а кнопки керування вікном стоять після тулбара в порядку maximize, fullscreen, minimize — тест 7d у `TerminalDock.window.test.tsx` зелений (SC-1)
- [x] «—» ставить open=false, а лічильник монтувань FakeXTerm не змінюється після згортання й повернення — тест 7a (SC-2)
- [x] StatusBar показує кількість табів і містить її в aria-label — тест StatusBar у `TerminalDock.window.test.tsx` (SC-3)
- [x] Максимізація ховає `<main>` атрибутом `hidden`; Esc поза `.xterm` виходить, а всередині `.xterm` — ні — тест 7b (SC-4)
- [x] Fullscreen викликає `requestFullscreen`, а `fullscreenchange` перемикає підпис кнопки — тест 7c (SC-5)
- [x] `npm --prefix tools/swarmery/web test -- src/terminal src/workspace`, `run lint`, `run build` і `run i18n:check` зелені, а нові рядки мають uk-переклад
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: 9 callers in web/src/workspace, web/src/terminal — ProjectWorkspaceLayout.tsx:149 (`<TerminalDock>`), ProjectWorkspaceLayout.tsx:150 (`<StatusBar>`), ProjectWorkspaceLayout.tsx:105 (`toggleDock`), TerminalDock.tsx:200 (`dockView`), TerminalDock.restart.test.tsx:49, 54 (`<TerminalDock>`), TerminalDock.test.ts:27-58 (`toggleDock`), TerminalDock.test.ts:67-77 (`dockView`) (sources: Grep sweep of `-w` symbols over tools/swarmery/web/src; graphify query not run — this planning run may only use git as a shell command; Serena down)
- `hidden` на `<main>` має не відмонтовувати Outlet. Атрибут `hidden` лише ховає елемент через `display:none`, тож сторінки зберігають стан, але fill-маршрути з власними ResizeObserver можуть отримати розмір 0×0. Після повернення вони перерахуються.
- `requestFullscreen` у jsdom відсутній, тому тест стабить `HTMLElement.prototype.requestFullscreen`.

## Notes

- Guard звужено: фаза пише новий тест `TerminalDock.window.test.tsx`, тому glob-и `**/*.test.tsx` і `**/*.test.ts` прибрано. Наявні тести (`TerminalDock.test.ts`, `TerminalDock.restart.test.tsx`) залишаються захищеними поіменно.
- Стан максимізації й fullscreen навмисно не зберігається (D-3: «лише CSS-стан»).

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "**/*_test.go"
  - "scripts/tests/**/*"
  - "tools/swarmery/web/src/terminal/TerminalDock.test.ts"
  - "tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx"
  - "tools/swarmery/internal/**/*.go"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
  - the armed/Start-strip change is not in origin/main
allow:
  - ".github/workflows/swarmery-ci.yml"
  - ".github/workflows/swarmery-release.yml"
  - "tools/swarmery/internal/term/session.go"
  - "tools/swarmery/internal/term/session_os_test.go"
  - "tools/swarmery/internal/term/session_test.go"
  - "tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx"
```

## Forecast

```yaml
kind: prior
written_at: 2026-11-24T13:10:00Z
areas: [tools/swarmery/web/src/terminal, tools/swarmery/web/src/workspace, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/terminal/TerminalDock.tsx, tools/swarmery/web/src/terminal/DockIcons.tsx, tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx, tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx, tools/swarmery/web/src/workspace/StatusBar.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["parallel WIP in TerminalDock.tsx not landed", "Esc conflicts with Claude Code interrupt"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-11-25T21:30:00Z
areas: [tools/swarmery/web/src/terminal, tools/swarmery/web/src/workspace, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/terminal/TerminalDock.tsx, tools/swarmery/web/src/terminal/DockIcons.tsx, tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx, tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx, tools/swarmery/web/src/workspace/StatusBar.tsx, tools/swarmery/web/src/locales/en/shared.po, tools/swarmery/web/src/locales/uk/shared.po]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["worktree base 6e2e6aef was not on origin/main: merged ad14816c in first", "jsdom has no Fullscreen API: stub requestFullscreen/exitFullscreen/fullscreenElement", "lingui catalog split may put new strings in a different .po than shared.po", "existing mixed indentation in TerminalDock.tsx may trip biome"]
confidence: 0.8
```

## Decisions

- **D-7** (stop: criterion-impossible) — The armed/Start-strip change (41bb5d97, branch fix/terminal-armed-start-strip) is not in origin/main (still 172a8bb9), and the phase contract forbids starting without it. → land-precondition-first
- **D-8** (stop: criterion-impossible) — The armed/Start-strip change (41bb5d97 on fix/terminal-armed-start-strip) is still not in origin/main (172a8bb9) and has no PR, so D-7's precondition is unmet and the contract forbids starting without it. → land-precondition-first
- **D-9** (stop) — The run touched protected paths: .github/workflows/swarmery-ci.yml, .github/workflows/swarmery-release.yml, tools/swarmery/internal/term/session.go, tools/swarmery/internal/term/session_os_test.go, tools/swarmery/internal/term/session_test.go, tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx. Allow (add to scope) or reject? → allow (add to scope): .github/workflows/swarmery-ci.yml, .github/workflows/swarmery-release.yml, tools/swarmery/internal/term/session.go, tools/swarmery/internal/term/session_os_test.go, tools/swarmery/internal/term/session_test.go, tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx — ok

## Operator feedback (2026-11-25 23:37)

> продовжуй

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Operator feedback (2026-11-25 23:40)

> що потрібно тей виправляй

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Completion Report

**DONE. Every executable criterion is ticked; only [LAND] is left.** Worktree `swarm/phase-54303`. Last run: 2026-11-25 21:40Z, after the operator's «що потрібно тей виправляй».

- **Precondition (D-7, D-8):** met. The armed/Start strip is in origin/main as `ad14816c` (#762). Base per L-93: the worktree head `6e2e6aef` (the unlanded phase-3 merge) was ahead of origin/main, so origin/main was merged in as `9931ae6e`, with no conflicts.
- **Commits:**
  - `95fd3b02 feat(swarmery): window controls in the terminal dock header`
  - `8d52bf5a fix(swarmery): release the dock's Esc key lock when it unmounts in full screen`
- **Files:**
  - new: `tools/swarmery/web/src/terminal/DockIcons.tsx` (five 16×16 currentColor aria-hidden SVGs) and `tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx` (11 tests).
  - modified: `terminal/TerminalDock.tsx`, `workspace/ProjectWorkspaceLayout.tsx`, `workspace/StatusBar.tsx`, `locales/{en,uk}/shared.po` (13 new messages, all with uk text).
- **What shipped, by criterion:**
  - **SC-1:** the header is `h-9 desk:h-10 items-center` and tabs are `py-1`. The `role="group"` "window controls" is the header's last child, after the toolbar, in the order maximize/restore → full screen/exit → minimize. Every label goes through Lingui `t`.
  - **SC-2 / D-5:** minimize exits full screen, clears `maximized`, then sets `open:false`. Tabs are untouched, and the FakeXTerm mount count stays 1 across minimize and reopen.
  - **SC-3:** the StatusBar takes `terminalCount?`. It shows a `tabular-nums` count and the aria-label `show/hide terminal (N open)`; the layout passes `dock.tabs.length`.
  - **SC-4 / D-3:** `maximized` lives in the layout. It is not persisted, and it resets on a slug change and when the last tab closes. `<main hidden={dockCoversPage(dock, maximized)}>` hides the page. The maximized dock is `flex-1` with no resize handle. A document Esc restores it, except while focus is inside `.xterm`.
  - **SC-5:** `requestFullscreen()` is called on the dock root, then Keyboard Lock `['Escape']` behind a typed guard (no `any`, errors swallowed). `fullscreenchange` syncs `isFullscreen` and unlocks on exit. The exit button's title is "Hold Esc to exit full screen".
  - **D-6:** no task in this phase names it, and nothing was done against it.
- **The fix in this run (`8d52bf5a`):**
  - Self-review found a real gap. If the dock unmounted while in full screen (for example, routing away from the workspace), the cleanup removed the `fullscreenchange` listener before the browser left full screen, so Escape stayed locked for the page's lifetime.
  - The effect cleanup now calls `unlockKeyboard()`.
  - Two new tests cover the lock/unlock path: lock on enter and unlock on exit; unlock on unmount. The unmount test failed before the fix and passes after it.
- **Verification (this run, from the worktree root):**
  - `npm --prefix tools/swarmery/web test -- src/terminal src/workspace`: 18 files, 353/353 passed.
  - `npm --prefix tools/swarmery/web run lint`: "Checked 544 files … No fixes applied."
  - `npm --prefix tools/swarmery/web run build`: `✓ built in 2.61s`, with tsc clean.
  - `npm --prefix tools/swarmery/web run i18n:check`: uk Missing = 0 in all four catalogs.
- **Deviations:**
  - `maximized` and `onMaximizedChange` are optional props, because the protected `TerminalDock.restart.test.tsx` renders the dock without them. The maximize button only renders when the callback is given.
  - Added the exported `dockCoversPage()` so the "main is hidden" rule can be tested without mounting the whole layout.
  - Added `data-testid="dock-header"` for the SC-1 assertion.
  - The biome formatter is disabled in `biome.json`. Prettier was not used.
- **Landing note:**
  - `git diff origin/main...HEAD` also carries `terminal/layout.ts` and `layout.test.ts`. That is the phase-3 DockState v2 commit `8bee0411`, via `6e2e6aef`, which is not in origin/main yet. Phase 1 does not import it.
  - Landing this branch lands phase 3 too. To land phase 1 alone, rebase `95fd3b02` and `8d52bf5a` onto origin/main.
  - The D-9 protected paths come only from the origin/main merge `9931ae6e`, not from this phase's commits.
- **Deferred:** a live Chrome check of full screen and Keyboard Lock. jsdom stubs both, so this needs a [MANUAL] look.
- **History:** two earlier runs (2026-11-24 and 2026-11-25 17:16Z) were BLOCKED because the armed/Start strip was not in origin/main yet. They produced no code.
- **Blocked calls:** an `ls` and a `sed` on `.swarmery/plan` were refused by phase-guard, so the doc was read with Read.
- **Delegation cost:** none.
- **Where reality diverged:** the forecast held (M, inside 90m–4h). The extra steps were the predicted origin/main merge and the unmount-unlock fix.
- **What would have made this cheaper:** the dispatcher could check the precondition grep before it starts a run, which would have avoided the two blocked runs.

### Plan close-out verification (2026-12-01)

- [LAND] confirmed: PR #763 merged 2026-11-25 21:50Z (`428fdb05`) and #764 merged 21:58Z (`96d20964`), both ancestors of origin/main. SC-1…SC-5 tests (`TerminalDock.window.test.tsx`) present and green.
- Re-checked on origin/main `96d190ff` in a clean worktree (`npm ci`): `vitest run src/terminal src/workspace` → 411/411 passed (1 failure on the first cold run, 9 following runs green — see plan SUMMARY Found); full `vitest run` → 186 files / 2125 tests passed; `run build` ✓, `run lint` 556 files no fixes, `run i18n:check` uk Missing 0 in all 4 catalogs. The installed daemon (build `0.2.2-282-g22c69601`) contains this work.
