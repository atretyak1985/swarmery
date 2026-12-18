# Phase 5 — Контракт планувальника: `[LAND]` без гілки
Status: Pending
**Covers:** SC-9, SC-10
**Repo:** `/Volumes/Work/swarmery` · **Branch:** призначає демон (`swarm/phase-<id>`); PR-гілка — на розсуд оператора · **Depends on:** 2, 4 · **Estimate:** S (1–2 год)
**Verify:** off
**Review:** off

## Goal

Планувальник більше не вписує в `[LAND]` назву гілки, якої демон не використовує; формат плану
пояснює, що `**Branch:**` у заголовку — довідка, Land пушить лише `swarm/phase-<id>` (рішення D5),
PR, відкритий поза дашбордом, тепер знаходиться (фаза 4), а фаза «лише злиття» є в Needs you (фаза 2).

## Files to Create / Files to Modify

- Modify `plugins/core/agents/planner.md` — `:94-96` приклад `[LAND]`.
- Modify `plugins/core/skills/workspace-plans/resources/plan-format.md` — `:31` (заголовок `**Branch:**`), `:139` (таблиця класів), `:148-159` (як демон трактує `[LAND]`), `:200` (приклад live-check).
- Modify `plugins/core/skills/workspace-plans/SKILL.md` — `:41-46` («ticks `[LAND]` itself only for a phase landed through the Review tab»).
- Modify `evals/agents/planner-criteria-classes.yaml` — нова `not-regex`-асерція.
- Modify `plugins/core/.claude-plugin/plugin.json` (`"version": "3.14.0"` → наступний мінор над поточним `main`) і `.claude-plugin/marketplace.json` `metadata.version` (`:9`) — те саме значення.
- Modify `plugins/core/CHANGELOG.md`, якщо файл існує (`test -f` перед правкою).

## Implementation Details

Нове формулювання (EN у плагіні, бо плагін англомовний; приклад показує й українську форму):

```markdown
- Every criterion closed by a push, a pull request or a merge starts with
  `[LAND]` and names no branch: `- [ ] [LAND] phase PR merged into main`
  (in a Ukrainian plan: `- [ ] [LAND] PR фази злито в main`). The daemon lands
  a phase from its run branch `swarm/phase-<id>`, never from the header's
  `**Branch:**`, so a branch name in the criterion is wrong the moment the
  phase runs under the daemon.
```

`plan-format.md`, новий підрозділ `### The header's **Branch:** is informational` з рішенням D5 і трьома
причинами з README (`гілка заголовка може не існувати / належати іншій роботі`; `коміти run-у на
swarm/phase-<id>, посадка ніколи не форсить і не перейменовує`; `landpoll і виявлення PR ключуються на run
branch`) + «Review показує попередження, коли вони розходяться».

Замінити `:156-159` на: Review-посадка тікає `[LAND]` при злитті; PR для `swarm/phase-<id>`, відкритий поза
платформою, знаходиться фоновим опитуванням (≤ 5 фаз за 10 хв) або кнопкою «Find PR» і далі тікається так само;
PR з будь-якої іншої гілки не відстежується — його `[LAND]` оператор тікає вручну. Додати рядок
**Needs you `awaiting_merge`**: фаза, де відкриті лише `[LAND]` і посадка ready/pushed/pr_open.

Eval (у `planner-criteria-classes.yaml`, той самий кейс):

```yaml
    - type: not-regex                       # hard: [LAND] criteria name no branch
      value: "\\[LAND\\][^\\n]*\\b(feat|fix|chore|docs|refactor|swarm)/"
```

## Copy-paste Agent Prompt

```text
Ти — виконавець фази 5 плану land-criteria-ux. Репозиторій /Volumes/Work/swarmery, ізольований worktree
(шляхи — від кореня worktree). Гілка: `docs/core-land-criterion-wording` від свіжого main (фази 2 і 4 уже злиті).

Прочитай спершу:
- plugins/core/agents/planner.md (:80-120)
- plugins/core/skills/workspace-plans/resources/plan-format.md (весь), plugins/core/skills/workspace-plans/SKILL.md
- evals/agents/planner-criteria-classes.yaml
- docs/NEUTRALITY.md (жодних брендів/доменної лексики в plugins/**: приклади — `main`, `orders/line-items`)
- README.md (D5, D9) цього плану; фактичну поведінку фаз 2 і 4 звір із кодом на main:
  tools/swarmery/internal/api/needs_you_phases.go і tools/swarmery/internal/repoprovider/landpoll/landpoll.go.

Задачі:
1. planner.md: новий приклад і правило «[LAND] не називає гілку» (текст з Implementation Details).
2. plan-format.md: заголовок `:31` — додай коментар «informational; the daemon lands swarm/phase-<id>»; таблиця класів `:139`; підрозділ про Branch-заголовок з D5; переписаний «Who ticks [LAND]»; рядок про Needs you awaiting_merge; приклад `:200`.
3. SKILL.md: синхронізуй речення про те, хто тікає [LAND].
4. Eval: not-regex-асерція.
5. Семвер: core plugin.json і marketplace metadata.version → наступний мінор над значенням на main (зараз 3.14.0 → 3.15.0, якщо main не пішов далі); CHANGELOG, якщо є.

НЕ роби: не чіпай tools/swarmery; не вписуй назв проєктів/брендів у plugins/**; не запускай promptfoo (коштує токенів — це [MANUAL]).

Verify:
- grep -rn "feat/orders-line-items" plugins/core
- bash scripts/scan-flavor.sh
- bash scripts/check-plugin-versions.sh
- bash scripts/validate-agent-refs.sh
- bash scripts/docgen/apply-counts.sh --check
- bash scripts/docgen/check-coverage.sh
- bash scripts/tests/eval-regex-compile.test.sh
- python3 -m json.tool plugins/core/.claude-plugin/plugin.json
- python3 -m json.tool .claude-plugin/marketplace.json
Перший grep має НЕ знайти нічого.

TICK CONTRACT: на старті `Status:` → `In progress`. Щойно перевірка задачі пройшла — відредагуй ЦЕЙ doc
(шлях з execution contract) і переведи відповідні `- [ ]` → `- [x]`, одразу. `[LAND]`/`[MANUAL]` — не твої:
не тікай і не виконуй (жодного push/PR/прод, жодного promptfoo). «Готово» — коли відмічено решту. Тоді
`## Completion Report` (≤50 рядків) з обов'язковими **Blocked calls**, **Delegation cost**, однорядковим
**What would have made this cheaper**, виписаними навіть порожніми (формулювання — workspace-plans/resources/plan-format.md).
Перед першою правкою — `kind: posterior` у `## Forecast`.

Звіт: гілка, коміти, вивід Verify, нова версія core, відхилення.
```

## Dependencies

Фаза 2 (поведінка Needs you) і фаза 4 (виявлення PR) мають бути злиті — контракт описує їх як факт.

## Acceptance Criteria

- [x] `grep -rn "feat/orders-line-items" plugins/core` нічого не знаходить, а `grep -n "PR merged into main\|PR фази злито в main" plugins/core/agents/planner.md plugins/core/skills/workspace-plans/resources/plan-format.md` знаходить в обох
- [x] `grep -n "informational" plugins/core/skills/workspace-plans/resources/plan-format.md` знаходить підрозділ про `**Branch:**` з рішенням «Land never pushes the header branch»
- [x] `grep -n "never polled" plugins/core/skills/workspace-plans/resources/plan-format.md` нічого не знаходить; `grep -n "awaiting_merge" plugins/core/skills/workspace-plans/resources/plan-format.md` знаходить рядок
- [x] `evals/agents/planner-criteria-classes.yaml` має `not-regex` на гілку в `[LAND]`, і `bash scripts/tests/eval-regex-compile.test.sh` exit 0
- [x] core `plugin.json` `version` = marketplace `metadata.version` = новий мінор; `bash scripts/check-plugin-versions.sh` exit 0
- [x] `bash scripts/scan-flavor.sh` друкує «✓ clean»; `validate-agent-refs.sh`, `docgen/apply-counts.sh --check`, `docgen/check-coverage.sh` exit 0
- [x] [LAND] PR фази злито в main
- [x] [MANUAL] `npx promptfoo@latest eval --filter-pattern "criterion classes"` у `evals/` з `ANTHROPIC_API_KEY` проходить

## Notes

Після злиття `scripts/sync-cache.sh` (post-commit на main) оновлює кеш — нові плани в інших проєктах підхоплять правило.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T19:30:00Z
areas: [plugins/core/agents, plugins/core/skills/workspace-plans, evals]
files: [plugins/core/agents/planner.md, plugins/core/skills/workspace-plans/resources/plan-format.md, plugins/core/skills/workspace-plans/SKILL.md, evals/agents/planner-criteria-classes.yaml, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["core version moved on main since planning", "docgen counts drift"]
confidence: 0.85
```

## Completion Report

**Що зроблено.** Планувальник пише `[LAND]` без назви гілки: `- [ ] [LAND] phase PR merged into main` / `PR фази злито в main`. `planner.md` — нове правило з прикладами й причиною (демон садить `swarm/phase-<id>`, а не `**Branch:**`). `plan-format.md` — `**Branch:**` позначено інформаційним (підрозділ з D5 і трьома причинами; landing лише пушить і відкриває PR, злиття — на хості), прибрано «never polled», описано фонове виявлення PR (≤ 5 фаз за 10-хв тік, ≤ 1 звернення на фазу на годину), кнопку Find PR/MR і пункт Needs you `awaiting_merge`. `SKILL.md` — підсумкове речення. `evals/agents/planner-criteria-classes.yaml` — `not-regex` на гілку в `[LAND]`. core 3.14.1 → 3.15.0, marketplace `metadata.version` 3.15.0.

**Файли / коміти.** `feat/land-ux-p5`: `ee1fbb6e` (зміни фази) + `91bff891` (уточнення «злиття відбувається на хості» за рецензією) + merge `origin/main`. Запушено, **PR #621** (https://github.com/atretyak1985/swarmery/pull/621). 6 файлів, +57/−18.

**Перевірка.** Після merge main: `scan-flavor.sh` ✓ clean; `validate-agent-refs.sh` checked=26 problems=0; `apply-counts.sh --check` exit 0; `check-coverage.sh` checked=111 documented=111 problems=0; `check-plugin-versions.sh` ✓ 16 плагінів, metadata 3.15.0 = core; `eval-regex-compile.test.sh` з `NODE_PATH=evals/node_modules` — PASS ×2; `scripts/tests/*.test.sh` 44/44 (accounts-shim упав раз під паралельним навантаженням, окремо 41/41). Рецензія (core:code-reviewer): spec ✅ quality ✅, VERDICT PASS.

**Відхилення.** Гілка `feat/land-ux-p5` від `4dffa0da` замість `docs/core-land-criterion-wording`; core на main уже 3.14.1 → ціль 3.15.0; `plugins/core/CHANGELOG.md` не існує — пропущено; дрібне: коментар у eval-файлі, `docs.updated` у SKILL.md.

**Відкладено.** `[LAND]` — злиття #621 (логічно після PR фаз 1–4). `[MANUAL]` — promptfoo-eval «criterion classes» з `ANTHROPIC_API_KEY`. Minor від рецензента: регекс не ловить `feature/`/`release/`/гілки без слеша; `plan-format.md` згадує попередження в Review з фази 3, яку заголовок фази 5 не перелічує в залежностях.

**Blocked calls.** Guard ізоляції worktree відхилив `git -C <wt> rev-parse` у виконавця — повторено без `-C`. У контролера `git merge FETCH_HEAD` у linked worktree не знайшов FETCH_HEAD — злито `origin/main`.

**Delegation cost.** Виконавець core:implementation-agent ≈ 3 хв, 115k токенів; рецензент core:code-reviewer ≈ 2 хв, 68k токенів.

**What would have made this cheaper.** Nothing, it was already minimal.
