# Phase 7 — System, Docs, Settings
Status: Done
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** 6 · **Estimate:** M
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

Останні три місця переходять у ту саму рамку, тому в застосунку більше не лишається повноекранних сторінок. Налаштування вигляду реально перемикають тему і щільність. Після цього етапу весь інтерфейс має одну форму.

## Goal

Реалізувати §9 для System, Docs, Settings.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Modify: web/src/pages/SystemShell.tsx, pages/SystemHub.tsx, pages/system/*, pages/system-hub/*, pages/agent-hub/*, pages/Docs.tsx, pages/Settings.tsx, pages/ProjectSettings.tsx, pages/settings/*, lib/theme.tsx, тести, локалі

## Implementation Details

Групи-акордеон у списку, деталь через `PageDetail`. System: агент = model · prompt vN · tools · permission tiers · перемикачі, лише наявні дані. Settings → Appearance: перемикач теми і compact; compact зберігається локально і міняє padding `ListRow`. Docs: наявні slug-и і `?lang=` працюють.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-7-system-docs-settings.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: System, Docs, Settings Appearance.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: 6.

## Acceptance Criteria

- [x] System, Docs, Settings у рамці з акордеоном
- [x] Тема й compact реально перемикаються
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
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["implementer turn cap", "fixture differs from design data"]
confidence: 0.55
```

## Completion Report

**Shipped:** System із дев'ятьма групами, Docs, Settings у рамці; тема, compact і motion працюють і зберігаються. Коміти `4496a7df`…`7dd0eaec`, злито в `8f6edc0a`.
**Verification:** light System 4.017 %, Docs 0.445 %, Settings 0.434 %; dark 3.223, 0.38, 0.403. System виправляється у фазі 8: розділ Overview згортається. 42 маршрути без помилок. tsc і тести зелені.
**Deviations:** додано групи Commands, Templates, Plugins, Mods, Insights і Palette, Language, This machine; `/agents` і `/system-hub` стали редиректами.
**Carried:** `/approvals/manage` ще на всю сторінку; `run once` не перевірено з активною дошкою.
**Blocked calls:** none
**Delegation cost:** один виконавець, один обрив мережі.
**What would have made this cheaper:** Nothing, it was already minimal.
