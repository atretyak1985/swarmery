# harness2-learning-upgrades — цикл навчання Свормері стає чесним щодо того, чого не знає

**Started:** 2026-10-23 · **Status:** archived

Task-id `2026-10-23-harness2-learning-upgrades` · Repo `/Volumes/Work/swarmery` (`tools/swarmery`, `evals`, `articles`) · Workspace `/Volumes/Work/swarmery-workspace/swarmery`
Джерело ідей: google-research/harness2 (Apache 2.0, arXiv 2610.14224), прочитано 2026-10-23. Інтерв'ю планувальника (fable, сесія `9326a309`) пройшло 11 питань і обірвалося на записі (ECONNRESET); план дописано за рішеннями інтерв'ю.

## Objective

Свормері вже має повний цикл прогноз → здивування → урок → інжекція → ефективність (`internal/surprise`, `internal/lessons`, `internal/turnforecast`, `internal/calibration`) і переписувач агентів з людським гейтом (`internal/improve`). Harness² розв'язує ту саму задачу суворіше в чотирьох місцях, і цей план переносить саме їх на наявні пакети, без нової підсистеми і без коду Harness²:

1. **Чесна атрибуція.** Ефективність уроку отримує вердикт, і `confounded` перемагає, коли в тому самому вікні змінилось ще щось.
2. **Дисципліна уроків.** Один урок, з confidence і явною причиною, коли уроку немає.
3. **Форма перед змістом.** Improve обирає, де має жити зміна (skill → script → subagent → hook → always-on), може відповісти KEEP_BASE і позначає lens.
4. **Probe перед apply.** Схвалену пропозицію можна прогнати проти базового агента, зі сліпим вибором на нічиїх.

Плюс два лінт-правила, датована жива перевірка і стаття з реальними числами. Усе advisory і з людським гейтом.

## Architecture decisions (D1–D16, з інтерв'ю 2026-10-23)

| # | Рішення | Де в коді |
|---|---|---|
| D1 | Усі ідеї в одному плані | цей README |
| D2 | Вердикт ефективності — новий тип `EffectVerdict` (`helped`/`hurt`/`no_effect`/`confounded`/`insufficient`), бо `verdict` уже зайнятий у `retire.go` (оцінка причини ретайрменту). Пріоритет: insufficient > confounded > helped/hurt/no_effect; `epsilon` — knob у `VerifyConfig` з env-override, дефолт 0.05 | `internal/lessons/effectiveness.go` |
| D3 | Три конфаундери, кожен — рядок `{kind, id, at, detail}` у `confounders_json`: (a) `lesson` — інший active-урок з перетином globs (`Matches`/`surprise.AreaOverlap`), activated_at у вікні; (b) `proposal` — `agent_change_proposals` зі `status='applied'` і `decided_at` у вікні, коли `target_path` перетинає globs уроку АБО агент пропозиції входить у набір ролей, які спавнить phaserun (після фази 3 рядок несе lens); (c) `model_switch` — домінантна `sessions.model` (та effort, якщо записаний) серед before-прогонів відрізняється від after-прогонів, з порогом частки, щоб complexity routing не давав confounded постійно. Бамп версії плагіна — НЕ конфаундер (core бампається майже на кожен PR) | `internal/lessons/effectiveness.go` |
| D4 | Ретайрмент пропонується лише на `no_effect` або `hurt` | `internal/lessons/retire.go` |
| D5 | Інжекція: `StoredEffectiveness` повертає score лише для helped/hurt (знак збережено); confounded/insufficient ранжуються як невиміряні (за свіжістю). Жоден урок не випадає з інжекції через вердикт чи confidence — змінюється лише порядок перед `Cut` | `internal/lessons/inject.go` (`Rank`, `Cut`) |
| D6 | Генерація уроків: ≤1 урок, `confidence` high/medium/low + `confidence_reason`; порожня відповідь вимагає `no_entry_reason`; low — бейдж і другий клік у черзі рев'ю; confidence — тай-брейк у `Rank` при рівному score перед свіжістю | `internal/lessons/{prompt,generate,validate,review,inject}.go` |
| D7 | Improve: драбина форм skill → script → subagent → hook → always-on, правило «додав always-on — виріж»; KEEP_BASE — колонка `outcome`, а не новий статус (CHECK на `status` з 0074 не змінюється без перебудови таблиці); KEEP_BASE не тримає слот «одна відкрита пропозиція» (індекс 0022); lens procedure/knowledge на кожному hunk + рівень пропозиції procedure/knowledge/mixed; `suggested_followups` | `internal/improve/{prompt,parse,generate,apply}.go` |
| D8 | Парсер improve суворий: без lens на кожному hunk, без секції FORM або KEEP_BASE без причини → `failed` (retriable), той самий шлях, що для непарсабельного diff | `internal/improve/parse.go` |
| D9 | Probe = promptfoo-набір агента (`evals/agents/<agent>.yaml`) на base vs proposal через тимчасову копію з підміненим `file://` шляхом; бенч — окремий опційний крок (фаза 6) | `internal/probe` (новий) |
| D10 | Сліпий суддя лише на нічиїх детермінованої перевірки; A/B перемішані, у промпті сказано, що вибір незміненого агента — нормальний результат; порядок delivery → fidelity → consistency → usable → finish; ≤6 рядків причини. Модель `SWARMERY_PROBE_JUDGE_MODEL`, дефолт `claude-sonnet-5` (як `trajjudge.DefaultModel`) | `internal/probe` |
| D11 | Probe ніколи не змінює статус пропозиції; ліміт `SWARMERY_PROBE_MAX_USD`, перевищення → `capped`; `POST /api/improve/proposals/{id}/probe` як фоновий job; для SKILL.md-пропозицій без набору — «немає набору» | `internal/probe`, `internal/api` |
| D12 | `always_on_budget` будується поверх `internal/firstreq`: `Measure` проти env-порогів (info/warn), топ-5 внесків з `Estimate`, fallback на `Estimate.Total` для проєктів без сесій (позначено «оцінка»). Другого оцінювача не пишемо | `internal/sysscan/lint.go`, `internal/firstreq` |
| D13 | Шість кодових фаз + live review (7) + стаття (8); бенч-крок probe виділено у фазу 6, щоб провал спайку `--plugin-dir` не блокував promptfoo-probe | таблиця нижче |
| D14 | Фаза 7 — датовані `[MANUAL]`-критерії з 2026-11-06 (≈2 тижні живих прогонів) | `phase-7-live-verdict-review.md` |
| D15 | Шапки: opus/high + Verify normal + Review on на 1, 3, 4, 6; 2 і 5 без піна (route-policy), Effort medium, Review on, Verify normal у 2 (міграція) / off у 5; 7 і 8 — Effort low, Verify/Review off, `[MANUAL]` | заголовки доків |
| D16 | Фаза 8 — стаття через `.claude/skills/write-article`, мова й місце за `articles/STYLE.md`, публікація `[MANUAL]` через `publish-substack`; у статті лише числа з Completion Report фази 7 | `articles/substack/<slug>/` |

Міграції — наступні вільні номери ≥ 0132 (0130/0131 зайняті worktree cleanup з verify-not-trust). Без FK на гарячі таблиці (нотатки 0082/0084). Формулювання промптів, близькі до Harness², несуть коментар-атрибуцію `adapted from google-research/harness2 (Apache 2.0)`.

## Phase sequencing

| # | Phase | Doc | Depends on | Model |
|---|-------|-----|------------|-------|
| 1 | Effect verdicts, confounders, retire gate, ranking | `phase-1-effect-verdicts.md` | — | opus/high |
| 2 | Lesson discipline: one lesson, confidence, NO_ENTRY | `phase-2-lesson-discipline.md` | — | route / medium |
| 3 | Improve: form ladder, KEEP_BASE outcome, lens, strict parser | `phase-3-improve-form-lens.md` | 1 | opus/high |
| 4 | Promptfoo probe of a proposal | `phase-4-promptfoo-probe.md` | 3 | opus/high |
| 5 | Harness lint: skill_missing_helper, always_on_budget | `phase-5-harness-lint.md` | — | route / medium |
| 6 | Bench step of probe (`--plugin-dir` spike) | `phase-6-bench-probe.md` | 4 | opus/high |

Critical path: 1 → 3 → 4 → 6. Parallel from day one: 2, 5. Фаза 1 і фаза 2 обидві торкаються `inject.go`: фаза 2 ребейзиться на 1, якщо 1 злилась першою.

## Split 2026-11-04

Phases 1–6 shipped: #704 (1), #705 (2), #706 (3), #709 (4), #707 (5), #718 (6). The old phases 7 (live verdict review, ≥ 2026-11-06) and 8 (the article) cannot close before their date, so they moved, docs and all, to `working/2026/11/04/harness2-live-review/plan/` as its phases 1 and 2 (SC-9 → SC-1, SC-10 → SC-2), and this plan was archived. D13–D16 below still describe them; their table rows were removed here.

## Risks

- `confounded` може спрацьовувати на більшості уроків. Фаза 1 показує частку на Insights; фаза 7 вирішує, чи звужувати правило перетину (будь-який спільний glob → той самий glob).
- Конфаундер `proposal`: рядок прогону не має імені агента, тому прив'язка йде через `target_path` або набір ролей phaserun; це груба оцінка, і вона позначена в `detail`.
- Суворий парсер (D8) може збільшити частку `failed`-пропозицій; golden-тести промпту фіксують формат, фаза 7 рахує частку до/після.
- Probe витрачає токени; лише за кліком, з лімітом, одна вибірка = шум (попередження з `evals/bench/README.md` на картці).
- Спайк `--plugin-dir` (фаза 6) може не дати чистого механізму; тоді фаза закривається чесним відкладенням з причиною.
- `make test` інколи нестабільний під навантаженням: виконавці перезапускають названі тести окремо перед звітом.

## Definition of Done

- Фази 1–6 Done з тікнутими критеріями, заповненими Completion Report і злитими PR; фаза 7 записала числа й рішення; фаза 8 має вичитаний драфт і `[MANUAL]` публікацію.
- Кожен SC-n у `spec.md` покритий і тікнутий.
- `make test` (покриття ≥ 70%), `npm test`, `npm run build` зелені; `activeguard_test.go` проходить; жоден новий шлях не активує урок і не застосовує пропозицію без оператора.
- Daemon встановлено з `main` після фази 6 (`make install`); запис у `CHANGELOG.md`.

## Follow-ups (не в цьому плані)

- Міжпроєктні уроки за «формою ситуації» (cue з Harness²) — конфліктують з правилом «ніколи `*`» у `lessons/prompt.go`, потрібен окремий дизайн.
