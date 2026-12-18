# Phase 4 — Правило сліпого брифу в core
Status: Done
**Covers:** SC-14
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/core-blind-review-brief` · **Depends on:** — · **Estimate:** 2–3 години (S)
**Verify:** off
**Review:** off
**Effort:** medium
**Depends on decisions:** D-2

## In plain words

Плани виконує не лише демон: часто їх веде людина разом з агентом-оркестратором, який сам роздає роботу виконавцям і рев'юверам. Якщо сліпі входи з'являться тільки в демоні, цей другий шлях лишиться зі старою вадою: оркестратор легко передасть рев'юверу звіт виконавця або власну думку «ніби все добре». Ця фаза записує те саме правило в інструкції, за якими працює оркестратор, і в опис формату планів. Після неї рев'ювер у будь-якому режимі отримує зміни й критерії, а не чужий висновок, і завдання йому формулюють нейтрально. Це текстова зміна без коду, але вона потребує нової версії пакета, щоб проєкти її отримали.

## Goal

Скіл `run-plan` має окреме правило сліпого брифу рев'ювера; `plan-format.md` описує, що показують рев'юверу; опис агента `code-reviewer` відповідає новій поведінці демона; версія `core` піднята.

## Files to Create / Files to Modify

- Modify `plugins/core/skills/run-plan/SKILL.md` — нове правило 14 після правила 13 (`:124–142`); уточнення в правилі 9 (`:55`)
- Modify `plugins/core/skills/workspace-plans/resources/plan-format.md` — абзац у розділі «`## Review`» (`:557`)
- Modify `plugins/core/agents/code-reviewer.md` — розділ «Headless phase review» (`:117–150`)
- Modify `plugins/core/.claude-plugin/plugin.json` — версія (зараз `3.31.0`) → наступна мінорна
- Modify `.claude-plugin/marketplace.json` — `metadata.version` (`:9`) на ту саму версію
- Modify `CHANGELOG.md` — запис про зміну

## Implementation Details

Жодного нового агента чи скіла: правило — ще один пункт наявного `run-plan`.

**Правило 14 у `run-plan/SKILL.md`** (англійською, у стилі сусідніх правил; назви проєктів і продуктів не вживати — діє сканер нейтральності):

```markdown
14. **Brief the reviewer blind.** A reviewer forms its verdict before it sees
    anyone else's. The round-1 brief, and any repeat the operator asks for,
    carries the phase doc WITHOUT its `## Completion Report`, without the
    executor's posterior forecast and without earlier `## Review` rounds. Never
    paste the executor's final message, your own opinion of the work, or
    another reviewer's verdict into it. Word the task neutrally — "here is the
    diff and the criteria; what does not hold?" — never "confirm that it
    works". The ticks stay: they are the executor's claims, and checking them
    is the reviewer's job. Two deliberate exceptions: rule 9's Look-first
    lines, and rule 10's round-2 brief, which exists to carry round 1's
    findings. A verifier gets the same doc, also without `## Review`.
```

**Правило 9** — одне речення в кінці: Look-first рядки є вказівниками місць, а не поясненнями; бриф не додає до них власної оцінки оркестратора.

**`plan-format.md`, розділ «`## Review`»** — абзац після опису блоку: що рев'ювер першого раунду і повторного рев'ю отримує документ без `## Completion Report`, posterior-прогнозу й попередніх раундів; що другий раунд отримує знахідки першого; що галочки лишаються як твердження виконавця; що відсутність цих секцій у брифі не є знахідкою.

**`code-reviewer.md`, «Headless phase review»** — рядок про «phase document as it stands (with the executor's ticks)» (`:126`) уточнити: документ приходить із галочками, але без звіту виконавця, його posterior-прогнозу й попередніх раундів рев'ю, з приміткою `INPUT NOTE`; їх відсутність не знахідка і не `drift`; копію документа в робочому дереві не читати.

**Версії.** `plugin.json` і `metadata.version` маркетплейсу — наступна мінорна над поточною на main у момент роботи (якщо main уже не `3.31.0`, брати наступну над фактичною).

## Copy-paste Agent Prompt

```
Репозиторій: /Volumes/Work/swarmery. Зміна лише в markdown і JSON-маніфестах плагіна core. Не пуш і не відкривай PR — це [LAND] оператора.

Прочитай спершу:
- цей фазовий документ цілком
- /Volumes/Work/swarmery/CLAUDE.md розділи «Hard rules» і «Conventions»
- plugins/core/skills/run-plan/SKILL.md рядки 20-145
- plugins/core/skills/workspace-plans/resources/plan-format.md рядки 557-595
- plugins/core/agents/code-reviewer.md рядки 108-175
- docs/NEUTRALITY.md

Завдання:
1. run-plan/SKILL.md: додай правило 14 дослівно з «Implementation Details» і одне речення до правила 9.
2. plan-format.md: абзац «що показують рев'юверу» в розділі про Review.
3. code-reviewer.md: онови опис входу в «Headless phase review».
4. Підніми версію core в plugins/core/.claude-plugin/plugin.json і metadata.version у .claude-plugin/marketplace.json до наступної мінорної; додай запис у CHANGELOG.md.
5. Запусти гейти нижче і встав їх реальний вивід у Completion Report.

Verify:
- bash scripts/scan-flavor.sh
- bash scripts/docgen/apply-counts.sh --check
- bash scripts/docgen/check-coverage.sh
- bash scripts/validate-agent-refs.sh
- python3 -m json.tool plugins/core/.claude-plugin/plugin.json
- python3 -m json.tool .claude-plugin/marketplace.json

TICK CONTRACT: на початку зміни «Status:» на «In progress». Щойно перевірка завдання пройшла — одразу, одним редагуванням на завдання, постав «- [x]» у критеріях цього документа за шляхом, який дав контракт запуску. Критерії з [LAND] не твої. Коли останній виконуваний критерій тікнуто — заповни «## Completion Report»: що зроблено, коміти, вивід гейтів, відхилення, і три обов'язкові поля: Blocked calls, Delegation cost, What would have made this cheaper (одне речення). Процитуй SC-14 і D-2.

Report back: нова версія core, вивід scan-flavor, diff stat.
```

## Dependencies

Немає. Фаза описує поведінку, яку фаза 1 додає в демон, але не залежить від її коду; якщо фаза 1 змінить назву примітки `INPUT NOTE`, оновити згадку в `code-reviewer.md` під час фази 5.

## Acceptance Criteria

- [x] `plugins/core/skills/run-plan/SKILL.md` містить правило 14 «Brief the reviewer blind» — `rg -n "Brief the reviewer blind" plugins/core/skills/run-plan/SKILL.md` знаходить один рядок
- [x] Розділ про Review у `plan-format.md` каже, що рев'ювер першого раунду не отримує Completion Report, posterior-прогнозу і попередніх раундів
- [x] «Headless phase review» у `code-reviewer.md` описує вхід без звіту виконавця і згадує `INPUT NOTE`
- [x] Версія в `plugins/core/.claude-plugin/plugin.json` і `metadata.version` у `.claude-plugin/marketplace.json` однакові й на одну мінорну вищі за попередню; обидва файли — валідний JSON
- [x] `bash scripts/scan-flavor.sh` показує `✓ clean`; `apply-counts.sh --check`, `check-coverage.sh` і `validate-agent-refs.sh` проходять — вивід у Completion Report
- [x] [LAND] PR фази злито в main

## Risks

- Blast radius: 0 callers — markdown and plugin manifests only, no code symbols change (sources: rg)
  - `reviewerRole` у `tools/swarmery/internal/phaserun/review.go:97` переказує `code-reviewer.md`; його текст міняє фаза 1, а не ця
- Встановлені плагіни беруться з кешу, тож зміна не діє в поточній сесії, доки core не оновлено через `/plugin update`. Перевіряти наживо через `claude --plugin-dir plugins/core`.
- Сканер нейтральності не пропустить назви проєктів чи продуктів у тексті правила. Приклади — лише нейтральні.
- Правило 14 і правило 9 можуть прочитатись як суперечність («нічого від виконавця» проти «Look first»). Тому виняток названо прямо в самому правилі.
- Довгий `SKILL.md` може перейти межу, яку перевіряє лінтер скілів, якщо така є; тоді скоротити формулювання, не виносити в окремий ресурс.

## Notes

- Guard лишається типовим: фаза не править тестів, хуків і CI.
- Тест promptfoo в `evals/` для цього правила не додається: це правило оркестратора, а не контракт виводу агента; якщо під час живих запусків оркестратор його порушить — тоді це стає тест-кейсом.
- `scripts/sync-cache.sh` запускається лише з основного checkout на main; виконавець у робочому дереві його не викликає.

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
  - the neutrality scan reports a hit that the new text introduced
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-01T13:00:00Z
areas: [plugins/core/skills, plugins/core/agents, plugins/core/.claude-plugin, .claude-plugin]
files: [plugins/core/skills/run-plan/SKILL.md, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/agents/code-reviewer.md, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json, CHANGELOG.md]
size_band: S
duration_band: <30m
outcome: done
risks: ["core version on main moved since the plan was written", "docgen counts check fails for an unrelated pending change"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-12-01T13:25:00Z
areas: [plugins/core/skills, plugins/core/agents, plugins/core/.claude-plugin, .claude-plugin]
files: [plugins/core/skills/run-plan/SKILL.md, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/agents/code-reviewer.md, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json, CHANGELOG.md]
size_band: S
duration_band: <30m
outcome: done
risks: ["docgen apply-counts or coverage check trips on an unrelated pending change", "neutrality scan flags a word in the new text"]
confidence: 0.85
```

## Completion Report

**Shipped (SC-14, D-2).** core піднято до **3.32.0** (з 3.31.0 — main не рухався), один коміт `69554af0` `feat(core): brief the reviewer blind in run-plan (core 3.32.0)` на гілці робочого дерева.

- `plugins/core/skills/run-plan/SKILL.md` — правило 14 «Brief the reviewer blind» дослівно з Implementation Details (рядок 145); у правило 9 додано одне речення: Look-first рядки — вказівники місць, а не пояснення, бриф не додає до них оцінки оркестратора.
- `plugins/core/skills/workspace-plans/resources/plan-format.md` — абзац **What the reviewer is shown** у розділі `## Review`: перший раунд і повтор отримують документ без `## Completion Report`, `kind: posterior` прогнозу й попередніх раундів; галочки лишаються як твердження виконавця; раунд 2 несе знахідки раунду 1; відсутність секцій — не знахідка.
- `plugins/core/agents/code-reviewer.md` — «Headless phase review» → Input: документ сліпий (галочки є, звіту, posterior і попередніх раундів немає), примітка `INPUT NOTE`, відсутність — не знахідка і не `drift`, копію документа в робочому дереві не читати.
- `plugins/core/.claude-plugin/plugin.json` і `.claude-plugin/marketplace.json` `metadata.version` → `3.32.0`.
- `CHANGELOG.md` — запис у `[Unreleased] → Added`.

Diff stat: 6 files changed, 40 insertions(+), 3 deletions(-).

**Verification output**
```
$ bash scripts/scan-flavor.sh
── Flavor scan: …/phase-75366/plugins ──
✓ clean — no project/domain tokens remain
$ bash scripts/docgen/apply-counts.sh --check; echo exit=$?
exit=0
$ bash scripts/docgen/check-coverage.sh
checked=112 documented=112 problems=0
$ bash scripts/validate-agent-refs.sh
checked=26 problems=0
$ python3 -m json.tool plugins/core/.claude-plugin/plugin.json  → valid
$ python3 -m json.tool .claude-plugin/marketplace.json          → valid
$ rg -n "Brief the reviewer blind" plugins/core/skills/run-plan/SKILL.md
145:14. **Brief the reviewer blind.** A reviewer forms its verdict before it sees
```

**Deviations / deferrals**
- Назву `INPUT NOTE` взято з плану: коду фази 1 у цьому дереві ще немає (`grep "INPUT NOTE" tools/swarmery/internal` — порожньо). Якщо фаза 1 назве примітку інакше, згадку в `code-reviewer.md` треба оновити (як і передбачено в Dependencies — фаза 5).
- Рядок «Current: `core` 3.12.0» у шапці CHANGELOG застарів ще до цієї фази; не чіпав (поза обсягом).
- [LAND] критерій не мій — злиття за оператором.

**Blocked calls:** 1 — `phase-guard` відхилив Bash-команду (python), яка редагувала лентований фазовий документ; перейшов на Edit.
**Delegation cost:** 0 — субагентів не запускав.
**What would have made this cheaper:** знати наперед, що лентований документ редагується лише через Edit, а не через Bash.
