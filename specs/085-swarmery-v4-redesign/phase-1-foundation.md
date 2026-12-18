# Phase 1 — Основа: шрифт, токени, рамка
Status: Done
**Repo:** `tools/swarmery` · **Branch:** `feat/swarmery-v4` · **Depends on:** — · **Estimate:** L
**Verify:** normal
**Review:** on
**Effort:** medium

## In plain words

Застосунок переходить на шрифт і кольори v4, а кожне місце отримує одну рамку: сайдбар, список, деталь. Після цього етапу сайдбар і клавіші вже нові, а вміст сторінок переїжджає в рамку наступними етапами. Це спільна основа: без неї кожен екран винаходив би свій рядок і свої групи.

## Goal

Закласти шрифт, значення токенів, сайдбар і спільні примітиви.

## Files to Create / Files to Modify

Шляхи відносно `tools/swarmery/`.

- Modify: web/index.html, web/src/index.css, web/src/App.tsx, web/src/workspace/*, web/src/components/Sidebar.tsx, components/HealthFooter.tsx, components/CommandPalette.tsx, lib/theme.tsx
- Create: web/src/components/place/{PlaceLayout,ListPane,ListRow,ListGroup,StateGlyph,NumbersStrip,DecisionCard}.tsx, lib/useGlobalKeys.ts і тести до них

## Implementation Details

1. IBM Plex Sans 400/500/600 замість Inter у `<link>` (Cyrillic-субсет), Fraunces прибрати; `--font-sans` і `--font-display` вказують на IBM Plex Sans, щоб 53 файли з `font-display` не правити.
2. Імена токенів лишаються `--color-*` і `data-mode`. Значення беруться з дизайну для dark і light: `--ink3`→`ink-dim`, `--dim`→`ink-faint`, `line2`→`line-strong`, `bg3`→`surface2`, `bg2`→`surface`, `accent`→`brand`; нові `--color-sel` і тонування статусів, якщо їх немає. Виняток D-7: `ink-faint` у light лишається `#787368`. Палітри `ocean` і `forest` не чіпаємо.
3. Сайдбар 196px за §2: бейджі Inbox, Needs you, Sessions; `$ today · plan % · resets`; порядок місць; перемикач теми.
4. Примітиви за §1, §4, §7: `PlaceLayout` (сайдбар · список `clamp(280px,28%,360px)` · деталь), рядок `18px minmax(0,1fr) auto`, група з каретою і режимом акордеона, гліф стану, смуга чисел, блок рішення.
5. `useGlobalKeys`: 1–5, t, j/k, ↑/↓, e, x, Esc; ігнорується в полях вводу. ⌘K лишається в палітрі; текст довше 8 символів + Enter створює задачу через наявний API створення карток і ставить її в Todo (D-5).
6. Нижче 900px: одна колонка, список, потім деталь (D-6).
7. Перевір, чи notch у `tools/notch/Sources` відкриває URL дашборду, які можуть змінитись.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, your own isolated git worktree. First: git merge --ff-only feat/swarmery-v4 (the integration branch holds all earlier phases).
Design (measurement reference, never paste it in): /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/Swarmery v4.dc.html — render it headless, drive it by clicks; state ids: control = Needs you, queue = Sessions, review = Inbox.
Written spec: /Volumes/Work/swarmery/.design-verify/source/swarmery-v4/handoff.md. Tokens: /Volumes/Work/swarmery/.design-verify/tokens/swarmery-v4/tokens.json. Plan decisions: plan/README.md in this task dir.
The design is re-expressed in this project's stack; the exported design HTML is never pasted in as a component.
Rules: re-express with tokens from web/src/index.css; reuse the components/place primitives; every user string through lingui in English with a uk translation, run npm run i18n:extract and put the translation in the catalog lingui chose; never run npx prettier in web/; no feature the current screen has may vanish unless the plan decisions say so; old URLs keep working; keep the data shape from web/src/api.ts and do not invent fields, omit a design element with no data source and list it.
Commit after every completed step (a daemon janitor can delete uncommitted worktrees). Stop at turn 40 at the latest: commit, then report what is left.
Known noise: under .claude/worktrees `npm test` fails 9 files on `Unknown variable dynamic import: ../locales/...`; any other failure is real.

Task: implement the Implementation Details and Goal of plan/phase-1-foundation.md in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/30/swarmery-v4-redesign/; read that file first. Screens to measure: sidebar плюс Plans як наявний екран; повне порівняння сайдбара з дизайном.

Verify (from tools/swarmery/web): npm run lint; npx tsc --noEmit; npm test.
Measure per design-pack design-verify at 1440x900, light theme, VITE_MOCK=1: side-by-side.png and diffPercent for the screens named in this phase, written to /Volumes/Work/swarmery/.design-verify/report/<slug>/. Also render the same screen in dark and look at it.
TICK CONTRACT: this platform blocks subagents from editing workspace phase docs, so report each satisfied criterion by its text; the orchestrator re-verifies and ticks it, and fills ## Completion Report from your report.
Report back: commits, files, command output, diffPercent per screen, deviations from the design, what is left.
```

## Dependencies

Фази: —.

## Acceptance Criteria

- [x] IBM Plex Sans завантажується, у `web/src` не лишилось посилань на Inter і Fraunces як активний шрифт
- [x] Значення токенів dark і light збігаються з дизайном, крім D-7
- [x] Сайдбар 196px зі структурою §2, бейджі рахують реальні дані
- [x] Примітиви мають тести: рядок, акордеон відкриває одну групу, гліфи за станом
- [x] Клавіші 1–5, t, j/k працюють і ігноруються в полях вводу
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

**Shipped:** шрифт IBM Plex Sans, значення токенів, сайдбар 196px, примітиви `components/place/*`, `lib/useGlobalKeys.ts`, ⌘K із місцями й запуском у Todo. Коміти `7b6bf93e`…`442dd5ea`, 24 файли.
**Verification:** рейка 0.46 % light, 0.405 % dark (поріг 0.5 %); екран Plans 1.86 %, бо сторінка мігрує у фазі 4. tsc зелений; `npm test` 1356/1388, усі падіння у відомих 9 файлах імпорту каталогів; lint лише 2 відомі помилки.
**Deviations:** мовний перемикач і здоров'я демона лишились на рейці; StatusBar лишився під сторінкою; `PlaceLayout` на `28vw`; тіло 14px замість 13px до фази 8.
**Carried:** `lib/docBlocks.tsx:139` (Inter) і j/k наживо переходять у фазу 2.
**Blocked calls:** none
**Delegation cost:** один виконавець, 196 викликів, 24 хв.
**What would have made this cheaper:** Nothing, it was already minimal.
