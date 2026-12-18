# Phase 2 — Пояснювальний шар на `/retro`

**Task:** `2026-08-24-retro-improve-loop`
**Covers:** SC-3
**Залежності:** — (незалежна від решти; тільки UI + копірайт)
**Файли:** `tools/swarmery/web/src/lib/glossary.ts`,
`tools/swarmery/web/src/pages/Retro.tsx`,
`tools/swarmery/docs/concepts.md`

## Контекст

Скарга оператора — «я бачу якийсь звіт і все» — має буквальне технічне
підтвердження: у дашборді вже є повноцінна система пояснень, і `/retro` не
використовує з неї **нічого**.

- `web/src/lib/glossary.ts` — єдине джерело копірайту пояснень: `term`, `short`
  (≤220 символів), `tone` (`explain` → «?», `action` → «!»), `actions` (≤4),
  `steps` (нумерований walkthrough), `facts` (числа/шляхи/env), `doc` (діплінк у
  `/docs`). `ConceptId` і `StepConceptId` виводяться з літерала, тому неоголошений
  id — помилка компіляції, а не тихий null.
- `components/Explain.tsx` — клікабельний popover із клавіатурним доступом.
- `components/HowItWorks.tsx` — нумерований блок «як це працює»; вже стоїть на
  `Settings`, `Sessions`, `PlanningMode`, `SessionDetail`, `Playbooks`, `Docs`.
- `internal/docsfs/glossary_drift_test.go` тримає `docs/concepts.md` у lockstep
  із глосарієм — новий концепт без секції в доці зробить тест червоним.

`grep -c "Explain\|HoverTip" pages/Retro.tsx` → `0`.

Окремо важливо зафіксувати в копірайті дві речі, які сьогодні вводять в
оману: кнопка **Analyze** не викликає модель (`internal/api/retro.go:1271` —
свідомо лише `trajeval.Compute` + `advisor.Run`, бо LLM-судья раніше давала
«сплеск загадкових System-сесій»), а per-agent **Improve** правит рівно один
файл агента, а не систему.

## Промпт для агента-виконавця

> Працюєш у `/Volumes/Work/swarmery`, каталог `tools/swarmery/web`.
>
> Завдання: `/retro` має пояснювати саму себе, використовуючи наявну систему
> пояснень дашборду. Нових компонентів не створювати.
>
> 1. Прочитай `src/lib/glossary.ts` (схему `Concept` і бюджет копірайту в
>    хедері), `src/components/Explain.tsx`, `src/components/HowItWorks.tsx` і те,
>    як `pages/Sessions.tsx` та `pages/PlanningMode.tsx` їх викликають. Прочитай
>    `pages/Retro.tsx` цілком і склади список блоків: lead card, recommendations
>    rail, proposals rail, таблиця агентів (зі стовпцями), friction board,
>    lessons, estimation accuracy.
> 2. Додай у `glossary.ts` концепти для кожного блоку `/retro` і для кожної дії
>    на ній. Мінімальний набір ids: `retro-page` (зі `steps` — walkthrough усього
>    циклу для `<HowItWorks>`), `retro-scorecard`, `retro-friction`,
>    `retro-lessons`, `retro-estimation`, `retro-recommendations`,
>    `retro-analyze-button`, `retro-agent-improve`.
>    Для кожного `short` мусить відповідати на три речі: **що вимірюється**,
>    **з якого джерела** і **що з цим робити**. У `facts` кладеш конкретику —
>    вікно (14 днів), ендпоінт, таблицю. Приклади обов'язкової конкретики:
>    - `retro-analyze-button`: явно сказати, що дія детермінована і моделі не
>      викликає (правила `internal/advisor/rules.go` R1..R9 + локальний
>      `trajeval`), тому вона безкоштовна й повторювана.
>    - `retro-agent-improve`: явно сказати, що вона генерує мінімальний diff до
>      РІВНО ОДНОГО `plugins/<pack>/agents/<name>.md` і що діє інвариант «одна
>      відкрита пропозиція на агента».
>    - `retro-recommendations`: життєвий цикл `proposed → accepted|dismissed →
>      adopted → verified` і те, що `adopted` детектується автоматично лише для
>      частини `target_kind` (`agent`, `tool`, `process`), а `error_group`/`config`
>      його не досягають — це вже описано в
>      `internal/store/migrations/0019_recommendations.sql`, перевір і не
>      розійдися з кодом.
> 3. Розстав `<Explain id="…"/>` біля заголовка кожного блоку в `Retro.tsx` і
>    один `<HowItWorks id="retro-page" />` під контролами діапазону. Дотримуйся
>    патерну сусідніх сторінок — не вигадуй нової верстки.
> 4. Додай відповідні секції у `tools/swarmery/docs/concepts.md` з тими самими
>    анкорами, які вказані в `doc` кожного концепту, і прогони
>    `go test ./internal/docsfs/...` — drift-тест мусить бути зелений.
> 5. Перевір копірайт-бюджет: `short` ≤ 220 символів, `actions` ≤ 4 — це
>    enforced by review, тож не перевищуй.
>
> Обов'язково: `cd web && npm run build` зелений (включно з `tsc --noEmit`),
> `cd tools/swarmery && make test` зелений. Бекенду в цій фазі не торкаєшся.

## Acceptance criteria

- [x] Кожен блок на `/retro` (lead card, scorecard-таблиця, friction, lessons,
      estimation accuracy, recommendations rail, proposals rail) має `<Explain>`
      біля заголовка.
- [x] Під контролами діапазону стоїть `<HowItWorks id="retro-page" />`, що
      описує цикл «звіт → аналіз → рекомендація → розбір → план» кроками.
- [x] Кожен новий `short` називає, що вимірюється і з якого джерела; `facts`
      несуть конкретне вікно/ендпоінт/таблицю.
- [x] Пояснення кнопки «Analyze» прямо стверджує, що вона детермінована і не
      викликає модель.
- [x] Пояснення per-agent «Improve» прямо стверджує, що вона змінює рівно один
      файл агента, і згадує інвариант «одна відкрита пропозиція на агента».
- [x] Пояснення рекомендацій не розходиться з життєвим циклом, описаним у
      `0019_recommendations.sql` (включно з тим, що `error_group`/`config` не
      досягають `adopted`).
- [x] `docs/concepts.md` містить секції для всіх нових концептів;
      `go test ./internal/docsfs/...` зелений.
- [x] `cd tools/swarmery/web && npm run build` зелений.

## Completion Report

**Статус:** виконано. Комміт `ba2a630` у гілці `feat/retro-improve-loop`.

**Що зроблено**

- `web/src/lib/glossary.ts` — 11 нових концептів: `retro-page` (зі `steps` для
  `<HowItWorks>`), `retro-kpis`, `retro-scorecard`, `retro-recommendations`,
  `retro-analyze-button`, `retro-agent-improve`, `retro-proposals`,
  `retro-judgments`, `retro-friction`, `retro-lessons`, `retro-estimation`.
  Кожен `short` називає, що вимірюється і з якого джерела; `facts` несуть
  конкретне вікно / ендпоінт / таблицю.
- `web/src/pages/Retro.tsx` — `<HowItWorks id="retro-page" />` під
  `<RangeControls>` і 10 `<Explain>` біля заголовків усіх блоків: lead card,
  recommendations rail (+ окремий біля «Analyze now»), proposals rail,
  trajectory judgments, agent scorecards (+ agent improve), lessons,
  estimation accuracy, friction board. Нових компонентів не створено.
  Заодно виправлено `data-tip` кнопки per-agent Improve — він казав
  «generate an improvement proposal for this agent», що приховувало радіус дії.
- `docs/concepts.md` — 11 секцій із тими самими анкорами.

**Відхилення від плану**

- Мінімальний набір розширено з 8 до 11 id: критерії вимагають `<Explain>` біля
  **кожного** блоку, а план не називав lead card, proposals rail і trajectory
  judgments окремими концептами.
- Анкор скоркарти — `agent-scorecard`, не `retro-scorecard`: drift-тест вимагає
  `anchor == slugify(term)`, а term — «Agent scorecard».

**Пастка, варта запису**

`npx prettier` у `tools/swarmery/web` тягне свіжий prettier БЕЗ конфігу репозиторію
(його там немає — форматер це biome) і мовчки переписує всі лапки з `'` на `"`.
Це ламає `internal/docsfs/glossary_drift_test.go`, який парсить `term: '…'`
регуляркою: тест падає з «no concepts parsed … the registry format changed», що
читається як зламаний реєстр, а не як переформатування. Форматувати web-файли
можна лише через `npm run lint` / biome.

**Верифікація**

```
go test ./internal/docsfs/...   → ok (drift у обидва боки + анкори + slug)
go vet ./... && go test ./...   → зелено повністю
cd web && npm run build         → ✓ built (включно з tsc --noEmit)
cd web && npm run lint          → Checked 188 files. No fixes applied.
копірайт-бюджет                 → усі short ≤ 220, усі actions ≤ 4 (перевірено скриптом)
```
