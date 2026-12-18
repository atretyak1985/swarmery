# Phase 2 — Claude-таб прив'язаний до сесії, назва з демона
Status: Done — landed in main via #765 (b4f2f2af); re-verified on origin/main 96d190ff 2026-12-01
**Covers:** SC-6, SC-7, SC-8
**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/terminal-dock-claude-session` · **Depends on:** phase 1 · **Estimate:** M (~0.5–1 day)
**Verify:** normal
**Review:** off
**Effort:** high
**Depends on decisions:** D-2

## In plain words

Коли ви відкриваєте Claude у терміналі, таб більше не називатиметься просто «Claude Code (2)». Він візьме назву розмови, коротко, до трьох слів, а повну назву покаже в підказці. Якщо перейменувати сесію в дашборді, таб теж перейменується. Перезапуск таба продовжить ту саму розмову, а не почне порожню нову.

## Goal

Кожен Claude-таб знає UUID своєї сесії. Його назва — ефективна назва сесії з демона, скорочена до ≤ 3 слів. Restart і Start відновлюють ту саму розмову.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/terminal/claudeSession.ts`: чисті `newSessionId()`, `claudeCommandFor(tab, known)`, `shortTitle(title, maxWords = 3, maxChars = 32)`.
- Create `tools/swarmery/web/src/terminal/useTabSessionTitles.ts`: хук, що повертає `Record<tabId, { title: string | null; known: boolean }>`.
- Create `tools/swarmery/web/src/terminal/claudeSession.test.ts` і `tools/swarmery/web/src/terminal/TerminalDock.session.test.tsx`.
- Modify `tools/swarmery/web/src/terminal/TerminalDock.tsx`: `TermTab.sessionId?`, `openClaudeTerminal`, `restartTab`, `startRun`, `newClaudeTab`, підпис таба.

## Implementation Details

1. **Модель.** У `TermTab` (`TerminalDock.tsx:17-31`) додається `sessionId?: string` (UUID Claude-сесії; є лише в табів із `run === CLAUDE_COMMAND`). `run` залишається `'claude'` як маркер типу, тому наявні тести на `run: CLAUDE_COMMAND` (`TerminalDock.test.ts:89`) не змінюються.
2. **`claudeSession.ts`.**
   - `newSessionId()` повертає `crypto.randomUUID()`.
   - `claudeCommandFor(tab, known)` повертає `known ? \`claude --resume ${id}\` : \`claude --session-id ${id}\``. Для таба без `run === CLAUDE_COMMAND` вона повертає `tab.run` без змін.
   - `shortTitle(title, maxWords, maxChars)`: обрізає пробіли, прибирає провідні не-літерні гліфи (`✳`, `*`, `#`, лапки), бере перші `maxWords` слів, а якщо результат довший за `maxChars`, обрізає за межею слова. Якщо щось відкинуто, додає `…`. Порожній результат дає `null`.
3. **Створення (SC-6).** `openClaudeTerminal` (`TerminalDock.tsx:457`) створює таб із `sessionId: newSessionId()` і тим самим `label`. `newClaudeTab` армує таб (наявний `setArmed`), і XTerm отримує `initialInput = claudeCommandFor(tab, false)` замість `tab.run`. Наразі це `TerminalDock.tsx:348`: `initialInput={armed.has(tab.id) ? tab.run : undefined}`, тож треба винести це в `commandFor(tab)`.
4. **Назва (SC-7).** `useTabSessionTitles(tabs)`:
   - на монтування та для кожного нового `sessionId` виконує один `fetchSession(uuid)` (`web/src/api.ts:530`): 200 дає `{ title, known: true }`, 404 або 202 — `{ title: null, known: false }`, мережеву помилку ігнорує;
   - підписується на `useLiveUpdates` (`web/src/lib/ws.ts:119`): кадр `session_started`/`session_updated`, у якому `payload.sessionUuid` збігається з `sessionId` якогось таба, оновлює `{ title: payload.title, known: true }`.

   Таб рендерить `shortTitle(title) ?? tab.label`, а `title` атрибутом є повна назва. Збережений `label` не переписується: назва береться з демона щоразу, тож перейменування в дашборді діє одразу.
5. **Restart і Start (SC-8).** `restartTab` і `startRun` (`TerminalDock.tsx:131-142`) набирають `claudeCommandFor(tab, titles[tab.id]?.known ?? false)`. Старий таб із `run === 'claude'` без `sessionId` спершу отримує `onChange` зі свіжим `sessionId`, а набирається `--session-id` з ним. Підписи кнопок «Restart Claude Code» і «Start Claude Code» залишаються.
6. **Кілька акаунтів.** PTY запускається з env акаунта проєкту (`internal/term/session.go:238`), і транскрипт однаково ingest-иться, тож нічого не потрібно.

## Copy-paste Agent Prompt

```text
You are implementing Phase 2 of the plan "Термінальний док у стилі WebStorm" in the swarmery repo.
Repo: the checkout your execution contract gives you (primary: /Volumes/Work/swarmery). Suggested branch: feat/terminal-dock-claude-session (informational).
Phase 1 (header/window controls) is merged; start from origin/main.

Read first, for conventions:
- tools/swarmery/web/src/terminal/TerminalDock.tsx (TermTab, armed/started sets, restartTab, startRun, openClaudeTerminal, the XTerm initialInput prop)
- tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx (FakeXTerm pattern: records initialInput and send())
- tools/swarmery/web/src/lib/ws.ts lines 100-151 (useLiveUpdates, applySessionMessage)
- tools/swarmery/web/src/api.ts line 530 (fetchSession) and tools/swarmery/web/src/api/types.ts lines 346-380 (Session.sessionUuid, Session.title)
- tools/swarmery/internal/api/handlers.go lines 806-832 (GET /api/sessions/{uuid}: 200 ingested, 202 daemon-minted pending, 404 unknown)

Tasks:
1. Add `sessionId?: string` to TermTab with a doc comment. Keep `run: 'claude'` as the kind marker.
2. Create tools/swarmery/web/src/terminal/claudeSession.ts with newSessionId(), claudeCommandFor(tab, known) and shortTitle(title, maxWords=3, maxChars=32), exactly as specified in this doc's Implementation Details §2.
3. openClaudeTerminal mints sessionId; every place that types a Claude command (XTerm initialInput for an armed tab, restartTab, startRun) uses claudeCommandFor(tab, known). A legacy Claude tab without sessionId gets one via onChange before its first Start/Restart.
4. Create tools/swarmery/web/src/terminal/useTabSessionTitles.ts: one fetchSession(uuid) per new sessionId (200 -> known + title; 404/202 -> unknown; errors ignored) plus useLiveUpdates frames matched on payload.sessionUuid. Render shortTitle(title) ?? tab.label in the tab, full title in the title attribute.
5. Tests:
   - tools/swarmery/web/src/terminal/claudeSession.test.ts: shortTitle ("Fix the flaky planrun test" -> "Fix the flaky…"; "✳ Refactor dock" -> "Refactor dock"; "" -> null; a 3-word title longer than 32 chars is word-trimmed with …); claudeCommandFor known/unknown/non-claude tab.
   - tools/swarmery/web/src/terminal/TerminalDock.session.test.tsx (mock ../api fetchSession and ../lib/ws useLiveUpdates; FakeXTerm as in the restart test): new Claude tab's initialInput matches /^claude --session-id [0-9a-f-]{36}$/; a session_updated frame with the tab's sessionUuid and title "Add WebStorm style splits" renders "Add WebStorm style…" and title attr = full text; a later frame with a renamed title updates the tab; Restart with known=true sends "claude --resume <uuid>"; Start on a restored tab with fetchSession 404 sends "claude --session-id <uuid>"; a legacy tab {run:'claude'} without sessionId gets one on Start.
6. npm --prefix tools/swarmery/web run i18n:extract and translate any new msgstr in locales/uk. Format with biome only.

Verify (from the repo root of your checkout):
- npm --prefix tools/swarmery/web test -- src/terminal
- npm --prefix tools/swarmery/web run lint
- npm --prefix tools/swarmery/web run build

TICK CONTRACT: at phase start flip `Status:` to `In progress`. The moment a task's verification passes, edit THIS phase doc (the path your execution contract names) and flip each Acceptance Criteria checkbox it satisfies `- [ ]` -> `- [x]`, one edit per task, immediately. Do not tick [LAND]/[MANUAL]. When the last executable box is ticked, fill `## Completion Report` (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper — ≤50 lines).

Report back: commits, verify outputs with pass counts, deviations.
```

## Dependencies

- Phase 1 злито (той самий файл `TerminalDock.tsx`; послідовність запобігає конфлікту).

## Acceptance Criteria

- [x] Новий Claude-таб набирає `claude --session-id <uuid>`, а `sessionId` є в стані таба — тест у `TerminalDock.session.test.tsx` (SC-6)
- [x] `shortTitle` проходить усі кейси з `claudeSession.test.ts` (≤ 3 слова, «…», гліфи прибрано, порожнє дає null) (SC-7)
- [x] WS-кадр `session_updated` з UUID таба перейменовує таб, а наступний кадр з іншою назвою оновлює його знову; повна назва є в `title` — тест (SC-7)
- [x] Restart відомої сесії надсилає `claude --resume <uuid>`, а Start невідомої — `claude --session-id <uuid>`; старий таб без sessionId отримує його — тести (SC-8)
- [x] `npm --prefix tools/swarmery/web test -- src/terminal`, `run lint` і `run build` зелені
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: 7 callers in web/src/terminal — TerminalDock.tsx:178 (`openClaudeTerminal`), TerminalDock.test.ts:86, 95, 96, 104 (`openClaudeTerminal`), TerminalDock.tsx:342-351 (`<XTerm initialInput>`), TerminalDock.restart.test.tsx:46 (TermTab literal); `TermTab` gains only an optional field (sources: Grep sweep over tools/swarmery/web/src; graphify not run — planning run is git-only shell; Serena down)
- Claude Code відмовляє `--session-id` з UUID, що вже використовується. Тому таб, сесію якого демон проіндексував, завжди йде через `--resume`. Між першим промптом і ingest-ом є коротке вікно, коли `known` ще false. Restart у цьому вікні впаде з помилкою Claude, а не вб'є дані, і повторний Restart за секунду спрацює.
- `fetchSession` повертає повну деталь (з turns) і важкий для довгих сесій. Він викликається лише раз на таб на монтування; далі назву оновлюють WS-кадри.

## Notes

- Guard звужено: фаза пише нові `claudeSession.test.ts` і `TerminalDock.session.test.tsx`. Наявні тести залишаються захищеними поіменно, і `TerminalDock.test.ts` має проходити без змін.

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
  - "tools/swarmery/web/src/terminal/TerminalDock.window.test.tsx"
  - "tools/swarmery/internal/**/*.go"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
  - a backend change looks necessary
allow:
  - "tools/swarmery/internal/api/handlers.go"
  - "tools/swarmery/web/src/terminal/TerminalDock.test.ts"
  - "tools/swarmery/web/src/terminal/TerminalDock.restart.test.tsx"
```

## Forecast

```yaml
kind: prior
written_at: 2026-11-24T13:10:00Z
areas: [tools/swarmery/web/src/terminal]
files: [tools/swarmery/web/src/terminal/TerminalDock.tsx, tools/swarmery/web/src/terminal/claudeSession.ts, tools/swarmery/web/src/terminal/useTabSessionTitles.ts, tools/swarmery/web/src/terminal/claudeSession.test.ts, tools/swarmery/web/src/terminal/TerminalDock.session.test.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["--session-id reuse rejected inside the ingest window", "ws mock shape in tests"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-11-25T22:05:00Z
areas: [tools/swarmery/web/src/terminal]
files: [tools/swarmery/web/src/terminal/TerminalDock.tsx, tools/swarmery/web/src/terminal/claudeSession.ts, tools/swarmery/web/src/terminal/useTabSessionTitles.ts, tools/swarmery/web/src/terminal/claudeSession.test.ts, tools/swarmery/web/src/terminal/TerminalDock.session.test.tsx]
size_band: M
duration_band: 90m-4h
outcome: blocked
risks: ["protected TerminalDock.restart.test.tsx asserts the bare `claude` command for new / Restart / Start (lines 101, 120, 138); SC-6 and SC-8 contradict it and the guard forbids editing it", "--session-id reuse rejected inside the ingest window", "ws mock shape in tests"]
confidence: 0.8
```

## Decisions

- **D-10** (stop: protected-path) — SC-6 and SC-8 require `claude --session-id <uuid>`, but the guard-protected TerminalDock.restart.test.tsx asserts the bare `claude` command at lines 101 and 138, so the test suite cannot pass without editing it. → allow-add-to-scope

## Operator feedback (2026-11-26 00:03)

> продовжуй я запушав

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Operator feedback (2026-11-26 09:53)

> продовжуй

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Completion Report

**Status: done** (all non-[LAND] criteria ticked). Run 1 blocked on the protected `TerminalDock.restart.test.tsx`. The operator answered with D-10 (allow-add-to-scope), and run 2 updated its two stale assertions, so the whole suite is now green.

**What shipped** (commits `c57fa2ec` feature + `aee57839` restart-test update, branch `swarm/phase-54304`, already on `origin/swarm/phase-54304` up to `c57fa2ec`; `aee57839` is local, not pushed):
- `tools/swarmery/web/src/terminal/claudeSession.ts` (new): `CLAUDE_COMMAND` (moved here, re-exported from `TerminalDock.tsx` to avoid an import cycle), `newSessionId()`, `claudeCommandFor(tab, known)` and `shortTitle(title, 3, 32)`. The ellipsis counts toward `maxChars`, and a single over-long word is cut inside the word.
- `tools/swarmery/web/src/terminal/useTabSessionTitles.ts` (new): one `fetchSession(uuid)` per new session id. 200 gives `{title, known:true}`, 202 (`isPendingSession`) or 404 gives unknown, and any other error is ignored. `useLiveUpdates` frames `session_started`/`session_updated` are matched on `payload.sessionUuid`. A live frame wins over a fetch that resolves later. Reconnect does not refetch.
- `tools/swarmery/web/src/terminal/TerminalDock.tsx`:
  - `TermTab.sessionId?` with a doc comment.
  - `openClaudeTerminal` mints the id.
  - `commandFor(tab)` feeds the XTerm `initialInput`.
  - `bindSession` gives a legacy Claude tab an id via `onChange`.
  - `restartTab(tab)` and `startRun` use `claudeCommandFor`.
  - The tab caption is `shortTitle(title) ?? tab.label`, with the full title in the span's `title`. The close button's aria-label follows the caption.
- Tests (new): `claudeSession.test.ts` (12 tests) and `TerminalDock.session.test.tsx` (11 tests). The second covers: a new tab's `--session-id` command plus `sessionId` in its state, the rename flow, ignoring frames for other sessions, the title fetched on mount, Restart after a 200 sending `--resume`, `--resume` after a `session_started` frame, Start after a 404 sending `--session-id`, a 202 treated as unknown, a legacy tab getting an id on Start and on Restart, and a plain shell left untouched.

**Run 2 (D-10): restart-test update.** In `TerminalDock.restart.test.tsx`, the Start test (former line 101) now expects one send matching `/^claude --session-id [0-9a-f-]{36}\r$/`. The new-tab test (former line 138) now expects `initialInput` matching `/^claude --session-id [0-9a-f-]{36}$/`. Both test names now describe the session id. The legacy-tab Restart assertion (line 120, `'claude'`) is left as it is: that test's `onChange` is a no-op, so the tab never gets an id. The real binding on Restart is covered in `TerminalDock.session.test.tsx`.

**Verification (run 2, after `aee57839`)**
- `npm --prefix tools/swarmery/web test -- src/terminal`: **9 files, 141 passed (141)**. `TerminalDock.test.ts` still passes unchanged.
- `run lint`: exit 0 (`Checked 548 files … No fixes applied`; only the existing biome config-migrate notice).
- `run build`: exit 0 (`✓ built in 2.79s`; only the existing chunk-size warning).
- `run i18n:check` (run 1): 1300/1300, uk missing 0. No new messages, so the catalogs did not change.

**Re-verification after the operator feedback:** criteria 1–4 still hold. Their tests are among the 141 that passed, so none was unticked. Criterion 5 is now ticked.

**Run 3 (operator feedback 2026-11-26 09:53, «продовжуй»):** `origin/main` had moved to `96d20964`, the squash of phase 1 (#764), which the branch did not contain (L-93). That squash's tree is byte-identical to `8d52bf5a`, so I merged `origin/main` with the branch tree kept as it is (merge commit `ba0a900f`; `git diff --cached HEAD` was empty before the commit). The only conflict was `TerminalDock.tsx`, the same phase-1 hunks applied twice. I re-ran the suite after the merge: `test -- src/terminal` **9 files, 141 passed (141)**, `lint` exit 0 (548 files, no fixes), `build` exit 0 (`✓ built in 1.53s`). Criteria 1–5 still hold, so none was unticked. `ba0a900f` and `aee57839` are local and not pushed.

**SC / criteria:** satisfied: SC-6, SC-7, SC-8. D-10 is applied. D-2 is followed (the title comes from the daemon each time, and the saved label is never rewritten). [LAND] is left to the operator.

**Where reality diverged:** the plan's Notes assumed only `TerminalDock.test.ts` needed to pass unchanged. But `TerminalDock.restart.test.tsx` (phase 0's fix #762) checks the bare `claude` command, and this phase replaces exactly that by design. The prior forecast did not list the risk. The posterior forecast predicted the block (`outcome: blocked`). After D-10 the outcome became `done` in a second, short run that only edited the test.

**Deviations:** `restartTab` now takes the tab rather than its id, because it needs the tab to bind a session. `CLAUDE_COMMAND` moved to `claudeSession.ts` and is re-exported.

**Blocked calls:** a `sed` read of `internal/api/handlers.go` and `cat` of `TerminalDock.test.ts` were refused by phase-guard (Bash naming a protected path); I re-read them with Read. The first commit attempt was refused because its message named the protected test file. In run 2, a `grep` naming this phase doc was refused (`.swarmery/plan/**` is implicitly protected for Bash), and I used Read instead.

**Delegation cost:** none (no subagents).

**What would have made this cheaper:** a planning-time grep for `'claude'` assertions across `src/terminal/*.test.*` would have shown the conflict with SC-6. The plan would then have put `TerminalDock.restart.test.tsx` lines 101 and 138 in scope.

### Plan close-out verification (2026-12-01)

- [LAND] confirmed: PR #765 merged 2026-11-26 08:18Z (`b4f2f2af`), ancestor of origin/main. `aee57839`/`ba0a900f` (reported local above) went in with that squash. SC-6…SC-8 tests (`TerminalDock.session.test.tsx`, `claudeSession.test.ts`) present and green.
- Re-checked on origin/main `96d190ff` in a clean worktree (`npm ci`): `vitest run src/terminal src/workspace` → 411/411 passed (1 failure on the first cold run, 9 following runs green — see plan SUMMARY Found); full `vitest run` → 186 files / 2125 tests passed; `run build` ✓, `run lint` 556 files no fixes, `run i18n:check` uk Missing 0 in all 4 catalogs. The installed daemon (build `0.2.2-282-g22c69601`) contains this work.
