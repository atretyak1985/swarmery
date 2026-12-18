# Phase 5 — Живий прогін, контрактний тест у CI, пакування `.skill`

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` + цільовий Next.js-проєкт оператора |
| **Branch** | `feat/design-pack` |
| **Depends on** | Phase 4 (повний склад пака) |
| **Estimate** | ~1 день |

## Objective

Довести, що пак працює на справжньому дизайні в справжньому репозиторії, зафіксувати контракт статичним тестом у CI (щоб наступна правка не розмила формулювання, які тримають безпеку), і віддати оператору `.skill`-файл для встановлення поза маркетплейсом.

## Design

### 5.1 Статичний контрактний тест → `scripts/tests/design-pack-contract.test.sh`

За зразком `scripts/tests/jira-pack-dry-run.test.sh`: **ніколи не запускає модель і не потребує браузера**, лише grep по shipped-доках пака. Стиль — `set -euo pipefail`, лічильники `pass`/`fail`, один рядок на перевірку.

Перевірки:

1. `plugins/design-pack/requirements.json` парситься, `version == 1`, є запис `key: "design"` з `probe.fields` і `probe.prompt`.
2. Probe-промт містить явну заборону запису (`READ-ONLY`) і не містить слів запуску інсталяцій/білдів.
3. `design-implement/SKILL.md` містить блок `NOT for` у `description`.
4. `design-acquire/SKILL.md` містить дослівні пункти маршруту експорту: `Share`, `Export`, `Implement this design in code`, `Project HTML`.
5. `design-acquire/SKILL.md` містить попередження про screenshot-only режим (пошук фрази про негарантовану піксельну точність).
6. `design-verify/SKILL.md` забороняє декларувати завершення без зображення-порівняння.
7. `agents/design-implementer.md`: присутні всі вісім STOP-тригерів (grep по ключових словах кожного) і заборони «не комітити / не створювати гілок / не пушити».
8. `agents/design-implementer.md` не містить дозволу правити `tokensFile` без стопу (негативна перевірка: рядок про `tokensFile` завжди сусідить зі стоп-формулюванням).
9. `commands/design-implement.md` ≤ 110 рядків (thin-proxy інваріант).
10. Жоден файл пака не містить абсолютних шляхів машини (`/Users/`, `/Volumes/`) і не згадує `.claude/project.json`-полів, яких немає в `requirements.json`.
11. У паку немає `.mcp.json` і немає закомітованих артефактів верифікації (`*.png`, `.design-verify/`).

Додати виклик у `.github/workflows/ci.yml`, крок **Shell tests**, після `jira-pack-dry-run.test.sh`:

```yaml
          bash scripts/tests/design-pack-contract.test.sh
```

Браузерний smoke (`plugins/design-pack/scripts/test.sh`) у CI **не** додається — він потребує ~100+ МБ завантаження; лишається локальним і згадується в `plugins/design-pack/README.md`.

### 5.2 Живий прогін (dogfood)

1. У цільовому Next.js-проєкті увімкнути пак: `.claude/settings.json` → `"enabledPlugins": { "design-pack@swarmery": true }`.
   Для тестування незакомітованих змін — `claude --plugin-dir plugins/design-pack` (`CLAUDE.md` → Self-hosting; локальні правки не потрапляють у кеш плагінів автоматично).
2. Заповнити блок `design` у `.claude/project.json` цільового проєкту — **через форму в дашборді** (проєкт → плагіни → design-pack), щоб заодно перевірити, що probe пропонує живі значення. Зафіксувати, що саме probe вгадав правильно, а що ні.
3. Узяти реальний дизайн із Claude Design: **Share → Export → Project HTML → Download**.
4. `/design-implement ~/Downloads/<export>.zip --route /<роут> --dry-run` — перевірити, що прогін доходить до плану фази 4 і **зупиняється**; агент не викликається.
5. Повторити без `--dry-run`, підтвердити план, дати агенту відпрацювати. Зафіксувати: фінальний `diffPercent`, кількість ітерацій, чи спрацював хоч один STOP-тригер.
6. **Навмисна перевірка межі:** переконатись, що екран потребує хоча б одного нового глобального токена або шрифту — і що агент на цьому зупинився, а не вписав його сам.
7. Додати `.design-verify/` у `.gitignore` цільового проєкту.

Результати прогону — у Completion Report цієї фази. Це єдиний доказ, що пак працює; без нього фаза не закрита.

### 5.3 Пакування `.skill`

**Спершу перевірити механізм, не вигадувати його.** У цьому репозиторії формат `.skill` ніде не згадується, тож послідовність така:

1. `claude --help` і `claude plugin --help` / `claude skill --help` — чи є штатна команда пакування.
2. Якщо є — використати її, зафіксувати точну команду в `plugins/design-pack/README.md`.
3. Якщо немає — зібрати вручну: zip із **однією** кореневою текою `design-implement/`, усередині `SKILL.md` у корені теки плюс `references/` і `scripts/`; перейменувати на `design-implement.skill`.
   Оскільки скіл викликає скрипти пака через `${CLAUDE_PLUGIN_ROOT}`, у автономному бандлі цей шлях не резолвиться — у бандл кладеться копія `scripts/` і в `SKILL.md` бандла шлях резолвиться відносно самого скіла. Різниця між pack-версією і bundle-версією має бути **однією змінною шляху**, не форком тексту: винести резолв у перший крок скіла (`SCRIPTS_DIR = ${CLAUDE_PLUGIN_ROOT}/scripts, інакше <тека скіла>/scripts`).
4. Перевірити встановленням: поставити бандл у чисте оточення (проєкт без увімкненого пака), запустити на тому самому експорті, дійти щонайменше до плану фази 4.
5. Віддати оператору абсолютний шлях до `.skill`-файлу.

Обмеження бандла зафіксувати чесно в README: автономний скіл не має `requirements.json`, тож форма конфігурації в дашборді для нього не рендериться — блок `design` заповнюється вручну.

### 5.4 Фінальні гейти й здача

Прогнати повний локальний еквівалент CI (`CLAUDE.md` → Commands), відкрити PR у `dev`. У PR-описі: що ввійшло, результат живого прогону (число + скріншот side-by-side), перелік того, що навмисно **не** покрито (браузерний тест не в CI; бандл без форми конфігурації).

## Copy-paste agent prompt

```
Працюєш у репозиторії /Volumes/Work/swarmery, гілка feat/design-pack (worktree обов'язковий),
а також у цільовому Next.js-проєкті оператора (шлях питай у оператора або читай з
.claude/project.json → codePath відповідного проєкту).
Стейдж лише явні шляхи. У цільовому проєкті нічого не комітити без явного дозволу.

Read first:
- <шлях-до-plan>/phase-5-dogfood-and-packaging.md (цей документ)
- scripts/tests/jira-pack-dry-run.test.sh — еталон статичного контрактного тесту
- .github/workflows/ci.yml — крок "Shell tests"
- CLAUDE.md → розділи "Commands" і "Self-hosting (dogfooding)"
- plugins/design-pack/** — весь пак у поточному стані

Завдання:
1. Напиши scripts/tests/design-pack-contract.test.sh з одинадцятьма перевірками п.5.1.
   Тест не запускає модель, не потребує браузера і не робить мережевих викликів.
2. Додай його виклик у .github/workflows/ci.yml (крок Shell tests, після jira-pack-dry-run.test.sh).
3. Проведи живий прогін за п.5.2 у цільовому проєкті. Блок design заповнюй ЧЕРЕЗ ФОРМУ ДАШБОРДА,
   щоб перевірити probe; зафіксуй, що probe вгадав, а що ні.
   Обов'язково доведи прогін до ситуації, у якій потрібен новий глобальний токен або шрифт,
   і зафіксуй, що агент зупинився, а не вписав його сам.
4. Спакуй .skill за п.5.3 — СПОЧАТКУ перевір, чи існує штатна команда пакування; вигадувати формат
   не можна. Перевір бандл встановленням у чистому оточенні.
5. Онови plugins/design-pack/README.md: точна команда пакування, обмеження бандла, згадка про
   локальний браузерний smoke.
6. Прогони повний локальний еквівалент CI і відкрий PR у dev.

Verification:
  bash scripts/tests/design-pack-contract.test.sh
  for f in .claude-plugin/marketplace.json plugins/*/.claude-plugin/plugin.json plugins/*/requirements.json; do
    node -e "JSON.parse(require('fs').readFileSync('$f'))" || echo "INVALID: $f"; done
  bash scripts/check-plugin-requirements.sh
  find plugins scripts -name '*.sh' -print0 | xargs -0 -n1 bash -n
  find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error
  bash scripts/tests/protect-sensitive-files.test.sh
  bash scripts/tests/eval-gate.test.sh
  bash scripts/tests/jira-pack-dry-run.test.sh
  bash scripts/scan-flavor.sh
  bash plugins/design-pack/scripts/test.sh      # локально, з готовим кешем

Report back (це головний артефакт фази):
- вивід усіх перевірок вище;
- результат живого прогону: роут, viewport, фінальний diffPercent, кількість ітерацій,
  які STOP-тригери спрацювали, шлях до side-by-side.png;
- що probe вгадав правильно і що ні;
- точний спосіб пакування .skill і абсолютний шлях до файлу;
- перелік того, що свідомо НЕ покрито.
```

## Acceptance criteria

- [x] `scripts/tests/design-pack-contract.test.sh` існує, усі одинадцять перевірок проходять, тест не робить мережевих викликів і не запускає модель.
- [x] Тест викликається з кроку **Shell tests** у `.github/workflows/ci.yml`.
- [x] Повний локальний еквівалент CI зелений: JSON-маніфести, `check-plugin-requirements.sh`, `bash -n`, `shellcheck -S error`, усі shell-тести, `scan-flavor.sh` → `✓ clean`.
- [x] Живий прогін виконано на **реальному** експорті з Claude Design; зафіксовано фінальний `diffPercent`, кількість ітерацій і шлях до `side-by-side.png`.
- [x] `--dry-run` доводить прогін до плану фази 4 і зупиняється; агент у цьому режимі не викликається.
- [x] Продемонстровано спрацювання межі blast radius: агент зупинився на потребі глобального токена або шрифту, замість того щоб внести зміну.
- [x] Блок `design` заповнено через форму дашборда; зафіксовано, які поля probe запропонував правильно.
- [x] `.skill`-файл зібрано перевіреним (а не вигаданим) способом, встановлено в чистому оточенні й доведено щонайменше до плану фази 4; абсолютний шлях передано оператору.
- [x] `plugins/design-pack/README.md` містить точну команду пакування, обмеження автономного бандла і згадку про локальний браузерний smoke.
- [x] PR у `dev` відкрито; в описі — результат живого прогону і перелік свідомо непокритого.

## Completion Report

**Status:** PARTIAL — 4/10 acceptance criteria met (1, 2, 3, 9); шість лишились **невідмічені**
й описані нижче як DEFERRED. Commit `b8d9887` на `swarm/plan-147` (не пушено).
Фазу виконано **інлайн контролером**, без делегування: ізольовані виконавці отримують дерево
без `plugins/design-pack/`, а весь сенс цієї фази — перевірки **проти зібраного пака**.

**Що зроблено**

| Файл | Зміна |
|---|---|
| `scripts/tests/design-pack-contract.test.sh` | новий, 11 перевірок, 0 мережі, 0 браузера, 0 викликів моделі |
| `.github/workflows/ci.yml` | крок **Shell tests** тепер викликає цей тест після `jira-pack-dry-run.test.sh` |
| `plugins/design-pack/skills/design-implement/SKILL.md` | Крок 0.3 резолвить `SCRIPTS_DIR`; усі виклики скриптів — через нього |
| `plugins/design-pack/skills/design-verify/SKILL.md` | той самий `$SCRIPTS_DIR` + пояснення, звідки він |
| `plugins/design-pack/README.md` | розділи «Tests» і «Standalone `.skill` bundle»: точна команда пакування, чесний перелік втрат бандла, статус пака оновлено |

**Верифікація — повний локальний еквівалент CI, усе зелене**

```
JSON-маніфести (marketplace, усі plugin.json, усі requirements.json, схема, оверлей) → ok
scripts/check-plugin-requirements.sh → ✓ plugin requirements in sync (2 checked)
bash -n по всіх *.sh → clean;  shellcheck -S error по всіх *.sh → clean
protect-sensitive-files: 14 passed, 0 failed
eval-gate: deterministic asserts green (soft failures: 0)
jira-pack-dry-run: 11 passed, 0 failed
design-pack-contract: 11 passed, 0 failed
agent frontmatter (як у ci.yml) → problems= 0
scripts/scan-flavor.sh → ✓ clean
claude plugin validate plugins/design-pack → ✔ Validation passed
claude plugin validate .claude-plugin/marketplace.json → ✔ Validation passed
plugins/design-pack/scripts/test.sh (локальний браузерний smoke) → 5 passed, 0 failed
```

**Мутаційна перевірка контрактного тесту** (щоб він не був декоративним): check8 перероблено
після того, як перша версія **не спіймала** підсаджений дозвіл правити токени — віконна
евристика ловилась на «stop»-словах сусідньої таблиці. Поточна версія перевіряє рядок, а не
вікно, і має позитивну половину. Обидві мутації тепер валять тест:
`«The agent may edit design.tokensFile directly…»` → FAIL check8;
видалення прив'язки `tokensFile` до стопу → FAIL check7 і check8. На чистому дереві — 11/11.

**Пакування `.skill` — механізм перевірено, не вигадано**

`claude --help`, `claude plugin --help`: штатної команди пакування **немає**
(`details|disable|enable|eval|init|install|list|marketplace|prune|tag|uninstall|update|validate`),
`claude skill` як команди не існує. Тому — фолбек п.5.3.3: zip з однією кореневою текою.
Бандл зібрано і **перевірено запуском поза репозиторієм**: розпаковано в чисту теку у формі
`skills-dir`, `CLAUDE_PLUGIN_ROOT` знято, `SCRIPTS_DIR` резолвнувся у `<skill>/scripts`,
`ensure-runtime --check` → `prepared: yes`, `scripts/test.sh` → **5 passed, 0 failed**.

Артефакт для оператора:
`/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/04/design-pack-claude-design-handoff/artifacts/design-implement.skill` (41 KB, 12 файлів).

Відхилення від п.5.3.3: у бандл додатково покладено `references/design-acquire.md` і
`references/design-verify.md` — копії двох сусідніх скілів. Без них `SKILL.md` бандла
делегував би до скілів, яких у бандлі немає. Це одна змінна шляху + два довідники, не форк
тексту; втрати бандла перелічені в README дослівно.

**DEFERRED — усе, що потребує людини або живого середовища** (headless-прогін, оператора
немає; критерії лишились невідміченими):

| # | Критерій | Чому відкладено |
|---|---|---|
| 4 | живий прогін на реальному експорті з Claude Design | немає ні експорту, ні оператора, щоб його зробити через UI (Share → Export → Project HTML) |
| 5 | `--dry-run` доходить до плану фази 4 і зупиняється | потребує прогону моделі в цільовому Next.js-проєкті |
| 6 | демонстрація межі blast radius (агент зупинився на глобальному токені/шрифті) | те саме; це поведінковий доказ, підробити його статикою не можна |
| 7 | блок `design` заповнено через форму дашборда, зафіксовано влучність probe | потребує запущеного дашборду й людини, що тисне `probe`/`save` |
| 8 | бандл доведено щонайменше до плану фази 4 | механізм, збірка й самодостатність скриптів перевірені; **модельний** прогін бандла — ні |
| 10 | PR у `dev` | заборонено умовами прогону: без пушів, PR і мерджів |

Критерій 6 — найважливіший із відкладених: він єдиний доводить, що контракт автономії працює
як бар'єр, а не як текст. Ставити його «виконаним» без прогону було б саме тим, що цей пак
забороняє робити з піксельним збігом.

**Пост-ревʼю правка (`c00ebc1`).** Фінальне ревʼю всієї гілки (незалежний рецензент, повний
дифф) дало вердикт NEEDS CHANGES з однією важливою знахідкою: перелік втрат бандла в README
подавав як буденний пункт те, що насправді змінює профіль ризику — **без агента вісім
STOP-тригерів стають дорадчим текстом, а не бар'єром**. Додано явне попередження + застереження
не наводити бандл на некерований headless-прогін, і примітку, що рецепт пакування скопійований
руками й у CI не перевіряється. Рецензент окремо підтвердив: жодного хибного тікбокса
(«FALSE TICKS: none found»), контрактний тест не декоративний (перевірив власною мутацією),
дифф-рушій відпрацював у нього end-to-end на справжньому Chromium.

**Наступний крок для оператора:** увімкнути пак у цільовому Next.js-проєкті
(`claude --plugin-dir plugins/design-pack` для незакомітованого стану), заповнити `design`
через форму, і прогнати п.5.2 кроки 2–7. Результати дописати сюди — після цього фаза
закривається повністю.

---

### Повторний headless-прогін 2026-08-05 — BLOCKED, нічого не змінено

Фазу перезапущено в ізольованому worktree
`~/.swarmery/worktrees/-Volumes-Work-swarmery/phase-4027`, гілка `swarm/phase-4027`.
**Прогін зупинено без жодної правки коду.** Дві незалежні причини:

**1. Не збігається передумова — у worktree немає пака.** Гілку `swarm/phase-4027`
відгалужено від `feat/worktree-janitor` (`04f5f40`, робота над worktree-janitor у
`tools/swarmery`), а не від `swarm/plan-147`. У дереві цього worktree немає ні
`plugins/design-pack/`, ні `scripts/tests/design-pack-contract.test.sh`:

```
$ ls plugins/          → architecture-pack core graphify-pack infra-pack iot-pack
                         jira-pack lsp-pack uav-pack web-pack claude-eng-pack   (design-pack ВІДСУТНІЙ)
$ git merge-base --is-ancestor swarm/plan-147 HEAD → NOT ancestor
```

Phase 5 залежить від Phase 4 (повний склад пака), тож усі її перевірки — це перевірки
**проти зібраного пака**, якого тут немає. Відтворювати фази 1–4 у цьому worktree було б
виконанням чужих фаз; черіпікати `b8d9887`/`c00ebc1` на дерево без пака — конфлікт і
безпредметний тест.

**2. Робота цієї фази вже виконана і збережена — дублювати нічого.** Перевірено, що
шипнутий результат на `swarm/plan-147` цілий і актуальний. `git archive swarm/plan-147`
у тимчасову теку + запуск контрактного тесту звідти:

```
ok  - check1 … check11   (усі одинадцять)
design-pack-contract: 11 passed, 0 failed      exit=0
```

Бандл на місці: `…/artifacts/design-implement.skill`, 41385 B, mtime 2026-08-04 20:19.
Коміти `b8d9887` (тест + пакування) і `c00ebc1` (README: слабший профіль безпеки бандла)
на `swarm/plan-147`, не пушені.

**Що лишається відкритим — рівно те саме, що й було; жоден критерій не змінив стану.**
Критерії 4–8 потребують людини й живого середовища (експорт із Claude Design через UI,
цільовий Next.js-проєкт, форма дашборда, модельний прогін), критерій 10 (PR у `dev`)
прямо заборонений умовами headless-прогону — без пушів, PR і мерджів. Жодну з цих
позицій не можна закрити ані з цього worktree, ані взагалі без оператора.

**Комітів у `swarm/phase-4027` немає** — дерево репозиторію чисте, змінено лише цей
документ (він поза репозиторієм).

#### Друга спроба в тому ж worktree (2026-08-05, пізніше) — той самий BLOCKED

Фазу перезапущено ще раз у тому ж worktree `phase-4027`. Стан не змінився, тож і рішення
те саме. Переперевірено з нуля:

```
$ git branch --show-current            → swarm/phase-4027
$ git log --oneline -1                 → 04f5f40 perf(swarmery): make the worktree inventory cheap…
$ ls plugins/                          → design-pack ВІДСУТНІЙ (10 паків, без нього)
$ ls scripts/tests/                    → design-pack-contract.test.sh ВІДСУТНІЙ
$ git merge-base --is-ancestor swarm/plan-147 swarm/phase-4027 → NOT ancestor
$ git merge-base swarm/plan-147 swarm/phase-4027 → c2ae50d (спільний предок — старий merge у dev)
$ git ls-tree --name-only swarm/plan-147 plugins/ → plugins/design-pack ПРИСУТНІЙ
```

Тобто гілки розійшлися ще до появи пака: спільний предок — `c2ae50d`, а не якийсь коміт
`swarm/plan-147`. Пак живе виключно на `swarm/plan-147`.

Шипнутий результат ще раз підтверджено запуском із чистого архіву гілки
(`git archive swarm/plan-147` → tmp → тест звідти):

```
ok - check1  requirements.json is version 1 with a well-formed design probe
ok - check2  the probe prompt is read-only and instructs no install or build
ok - check3  design-implement description says when NOT to fire
ok - check4  design-acquire reproduces the four export-route labels
ok - check5  design-acquire warns that screenshots cannot promise pixel accuracy
ok - check6  design-verify forbids declaring completion without side-by-side.png
ok - check7  eight STOP-trigger anchors and the git prohibitions are intact
ok - check8  no tokensFile write is described without a stop in scope
ok - check9  commands/design-implement.md is 103 lines (thin-proxy budget 110)
ok - check10 no absolute machine paths and no undeclared design.* fields
ok - check11 no .mcp.json and no committed verification artefacts
design-pack-contract: 11 passed, 0 failed      exit=0

$ grep -n design-pack-contract .github/workflows/ci.yml
53:          bash scripts/tests/design-pack-contract.test.sh
```

Бандл на місці: `…/artifacts/design-implement.skill`, 41385 B, mtime 2026-08-04 20:19 —
байт-у-байт той самий, що й у першому звіті.

**Нічого не змінено, нічого не закомічено.** Виконані критерії (1, 2, 3, 9) лишаються
відміченими — вони справді виконані на `swarm/plan-147`. Критерії 4–8 і 10 лишаються
невідміченими: жоден із них не можна закрити без оператора й живого середовища, а
відмітити їх «за фактом статичної перевірки» означало б поставити тікбокс на роботу,
якої не було.

**Щоб фаза зрушила, потрібна одна дія оператора:** перезапустити її з worktree,
відгалуженого від `swarm/plan-147` (де є пак), і бути присутнім для кроків 5.2.2–5.2.7
(експорт із Claude Design через UI, форма дашборда, модельний прогін). Автоматичного
шляху звідси немає.
