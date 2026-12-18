# Phase 2 — Український контент сайту
Status: Done
**Covers:** SC-2, SC-4, SC-6, SC-10

Repo: `/Volumes/Work/swarmery` · Branch: `feat/site-uk-locale` · Depends on: 1 · Estimate: 90m-4h

## Goal

`scripts/site/locales/uk.py` заповнений повністю: усі `UI`-ключі і весь контент із `data.py`
(6 фіч × kicker/title/lede/menu/3 beats/розділи, промо, 29 підписів до скриншотів, 6 принципів,
9 сторінок центру керування, теги постів). `python3 scripts/site/build.py --strict` збирає
`site/uk/**` без жодного fallback, лічильники docgen мають українські підписи, і згенерований
`site/uk/` закомічений.

## Files to Create

- `site/uk/**/*.html` — згенерований вихід (13 сторінок: головна, features/, 6 фіч, videos/, blog/, plugins/, install/).

## Files to Modify

- `scripts/site/locales/uk.py` — `UI`, `CONTENT`, `MONTHS = ["січня", …, "грудня"]`, `DATE = "{d} {mon} {y}"`.
- `scripts/site/build.py` — `404.html` отримує рядок `<p class="muted"><a href="uk/">Українська версія</a></p>`; лede сторінки videos для uk містить примітку про англійське озвучення (ключ `videos.voice_note`, порожній рядок в `en`).
- `scripts/docgen/apply-counts.sh` — `tile()` і `heroStats()/controlPlaneStats()` приймають словник `L`; `targets` додає `{ rel: 'site/uk/index.html', regions: [...], labels: UK }` де `UK = { packs: 'пакетів плагінів', agents: 'агентів', skills: 'скілів', cp: 'локальний центр керування', go: 'Go-пакетів', routes: 'REST-маршрутів', port: 'порт дашборду', iface: 'єдиний інтерфейс, який він слухає' }`.
- `scripts/tests/site-locale.test.sh` — два нові кейси: `strict-build-clean` (`python3 build.py <tmp> --strict` → exit 0) і `uk-no-english-leak`.
- `site/**/*.html` (en) — перезбірка після змін у шаблонах.

## Implementation Details

1. **Переклад UI.** Пройти `locales/en.py` ключ за ключем. Глосарій і типографіка з `plan/README.md` обов'язкові: апостроф `’`, лапки `«»`, тире `—`. Кнопки коротко: `Get started` → `Почати`, `Star on GitHub` → `Зірка на GitHub`, `Read on Substack →` → `Читати на Substack →`, `Copied` → `Скопійовано`, `Chapters` → `Розділи`, `Episode %d` → `Епізод %d`, `nav.switch_label` для uk = `EN`, для en = `UK`.
2. **Переклад контенту.** `CONTENT["features"][slug]` для всіх шести slug із `data.py` (`planning, inbox, health, sessions, learning, knowledge`), кожен із `kicker, title (з тим самим <em>…</em>), lede, menu, beats: [(k, h, p, [b1, b2, b3])] × 3, chapters: [c1 … cN]` у тому ж порядку і кількості, що в `data.py`. Назви сторінок дашборду за D6 лишаються англійськими; у `lede` сторінки фічі на першій згадці — українське пояснення в дужках.
3. **Дати.** `post_card()` для uk форматує `7 жовтня 2026`; `MONTHS` у родовому відмінку.
4. **Блог.** Заголовки постів (`POSTS[i][1]`) і підзаголовки лишаються англійськими (D6); `tag` перекладається через `CONTENT["posts"] = {i: tag}`; еyebrow і лede сторінки blog українські, з реченням, що статті англійською.
5. **Відео.** `videos.voice_note` для uk: `Озвучення епізодів англійською.` Розділи (chapters) перекладені, бо вони лише навігація в модалці.
6. **docgen.** Після правки `apply-counts.sh` запустити `bash scripts/docgen/apply-counts.sh` (без `--check`), щоб регіони в `site/uk/index.html` отримали реальні числа, і лише тоді `--check`.
7. **Leak-евристика** (`uk-no-english-leak`): для кожної uk-сторінки `sed` вирізає `<pre>…</pre>`, `<code>…</code>`, `<kbd>`, атрибути; з текстових вузлів друкує послідовності ≥ 4 ASCII-слів поспіль, яких немає в allowlist (`Claude Code`, `Swarmery`, `GitHub`, `Substack`, `Serena`, `Graphify`, `TrailMap`, `Ledgerly API`, `PolyForm Noncommercial`, `Apache-2.0`, `Anthropic`, `Go`, `React`, `SQLite`, назви сторінок дашборду, заголовки `POSTS`). Allowlist живе в шапці тесту; критерій — 0 рядків.
8. **Перевірка шляхів для SC-10.** Кейс `uk-asset-paths` у тому ж тесті: кожен `src`, `data-src`, `data-play`, `data-zoom`, `poster`, `href` на `assets/`/`video/`/`favicon.svg` зі сторінок `site/uk/**` після розв'язання відносно файлу існує у збірці або (для `video/`) у `docs/video/`.
9. **Збірка і коміт.** `python3 scripts/site/build.py --strict`; прибрати `site/uk` з `.git/info/exclude`; коміти `feat(site): Ukrainian locale content …` і `chore(site): rebuild en+uk`.

## Copy-paste Agent Prompt

```
Repo /Volumes/Work/swarmery, branch feat/site-uk-locale (phase 1 landed there; git log must show "locale layer in the generator"). Read first: plan README Decisions D1–D7 and the Glossary (mandatory), scripts/site/locales/en.py (every key you must translate), scripts/site/data.py (every content field), scripts/site/build.py (merge rules and count assertions), scripts/docgen/apply-counts.sh, scripts/tests/site-locale.test.sh. Then read this phase doc at the path the execution contract gave you.

Tasks:
1. Fill scripts/site/locales/uk.py: UI for every en key, CONTENT for all six features (same beat/chapter counts), promo, shot_captions (all 29), principles (6), cp_pages (9), post tags, MONTHS/DATE. Follow the glossary and typography rules exactly. Ukrainian must read as native copy, not word-for-word; keep sentences short.
2. build.py: the 404 link line and videos.voice_note (details in "Files to Modify").
3. apply-counts.sh: labels per target, add the site/uk/index.html target; run it, then --check.
4. Add test cases strict-build-clean, uk-no-english-leak, uk-asset-paths (details 7–8).
5. Rebuild with --strict, un-exclude site/uk, commit as in detail 9.

Verify:
- python3 /Volumes/Work/swarmery/scripts/site/build.py --strict
- bash /Volumes/Work/swarmery/scripts/tests/site-locale.test.sh
- bash /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh --check
- shellcheck -S error /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh /Volumes/Work/swarmery/scripts/tests/site-locale.test.sh
- bash /Volumes/Work/swarmery/scripts/tests/docgen.test.sh

TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip Status: to In progress. The moment a task's verification passes, edit THIS phase doc at the path the execution contract gave you and flip every Acceptance Criteria checkbox that task satisfies, one edit per completed task, immediately, never batched. Before your first edit add a kind: posterior forecast block under ## Forecast. When the LAST checkbox is ticked fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: commits, test output verbatim, the apply-counts --check output, and any glossary term you had to add (with the Ukrainian you chose).
```

## Dependencies

Phase 1 (locale layer, test harness).

## Acceptance Criteria

- [x] `python3 scripts/site/build.py --strict` → exit 0, вивід без `missing` (SC-4).
- [x] `find site/uk -name index.html | wc -l` = 12 (404 лишається лише англійський, тому двійників 12, не 13) і `grep -L 'lang="uk"' $(find site/uk -name '*.html')` порожній; `grep -c '>Українська версія</a></p>' site/404.html` = 1 (посилання абсолютне `/swarmery/uk/`, бо Pages віддає 404 на будь-якій глибині) (SC-2).
- [x] `bash scripts/tests/site-locale.test.sh` → `uk-no-english-leak` ok (0 рядків) і `uk-asset-paths` ok (SC-10, статична частина; браузерна частина у фазі 4).
- [x] `bash scripts/docgen/apply-counts.sh --check` чистий, `grep -c 'пакетів плагінів' site/uk/index.html` = 1 (SC-6, сайт).
- [x] `git status --porcelain site/` порожній після свіжої збірки `python3 scripts/site/build.py --strict` (детермінізм, SC-2).

## Notes

- Обсяг перекладу: ~190 UI-ключів + ~230 контентних рядків. Робити по файлу `data.py` зверху вниз, щоб не загубити beat.
- Не перекладати `data-url`-підписи до кліпів (`127.0.0.1:7777/plans/new`) і команди на сторінці install.

## Forecast

```yaml
kind: prior
written_at: 2026-10-10T00:20:00Z
areas: [scripts/site/locales, scripts/docgen, site/uk]
files: [scripts/site/locales/uk.py, scripts/docgen/apply-counts.sh, scripts/tests/site-locale.test.sh, site/uk/**]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["leak heuristic needs a longer allowlist than planned", "beat/chapter count drift in data.py during the phase"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-10T08:00:00Z
areas: [scripts/site/locales, scripts/site, scripts/docgen, scripts/tests, site/uk]
files: [scripts/site/locales/uk.py, scripts/site/locales/en.py, scripts/site/build.py, scripts/docgen/apply-counts.sh, scripts/tests/site-locale.test.sh, site/uk/**, site/404.html]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["'explore'/'feature.shots.title' get a lowercased feature name, awkward in Ukrainian", "videos.voice_note reported unknown until the mechanics leg lands", "data.py has 28 captions, not 29", "404 href=\"uk/\" is relative on a page Pages serves at any depth, so it needs an absolute path", "leak heuristic false positives beyond the allowlist", "keep_counters keeps a fallback-built uk region verbatim, so the first translated build needs apply-counts.sh"]
confidence: 0.75
```

## Completion Report

**What shipped.** `scripts/site/locales/uk.py` (564 lines): 236 UI keys, six features (18 beats, 79 chapters), promo, 28 captions, 6 principles, 9 control-plane pages, 8 post tags; `python3 scripts/site/build.py --strict` exits 0. `site/uk/**` (12 pages) committed; `site/404.html` links to the Ukrainian home. `scripts/docgen/apply-counts.sh`: per-language stat labels, `site/uk/index.html` target, all targets checked and every splice computed before any write. `scripts/tests/site-locale.test.sh`: `strict-build-clean`, `uk-no-english-leak` (python scanner with allowlist from data.py and marketplace.json), `uk-asset-paths` (incl. srcset, data-clip), derived twin count, 404 link counted as an allowed addition. `en.py` gains `videos.voice_note`.

**Commits.** a4e3537d feat(site) uk content · 405d3954 chore(site) site/uk build · 5ad91ada test(site) 404 addition · d8a34d9c fix(site) review fixes.

**Verification (controller).** `--strict` exit 0 · `site-locale.test.sh` 28/0 default and 28/0 with `SITE_BASE_REF=032c5f7f` · `apply-counts.sh --check` exit 0 · `docgen.test.sh` 80/0 · `readme-uk-parity` 15/0 · shellcheck exit 0 · rebuild deterministic (clean tree) · 12 uk pages all `lang="uk"` · «пакетів плагінів» ×1 · 404 line ×1. Browser (Playwright, local http.server): 72 page×width×theme combinations, 0 overflow, Literata on every h1, switch hrefs correct.

**Review.** Round 1, two reviewers: translation spec PASS / quality FAIL (Critical: «кожне перевіряє інструмент» read as the inverse of "each enforced by"; Important: «Інструменти, які викликають агенти»; 9 Minor calques); mechanics spec PASS / quality FAIL (Important: «навичок» counter vs «скіли» everywhere; 4 Minor). Controller applied every fix; round 2 PASS/PASS, no new findings.

**Where reality diverged.** Two executors instead of one (translation vs mechanics, disjoint files). 404 link is absolute `/swarmery/uk/`. 12 uk pages, not 13 (404 is en-only). Leak allowlist also covers post subtitles and marketplace.json pack descriptions (rendered English by design); series titles after "Part N: "; one-letter words extend but do not count. Term decision: skill → скіл everywhere (plan glossary updated). The stale `STATS_*_SEED` numbers mean the first uk build needs `apply-counts.sh` before `--check`.

**Deferred.** README.uk.md still says «стає кандидатом в уроки» and «храповик нейтральності» (phase 3 wording) — aligned in phase 4.

**Blocked calls** — translation executor: a heredoc write and `git -C` refused by the worktree guard (used the Write tool and plain git). Controller: one stale `index.lock` in the integration worktree (removed after confirming no git process).

**Delegation cost** — implementation-agent 2a (translation): 11 m 14 s, 219k tokens; implementation-agent 2b (mechanics): 9 m 14 s, 155k tokens; code-reviewer (translation): 3 m 14 s, 123k tokens; code-reviewer (mechanics): 2 m 46 s, 81k tokens; code-reviewer (re-review): 1 m 0 s, 63k tokens.

**What would have made this cheaper** — Fixing the skill term and the 404 path in the plan before dispatch would have removed the only Important findings.
