# Phase 3 — Needs you і Inbox
Status: Done
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** 1 · **Estimate:** L
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

Рішення збираються в один шаблон: що сталося, факти, варіанти списком і одна кнопка, що повторює вибір. Needs you тримає все блокуюче, а Inbox лише неблокуюче, тому оператор одразу бачить, що справді чекає на нього. Рівні дозволу відрізняються формою, а не лише кольором.

## Goal

Реалізувати §7 і §8.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Modify: web/src/pages/NeedsYou.tsx, lib/needsYou.ts, pages/inbox/*, pages/Approvals.tsx лише за потреби, їхні тести, локалі

## Implementation Details

Needs you: групи Decide here (permission, question, guard stop) і Open & tick by hand (manual checks), деталь — `DecisionCard` за §7 для всіх десяти типів `NeedsYouItem`. Approvals і запитання переїжджають з Inbox у Needs you, вкладка `?tab=approvals` редиректить сюди. Рівні: перевір за API, що справді є (destructive, write, question, always allow); елемент без даних не вигадуємо.
Inbox: групи за типом, деталь за §8, картки if you accept / if you dismiss, `e`/`x`, порожній стан `All reviewed.` Банер TriageBanner прибрано з Inbox (§11), бекенд і хуки триажу не видаляємо, бейдж `agent: accept` у рядку. Виправ заодно lint-помилку в `pages/inbox/InboxDetail.tsx:202`.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-3-needs-you-inbox.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: Needs you (permission, question, guard stop) і Inbox.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: 1.

## Acceptance Criteria

- [x] Кожен тип `NeedsYouItem` рендериться в `DecisionCard`
- [x] Варіанти — radiogroup, головна кнопка повторює вибране
- [x] Inbox не містить блокуючих елементів
- [x] Усі дії колишніх карток лишаються доступними
- [x] `e`/`x` виконують головну й другорядну дію
- [x] `npx tsc --noEmit` зелений, `npm test` без нових падінь

## Risks

- Blast radius: етап міняє спільні екрани дашборду; споживачі перевіряються `rg` перед зміною експорту.
- Пороговий diff 0.5 % може бути недосяжним через інші дані у фікстурі.

## Notes

Фаза редагує тести, бо змінює розмітку, яку вони закріплюють.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-30T15:00:00Z
areas: [tools/swarmery/web/src]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["implementer turn cap", "fixture differs from design data"]
confidence: 0.55
```

## Completion Report

**Shipped:** Needs you із групами Decide here і Open & tick by hand, усі десять типів у `DecisionCard`; Inbox лише неблокуючий (сповіщення за D-15), редиректи `/approvals`. Коміти `c74775a2`…`f8b50598`.
**Verification:** light permission 0.702 %, question 0.499 %, guard 0.231 %, inbox 0.986 %; dark 0.651, 0.358, 0.210, 0.663. Геометрія збігається, різниця від тексту без джерела даних (D-14). tsc зелений, `npm test` 1455/1455.
**Deviations:** таби замінено групами, `s` прибрано, `reply` тепер надсилає повідомлення, баннер триажу прибрано.
**Carried:** `SessionGate.tsx:204` веде на загальну чергу; Plans і Knowledge сірі в режимі All projects; `Plans.affordances.test.tsx:317`.
**Blocked calls:** 1 хибна відмова guard-pack.
**Delegation cost:** один виконавець, один запуск.
**What would have made this cheaper:** Nothing, it was already minimal.
