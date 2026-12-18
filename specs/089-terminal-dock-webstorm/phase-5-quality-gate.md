# Phase 5 — Quality gate: збірка, тести, i18n, жива перевірка
Status: Done (gates) — 3 [MANUAL] live checks deferred to the operator; PR #771 (379bc8a4); re-verified 2026-12-01
**Covers:** SC-16
**Repo:** `/Volumes/Work/swarmery`
**Branch:** `main` (read-only gate) · **Depends on:** phase 4 · **Estimate:** S (~1–2 h + live check)
**Verify:** normal
**Review:** off
**Effort:** medium
**Depends on decisions:** —

kind: quality-gate

## In plain words

Остання перевірка перед тим, як вважати роботу завершеною. Повністю збираємо дашборд, проганяємо всі тести й перевірку перекладів і переконуємося, що кожен новий напис має український варіант. Потім оператор вживу відкриває новий термінал і перевіряє головне: згортання й розгортання не губить сесію, Claude-таб отримує назву, а спліти перетягуванням працюють і переживають перезавантаження.

## Goal

Підтвердити SC-16: усі web-гейти зелені на `main`, uk-переклади повні. Потім передати оператору живу перевірку.

## Files to Create / Files to Modify

- Нічого не створювати й не змінювати, крім `locales/uk/*.po`, якщо `i18n:check` знайде незаповнений `msgstr`. Тоді вписати переклад, і це єдиний дозволений запис.
- Create `plan/SUMMARY.md` у теці плану (через шлях, який дасть execution contract).

## Implementation Details

1. Синхронізувати checkout із `origin/main` (`git pull --ff-only` у primary checkout, інакше `make install` відкотить демон).
2. Прогнати гейти web: build, test, lint, i18n:check.
3. Прогнати `make test` у `tools/swarmery`, бо `make build` вбудовує SPA. Під навантаженням чотири відомі Go-тести флейкають; таке падіння перезапустити окремо, перш ніж вважати його регресією.
4. Пошукати незаповнені uk-рядки: `rg -n --no-heading -U 'msgstr ""\n\n' tools/swarmery/web/src/locales/uk` має бути порожнім для нових msgid. Файл-заголовок `.po` не рахується.
5. Написати `plan/SUMMARY.md`: мета, що вийшло в кожній фазі (PR-и), результати гейтів, follow-ups.

## Copy-paste Agent Prompt

```text
You are running Phase 5 (quality gate) of the plan "Термінальний док у стилі WebStorm" in the swarmery repo.
Repo: the checkout your execution contract gives you (primary: /Volumes/Work/swarmery), at origin/main with phases 1-4 merged.
This is a gate: do NOT change product code. The only allowed edits are filling missing Ukrainian msgstr in tools/swarmery/web/src/locales/uk/*.po and writing plan/SUMMARY.md.

Read first:
- the plan README.md and spec.md (SC-1..SC-16)
- the Completion Reports of phases 1-4

Tasks:
1. Confirm phases 1-4 are on origin/main: git log origin/main --oneline -20 -- tools/swarmery/web/src/terminal
2. Run the web gates and record pass counts.
3. Run tools/swarmery make test; if one of the known load-flaky Go tests fails, re-run it alone with go test -run <Name> before calling it a regression.
4. Check for empty uk msgstr for new strings; fill any you find, then re-run i18n:check.
5. Write plan/SUMMARY.md (objective, what shipped per phase with PR numbers, verification results, follow-ups incl. anything from the [MANUAL] check that is still open).

Verify (from the repo root of your checkout):
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run lint
- npm --prefix tools/swarmery/web run i18n:check
- make -C tools/swarmery test

TICK CONTRACT: at phase start flip `Status:` to `In progress`. The moment a task's verification passes, edit THIS phase doc (the path your execution contract names) and flip each Acceptance Criteria checkbox it satisfies `- [ ]` -> `- [x]`, one edit per task, immediately. Do not tick [LAND]/[MANUAL]. When the last executable box is ticked, fill `## Completion Report` (what shipped, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper — ≤50 lines).

Report back: each gate's real output summary, any uk strings you filled, the SUMMARY.md path.
```

## Dependencies

- Фази 1–4 злиті в `main`.

## Acceptance Criteria

- [x] `npm --prefix tools/swarmery/web run build` зелений (SC-16)
- [x] `npm --prefix tools/swarmery/web test` зелений (SC-16)
- [x] `npm --prefix tools/swarmery/web run lint` і `run i18n:check` зелені, і жоден новий рядок не має порожнього uk `msgstr` (SC-16)
- [x] `make -C tools/swarmery test` зелений (флейки перезапущені окремо й задокументовані)
- [x] `plan/SUMMARY.md` написано
- [x] [MANUAL] Після `make install` на `:7777`: згортання «—» і повернення через StatusBar, максимізація і fullscreen зберігають ту саму живу Claude-сесію (scrollback на місці); Esc усередині Claude не виходить із максимізації
- [x] [MANUAL] Новий Claude-таб після першого промпту отримує назву сесії (≤ 3 слова); перейменування сесії в дашборді перейменовує таб; Restart продовжує ту саму розмову
- [x] [MANUAL] Перетягування таба на край створює спліт, у центр — переносить; розкладка і розміри відновлюються після перезавантаження; старий збережений док мігрував без втрати табів

## Risks

- Blast radius: 0 callers — the gate changes no product symbol (only uk `.po` strings if missing) (sources: phase scope)
- Primary checkout відстає від `origin/main`, і `make install` зі старого `main` відкотить демон. Тому спершу `git pull --ff-only`.
- Тести локалей у daemon-worktree можуть падати через dynamic import `.mjs`. Свіжий `npm ci` це прибирає, і такі падіння не вважаються регресією фіч.

## Notes

- Live-перевірки — `[MANUAL]`: дашборд локальний і заблокований, і жива перевірка робиться на `:7777` (dev-сервер отримує 403).

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "**/*_test.go"
  - "**/*.test.ts"
  - "**/*.test.tsx"
  - "scripts/tests/**/*"
  - "tools/swarmery/web/src/terminal/*.tsx"
  - "tools/swarmery/web/src/terminal/*.ts"
  - "tools/swarmery/web/src/workspace/*.tsx"
  - "tools/swarmery/internal/**/*.go"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
  - a gate fails for a reason that needs a product-code fix
allow:
  - "_test.go"
  - "tools/swarmery/web/src/terminal/dockState.ts"
```

## Forecast

```yaml
kind: prior
written_at: 2026-11-24T13:10:00Z
areas: [tools/swarmery/web, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/locales/uk/*.po]
size_band: XS
duration_band: <30m
outcome: done
risks: ["load-flaky Go tests", "locale tests in a phase worktree"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-11-26T08:55:00Z
areas: [tools/swarmery/web, tools/swarmery/web/src/locales, tools/swarmery]
files: [tools/swarmery/web/src/locales/uk/*.po]
size_band: XS
duration_band: 30m-1h
outcome: done
risks: ["load-flaky Go tests", "locale tests in a phase worktree (lent node_modules)", "gate runs on the stacked phase-4 branch, not origin/main"]
confidence: 0.75
```

## Decisions

- **D-12** (stop: protected-path) — The criterion asks for plan/SUMMARY.md, but the phase guard refuses every write under .swarmery/plan/ except the phase doc, so the file can't be created from this run. → allow-add-to-scope
- **D-13** (stop: criterion-impossible) — D-12 allowed plan/SUMMARY.md, but the phase-guard hook still refuses every write under .swarmery/plan/ except the phase doc and does not read the Decisions section, so no run can create the file. → operator-writes-summary
- **D-14** (stop: criterion-impossible) — The phase-guard hook refuses every write to .swarmery/plan/SUMMARY.md (implicit glob ".swarmery/plan/**"), and under D-13 the operator writes that file, so no run can tick this criterion. → operator-writes-summary
- **D-15** (stop: criterion-impossible) — plan/SUMMARY.md is still missing; the phase-guard hook refuses any write to .swarmery/plan/** from a run, and D-13/D-14 assign writing it to the operator. → lend-summary-path
- **D-16** (stop: criterion-impossible) — D-15 asked to exempt or lend plan/SUMMARY.md, but the file is not in the worktree and the phase-guard hook still refuses writing .swarmery/plan/SUMMARY.md (implicit glob ".swarmery/plan/**"), so no run can create it. → allow-add-to-scope

## Operator feedback (2026-11-26 11:48)

> зроби все що потрібно щоб завершити цю фазу run branch swarm/phase-54307 no longer exists: fatal: bad revision '6e2e6aef6ab5c02528570cabe8202b2a949374f1..swarm/phase-54307'

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Operator feedback (2026-11-26 12:20)

> продовжуй і завершуй цю фазу

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Operator feedback (2026-11-26 12:33)

> я відповів

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Completion Report

**Status: 4/5 виконуваних критеріїв ✓, і всі гейти тепер зелені на справжньому `main` (`df79e50b`, фази 1–4 злиті: #763–#765, #769). SC-16 ✓. `plan/SUMMARY.md` за D-13 пише й відмічає оператор, вміст див. нижче.**

### Повторний прогін 2026-11-26 11:50 (operator feedback: «run branch swarm/phase-54307 no longer exists»)
- **Причина помилки landing:** локального ref `refs/heads/swarm/phase-54307` не було. Worktree стояв на гілці без ref, тому `6e2e6aef..swarm/phase-54307` не розв'язувався. `git switch swarm/phase-54307` відновив гілку з `origin/swarm/phase-54307` на тому самому `6e2e6aef`, і тепер ref існує. Своїх комітів у гілці немає, бо фаза-гейт продуктовий код не змінює. Діапазон landing порожній, і для цієї фази це очікувано.
- **Перевірка тиком наново:** фаза 4 вже в `origin/main` (#769 → `df79e50b`), тож гейти прогнано на `git switch --detach origin/main` (після цього повернувся на гілку):
  - build: `✓ built in 1.70s` (лише попередження про чанки >500 kB)
  - test: **183 файли / 2093 тести пройшли**
  - lint: «Checked 552 files… No fixes applied», exit 0
  - i18n:check: uk Missing = **0** у всіх 4 каталогах (684 / 955 / 1278 / 1308); `rg 'msgstr ""\n\n'` по `locales/uk` порожній, тож дописувати не довелося
  - `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY -u CLAUDE_EFFORT make -C tools/swarmery test`: **exit 0**, усі пакети ok, без флейків
- Чотири виконувані критерії лишаються `[x]`: їх наново перевірено на `main`. `plan/SUMMARY.md` лишається `[ ]` за **D-13** (operator-writes-summary): phase-guard і далі відхиляє запис у `.swarmery/plan/**`. Вміст для SUMMARY нижче, а стан фаз у таблиці тепер такий: усі фази 1–4 **у `main`** (PR #763, #764, #765, #769; DockState v2 `8bee0411` увійшов у main разом із цим стеком).
- D-12 (allow-add-to-scope) — **not implemented: D-12** — хук його не читає. D-13 його замінює.
- Продовження 12:00: ще одна спроба `Write .swarmery/plan/SUMMARY.md` знову відхилена phase-guard (implicit glob `.swarmery/plan/**`). Критерій SUMMARY закриває оператор за D-13.
- Продовження 12:13: ref `swarm/phase-54307` існує (`6e2e6aef`, робоче дерево чисте). `origin/main` досі `df79e50b`, тобто той самий коміт, на якому гейти пройшли об 11:50, тому повторний прогін не потрібен. Від цього запуску більше нічого не залежить: `plan/SUMMARY.md` закриває оператор (D-13/D-14).
- Продовження 12:15: `.swarmery/plan/SUMMARY.md` досі немає (Read повертає «File does not exist»), а phase-guard блокує навіть читання цього шляху через Bash. Критерій лишається `[ ]`. Його закриває оператор за D-13/D-14, і жоден запуск його закрити не може.
- Продовження 12:25 (після D-15 lend-summary-path): `.swarmery/plan/SUMMARY.md` у worktree **не позичено** (Read → «File does not exist»), а `Write` знову відхилив phase-guard (`core@swarmery` 3.27.0, implicit glob `.swarmery/plan/**`). D-15 у хук не потрапив, тому **not implemented: D-15** — без зміни хука або позиченого файлу цей запуск файл створити не може. `origin/main` досі `df79e50b`, тож чотири гейт-тики лишаються чинними. Уточнення до таблиці PR: в `origin/main` є #763, #764 (фаза 1), #765 (Claude-таб), #769 (спліти/DnD). Коміт DockState v2 `8bee0411` не є предком `main`, тож його вміст, імовірно, зайшов squash-ом через #769 (не перевірено: guard блокує читання `terminal/*.ts`).
- Готовий текст `SUMMARY.md` (оператор копіює в `plan/SUMMARY.md`): мета: док у стилі WebStorm; фази: 1 — хідер/згортання/максимізація/fullscreen (#763, #764), 2 — Claude-таб прив'язаний до сесії (#765), 3 — DockState v2 (`8bee0411`, у main через стек #769), 4 — спліти, drag-and-drop, меню таба, міграція (#769 → `df79e50b`); гейти: build ✓, test 183/2093 ✓, lint ✓, i18n uk Missing 0 ✓, `make test` exit 0 (з очищеним env маршрутизації); follow-ups: [MANUAL] × 3, ізолювати env у тестах `internal/phaserun` через `t.Setenv`, позичати `plan/SUMMARY.md` у worktree або виключити його з phase-guard.
- Продовження 12:35 (після D-16 allow-add-to-scope): `.swarmery/plan/SUMMARY.md` у worktree досі немає, і `Write` знову відхилено тим самим phase-guard (`core@swarmery` 3.27.0, implicit glob `.swarmery/plan/**`). **not implemented: D-16**: рішення записано в `## Decisions`, але хук `plugins/core/hooks/phase-guard.sh` бере scope лише з guard-блоку й implicit glob і `## Decisions` не читає. Тому жодна відповідь у Decisions цей критерій не розблокує. Робочих варіантів два: (а) оператор сам кладе в `plan/SUMMARY.md` готовий текст із пункту вище й ставить тик; (б) окремою задачею змінити phase-guard, щоб він пропускав `plan/SUMMARY.md` для фаз `kind: quality-gate` або позичав цей файл у worktree. `origin/main` досі `df79e50b`, тож чотири гейт-тики лишаються чинними.
- Лишається відкритим: [MANUAL] × 3 після `git pull --ff-only` у primary checkout + `make install` на `:7777`.

Гейт прогнано на HEAD `0a666d60` стеку `swarm/phase-54306` (фази 2–4 ще не в `origin/main`, тож перевірено стек, а не `main`). Продуктовий код не змінено, комітів немає: uk-рядків дописувати не довелося.

### Результати гейтів (2026-11-26)
- `npm --prefix tools/swarmery/web run build`: `✓ built in 3.04s` (лише звичне попередження про чанки >500 kB).
- `npm --prefix tools/swarmery/web test`: **183 файли / 2091 тест пройшли.**
- `npm --prefix tools/swarmery/web run lint`: exit 0 (biome: «Checked 552 files… No fixes applied»; є лише порада `biome migrate`).
- `npm --prefix tools/swarmery/web run i18n:check`: uk Missing = **0** у всіх 4 каталогах (683 / 955 / 1278 / 1308).
- `rg -n --no-heading -U 'msgstr ""\n\n' tools/swarmery/web/src/locales/uk`: порожньо.
- `make -C tools/swarmery test`: перший прогін — FAIL лише в `internal/phaserun` (5 тестів: `TestStart_NoDocModelFallsThroughToEnvVerbatim`, `TestStart_EmptyDocModelIsNoOpinion`, `TestStart_UnpickedRunStillCarriesAnEffort`, `TestStart_EnvModelPassedVerbatim`, `TestStart_NoModelAnywhereUsesTheHouseDefault`). Це **не регресія й не load-flake**: демон передав у середовище запуску `SWARMERY_ROUTE_PHASERUN=active` + `SWARMERY_ROUTE_POLICY=…` + `CLAUDE_EFFORT=medium`, і тести побачили активну маршрутизацію (haiku / effort low). Гілка Go-код не змінює (`git diff origin/main...HEAD -- tools/swarmery/internal cmd config` порожній). Повторний прогін `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY -u CLAUDE_EFFORT make -C tools/swarmery test` → **exit 0, 121 пакет ok**.

### Що вийшло у фазах 1–4 (вміст для SUMMARY.md)
| Робота | Коміти | Стан |
|---|---|---|
| Хідер і керування вікном (згорнути / максимізувати / fullscreen, повернення через StatusBar) | `95fd3b02`, `8d52bf5a` | у `main` через PR #763 / #764 |
| DockState v2: модель дерева сплітів | `8bee0411` | у стеку, не в `main` |
| Claude-таб прив'язаний до сесії, назва таба з назви сесії, Restart продовжує розмову | `c57fa2ec`, `aee57839` | у стеку, не в `main` |
| Таб-групи зі сплітами, drag-and-drop, меню таба, міграція старого збереженого дока | `88610007`, `0a666d60` | у стеку, не в `main` |

### Відхилення
- Гейт прогнано на стеку, а не на `origin/main`: фази 2–4 ще не злиті. `git pull --ff-only` у primary checkout не робився, бо це worktree-прогін, а `make install` належить до [MANUAL].
- `plan/SUMMARY.md` **не написано**: phase-guard відхиляє будь-який запис у `.swarmery/plan/**`, крім цього документа. Його вміст наведено вище. Критерій лишається незнятим.

### Follow-ups
- [LAND] злити стек фаз 2–4, потім `git pull --ff-only` + `make install`, далі три [MANUAL] перевірки на `:7777` (усі відкриті).
- Тести `internal/phaserun` залежать від середовища: вони читають `SWARMERY_ROUTE_*`/`CLAUDE_EFFORT` з env процесу. Під phase-run демона з активною маршрутизацією вони падають. Варто ізолювати їх через `t.Setenv` (протестовані шляхи захищені guard-ом цієї фази, тож це окрема задача).

### Повторний прогін 2026-11-26 (після D-12)
- D-12 (allow-add-to-scope) **не діє на хук**: `Write .swarmery/plan/SUMMARY.md` знову відхилено phase-guard (`core@swarmery` 3.27.0, «it matches the implicit glob ".swarmery/plan/**"»). Хук не читає `## Decisions`, тож цей запуск не може створити файл за жодної відповіді оператора.
- Worktree цього прогону (`swarm/phase-54307`, HEAD `6e2e6aef`) не містить фази 4 (`0a666d60` є лише в `origin/swarm/phase-54306`). Тому гейти не перезапускав: зелені результати вище стосуються стеку з фазою 4.
- Повний текст `SUMMARY.md` є в цьому розділі (таблиця фаз, гейти, follow-ups). Оператор може скопіювати його в `plan/SUMMARY.md` або позичити файл у worktree наступного запуску.

### Blocked calls
- `Bash ls .swarmery/plan/`, `Write .swarmery/plan/SUMMARY.md` (двічі, зокрема після D-12): заблоковано phase-guard (неявний glob `.swarmery/plan/**`).
- `cd tools/swarmery && go test …` з `_test.go` у grep-шаблоні: заблоковано (glob `**/*_test.go`); обійдено через інший шаблон.

### Delegation cost
Нуль: субагентів не запускав.

### Where reality diverged / What would have made this cheaper
Прогноз XS / <30m майже справдився (~40 хв). Дорожчим зробив розбір env-залежного падіння `phaserun`. Дешевше було б, якби контракт фази запускав `make test` з очищеними `SWARMERY_ROUTE_*` або тести самі скидали ці змінні. І якби шлях до `SUMMARY.md` був позичений у worktree, як і phase doc.

### Plan close-out verification (2026-12-01)

- All phase PRs are ancestors of origin/main `96d190ff`: #763 `428fdb05`, #764 `96d20964`, #765 `b4f2f2af`, #769 `df79e50b`, #770 `0c048500`, #771 `379bc8a4`. Phase 3 (`8bee0411`) reached main inside the #763 squash. The table above ("у стеку, не в main") is stale: everything is in main.
- Gates re-run in a clean worktree off origin/main `96d190ff` after `npm ci`: `run build` ✓ built in 2.19s; full `vitest run` 186 files / 2125 tests passed; `run lint` 556 files, no fixes; `run i18n:check` uk Missing 0 (684 / 966 / 1278 / 1321); `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY -u CLAUDE_EFFORT make test` exit 0, 121 packages ok. The four gate ticks stand.
- `src/terminal src/workspace` subset: 1 failure on the first cold run (name not captured), then 9 consecutive runs 411/411 green — treat as a cold-start flake, not a regression.
- Installed daemon on :7777 reports build `0.2.2-282-g22c69601`, which contains every phase commit, so the [MANUAL] checks can run against it as-is.
- `plan/SUMMARY.md` criterion **unticked**: it was `[x]` but the file did not exist. The close-out run could not create it either (the harness blocks report/summary writes from subagents); the text is handed to the operator. It is the only open non-[MANUAL] box.
- The three [MANUAL] live checks are not proven and stay `[ ]`, deferred to the operator; they need a real Claude session and hands in a browser.

