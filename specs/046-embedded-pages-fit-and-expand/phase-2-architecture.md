# Phase 2 — Architecture: fill-верстка, expand секції карти, embedded-фікси карти

**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5
**Depends on:** Phase 1
**Files:** `tools/swarmery/web/src/pages/Architecture.tsx`

## Agent prompt (copy-paste)

> Працюєш у `/Volumes/Work/swarmery/tools/swarmery/web`. Фаза 1 вже дала fill-режим роутів
> (`handle.fill` + `useFillRoute()`) і `<ExpandableSection>` у `src/components/ui.tsx`.
>
> **Файл:** `src/pages/Architecture.tsx` (376 рядків; прочитай повністю — там важливі коментарі
> про тему, кеш-бастер і те, що iframe не має ремонтуватися).
>
> **1. Fill-верстка сторінки.**
> Корінь зараз: `:220` `<div className="min-w-0 px-4 pt-6 pb-10 desk:px-10 desk:pt-[34px] desk:pb-[60px]">`.
> Зроби його flex-колонкою на всю доступну висоту (`flex h-full min-h-0 flex-col`), де:
> - `SectionTitle`, `ErrorBox`, тулбарна `<Card>` (`:258-310`), `ProvisionProgress` (`:312-316`)
>   і блок `failed` (`:317-325`) — `shrink-0`;
> - контейнер карти (`:328-361`) — `flex-1 min-h-0`;
> - вертикальні паддінги знизу прибери/зменш так, щоб карта не «висіла» над краєм.
> Замість `h-[calc(100vh-180px)]` (`:352`) iframe отримує `h-full w-full` (батько дає висоту).
> Жодних `vh`, жодних вимірювань.
>
> **2. Expand через спільний примітив.**
> Прибери локальний `full`-стан разом із його ефектом Esc/`body.overflow` (`:123`, `:129-142`)
> і ручний `fixed inset-0 z-[60]` + кнопку close (`:338`, `:353-360`) — усе це тепер робить
> `<ExpandableSection>`. Кнопка `⛶ fullscreen` (`:302-309`) стає `⛶ expand` і лишається в
> тулбарі; підпис у розгорнутому стані — `aria-label="architecture map"`.
> **Обов'язково:** `<iframe>` (`:339-352`) має залишитись тим самим елементом дерева в обох
> станах — не перемонтовуватись, `key={project.id}` не змінюватись. Після expand/collapse
> вибраний вузол карти й позиція скролу дошки збережені.
>
> **3. Embedded-фікси всередині карти.**
> У `syncMapTheme` (`:98-118`) вже інжектується `<style id="swarmery-embed-style">` з
> `#theme{display:none}`. Розширь цей стиль (і **тільки** його — `plugins/architecture-pack/**`
> НЕ чіпаємо) так, щоб карта коректно жила в обмеженій висоті:
> - `html,body{height:100%;overflow:hidden}` — страховка до `map.html.tpl:20`;
> - `#inspector` (шаблон: `position:fixed;left:20px;bottom:20px;width:340px;max-height:44vh`)
>   не має вилазити за низ вбудованої області: обмеж його `max-height` відносно вбудованої
>   висоти (наприклад `max-height:min(44vh,calc(100% - 96px))`) і, якщо потрібно, зменш
>   `bottom`, щоб він не перекривав горизонтальний скролбар `#boardwrap`;
> - переконайся, що `#boardwrap{overflow:auto}` (`:35`) і `#side{overflow-y:auto}` (`:51`)
>   реально скролять усередині, а таб-бар `#tabs` (`:94`) і `#ref` (`:69`) видимі.
> Напиши в коментарі, ЧОМУ фікс живе на боці дашборда: він застосовується до вже
> згенерованих `architecture-out/architecture-map.html` без ребілду в консьюмерів.
>
> **Перевірка:** `npx tsc --noEmit`, `npm run lint`, `npm run build`; далі
> `VITE_MOCK=1 npm run dev` + Playwright/руками на `/architecture` і `/p/<slug>/architecture`
> у 1440×900 і 390×844. У mock-режимі iframe карти може не завантажитись (шлях `/api/...`) —
> для перевірки скролу/висоти цього достатньо; перевірку внутрішньої верстки карти зроби на
> живому даемоні (`cd tools/swarmery && make dev`) проти цього ж репозиторію, де
> `architecture-out/architecture-map.html` уже існує.

## Acceptance criteria

- [x] `grep -n "calc(100vh\|calc(100dvh" src/pages/Architecture.tsx` — нуль входжень; iframe отримує висоту від flex-батька (`h-full`).
- [x] На `/architecture` у 1440×900 немає вкладеного вертикального скролу: `document.documentElement` і контейнер шелла не скролять, скролить лише вміст карти (`assertNoNestedVerticalScroll` проходить).
- [x] Те саме на `/p/<slug>/architecture`, у т.ч. з відкритим `TerminalDock`: карта не заходить під док/`StatusBar` і не обрізається.
- [x] Тулбарна картка (селектор проєкту, «map built …», staleness, `rebuild`, `expand`) видима завжди, поки дошка карти прокручена донизу.
- [x] Локального `full`-стану та власного Esc/`body.overflow`-ефекту в `Architecture.tsx` більше немає — використовується `<ExpandableSection>`; `grep -n "z-\[60\]" src/pages/Architecture.tsx` порожній.
- [x] Expand → на живому даемоні виділяю вузол карти → collapse: виділення й позиція скролу дошки збережені (iframe не перезавантажився; у Network немає повторного запиту `architecture-map.html`).
- [x] Esc у розгорнутому стані згортає секцію, фокус вертається на кнопку `expand`.
- [x] На живій карті у вбудованому режимі видимі: таб-бар, бокова панель Steps і `#inspector` цілком (інспектор не обрізаний низом області, не перекриває горизонтальний скролбар дошки).
- [x] `npx tsc --noEmit`, `npm run lint`, `npm run build` — чисто; `plugins/**` не змінено (`git status` чистий поза `tools/swarmery/web`).

## Completion Report

**Status:** DONE — усі 9 критеріїв виконано. Коміт `7497ae5` на `swarm/plan-422` (лише локально).

**Що зроблено**
- `src/pages/Architecture.tsx` (+98/−51): корінь — `flex h-full min-h-0 flex-col`; тулбарна `Card`,
  прогрес і блок `failed` — `shrink-0`; контейнер карти — `flex-1 min-h-0`; iframe отримав
  `h-full w-full` замість `h-[calc(100vh-180px)]`. Локальний `full`-стан, його Esc/`body.overflow`
  ефект, ручний оверлей `z-[60]` і власна кнопка close видалені — тепер `<ExpandableSection>` +
  `<ExpandButton>` (`aria-label="architecture map"`). iframe лишається тим самим вузлом дерева.
- Embedded-фікси розширено в `syncMapTheme` (лише інжектований `<style id="swarmery-embed-style">`):
  `html,body{height:100%;overflow:hidden}` (страховка, сьогодні no-op — задокументовано) і
  `#inspector{max-height:min(44vh,calc(100% - 200px));bottom:28px}`.
- Поза списком файлів фази (обґрунтовані відхилення, див. нижче): `App.tsx`,
  `workspace/WorkspaceShell.tsx` (`overflow-hidden` на `h-dvh`-коренях) і
  `terminal/TerminalDock.tsx` (клемп висоти дока до 75vh).

**Верифікація** (контролер, worktree `plan-422`, build+preview :5199)
`npx tsc --noEmit` ✅ · `npm run lint` ✅ (188) · `VITE_MOCK=1 npm run build` ✅ ·
харнес скріншотів ✅ (28 `✓`, без регресій) ·
`grep -cE "calc\(100vh|calc\(100dvh|z-\[60\]" src/pages/Architecture.tsx` → **0**.
Playwright-зонд проти **справжнього** `architecture-out/architecture-map.html` (запит підмінено
через route-interception, тому `syncMapTheme` відпрацював по-справжньому) — **34/34**:
- 1440×900 і 390×844, `/architecture` і `/p/swarmery/architecture`: документ не скролить,
  `[data-shell-scroller]` має `overflow-y: hidden`, жоден контейнер шелла не скролить,
  висота iframe 472–654px;
- expand → Esc → collapse: артефакт запитано **рівно один раз**, iframe — той самий DOM-вузол,
  скрол дошки `(180,70)` збережено, фокус повернувся на кнопку `expand`;
- усередині живої карти (після вибору вузла): стиль інжектовано, body 652 ≈ frame 654,
  `#inspector` 287px з `bottom 624 ≤ 654`, `#tabs` і `#side` видимі, `#boardwrap`/`#side`
  скролять усередині.
Зонд збережено: `reports/probes/phase-2-architecture.probe.mjs`.

**Ревʼю.** APPROVED (spec + quality, 4/5). Виправлено за зауваженнями: `#inspector` `max-height`
був інертним (`min(44vh, 100% - 96px)` ніколи не спрацьовував — усередині фрейма `44vh` і так
відносний до панелі), поріг змінено на `calc(100% - 200px)`, а коментар, що називав `min()`
«підлогою», переписано; застарілу назву `assertShellHandsOffScroll` у коментарі виправлено на
`assertShellScroll`.

**Відхилення від плану (усі задокументовані й перевірені)**
1. `bottom` інспектора піднято 20px→28px, а не зменшено, як пропонував текст фази: offset
   рахується від низу фрейма, тож більше значення **віддаляє** панель від горизонтального
   скролбара `#boardwrap`. Ревʼю підтвердило, що план тут помилявся.
2. Понад `**Files:**` змінено `App.tsx` і `WorkspaceShell.tsx` — `overflow-hidden` на
   `h-dvh`-коренях. Причина: на 390×844 `/p/<slug>/architecture` документ скролив на 1px
   (дробова висота мобільної таб-стрічки округлялась угору), що ламало інваріант фази 2 і
   майбутній sweep фази 5. Ревʼю перевірило: жодна не-fill сторінка не регресує (скролер —
   завжди нащадок, `position:fixed` не обрізається, `window.scrollTo` ніде не використовується).
3. `TerminalDock.tsx` — висота дока клемпиться до 75vh. Це наслідок п.2: до нього док вищий за
   вікно виштовхував `StatusBar` (де живе кнопка закриття дока), а документ більше не скролить.

**DEFERRED / follow-ups**
- На 390px вбудована карта все одно непридатна: власний `<header>` артефакту має висоту 732px і
  виштовхує дошку. Це дефект самого артефакту (`plugins/architecture-pack`, поза межами плану за
  D4) і відтворюється і зі старою висотою `calc(100vh-180px)`.
- `html,body{height:100%}` — сьогодні no-op (артефакт використовує `body{height:100vh}`);
  лишено як страховку, позначено коментарем.
