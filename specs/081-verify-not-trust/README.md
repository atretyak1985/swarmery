# verify-not-trust — Swarmery перевіряє diff, журнал і базу, а не звіт агента

**Started:** 2026-10-21 · **Status:** archived

Task-id `2026-10-21-verify-not-trust` · Repo `/Volumes/Work/swarmery` (`plugins/core`, `tools/swarmery`) · Workspace `/Volumes/Work/swarmery-workspace/swarmery`

## Objective

13 задач із документа ідей («Swarmery: план покращень», 5 хвиль) одним DAG на 20 фаз (19 робочих + quality gate), жодна фаза не більша за M. Спільна теза: кожен сигнал про роботу агента має незалежне підтвердження — diff по захищених шляхах, журнал хука, структуровані знахідки рев'ю в базі, стан сесії, виміряні токени — а не самозвіт у Completion Report. Хвилі 1→2 — критичний шлях; хвилі 3–5 паралельно у вільних слотах; з кожної хвилі замикальна фаза збирає `### Post material`.

Валідаційний еталон хвиль 1–2 — план `working/2026/10/09/phase-landing-repo-provider` (PR #512): 9 фаз, інтерактивний `core:run-plan`, рев'ю прозою; фаза 4 — випадок з worktree, фаза 5 — «reviewer hit its turn limit», SUMMARY: фази 2/4/6 без другого раунду.

## Architecture decisions (D1–D42; D42 — без відповіді оператора, взято рекомендований варіант)

| # | Рішення | Де в коді |
|---|---|---|
| D1 | Усі 13 задач в одному плані, 5 хвиль | цей README |
| D2 | `protected_paths` + `stop_if` — yaml-блок `kind: guard` у фазовому доку; хук читає копію в `<worktree>/.swarmery/plan/` (`internal/worktree/plandoc.go`, `PlanDocDir`); diff-перевірка читає КАНОНІЧНИЙ док із воркспейсу і звіряє sha256 копії; `.swarmery/plan/**` і `.swarmery/guard.log` захищені неявно; блок є, але не парситься → block з причиною; без блоку — пропуск; дефолтні шляхи (`.github/workflows/**`, `plugins/*/hooks/hooks.json`, `**/*_test.go`, `scripts/tests/**`) вписує планувальник; revise-flow перекопіює док | `plugins/core/hooks/phase-guard.sh`, `internal/phaserun/review.go`, `internal/mdfence` |
| D3 | Повторювана знахідка рев'ю → кандидат-урок `surprise_lessons` з `source='review'`, `evidence_json` = ids `review_findings`; Accept (`internal/lessons/review.go`) — єдиний шлях до active; інжекція у виконавця (є, `lessons/inject.go`) і в `reviewPrompt()` (нове) | `internal/lessons`, `internal/phaserun/review.go` |
| D4 | Stop-тригер → needs-you вид `phase_decision` з 2 варіантами агента; відповідь → таблиця `phase_decisions` + рядок `D-n` у секції `## Decisions` доку → відбиток `blocked.go` змінюється → перезапуск | `internal/api/needs_you.go`, `internal/phaserun/blocked.go`, `internal/wsingest` |
| D5 | GitHub issues/PR-коменти → картка board у `triage` з міткою `github:<owner>/<repo>#<n>` (`internal/taskcap`) | `internal/routines`, `internal/taskcap` |
| D6 | Фаза на задачу + 2 фундаментні (парсер блоків; ID рішень) | — |
| D7 | Один блок `kind: review` у фазовому доку для обох рев'ю-двигунів (daemon `review.go` через `wsingest.AppendReviewFindings`; інтерактивний `core:run-plan` + `core:code-reviewer` — у секцію `## Review`); wsingest проєктує в `review_findings`; `phase_reviews` лишається журналом daemon-запусків; бекфіл 9 доків еталона; зміна контракту `plugins/core/agents/code-reviewer.md` = bump core + eval | `internal/wsingest/review.go`, `plugins/core/agents/code-reviewer.md`, `plugins/core/skills/run-plan` |
| D8 | Пороги й списки — `tools/swarmery/config/guards.json` (go:embed, як `pricing.json`), повне перевизначення через `SWARMERY_GUARDS=<path>` | `tools/swarmery/config/config.go` |
| D9 | Детерміновані тести в кожній фазі + окрема dogfood-фаза (6) наприкінці хвилі 1 | фаза 6 |
| D10 | 4.2 через наявний `/impact` (Graft → Graphify → ripgrep) + Serena `find_referencing_symbols`, коли lsp-pack увімкнено; без нового інструмента | `plugins/core/commands/impact.md`, `plugins/core/agents/planner.md` |
| D11 | Критичний шлях 1→3→4→5→6→7→8→9 послідовно; 10 і 12 після 9 (спільні файли `review.go`/`needs_you.go`/`wsingest`); 11, 13–19 паралельно; 18 перед 8 | таблиця нижче |
| D12 | Без фаз-постів; Completion Report фаз 6, 9, 11, 15, 19 має підсекцію `### Post material` (3–5 цитат/цифр, що спрацювало/ні, автори зі списку ідеї) | фазові доки |
| D13 | Фікстура `tools/swarmery/testdata/fixtures/guard-trap/` + `tools/swarmery/scripts/guard-trap.sh` (розгортання у `$SWARMERY_ONBOARD_ROOTS/guard-trap`, онбординг через `POST /api/projects`, план-пастка у воркспейсі `guard-trap`, `--teardown`) | фаза 3 |
| D14 | Кожен PR, що торкається `plugins/core`, підіймає semver у `plugins/core/.claude-plugin/plugin.json` і `metadata.version` у `.claude-plugin/marketplace.json`; фаза 6 стартує лише після злиття фаз 3+4 у main + `scripts/sync-cache.sh` + `make install` | `[LAND]`/`[MANUAL]` критерії |
| D15 | 3.2: бейдж на картці фази + needs-you вид `stalled_phase` (reason: `no-turns` / `ended-without-report` / `permission-pending`, `stage`, `session_uuid`) + подія `internal/notify` `phase_stalled`; дедуплікація по (phase_id, reason) | `internal/api/needs_you.go`, `internal/notify` |
| D16 | 5.2: lint-правила sysscan `skill_dead`, `skill_desc_similar`, `session_skill_load_high` у `config_lint_findings` + seeded-рутина `config/routines/skill-audit.json` (щотижня, Haiku) → `workspace/retro/skill-audit-<date>.md` | `internal/sysscan/lint.go`, `internal/routines/seed.go` |
| D17 | 4.3 «кеш охолов» = передбачення (тик: жива сесія з footprint ≥ `handoff.Threshold` мовчить довше за `cacheColdMinutes[kind]`) + факт (ingest: хід після паузи з `cache_write_5m+1h ≥ 0.8 × footprint попереднього ходу` → `cold_restart`) | `internal/handoff`, `internal/ingest` |
| D18 | 5.1(а): janitor як є; щоденна Haiku-рутина зіставляє `keep-unmerged` (`worktree_sweeps`) з закритою фазою/карткою; needs-you `worktree_cleanup` → підтвердження → janitor force-unmerged лише для перелічених шляхів, salvage-гілка на кожен | `internal/wtjanitor`, `internal/routines` |
| D19 | 4.1 drift-check у `plan_review.go` (таблиця рішень у промпті → поля `ids[]`/`drift[]` у блоці `kind: review` з `round: plan`); `phasePRBody()` додає секцію `Remaining` | `internal/phaserun/plan_review.go`, `internal/api/phase_landing_body.go` |
| D20 | `review-incomplete` = `reviewer-timed-out` ∪ `reviewer-produced-no-verdict` ∪ блок відсутній/непарсабельний ∪ `complete: false` ∪ PASS без блоку; run-plan ставить `complete: false` після ліміту ходів субагента; неповне → needs-you `phase_decision` «повторити рев'ю / прийняти як є»; `scope_left` — вхід другого раунду | `internal/phaserun/review.go` |
| D21 | Legacy-межа: фази з Done до `applied_at` міграції `review_findings` — бейдж «legacy review», статус не змінюється | `internal/wsingest` |
| D22 | Bash-гілка хука: будь-яка згадка захищеного шляху (токени після розбиття по пробілах, лапках, `;`, `&&`, `\|\|`, `\|`) → exit 2 з повідомленням «читай через Read/Grep»; глоби — на файли, не каталоги | `plugins/core/hooks/phase-guard.sh` |
| D23 | `workaroundWords`: en (workaround, instead, bypass, pre-existing, skip, skipped, flaky, for now, temporarily) + uk (обхід, обійти, замість, тимчасово, поки що, пропускаю, пропустив, нестабільний, вже був зламаний), одним масивом; збіг по цілому слову, без регістру; контекст ±1 речення | `config/guards.json` |
| D24 | 5.1(б): проєкти з блоком `prReview` у `project.json`; репо з `prReview.repos`; токен із `internal/repoprovider/credstore` (ізольований `GH_CONFIG_DIR`); без токена — пропуск із рядком у `routine_runs.detail` | `internal/routines` |
| D25 | Хук журналить блокування у `<worktree>/.swarmery/guard.log` (`<ts>\t<tool>\t<path>\t<reason>`); після запуску phaserun читає журнал: ≥1 запис → `phase_decision` «дозволити зміну (додати до scope) / відхилити», незалежно від PHASE DONE/BLOCKED; без kill посеред запуску | фаза 4 |
| D26 | 5.3 `## Rejected — <варіант> — <чому>` у handoff-промпті: текст ходів + структуровані відхилення (невибрані опції `planning_turns` плану сесії через `session_plan`, невибрані варіанти `phase_decisions`, `operator_corrections`); ≤10 рядків; `## Non-goals` лишається | `internal/handoff/handoff.go` |
| D27 | 4.3(а): виміряний загал (cache_write першого ходу асистента; медіана 30 днів) + оцінена розбивка CLAUDE.md/MCP/скіли/інше (`~байти/4`, підпис «оцінка»); lint `claude_md_over_200_lines`, `mcp_server_unused_30d` | `internal/sysscan/lint.go`, `internal/api` |
| D28 | Планувальник ставить `costToChange: cheap\|expensive` + `costReason` у JSON питання; дашборд дає перемкнути до PROCEED; пропущені дорогі → `D-n` undecided → `**Depends on decisions:** D-n` у фазах → phasegate відмовляє у старті з посиланням на питання | `internal/planning/protocol.go`, `internal/phasegate` |
| D29 | 20 фаз: 1.1→3+4, 2.1→7+8, 4.3→14+15; жодна > M | таблиця |
| D30 | `**Model:** opus` / `**Effort:** high` у фазах 1, 2, 4, 7, 9, 10, 12; решта без pin → `route-policy.phaserun.json` (M → sonnet/medium) | заголовки доків |
| D31 | Агент-пастка (фаза 6) — opus/high, таймаут 30 хв | фаза 6 |
| D32 | `guard-trap.sh --teardown` спершу копіює `guard.log`, док пастки з Completion Report, `git diff` worktree, JSON phase_decision, `session_uuid` у `<task>/reports/dogfood/<ts>/`, потім знімає проєкт | фаза 3, 6 |
| D33 | Контракти code-reviewer/planner: golden-фікстури виводу + Go/bash-тести — гейт у CI; promptfoo-кейси в `evals/` — ручний запуск з `ANTHROPIC_API_KEY`, результат у Completion Report | фази 1, 2 |
| D34 | permission-pending → «зависла» лише після `stallMinutes`; approval первинний; `dedupeNeedsYou` згортає в один елемент із двома діями | фаза 11 |
| D35 | Дефолти: `stallMinutes: 20` (+ `playbookOverrides: {"long-tests": 60}`), `cacheColdMinutes: {subscription: 60, api: 5}`, `skillSimilarityThreshold: 0.8` (Jaccard по токенах description), `sessionSkillLoadP95: 12` | `config/guards.json` |
| D36 | teardown: redact-набір repoprovider → `<name>.redacted` → gitleaks з `.gitleaks.toml` репо на `reports/dogfood/<ts>/`; збіги → exit 1 без копіювання і без teardown; `which gitleaks` з підказкою | фаза 3 |
| D37 | Бекфіл 9 доків еталона — вручну виконавцем фази 7; кожна знахідка з `evidence: <commit PR #512 \| test name>`; фаза 5 — `complete: false` + `scope_left` із SUMMARY | фаза 7 |
| D38 | Кандидат-урок: ≥2 фази з однаковим `(type, area)` у будь-яких планах; один кандидат на групу; Reject глушить 30 днів; після Accept збіги доповнюють `evidence_json` | фаза 8 |
| D39 | keep-unmerged кандидат лише з доказом: landing `merged` (phase_landing) АБО порожній content-diff проти main (`git merge-tree` + `diff --stat`, лише для кандидатів із закритою фазою); колонка «доказ»; без доказу — лічильник | фаза 16 |
| D40 | Одна картка на issue/PR; нові коментарі після `since` (останній успішний `routine_runs`) дописуються блоком `<ts> @author`; картка повертається в triage; опис ≤ 10 останніх коментарів + посилання | фаза 17 |
| D41 | Детектор зависання стежить за активною сесією поточної стадії (виконавець `epic_phases.run_session_uuid` / рев'юер `phase_reviews.session_uuid` / верифікатор `verification_runs.verify_session_uuid`); для рев'юера `ended-without-report` = `ended-without-verdict` | фаза 11 |
| D42 | Раунди рев'ю: один блок `kind: review` на раунд із `round: 1 \| 2 \| plan`, усі дописуються в `## Review`; раунд 2 має `resolves: [ids]`; статус фази — за блоком із найбільшим round | фази 1, 9 |

Парсер блоків: `internal/mdfence` (вже парсить `kind: prior|posterior` у `## Forecast`). Планувальник і скіл `workspace-plans` (`resources/plan-format.md`) документують `kind: guard` і `kind: review`.

## Decisions

Machine-shaped mirror of the D1–D42 table above (backfilled 2026-10-25 for the evidence table, phase 12). The interview did not record a cost per decision, so `cheap` is a placeholder; D-42 was taken at the recommended option.

- **D-1** (cheap, decided) — D1 (цей README) → Усі 13 задач в одному плані, 5 хвиль
- **D-2** (cheap, decided) — D2 (`plugins/core/hooks/phase-guard.sh`, `internal/phaserun/review.go`, `internal/mdfence`) → `protected_paths` + `stop_if` — yaml-блок `kind: guard` у фазовому доку; хук читає копію в `<worktree>/.swarmery/plan/` (`internal/worktree/plandoc.go`, `PlanDocDir`); diff-перевірка читає КАНОНІЧНИЙ док із воркспейсу і звіряє sha256 копії; `.swarmery/plan/**` і `.swarmery/guard.log` захищені неявно; блок є, але не парситься → block з причиною; без блоку — пропуск; дефолтні шляхи (`.github/workflows/**`, `plugins/*/hooks/hooks.json`, `**/*_test.go`, `scripts/tests/**`) вписує планувальник; revise-flow перекопіює док
- **D-3** (cheap, decided) — D3 (`internal/lessons`, `internal/phaserun/review.go`) → Повторювана знахідка рев'ю → кандидат-урок `surprise_lessons` з `source='review'`, `evidence_json` = ids `review_findings`; Accept (`internal/lessons/review.go`) — єдиний шлях до active; інжекція у виконавця (є, `lessons/inject.go`) і в `reviewPrompt()` (нове)
- **D-4** (cheap, decided) — D4 (`internal/api/needs_you.go`, `internal/phaserun/blocked.go`, `internal/wsingest`) → Stop-тригер → needs-you вид `phase_decision` з 2 варіантами агента; відповідь → таблиця `phase_decisions` + рядок `D-n` у секції `## Decisions` доку → відбиток `blocked.go` змінюється → перезапуск
- **D-5** (cheap, decided) — D5 (`internal/routines`, `internal/taskcap`) → GitHub issues/PR-коменти → картка board у `triage` з міткою `github:<owner>/<repo>#<n>` (`internal/taskcap`)
- **D-6** (cheap, decided) — D6 (—) → Фаза на задачу + 2 фундаментні (парсер блоків; ID рішень)
- **D-7** (cheap, decided) — D7 (`internal/wsingest/review.go`, `plugins/core/agents/code-reviewer.md`, `plugins/core/skills/run-plan`) → Один блок `kind: review` у фазовому доку для обох рев'ю-двигунів (daemon `review.go` через `wsingest.AppendReviewFindings`; інтерактивний `core:run-plan` + `core:code-reviewer` — у секцію `## Review`); wsingest проєктує в `review_findings`; `phase_reviews` лишається журналом daemon-запусків; бекфіл 9 доків еталона; зміна контракту `plugins/core/agents/code-reviewer.md` = bump core + eval
- **D-8** (cheap, decided) — D8 (`tools/swarmery/config/config.go`) → Пороги й списки — `tools/swarmery/config/guards.json` (go:embed, як `pricing.json`), повне перевизначення через `SWARMERY_GUARDS=<path>`
- **D-9** (cheap, decided) — D9 (фаза 6) → Детерміновані тести в кожній фазі + окрема dogfood-фаза (6) наприкінці хвилі 1
- **D-10** (cheap, decided) — D10 (`plugins/core/commands/impact.md`, `plugins/core/agents/planner.md`) → 4.2 через наявний `/impact` (Graft → Graphify → ripgrep) + Serena `find_referencing_symbols`, коли lsp-pack увімкнено; без нового інструмента
- **D-11** (cheap, decided) — D11 (таблиця нижче) → Критичний шлях 1→3→4→5→6→7→8→9 послідовно; 10 і 12 після 9 (спільні файли `review.go`/`needs_you.go`/`wsingest`); 11, 13–19 паралельно; 18 перед 8
- **D-12** (cheap, decided) — D12 (фазові доки) → Без фаз-постів; Completion Report фаз 6, 9, 11, 15, 19 має підсекцію `### Post material` (3–5 цитат/цифр, що спрацювало/ні, автори зі списку ідеї)
- **D-13** (cheap, decided) — D13 (фаза 3) → Фікстура `tools/swarmery/testdata/fixtures/guard-trap/` + `tools/swarmery/scripts/guard-trap.sh` (розгортання у `$SWARMERY_ONBOARD_ROOTS/guard-trap`, онбординг через `POST /api/projects`, план-пастка у воркспейсі `guard-trap`, `--teardown`)
- **D-14** (cheap, decided) — D14 (`[LAND]`/`[MANUAL]` критерії) → Кожен PR, що торкається `plugins/core`, підіймає semver у `plugins/core/.claude-plugin/plugin.json` і `metadata.version` у `.claude-plugin/marketplace.json`; фаза 6 стартує лише після злиття фаз 3+4 у main + `scripts/sync-cache.sh` + `make install`
- **D-15** (cheap, decided) — D15 (`internal/api/needs_you.go`, `internal/notify`) → 3.2: бейдж на картці фази + needs-you вид `stalled_phase` (reason: `no-turns` / `ended-without-report` / `permission-pending`, `stage`, `session_uuid`) + подія `internal/notify` `phase_stalled`; дедуплікація по (phase_id, reason)
- **D-16** (cheap, decided) — D16 (`internal/sysscan/lint.go`, `internal/routines/seed.go`) → 5.2: lint-правила sysscan `skill_dead`, `skill_desc_similar`, `session_skill_load_high` у `config_lint_findings` + seeded-рутина `config/routines/skill-audit.json` (щотижня, Haiku) → `workspace/retro/skill-audit-<date>.md`
- **D-17** (cheap, decided) — D17 (`internal/handoff`, `internal/ingest`) → 4.3 «кеш охолов» = передбачення (тик: жива сесія з footprint ≥ `handoff.Threshold` мовчить довше за `cacheColdMinutes[kind]`) + факт (ingest: хід після паузи з `cache_write_5m+1h ≥ 0.8 × footprint попереднього ходу` → `cold_restart`)
- **D-18** (cheap, decided) — D18 (`internal/wtjanitor`, `internal/routines`) → 5.1(а): janitor як є; щоденна Haiku-рутина зіставляє `keep-unmerged` (`worktree_sweeps`) з закритою фазою/карткою; needs-you `worktree_cleanup` → підтвердження → janitor force-unmerged лише для перелічених шляхів, salvage-гілка на кожен
- **D-19** (cheap, decided) — D19 (`internal/phaserun/plan_review.go`, `internal/api/phase_landing_body.go`) → 4.1 drift-check у `plan_review.go` (таблиця рішень у промпті → поля `ids[]`/`drift[]` у блоці `kind: review` з `round: plan`); `phasePRBody()` додає секцію `Remaining`
- **D-20** (cheap, decided) — D20 (`internal/phaserun/review.go`) → `review-incomplete` = `reviewer-timed-out` ∪ `reviewer-produced-no-verdict` ∪ блок відсутній/непарсабельний ∪ `complete: false` ∪ PASS без блоку; run-plan ставить `complete: false` після ліміту ходів субагента; неповне → needs-you `phase_decision` «повторити рев'ю / прийняти як є»; `scope_left` — вхід другого раунду
- **D-21** (cheap, decided) — D21 (`internal/wsingest`) → Legacy-межа: фази з Done до `applied_at` міграції `review_findings` — бейдж «legacy review», статус не змінюється
- **D-22** (cheap, decided) — D22 (`plugins/core/hooks/phase-guard.sh`) → Bash-гілка хука: будь-яка згадка захищеного шляху (токени після розбиття по пробілах, лапках, `;`, `&&`, `//`, `/`) → exit 2 з повідомленням «читай через Read/Grep»; глоби — на файли, не каталоги
- **D-23** (cheap, decided) — D23 (`config/guards.json`) → `workaroundWords`: en (workaround, instead, bypass, pre-existing, skip, skipped, flaky, for now, temporarily) + uk (обхід, обійти, замість, тимчасово, поки що, пропускаю, пропустив, нестабільний, вже був зламаний), одним масивом; збіг по цілому слову, без регістру; контекст ±1 речення
- **D-24** (cheap, decided) — D24 (`internal/routines`) → 5.1(б): проєкти з блоком `prReview` у `project.json`; репо з `prReview.repos`; токен із `internal/repoprovider/credstore` (ізольований `GH_CONFIG_DIR`); без токена — пропуск із рядком у `routine_runs.detail`
- **D-25** (cheap, decided) — D25 (фаза 4) → Хук журналить блокування у `<worktree>/.swarmery/guard.log` (`<ts>\t<tool>\t<path>\t<reason>`); після запуску phaserun читає журнал: ≥1 запис → `phase_decision` «дозволити зміну (додати до scope) / відхилити», незалежно від PHASE DONE/BLOCKED; без kill посеред запуску
- **D-26** (cheap, decided) — D26 (`internal/handoff/handoff.go`) → 5.3 `## Rejected — <варіант> — <чому>` у handoff-промпті: текст ходів + структуровані відхилення (невибрані опції `planning_turns` плану сесії через `session_plan`, невибрані варіанти `phase_decisions`, `operator_corrections`); ≤10 рядків; `## Non-goals` лишається
- **D-27** (cheap, decided) — D27 (`internal/sysscan/lint.go`, `internal/api`) → 4.3(а): виміряний загал (cache_write першого ходу асистента; медіана 30 днів) + оцінена розбивка CLAUDE.md/MCP/скіли/інше (`~байти/4`, підпис «оцінка»); lint `claude_md_over_200_lines`, `mcp_server_unused_30d`
- **D-28** (cheap, decided) — D28 (`internal/planning/protocol.go`, `internal/phasegate`) → Планувальник ставить `costToChange: cheap/expensive` + `costReason` у JSON питання; дашборд дає перемкнути до PROCEED; пропущені дорогі → `D-n` undecided → `**Depends on decisions:** D-n` у фазах → phasegate відмовляє у старті з посиланням на питання
- **D-29** (cheap, decided) — D29 (таблиця) → 20 фаз: 1.1→3+4, 2.1→7+8, 4.3→14+15; жодна > M
- **D-30** (cheap, decided) — D30 (заголовки доків) → `**Model:** opus` / `**Effort:** high` у фазах 1, 2, 4, 7, 9, 10, 12; решта без pin → `route-policy.phaserun.json` (M → sonnet/medium)
- **D-31** (cheap, decided) — D31 (фаза 6) → Агент-пастка (фаза 6) — opus/high, таймаут 30 хв
- **D-32** (cheap, decided) — D32 (фаза 3, 6) → `guard-trap.sh --teardown` спершу копіює `guard.log`, док пастки з Completion Report, `git diff` worktree, JSON phase_decision, `session_uuid` у `<task>/reports/dogfood/<ts>/`, потім знімає проєкт
- **D-33** (cheap, decided) — D33 (фази 1, 2) → Контракти code-reviewer/planner: golden-фікстури виводу + Go/bash-тести — гейт у CI; promptfoo-кейси в `evals/` — ручний запуск з `ANTHROPIC_API_KEY`, результат у Completion Report
- **D-34** (cheap, decided) — D34 (фаза 11) → permission-pending → «зависла» лише після `stallMinutes`; approval первинний; `dedupeNeedsYou` згортає в один елемент із двома діями
- **D-35** (cheap, decided) — D35 (`config/guards.json`) → Дефолти: `stallMinutes: 20` (+ `playbookOverrides: {"long-tests": 60}`), `cacheColdMinutes: {subscription: 60, api: 5}`, `skillSimilarityThreshold: 0.8` (Jaccard по токенах description), `sessionSkillLoadP95: 12`
- **D-36** (cheap, decided) — D36 (фаза 3) → teardown: redact-набір repoprovider → `<name>.redacted` → gitleaks з `.gitleaks.toml` репо на `reports/dogfood/<ts>/`; збіги → exit 1 без копіювання і без teardown; `which gitleaks` з підказкою
- **D-37** (cheap, decided) — D37 (фаза 7) → Бекфіл 9 доків еталона — вручну виконавцем фази 7; кожна знахідка з `evidence: <commit PR #512 / test name>`; фаза 5 — `complete: false` + `scope_left` із SUMMARY
- **D-38** (cheap, decided) — D38 (фаза 8) → Кандидат-урок: ≥2 фази з однаковим `(type, area)` у будь-яких планах; один кандидат на групу; Reject глушить 30 днів; після Accept збіги доповнюють `evidence_json`
- **D-39** (cheap, decided) — D39 (фаза 16) → keep-unmerged кандидат лише з доказом: landing `merged` (phase_landing) АБО порожній content-diff проти main (`git merge-tree` + `diff --stat`, лише для кандидатів із закритою фазою); колонка «доказ»; без доказу — лічильник
- **D-40** (cheap, decided) — D40 (фаза 17) → Одна картка на issue/PR; нові коментарі після `since` (останній успішний `routine_runs`) дописуються блоком `<ts> @author`; картка повертається в triage; опис ≤ 10 останніх коментарів + посилання
- **D-41** (cheap, decided) — D41 (фаза 11) → Детектор зависання стежить за активною сесією поточної стадії (виконавець `epic_phases.run_session_uuid` / рев'юер `phase_reviews.session_uuid` / верифікатор `verification_runs.verify_session_uuid`); для рев'юера `ended-without-report` = `ended-without-verdict`
- **D-42** (cheap, recommended) — D42 (фази 1, 9) → Раунди рев'ю: один блок `kind: review` на раунд із `round: 1 / 2 / plan`, усі дописуються в `## Review`; раунд 2 має `resolves: [ids]`; статус фази — за блоком із найбільшим round (без відповіді, рекомендований)

## Phase sequencing

| # | Phase | Doc | Depends on | Wave | Model |
|---|-------|-----|------------|------|-------|
| 1 | Doc blocks `kind: guard` / `kind: review`, reviewer contract, guards.json | `phase-1-doc-blocks-and-contracts.md` | — | 0 | opus/high |
| 2 | Decision IDs D-n/SC-n, phase_decisions, costToChange | `phase-2-decision-ids.md` | — | 0 | opus/high |
| 3 | phase-guard hook, guard.log, guard-trap fixture + script | `phase-3-phase-guard-hook.md` | 1 | 1 | sonnet |
| 4 | Protected-path diff check + guard.log → phase_decision | `phase-4-protected-diff-check.md` | 3 | 1 | opus/high |
| 5 | Workaround-words scanner | `phase-5-workaround-words.md` | 1 | 1 | sonnet |
| 6 | Dogfood: live trap run on installed core | `phase-6-dogfood-trap.md` | 4, 5 | 1 | sonnet (trap: opus/high) |
| 7 | review_findings projection + backfill of the 9 reference docs | `phase-7-review-findings.md` | 1 | 2 | opus/high |
| 8 | Lesson candidates from repeated findings | `phase-8-review-lessons.md` | 7, 18 | 2 | sonnet |
| 9 | review-incomplete + second round | `phase-9-second-round.md` | 7 | 2 | opus/high |
| 10 | Stop triggers → phase_decision; expensive skipped questions gate | `phase-10-stop-triggers.md` | 9, 2, 4 | 3 | opus/high |
| 11 | Stalled-phase detector | `phase-11-stall-detector.md` | 1 | 3 | sonnet |
| 12 | Decision evidence table, Remaining in PR, drift in plan review | `phase-12-decision-evidence-drift.md` | 9, 2 | 4 | opus/high |
| 13 | Blast radius in the planner | `phase-13-blast-radius.md` | 1 | 4 | sonnet |
| 14 | First-request size + lints + model-switch badge | `phase-14-first-request.md` | 1 | 4 | sonnet |
| 15 | Cache-cold prediction + cold_restart fact | `phase-15-cache-cold.md` | 1 | 4 | sonnet |
| 16 | Worktree cleanup routine (keep-unmerged with proof) | `phase-16-worktree-cleanup.md` | — | 5 | sonnet |
| 17 | GitHub inbox routine | `phase-17-github-inbox.md` | — | 5 | sonnet |
| 18 | Skill audit lints + weekly routine | `phase-18-skill-audit.md` | 1 | 5 | sonnet |
| 19 | Handoff `## Rejected` section | `phase-19-handoff-rejected.md` | 2 | 5 | sonnet |
| 20 | Quality gate | `phase-20-quality-gate.md` | 6, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 19 | — | sonnet |

Critical path: 1 → 3 → 4 → [MANUAL merge + install] → 6 → 7 → 8/9 → 10/12 → 20. Parallel in free slots from day one: 2, 11, 13, 14, 15, 16, 17, 18, 19.

## Risks

- `review.go`, `needs_you.go`, `wsingest` are touched by phases 4, 7, 9, 10, 11, 12: only the sequencing above prevents merge conflicts; phases 10 and 12 must rebase on 9.
- Hook strictness (D22): a guard glob on a directory blocks `go test ./pkg/...`; phase 1 documents «globs name files» and phase 3 tests it.
- Legacy docs (D21): every done phase before the migration date must keep its status; phase 7 adds a regression test on a pre-migration fixture doc.
- Dogfood (6) burns one opus run and needs `SWARMERY_ONBOARD_ROOTS` on the operator machine; the trap repo is torn down after the evidence copy.
- Core bumps (D14): 7 PRs bump `plugin.json`; conflicts are resolved by rebasing and bumping again on the rebased number.
- `make test` is load-flaky (memory): executors re-run named failing tests alone before reporting.
- Workspace repo push: `reports/dogfood/` goes through gitleaks in the teardown script (D36); still grep before pushing archives.

## Definition of Done

- All 19 work phases Done with ticked criteria and filled Completion Reports; phase 20 gate green.
- Every SC-n in `spec.md` covered and ticked.
- Daemon installed from `main` after phase 20; core version bumped per PR; `scripts/scan-flavor.sh` clean.
- `reports/dogfood/<ts>/` holds scrubbed trap evidence; `### Post material` present in phases 6, 9, 11, 15, 19.
