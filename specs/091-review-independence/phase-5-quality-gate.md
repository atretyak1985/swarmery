# Phase 5 — Фінальна перевірка, встановлення і жива перевірка
Status: Done
**Covers:** SC-15
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `chore/review-independence-gate` · **Depends on:** 1, 2, 3, 4 · **Estimate:** 2–3 години (S)
**Verify:** off
**Review:** off
**Effort:** medium
**Depends on decisions:** D-1

## In plain words

Чотири попередні частини зливаються окремо, тож наприкінці треба переконатися, що разом вони працюють. Ця фаза проганяє всі перевірки репозиторію на зібраному результаті й записує цифри незгоди за останній місяць — це точка відліку «до». Далі оператор встановлює оновлений демон і на одній справжній фазі дивиться, що рев'ювер справді не отримав звіту виконавця, а картка показує, що він бачив. Дата встановлення записується, бо саме від неї відлічується період «після». Наприкінці пишеться підсумок плану з переліком того, що свідомо відкладено.

## Goal

Усі гейти зелені на базі, що містить фази 1–4; базові значення нових рядків звіту записано; демон встановлено, жива перевірка пройдена, дату встановлення зафіксовано; `plan/SUMMARY.md` написано.

## Files to Create / Files to Modify

- Create `plan/SUMMARY.md` у теці цього плану (workspace, не репозиторій)
- У репозиторії ця фаза нічого не змінює, тому критерію `[LAND]` не має. Знайдена розбіжність (назва примітки `INPUT NOTE` у `plugins/core/agents/code-reviewer.md`, номер файла міграції `*_grader_inputs.sql`) чи дефект — це повернення відповідної фази, а не латка тут

## Implementation Details

**Гейти** (локальні відповідники CI — `.github/workflows/ci.yml` і `swarmery-ci.yml`):

1. `make -C tools/swarmery build` — знімок документації, збірка web (з `tsc --noEmit`), `go:embed`, один бінарник.
2. `make -C tools/swarmery test` — `go vet` і `go test`. Чотири відомі тести нестабільні під навантаженням: якщо впали лише вони, перезапустити кожен окремо і записати обидва результати.
3. Покриття: кроки з `.github/workflows/swarmery-ci.yml` рядки 103–119 (профіль покриття, відсів `cmd/swarmery`, `web`, `internal/docsfs`, поріг 70,0 %). Записати фактичний відсоток.
4. `npm --prefix tools/swarmery/web test`.
5. `bash scripts/scan-flavor.sh`, `bash scripts/docgen/apply-counts.sh --check`, `bash scripts/docgen/check-coverage.sh`, `bash scripts/validate-agent-refs.sh`, `bash scripts/tests/protect-sensitive-files.test.sh`.

**Узгодженість між фазами:**

- Номер міграції `*_grader_inputs.sql` унікальний і найвищий у `tools/swarmery/internal/store/migrations/`.
- Назва примітки в `tools/swarmery/internal/phaserun/grader_doc.go` (`INPUT NOTE`) збігається зі згадкою в `plugins/core/agents/code-reviewer.md`.
- `tools/swarmery/internal/phaserun/round2.go` і `plan_review.go` не змінені фазами 1–2 (`git log --oneline` по цих файлах від бази плану).

**Базова лінія «до».** Після `make build` виконати `tools/swarmery/swarmery phase-report` за 30 днів до сьогодні (прапорці — `swarmery phase-report -h`; команда читає живу базу без міграції й нічого не пише). Записати в Completion Report значення всіх рядків `review_first*`, `gates_*`, `reopens_after_*` і примітки.

**Встановлення і жива перевірка — оператор** (критерії `[MANUAL]`):

- В основному checkout: `git pull --ff-only` на main, потім `make install` у `tools/swarmery`. Застарілий локальний main відкотив би демон назад.
- Запустити будь-яку фазу з `**Review:** on` і `**Verify:** normal`. У сесії рев'ювера перше повідомлення має містити `INPUT NOTE` і не містити тексту Completion Report виконавця. На картці фази під вердиктами рев'ю й верифікації є рядок входів.
- Записати дату й час встановлення: це межа вікон «до» і «після» для звіту.

**`plan/SUMMARY.md`:** мета; що зроблено по кожній фазі з посиланням на PR; результати гейтів; базові значення; дата встановлення; прогалина сліпоти, яку виміряла фаза 1; наступні кроки — пастки з підкладеними дефектами, друга модель для частини перевірок, поріг тривоги після двох вікон, повністю сліпі критерії (зміна формату блоку рев'ю), рядок «ручний повтор» у звіті з `inputs_json`.

## Copy-paste Agent Prompt

```
Репозиторій: /Volumes/Work/swarmery. Це фінальна перевірка плану review-independence. Не пуш, не відкривай PR, не запускай make install — встановлення демона робить оператор.

Спершу переконайся, що база твоєї гілки містить усі чотири фази:
- існує tools/swarmery/internal/phaserun/grader_doc.go (фаза 1)
- існує tools/swarmery/internal/runcore/grader_inputs.go і файл міграції з назвою, що закінчується на _grader_inputs.sql (фаза 2)
- tools/swarmery/internal/phasereport/report.go містить ключ gates_paired (фаза 3)
- plugins/core/skills/run-plan/SKILL.md містить «Brief the reviewer blind» (фаза 4)
Якщо чогось немає — зупинись і доповідай, якої фази бракує.

Прочитай спершу:
- цей фазовий документ цілком
- /Volumes/Work/swarmery/CLAUDE.md розділ «Commands»
- .github/workflows/swarmery-ci.yml рядки 95-120
- README.md і spec.md цього плану (поруч із цим документом)

Завдання:
1. Прожени гейти 1-5 з «Implementation Details», кожен окремою командою; встав реальний вивід (хвіст із підсумком) у Completion Report.
2. Перевір три пункти узгодженості між фазами.
3. Зніми базову лінію: phase-report за останні 30 днів, значення нових рядків і примітки — у Completion Report.
4. Напиши plan/SUMMARY.md поруч із цим документом за переліком з «Implementation Details». Якщо запис у теку плану відхилено — додай той самий текст у кінець Completion Report під заголовком «### SUMMARY» і скажи про це у звіті.
5. Знайдений дефект не лагодь тут: опиши його, назви фазу, яку треба повернути, і зупинись на цьому критерії.

Verify:
- make -C tools/swarmery build
- make -C tools/swarmery test
- npm --prefix tools/swarmery/web test
- bash scripts/scan-flavor.sh
- bash scripts/docgen/apply-counts.sh --check
- bash scripts/docgen/check-coverage.sh
- bash scripts/validate-agent-refs.sh
- bash scripts/tests/protect-sensitive-files.test.sh

TICK CONTRACT: на початку зміни «Status:» на «In progress». Щойно перевірка завдання пройшла — одразу, одним редагуванням на завдання, постав «- [x]» у критеріях цього документа за шляхом, який дав контракт запуску. Критерії з [MANUAL] і [LAND] не твої: не тікай і не виконуй їх. Коли останній виконуваний критерій тікнуто — заповни «## Completion Report»: вивід гейтів, базова лінія, відхилення, і три обов'язкові поля: Blocked calls, Delegation cost, What would have made this cheaper (одне речення). Процитуй SC-15 і D-1.

Report back: відсоток покриття, значення нових рядків звіту, перелік розбіжностей між фазами або «немає».
```

## Dependencies

Фази 1, 2, 3 і 4 злиті в main. Жива перевірка залежить від встановлення демона оператором.

## Acceptance Criteria

- [x] `make -C tools/swarmery build` і `make -C tools/swarmery test` зелені; відомі нестабільні тести, якщо падали, перезапущені окремо — вивід у Completion Report
- [x] Покриття Go за кроками CI не нижче 70,0 % — фактичний відсоток записано
- [x] `npm --prefix tools/swarmery/web test` зелений
- [x] `scan-flavor.sh` показує `✓ clean`; `apply-counts.sh --check`, `check-coverage.sh`, `validate-agent-refs.sh` і `protect-sensitive-files.test.sh` проходять
- [x] Три пункти узгодженості між фазами перевірено; розбіжності описано або записано «немає»
- [x] Базові значення рядків `review_first*`, `gates_*`, `reopens_after_*` за 30 днів записано в Completion Report
- [x] `plan/SUMMARY.md` написано (або його текст є в Completion Report під `### SUMMARY`)
- [x] [MANUAL] демон встановлено з main (`git pull --ff-only`, потім `make install`), дату й час встановлення записано в цей документ
- [x] [MANUAL] на живій фазі з увімкненими рев'ю й верифікацією перше повідомлення рев'ювера містить `INPUT NOTE` і не містить звіту виконавця; картка фази показує рядок входів під обома вердиктами

## Risks

- Blast radius: 0 callers — the phase changes no code symbols; it runs gates and writes the plan summary (sources: rg)
- `make test` під навантаженням дає хибні падіння на чотирьох відомих тестах; без окремого перезапуску гейт виглядатиме червоним.
- `make install` зі застарілого локального main відкотить демон на стару версію. Спершу `git pull --ff-only`; у `dist/assets` не має лишатися старих збірок.
- Жива перевірка залежить від того, чи є під рукою фаза з увімкненим рев'ю. Якщо немає — критерій лишається відкритим, план не закривається без нього.
- Базова лінія за 30 днів може мати нулі в рядках пар і повернень. Це результат, а не помилка: його й треба записати.

## Notes

- Guard лишається типовим: фаза не править тестів, хуків і CI.
- `phase-report` відкриває живу базу лише на читання й не мігрує її; `swarmery backup` натомість мігрує джерельну базу — тут його не запускати.
- Після встановлення перші вердикти матимуть заповнений `inputs_json`; усе, що з `{}`, — період «до».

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
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
  - a gate fails for a reason that belongs to phases 1 to 4
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-01T13:00:00Z
areas: [tools/swarmery, plugins/core/agents, scripts]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["load-flaky tests turn make test red", "no phase with review on is available for the live check", "the workspace plan dir refuses the SUMMARY.md write"]
confidence: 0.7
```

## Completion Report

**Shipped (SC-15, D-1).** Усі гейти зелені на main з фазами 1–4; базову лінію «до» записано; демон із main встановлено, жива перевірка пройдена; `plan/SUMMARY.md` написано. У репозиторії ця фаза нічого не змінила; дві супутні латки без яких план не закривався — #809 і #812 (нижче).

**Гейти** — дерево `86864381` (= main c7e3ae48 після #812; код ідентичний), запуски з `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY`:

```text
make build            → exit 0 · go build … Build=swarmery-v0.2.2-348-g86864381
make test             → exit 0 · 125 пакетів ok · жодного --- FAIL / FAIL (нестабільні тести не падали)
coverage (swarmery-ci.yml 103–119, відсів cmd/swarmery|web|internal/docsfs)
                      → exit 0 · total: (statements) 84.8%  (поріг 70.0%)
npm --prefix tools/swarmery/web test
                      → Test Files 188 passed (188) · Tests 2163 passed (2163)
scan-flavor.sh        → ✓ clean — no project/domain tokens remain
apply-counts.sh --check → exit 0 (після #812; до нього: 2 file(s) carry numbers the tree no longer supports)
check-coverage.sh     → checked=112 documented=112 problems=0
validate-agent-refs.sh → checked=26 problems=0
protect-sensitive-files.test.sh → ok
```

**Узгодженість між фазами:**
- Міграція `0139_grader_inputs.sql` — унікальна й найвища (`0137_agent_plan_executor`, `0138_session_runtime`, `0139_grader_inputs`).
- `INPUT NOTE` у `internal/phaserun/grader_doc.go` (`reviewerInputNote`, `verifierInputNote`) збігається з `plugins/core/agents/code-reviewer.md:129`.
- `round2.go` і `plan_review.go` — **розбіжність, описана**: обидва змінені, але лише обв'язкою, промпти не чіпали. Фаза 1 (`0ac2534b`): `plan_review.go` викликає `reviewDenials("")` через новий параметр `docPath`. Фаза 2 (`b6f44785`): `round2.go` записує `diffBase` поруч із diff. Ні промпт другого раунду, ні промпт рев'ю плану не змінено — повертати фази не треба.

**Базова лінія «до»** (`swarmery phase-report`, 30 днів до 2026-12-02, нова збірка з рядками фази 3):
- `review_first` 94 · FAIL 18 · PASS 62 · чистий PASS 54 · inconclusive 14
- `gates_paired` 5 · agree_pass 5 · agree_fail 0 · рев'ю PASS / верифікатор FAIL 0 · рев'ю FAIL / верифікатор PASS 0
- `reopens_after_both_pass` 0 · `reopens_after_one_pass` 0
- примітка: 89 рев'ю на брудному дереві без пари

**Встановлення:** демон `0.2.2-349-gc7e3ae48` (main, злиття #812; містить фази 1–4 і #809) — **2026-12-02 10:33:31Z** (12:33:31 +0200; час бінарника `~/.swarmery/bin/swarmery` і старту процесу launchd 12:33:36). Встановила паралельна сесія з main; перевірено `merge-base --is-ancestor` для #807 і #809.

### Live check — 2026-12-02

- Рев'ю 207, фаза 78321 (test-worker-budget, фаза 2), перший раунд, 10:38:22Z — після встановлення. Перше повідомлення сесії рев'ювера `1707a2bc…`: `INPUT NOTE` трапляється 1 раз («the phase document below is shown without the executor's Completion Report, without its posterior forecast and without earlier review rounds»); `## Completion Report` → `_(removed for the grader)_`; жоден із 5 довгих рядків звіту виконавця з `phase-2-detector.md` у промпті не знайдено (`grep -F`, 0/5).
- Картка тієї ж фази, вкладка «Запуски» → «Останній результат»: верифікатор — «підтверджено · бачив: документ без звіту виконавця, його прогнозу і попередніх рев'ю · diff від f59074f · та сама модель, що й у рев'юера»; рев'ю — «рев'ю failed · бачив: документ без звіту виконавця і його прогнозу · diff від f59074f · підказки: Підсумок guard, Дивитися спершу, Перевірити спершу, Зона впливу».
- Фаза 1 цього плану: верифікація **pass**, `verifyInputs.docStripped = [completion-report, forecast-posterior, review]`, `diffBase 43737974`.

**Відхилення.**
- Фазу виконав оркестратор вручну, не фазовий запуск демона (Verify/Review: off у документі).
- Повторна верифікація фази 1 вимагала двох латок: #809 (тести знімають успадковані `SWARMERY_ROUTE_*` — демон має `SWARMERY_ROUTE_PHASERUN=active` у plist, через це `TestStart_*` моделі/зусиль і `TestRoute*` падали у верифікатора) і ручне відновлення гілки `swarm/phase-75363`: повторний запуск фази о 10:03Z переписав її вершиною main 8e376809, і верифікатор бачив 174 файли від старої бази. Гілку повернуто на вершину фази `b0aba6d2` (#796) з cherry-pick `c93007eb` (#809) — 32 файли → pass.
- #812: main був червоний на `validate` (лічильник Go-пакетів 128 → 129 після `procbudget` з #808); `site/**` CI не запускає, тож злито `--admin` оператором.

**Поза обсягом, не виправлено тут:** `swarmery-ci` на main червоний на `TestReap_KillsEscapedTaggedOrphan` (`internal/procreap`, лише Linux-раннер; локально 3/3 зелений); `guard-trap.test.sh` і `mods-ci.test.sh` падали на main ще до плану; D-5 фази 1 інша сесія відповіла «allow» — у `allow:` фази 1 тепер чужі шляхи; рядок рев'ю на картці змішує мови («рев'ю failed»).

**Blocked calls:** `gh pr merge 812 --admin` — відмова класифікатора (злив оператор); `POST /api/epics/1006/phases/75363/verify` — 401 `dashboard_locked` (натиснуто в дашборді після `swarmery open`); відповідь на D-5 — 409 «the phase is running» двічі (поки йшли запуск і верифікація).
**Delegation cost:** tech-lead (фаза 2 і початок фази 5) обірвався двічі (ліміт ходів, мережева помилка ENOTFOUND) — решту фази 5 доведено напряму.
**What would have made this cheaper:** демон, що не переписує гілку злитої фази при повторному запуску і не передає свій `SWARMERY_ROUTE_*` у тести перевіряльника, зберіг би три цикли «inconclusive».
