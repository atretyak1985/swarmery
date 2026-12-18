# Phase 3 — README.uk.md
Status: Done
**Covers:** SC-7, SC-6

Repo: `/Volumes/Work/swarmery` · Branch: `feat/site-uk-locale` · Depends on: — (паралельно з 1 і 2) · Estimate: 90m-4h

## Goal

Повний український переклад `README.md` як `README.uk.md`, з перемикачем мови під заголовком в
обох файлах, із тим самим генерованим блоком `generated:packs`, який `scripts/docgen/apply-counts.sh`
оновлює і перевіряє так само, як в англійському README.

## Files to Create

- `README.uk.md`.

## Files to Modify

- `README.md` — один рядок під `### Run your Claude Code agents like a fleet…` усередині `<div align="center">`: `**English** · [Українська](README.uk.md)`.
- `scripts/docgen/apply-counts.sh` — `packsTable(L)` приймає підписи (`header: "| Плагін | Що всередині |"`, `coreRow` українською з тими самими числами); `targets` додає `{ rel: 'README.uk.md', regions: [['generated:packs', packsTable(UK)]] }`. Якщо фаза 2 ще не змерджила свій словник `UK`, додати лише ключі README у той самий об'єкт: ключі не перетинаються.
- `scripts/tests/site-locale.test.sh` — кейс `readme-uk-parity`.

## Implementation Details

1. **Структура.** `README.uk.md` повторює `README.md` розділ у розділ (`## Quick start` → `## Швидкий старт`, `## What it does` → `## Що він робить`, `## Why` → `## Навіщо`, `## Set up a project` → `## Налаштування проєкту`, `## How the loop closes` → `## Як замикається цикл`, `## The plugin marketplace` → `## Маркетплейс плагінів`, `## Configuration` → `## Конфігурація`, `## Scope and limits` → `## Межі та обмеження`, `## Working on swarmery itself` → `## Робота над самим swarmery`, `## Follow the build` → `## Слідкувати за розробкою`, `## License` → `## Ліцензія`). Кількість `## ` і `### ` заголовків збігається.
2. **Що не перекладається.** Блоки коду, команди, шляхи, назви прапорців і env-змінних, бейджі (лише `alt`), URL. Назви сторінок дашборду за D6. Коментарі всередині bash-блоків перекладаються (`# listens on :7777` → `# слухає :7777`).
3. **Посилання.** Відносні посилання (`docs/TOUR.md`, `#set-up-a-project`) лишаються; якорі на українські заголовки оновлюються під GitHub-slug (`#налаштування-проєкту`). Посилання на сайт ведуть на `/uk/` там, де сторінка існує (головна, features/*, videos, plugins, install), інакше на англійську.
4. **Генерований блок.** Між `<!-- BEGIN generated:packs -->` і `<!-- END generated:packs -->` вставити вміст, згенерований скриптом (запустити `apply-counts.sh` після правки, потім `--check`). Описи пакетів англійські (D7); речення над таблицею пояснює це одним рядком.
5. **Глосарій** із `plan/README.md` обов'язковий. Переклад — жива проза для українського розробника, не калька: речення коротші за англійські, без «ви можете».
6. **Тест** `readme-uk-parity`: `grep -c '^## ' README.md` = те саме для `README.uk.md`; те саме для `^### `; кількість fenced-блоків (`^\`\`\``) однакова; обидва файли містять обидва маркери `generated:packs`; рядок перемикача мови присутній в обох.

## Copy-paste Agent Prompt

```
Repo /Volumes/Work/swarmery. Work on branch feat/site-uk-locale if it exists, otherwise create it from origin/main (git fetch first); this phase touches only README.md, README.uk.md, scripts/docgen/apply-counts.sh and scripts/tests/site-locale.test.sh, so it merges cleanly with phases 1–2. Read first: plan README Decisions D6–D8 and the Glossary (mandatory), README.md in full, scripts/docgen/apply-counts.sh (packsTable and targets), scripts/tests/docgen.test.sh (test style). Then read this phase doc at the path the execution contract gave you.

Tasks:
1. Write README.uk.md per Implementation Details 1–5. Translate section by section; keep every code block byte-identical except bash comments.
2. Add the language switch line to README.md (exact text in "Files to Modify").
3. apply-counts.sh: packsTable(L) with Ukrainian header/core row, the README.uk.md target; run bash scripts/docgen/apply-counts.sh, then --check.
4. Add test case readme-uk-parity to scripts/tests/site-locale.test.sh (create the file with the docgen.test.sh harness if phase 1 has not landed yet; phase 1 will merge its cases in).
5. Commit: docs(readme): Ukrainian README with docgen-managed pack table.

Verify:
- bash /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh --check
- bash /Volumes/Work/swarmery/scripts/tests/site-locale.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/docgen.test.sh
- shellcheck -S error /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh

TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip Status: to In progress. The moment a task's verification passes, edit THIS phase doc at the path the execution contract gave you and flip every Acceptance Criteria checkbox that task satisfies, one edit per completed task, immediately, never batched. Before your first edit add a kind: posterior forecast block under ## Forecast. When the LAST checkbox is ticked fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: the commit, heading counts for both READMEs, apply-counts --check output, and every glossary term you added.
```

## Dependencies

None hard. Shares `apply-counts.sh` and the test file with phases 1–2: keep edits additive (new keys, new target, new case) so the merge is trivial.

## Acceptance Criteria

- [x] `README.uk.md` існує; `grep -c '^## ' README.md` = `grep -c '^## ' README.uk.md`; те саме для `^### ` і для `^\`\`\`` (SC-7).
- [x] `grep -c 'README.uk.md' README.md` = 1 і `grep -c '](README.md)' README.uk.md` = 1: перемикач мови в обох (SC-7).
- [x] `bash scripts/docgen/apply-counts.sh --check` чистий для `README.uk.md`; `grep -c '| Плагін | Що всередині |' README.uk.md` = 1 (SC-6, README).
- [x] `bash scripts/tests/site-locale.test.sh` → `readme-uk-parity` ok; `bash scripts/tests/docgen.test.sh` зелений.
- [x] `bash scripts/scan-flavor.sh` → `✓ clean` (README поза `plugins/**`, але гейт запускається, бо входить у PR-шаблон).

## Notes

- `README.md` містить `<!-- BEGIN generated:packs -->` на рядку ~220; українська таблиця має ті самі 14 рядків пакетів, бо дані спільні.
- Відео в README (`docs/screenshots/hero-loop.gif`) лишається; підпис під ним перекладається.

## Forecast

```yaml
kind: prior
written_at: 2026-10-10T00:20:00Z
areas: [README, scripts/docgen, scripts/tests]
files: [README.uk.md, README.md, scripts/docgen/apply-counts.sh, scripts/tests/site-locale.test.sh]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["apply-counts.sh edit collides with phase 2's edit of the same function", "GitHub anchor slugs for Cyrillic headings differ from the guess"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-09T21:18:18Z
areas: [README, scripts/docgen, scripts/tests]
files: [README.uk.md, README.md, scripts/docgen/apply-counts.sh, scripts/tests/readme-uk-parity.test.sh]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["the controller's /uk/ allow-list omits /uk/features/ (index) while D3 implies it exists", "packsTable(L) refactor must keep README.md byte-identical; --check before adding the uk target is the guard", "GitHub slug for Cyrillic headings with an em dash needs care; only two anchors are linked, both dash-free"]
confidence: 0.8
```

## Completion Report

**What shipped.** `README.uk.md` (436 lines): full Ukrainian translation of `README.md`, same 11 `##` / 11 `###` headings, 26 fences, code blocks byte-identical except bash comments, Cyrillic anchors under GitHub's slug rule, website links on `/uk/` where the page will exist. `README.md`: one language-switch line. `scripts/docgen/apply-counts.sh`: `LABELS = {en, uk}`, `packsTable(L)`, `ukPlural()`, new `README.uk.md` target; English output byte-identical. New `scripts/tests/readme-uk-parity.test.sh` (15 cases, CI picks it up via the glob).

**Commits.** None yet: the tree sits dirty on the integration worktree `feat/site-uk-locale` (base 032c5f7f); the controller commits after phase 1 integrates (ASK-gated).

**Verification (run by the controller on the reconciled tree).** `apply-counts.sh --check` exit 0 · `readme-uk-parity.test.sh` 15 passed, 0 failed · `docgen.test.sh` 80 passed · `scan-flavor.sh` ✓ clean · shellcheck -S error exit 0 · heading/fence counts 11/11, 11/11, 26/26.

**Review.** Round 1: spec PASS, quality FAIL (1 Critical: «позичає у worktree» inverted "lent into"; 7 Minor: calques, a plan/тарифний план ambiguity, test could pass silently if node failed, slug code stripped underscores). Controller applied all fixes; round 2: spec PASS, quality PASS, no new findings.

**Where reality diverged.** Parity checks live in their own `scripts/tests/readme-uk-parity.test.sh` instead of `site-locale.test.sh` (controller's instruction, to avoid a merge conflict with phase 1). Two Features links were moved to `/uk/features/` after the executor flagged the allow-list gap. Glossary grew by 19 terms (диспетчер, шим, автопогодження, оверлей, дрейф, кандидат в уроки, агент-сортувальник, простір імен, правило просування, демон, дашборд, дифф, скіл, …) — carried into phase 2.

**Deferred.** Cyrillic anchors verified with a local re-implementation of GitHub's slug rule, not on GitHub; phase 4 checks them on the pushed branch.

**Blocked calls** — none.

**Delegation cost** — implementation-agent (phase 3 executor): 7 m 17 s, 158k tokens; code-reviewer round 1: 2 m 58 s, 98k tokens; code-reviewer round 2: 35 s, 58k tokens.

**What would have made this cheaper** — Listing `/uk/features/` in the dispatch allow-list and asking the executor to self-check for meaning inversions against the English before hand-back would have removed one fix round.
