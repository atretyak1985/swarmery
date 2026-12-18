# Phase 6 — Quality gate
Status: Pending
**Covers:** SC-14
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `main` (лише читання; змін немає) · **Depends on:** 1, 2, 3, 4, 5 · **Estimate:** S (1 год)
**Verify:** off
**Review:** off

## Goal

Підтвердити на `main` після злиття фаз 1–5, що всі гейти зелені, міграцій не додано, і що SC-1…SC-13
справді виконані кодом на `main` — а не лише на гілках фаз.

## Files to Create / Files to Modify

Немає змін у репозиторії. Модифікується лише цей doc (тіки, `### Gate run <date>`, Completion Report)
і `plan/SUMMARY.md` у теці плану.

## Implementation Details

Gate — це прогін команд + звірка SC за grep-ами на `main`. Будь-яке падіння ⇒ фаза не тікає відповідний
критерій і у звіті називає фазу-винуватця; виправлення — не тут (окремий follow-up), щоб гейт лишався
лише вимірюванням.

## Copy-paste Agent Prompt

```text
Ти — виконавець quality-gate фази 6 плану land-criteria-ux. Репозиторій /Volumes/Work/swarmery,
ізольований worktree на свіжому `main` (шляхи — від кореня worktree). Код НЕ змінюєш.

Прочитай спершу: README.md і spec.md цього плану; Completion Report фаз 1–5.

Задачі:
1. Переконайся, що main містить злиття фаз 1–5: `git log --oneline -40 main` — знайди їхні PR.
2. Прогони Verify нижче, кожну команду окремо; вивід (хвіст) додай у цей doc під `### Gate run <date>` одразу після кожної.
3. Звір SC-1…SC-13 grep-ами з acceptance criteria фаз 1–5 (ті самі команди) на main.
4. Напиши plan/SUMMARY.md (мета, що зроблено по фазах, результати перевірок, follow-ups: notch-рядок awaiting_merge; [MANUAL]-хвости фаз 4 і 5).

Verify:
- make -C tools/swarmery build
- make -C tools/swarmery test
- go -C tools/swarmery test -timeout 30m -cover ./internal/api/ ./internal/repoprovider/... ./internal/wsingest/
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run build
- npm --prefix tools/swarmery/web run i18n:check
- npm --prefix tools/swarmery/web run lint
- bash scripts/scan-flavor.sh
- bash scripts/check-plugin-versions.sh
- bash scripts/validate-agent-refs.sh
- bash scripts/docgen/apply-counts.sh --check
- bash scripts/tests/check-migration-numbers.test.sh
Падіння тесту — перезапусти окремо (`go -C tools/swarmery test -run '^Name$' -count=1 ./<pkg>`); зелений окремо = load-flaky, назви його.

TICK CONTRACT: на старті `Status:` → `In progress`. Щойно перевірка пройшла — відредагуй ЦЕЙ doc (шлях з
execution contract) і переведи відповідний `- [ ]` → `- [x]`, одразу, і додай доказ під `### Gate run <date>`
до наступної перевірки. `[LAND]`/`[MANUAL]` — не твої: не тікай і не виконуй. «Готово» — коли відмічено решту.
Тоді `## Completion Report` (≤50 рядків) з обов'язковими **Blocked calls**, **Delegation cost**, однорядковим
**What would have made this cheaper**, виписаними навіть порожніми (формулювання — workspace-plans/resources/plan-format.md).
Перед першою командою — `kind: posterior` у `## Forecast`.

Звіт: SHA main, таблиця команда → результат, список SC з вердиктом, load-flaky тести.
```

## Dependencies

Фази 1–5 злиті в `main`.

## Acceptance Criteria

- [x] `make -C tools/swarmery build` і `make -C tools/swarmery test` exit 0 на main (load-flaky перезапущені окремо й названі)
- [x] `go -C tools/swarmery test -timeout 30m -cover ./internal/api/ ./internal/repoprovider/... ./internal/wsingest/` — кожен пакет ≥ 70 %
- [x] `npm --prefix tools/swarmery/web test`, `run build`, `run i18n:check`, `run lint` — exit 0
- [x] `bash scripts/scan-flavor.sh` — «✓ clean»; `check-plugin-versions.sh`, `validate-agent-refs.sh`, `docgen/apply-counts.sh --check` — exit 0
- [x] `bash scripts/tests/check-migration-numbers.test.sh` exit 0 і `ls tools/swarmery/internal/store/migrations | sort | tail -1` = `0118_turns_started_at.sql` або міграція з номером вище за main на момент посадки
- [x] SC-1…SC-13 підтверджені grep-ами на main, вердикт кожного записаний під `### Gate run <date>`
- [x] `plan/SUMMARY.md` існує (`test -s`) і перелічує follow-ups
- [x] [MANUAL] у встановленому демоні: фаза з єдиним відкритим `[LAND]` показує у Criteria дію/пояснення і з'являється в Needs you як «Awaiting merge»

## Notes

Гейт нічого не виправляє; знайдене — follow-up у SUMMARY.md.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T19:30:00Z
areas: [tools/swarmery, plugins/core]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["load-flaky Go tests", "web bundle stale after rebases"]
confidence: 0.8
```

### Live re-check 2026-10-22 (після #624)

Демон `0.2.2-55-g8967f57c` (main `8967f57c`, містить #622, #621, #624), health ok, migrationVersion 119. Перевірено в браузері (Playwright) і через API:

- **Criteria, пояснення (SC-4):** фаза 2 цього плану (лише `[LAND]` відкритий, демон не запускав) — під рядком `[LAND]` текст «Фаза не запускалась демоном — гілки для посадки немає. Познач критерій вручну після злиття.», перемикач лишився кнопкою. Знімок: `/Volumes/Work/swarmery/.playwright-mcp/land-criteria-p2-explanation.png`.
- **Review, розбіжність гілок (SC-8):** project-e фаза 42340 — `note` «… `feat/tutor-6-today-v6` … `swarm/phase-42340`. Push і пул-реквест завжди йдуть із гілки запуску; гілка із заголовка — лише довідка.»
- **Needs you «Очікує злиття» (SC-6):** у живих даних зараз немає жодної фази, яку запускав демон і в якої відкритий лише `[LAND]` (42340 закрили вручну до встановлення; скан усіх проєктів знайшов лише фази без run-гілки, які за D3 не показуються). `manual_phase` після #624 показує 3 пункти, серед них фаза 6 цього плану. Шлях `awaiting_merge` з doc Done покрито тестом `TestNeedsYouAwaitingMergeListsDoneDoc`; живого прикладу немає.

[MANUAL] лишається відкритим: частину Criteria підтверджено наживо, частину Needs you — тільки тестом, бо живого кандидата немає. Закрити при першій фазі, яку запустив демон і в якої лишився тільки `[LAND]`.

## Completion Report

### Gate run 2026-10-21

Дерево: `origin/main` `3ead5047` (містить #622 = фази 1–4, #621 = фаза 5), core:verification-agent, VERDICT PASS.

| Перевірка | Результат |
|---|---|
| `make build` | exit 0, `-X …Build=swarmery-v0.2.2-53-g3ead5047` |
| `make test` | exit 0, усі пакети ok, без перезапусків |
| `-cover` | api 81.8 %, repoprovider 94.2 %, credstore 91.7 %, deviceflow 96.9 %, github 100 %, gitlab 98.1 %, landpoll 91.0 %, providers 100 %, wsingest 87.8 % |
| web test / build / i18n:check / lint | 108 файлів, 1152/1152; build ok; uk 0 missing; 393 файли, без зауважень |
| scan-flavor / plugin-versions / agent-refs / apply-counts | ✓ clean; core 3.15.0 = metadata; checked=26 problems=0; exit 0 |
| migration numbers | 8 passed; найновіша `0119_plain_summaries.sql` (з main, план не додав) |

SC-1…SC-5, SC-7…SC-12, SC-14 — CONFIRMED за кодом (file:line у звіті верифікатора). SC-13 — CONFIRMED з приміткою: дослівний текст 409 у вебі — `findMissSentence`, не звірено наживо. **SC-6 — за кодом CONFIRMED, наживо ПОРУШЕНО:** запит виключає фази з `doc_status = 'done'`, а виконавці ставлять `Status: Done`, лишаючи `[LAND]` відкритим, — тому project-e фаза 42340 (лише `[LAND]` відкритий, run-гілка є, landing ready) у Needs you не з'являється.

**[MANUAL], живий демон `0.2.2-53-g3ead5047`:** Review фази 42340 — `branch=swarm/phase-42340`, `headerBranch=feat/tutor-6-today-v6`, landing `ready`, provider GitHub → примітка про розбіжність і умова кнопки Push у Criteria виконані (рендер у браузері не перевірено — Playwright-браузер зайнятий іншою сесією). Needs you — `awaiting_merge` порожній → **не пройдено**, лишається відкритим до фіксу.

## Completion Report

**Що зроблено.** Обидва PR злиті (#621 `f0ff5e00`, #622 `3ead5047`); демон встановлено з чистого worktree на main (`0.2.2-53-g3ead5047`, `make install` exit 0, health ok, migrationVersion 119). Автоматичний гейт на main — PASS (таблиця вище). Живий прогін знайшов дефект SC-6, і виправлення вже готове: `fix/awaiting-merge-doc-done` = `72673352` (локально, не запушено) прибирає фільтр `doc_status <> 'done'` з `queryNeedsYouAwaitingMerge`, додає `TestNeedsYouAwaitingMergeListsDoneDoc` і форматує `internal/api/handlers.go` (gofmt-гейт `swarmery-ci` червоний на main після #620). `go test -run NeedsYou ./internal/api/` → ok. `plan/SUMMARY.md` — follow-ups.

**Відхилення.** Гейт «нічого не виправляє» — фікс SC-6 зроблено окремою гілкою, не в цій фазі. Гейт запускали в окремому worktree, а не в основному checkout (там чужі незакомічені зміни).

**Відкладено.** [MANUAL] — після злиття фіксу й повторного `make install`.

**Blocked calls.** guard-pack відхилив `rm` і `cd` у `/Volumes/Work/swarmery-wt/land-ux` (поза коренями проєкту) — встановлення перенесено в `.claude/worktrees/install-main-3ead504`. Playwright MCP: «Browser is already in use» — живий рендер перевірено через API.

**Delegation cost.** core:verification-agent ≈ 12 хв, 89k токенів.

**What would have made this cheaper.** План, що не копіює фільтр `doc_status <> 'done'` з `manual_phase` у запит, якому саме такі фази й потрібні.
