# SUMMARY — Українська локалізація лендингу та README

Task-id: `2026-10-10-site-readme-uk-locale` · Branch: `feat/site-uk-locale` · PR: https://github.com/atretyak1985/swarmery/pull/517 (MERGED 2026-10-10 05:33Z; live /uk/ verified)

## Objective

Повна українська версія лендингу під `/uk/` і `README.uk.md`, без змін дашборду, відео та скриншотів; генератор отримує шар локалізації, англійський вихід лишається незмінним за змістом.

## What shipped per phase

| # | Phase | Status | What landed |
|---|-------|--------|-------------|
| 1 | Шар локалізації в генераторі | Done | `build.py` будує `LANGS` з одного `data.py`; `locales/en.py` (235 ключів, `ESCAPED_KEYS`), `locales/uk.py` overlay, `T()/TE()/apply_fmt()`, злиття контенту за slug/id/URL, `--strict`, hreflang en/uk/x-default + `og:locale`, перемикач мови, Literata для uk (Fraunces без кирилиці), `site-locale.test.sh`. Коміти ed43f3d7, e501fe29. |
| 2 | Український контент сайту | Done | `uk.py` 236 UI-ключів + 6 фіч/промо/28 підписів/6 принципів/9 сторінок/8 тегів; `site/uk/**` (12 сторінок); лічильники docgen українською; 404 → `/swarmery/uk/`; тести strict-build-clean, uk-no-english-leak, uk-asset-paths. Коміти 7e398b4c, 34e55c2a, 0e45d1e6, e26832f3. |
| 3 | README.uk.md | Done | Повний переклад (11/11 `##`, 11/11 `###`, 26/26 fences), перемикач мови в обох README, `apply-counts.sh` з таблицею пакетів для `README.uk.md`, `readme-uk-parity.test.sh`. Коміти 7324804b, 92b5c9f5. |
| 4 | Quality gate, вичитка, PR | Done | Rebase на 98b7c1b2, усі гейти зелені, браузерний прохід 72 комбінації + інтерактив, фінальне рев'ю гілки READY, PR #517 відкритий. Лишилось оператору: вичитка (SC-9) і злиття + перевірка живого `/uk/`. |

## Verification results

- `scan-flavor.sh` ✓ clean · `apply-counts.sh --check` 0 · `check-coverage.sh` 111/111 · `validate-agent-refs.sh` 26/0 · 34 test suites 0 failed · shellcheck -S error 0 · `build.py --strict` 0 з чистим деревом.
- Браузер: 12 × 3 × 2 без переповнень і помилок консолі; модалка, лайтбокс, кліпи, копіювання працюють на `/uk/`.
- Рев'ю: кожна фаза пройшла незалежний рев'ю з одним раундом виправлень (фаза 1: пости за URL, тест проти HEAD; фаза 2: інверсія в заголовку шести правил, «скіли» в лічильнику; фаза 3: інверсія «позичає у worktree»); фінальне рев'ю гілки READY.
- CI на PR #517: validate, agent-evals, secret-scan, CodeQL (actions/go/js/python) pass; CodeQL swift pending на момент запису.

## Spec coverage

SC-1…SC-10 ticked (SC-9: оператор написав «вичитав» 2026-10-10).

## Follow-ups

1. Оператор: вичитати `site/uk/` (у браузері з PR-гілки або локально через `python3 -m http.server --directory site`) і `README.uk.md`; правки в `scripts/site/locales/uk.py` / `README.uk.md`, потім `python3 scripts/site/build.py --strict` + `bash scripts/docgen/apply-counts.sh`; тикнути SC-9 і критерій у `phase-4-quality-gate.md`.
2. Злити PR #517; після деплою Pages: `curl -sI https://atretyak1985.github.io/swarmery/uk/` → 200, перемикач мови в обидва боки; тикнути останній критерій фази 4 і закрити фазу.
3. Прибрати інтеграційний worktree `/Volumes/Work/swarmery/.claude/worktrees/wt-site-uk-locale` після злиття.
4. Дрібна розбіжність термінів для вичитки: «перевіряльник» лише в README; «перевірка нейтральності» (README) vs «Сканування нейтральності» (сайт).
5. Поза обсягом, за бажанням: субтитри `.vtt` для епізодів; локалізація дашборду (окремий план, ~1100 рядків у 211 tsx без i18n-шару).
