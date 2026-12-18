# Land-criteria UX — план

**Started:** 2026-10-21 · **Status:** active

## Мета

Оператор бачить у вкладці **Criteria** фази `○ [LAND] PR \`feat/tutor-5-planner\` злито в \`main\``
і не має жодної кнопки, щоб це закрити: Push/PR живуть лише у вкладці **Review**, фаза з
самими `[LAND]` не потрапляє в Needs you, гілка з заголовка плану не існує (демон працює на
`swarm/phase-<id>`), а PR, відкритий поза дашбордом, ніхто не знаходить. План закриває всі
чотири розриви: дію на `[LAND]`-критерії, тип Needs you «очікує злиття», попередження про
розбіжність гілок + контракт планувальника без назви гілки, та виявлення PR для `run_branch`.

## Архітектурні рішення

- **D1 — Criteria-вкладка використовує ту саму модель, що й Review.** Умова показу Push / Push + open PR —
  `canLand()` з `tools/swarmery/web/src/pages/plans/landingModel.ts:62`, плюс непорожній `runBranch`.
  Клас критерію — існуючий `criterionClassOf()` з `web/src/pages/plans/CriterionLint.tsx:48`.
  Нової логіки посадки у вебі не з'являється; API-виклик той самий, що в `PhaseReview.tsx` (`act({action})`).
- **D2 — `runBranch` у DTO фази без міграції.** `internal/api/epics.go:739` вже SELECT-ить
  `COALESCE(e.run_branch,'')`, але подає його лише в `phaserun.ReverifyEligible` (`epics.go:891`).
  Додаємо поле `RunBranch string \`json:"runBranch"\`` у `epicPhaseDTO` і `runBranch: string` в `EpicPhase`
  (`web/src/api/types.ts`). Коментар у `landingModel.ts:74-78` («DTO не несе run branch») стає хибним — оновити.
- **D3 — `awaiting_merge` — окреме джерело Needs you, поруч із `manual_phase`.** Новий запит у
  `internal/api/needs_you_phases.go` за тим самим шаблоном, що `queryNeedsYouManualPhases` (`:38-77`):
  `criteria_land_open > 0 AND checkboxes_total - checkboxes_done = criteria_land_open` і стан посадки
  ∈ {ready, pushed, pr_open}, де `ready` виводиться як `landing_state='none' AND run_state='done'`
  (так само, як `landingRow.dto`, `phase_landing.go:121-125`). Ранг у `needsYouKindRank` — 6 (після `manual_phase`).
  Фаза без `run_branch` (не запускалась демоном) у чергу **не** потрапляє: дати їй дію нема чим — її пояснює D1.
- **D4 — Notch не змінюється.** `tools/notch` не читає `GET /api/needs-you` взагалі: його кошик
  `needsYou` будується з сесій/approvals у `tools/notch/Sources/SwarmeryNotch/Core/AttentionModel.swift:144-160`.
  Сумісність — це лише веб (`NeedsYouKind` у `types.ts:1782`, `KIND_BADGE` у `NeedsYou.tsx:40`, `KIND_LABELS`
  у `lib/needsYou.ts:27`) і лічильник сайдбара (`components/Sidebar.tsx:198`).
- **D5 — Land ніколи не пушить гілку із заголовка.** `**Branch:**` у заголовку фази — інформаційний рядок
  для людини. Демон його не парсить (у `internal/` немає жодного парсера) і посадка працює тільки з
  `epic_phases.run_branch` (`phase_landing.go:530-546`). Причини: (1) гілка заголовка може не існувати
  або належати іншій роботі — пуш у неї є записом у чужу гілку; (2) коміти run-у живуть на
  `swarm/phase-<id>`, тож пуш «іменованої» гілки вимагав би перейменування/форс-пушу, а посадка
  принципово ніколи не форсить (`phase_landing.go` коментар `:33`); (3) `landpoll`, `branchToPhaseId`
  (`landingModel.ts:96`) і виявлення PR (D7) ключуються на `swarm/phase-<id>`. Розбіжність лише
  показується як попередження у Review (фаза 3).
- **D6 — Парсер заголовка `**Branch:**` — у `wsingest`, читається на запит.** Новий
  `wsingest.ParseDocBranch(text string) string` поруч із `ParseDocVerify` (`internal/wsingest/epics.go:181-210`,
  той самий бюджет `docStatusHeaderLines = 15` з `:128`). `getPhaseReview` (`phase_landing.go:300`) читає
  doc за `t.DocPath` і віддає `headerBranch` у `phaseReviewDTO` (`:154`). Без колонки й без міграції.
- **D7 — Виявлення PR — новий метод `Provider.FindChangeRequest`.** Інтерфейс `internal/repoprovider/provider.go:169`.
  GitHub: `gh pr list --head <branch> --state all --json number,url,state,mergedAt --limit 20 [--repo …]`;
  GitLab: `glab mr list --source-branch <branch> --all --output json [-R …]`. Вибір: відкритий → інакше
  найсвіжіший злитий → закриті без злиття ігноруються. Фейкових реалізацій `Provider` у тестах немає
  (перевірено grep) — тести йдуть через фейковий `repoprovider.Exec`.
- **D8 — Обмеження частоти й ідемпотентність виявлення.** `landpoll.RunOnce` (`landpoll.go:161`) отримує
  другий прохід `discover`: кандидати — `run_branch <> ''`, `pr_url` порожній, стан ready/pushed, план
  не архівований, `criteria_land_open > 0 OR landing_state='pushed'`; впорядковано за `pr_checked_at`
  (NULL першими), пропуск якщо перевірено < 1 год тому, ліміт `DiscoverMax` (дефолт 5) на тік.
  `pr_checked_at` перевикористовується як «останнє звернення до хоста» — без міграції. Запис —
  `UPDATE … WHERE id=? AND landing_state IN ('none','pushed') AND COALESCE(pr_url,'')=''`, тож гонка з
  кнопкою PR чи другим тіком нічого не дублює. Злитий знайдений PR проходить звичайний `store` → `merged` + `tickLand`.
- **D9 — Формулювання `[LAND]` без гілки.** `plugins/core/agents/planner.md:96` і
  `plugins/core/skills/workspace-plans/resources/plan-format.md:139,200` міняють приклад на
  `- [ ] [LAND] PR фази злито в main`; `plan-format.md:156-159` («merged outside the platform is never polled»)
  переписується під D7/D8. Семвер core + `metadata.version` маркетплейсу.
- **Міграцій немає** у жодній фазі. Якщо виконавець усе ж додасть — номер `NNNN` береться при посадці,
  вище за найбільший на `main` (зараз `0118_turns_started_at.sql`), гейт CI #595.

## Послідовність

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Дія на `[LAND]` у вкладці Criteria | `phase-1-criteria-land-action.md` | — |
| 2 | Needs you: «очікує злиття» | `phase-2-needs-you-awaiting-merge.md` | — |
| 3 | Попередження про розбіжність гілок у Review | `phase-3-review-branch-mismatch.md` | — |
| 4 | Виявлення PR для run_branch | `phase-4-pr-discovery.md` | — |
| 5 | Контракт планувальника: `[LAND]` без гілки | `phase-5-planner-land-contract.md` | 2, 4 |
| 6 | Quality gate | `phase-6-quality-gate.md` | 1, 2, 3, 4, 5 |

**Критичний шлях:** 4 → 5 → 6 (фаза 4 — найбільша, L). Фази 1–4 незалежні за кодом і можуть іти
паралельно в окремих worktree, але **приземлятися послідовно**: усі чотири торкаються каталогів
`web/src/locales/{en,uk}/*.po` і `web/src/api/types.ts`; кожна наступна перед PR робить rebase на
`main` і перезапускає `npm run i18n:extract`.

## Ризики

1. **Конфлікти в `.po`-каталогах і `types.ts`** між паралельними гілками — пом'якшення: послідовна
   посадка + повторний `i18n:extract` після rebase (прописано в кожному промпті).
2. **Виявлення масово «доземлить» старі фази** (позначить `[LAND]` у давніх doc-ах, коли знайде злиті
   PR) — пом'якшення: кандидати лише з неархівованих планів і `criteria_land_open > 0 OR pushed`; тест
   на архівований план; це бажана поведінка, але її видно в логах `landpoll: … discovered`.
3. **Ліміти API хоста** — ≤ 5 викликів `gh/glab` на 10-хв тік (≤ 30/год) + пропуск < 1 год; ручний
   refresh — один виклик на клік.
4. **Load-flaky Go-тести** — чотири відомі тести падають лише під навантаженням; падіння поза
   зачепленими пакетами перезапускається окремо (`-run '^Name$' -count=1`) і фіксується у звіті.
5. **Покриття Go ≥ 70 %** (CI `swarmery-ci.yml`) — кожна Go-зміна йде з тестами в тому ж пакеті.

### Pre-mortem (три найімовірніші провали і що змінено)

- **Discover-прохід зависає на одному з'єднанні сховища** (запис при відкритому курсорі; `landpoll.go:167-169` це вже описує) → фаза 4 явно вимагає «спершу прочитати всі рядки, потім писати» і тест на discover у `RunOnce`.
- **Фаза 1 тоне у фікстурах `EpicPhase`** (нове обов'язкове поле ламає `tsc` у десятках тестів) → у промпті окремий крок «онови фікстури, tsc підкаже»; розмір M, не S.
- **Фаза 5 описує поведінку, якої на main ще нема** → залежність 5 ← 2, 4 і крок «звір із кодом на main» у промпті.

## Definition of Done

- Усі SC-1…SC-14 зі `spec.md` відмічені; фази 1–6 мають заповнений `## Completion Report`.
- `make -C tools/swarmery test`, `npm --prefix tools/swarmery/web test`, `npm --prefix tools/swarmery/web run build`,
  `npm --prefix tools/swarmery/web run i18n:check`, `bash scripts/scan-flavor.sh` — зелені на `main` після злиття.
- Жодна фаза не додала міграцію (або додала з номером вище за `main`).
- Рішення D5 (Land не пушить гілку заголовка) зафіксоване в `plan-format.md`.

## Відкриті питання

- Немає блокуючих. Неблокуюче: чи потрібен notch-у власний рядок «очікує злиття» — поза обсягом (D4), кандидат у follow-up.
