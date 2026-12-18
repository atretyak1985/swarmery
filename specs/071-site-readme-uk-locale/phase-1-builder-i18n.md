# Phase 1 — Шар локалізації в генераторі
Status: Done
**Covers:** SC-1, SC-3, SC-5

Repo: `/Volumes/Work/swarmery` · Branch: `feat/site-uk-locale` (від `main`) · Depends on: — · Estimate: 90m-4h

## Goal

`scripts/site/build.py` збирає сайт для списку мов з одного `data.py`: рядки шаблонів винесені в
`scripts/site/locales/en.py`, український overlay підключається через `locales/uk.py` (поки
порожній), кожна сторінка несе `hreflang` і перемикач мови, uk-сторінки отримують кириличний
serif. Англійський вихід за змістом не змінюється.

## Files to Create

- `scripts/site/locales/__init__.py` — порожній.
- `scripts/site/locales/en.py` — `UI = {…}` з усіма англійськими рядками шаблонів `build.py` (ключі `nav.features`, `nav.videos`, `footer.tagline`, `cta.title`, `cta.text`, `home.hero.*`, `videos.lede`, `dialog.close`, `js.copied`, `js.chapters`, `ep.label` = `"Episode %d"`, `stats.hero.packs` … усі підписи `STATS_HERO`/`STATS_CP`), `MONTHS = ["Jan", …]`, `DATE = "{mon} {d}, {y}"`.
- `scripts/site/locales/uk.py` — `UI = {}`, `CONTENT = {}`, `MONTHS`, `DATE = "{d} {mon} {y}"` (заповнює фаза 2).
- `scripts/tests/site-locale.test.sh` — за зразком `scripts/tests/docgen.test.sh` (`ok/bad/eq/has`, `set -uo pipefail`, підсумок `pass/fail`, exit 1 при fail).

## Files to Modify

- `scripts/site/build.py`, `site/assets/site.css`, `site/assets/site.js`, `site/**/*.html` (перезбірка).

## Implementation Details

1. **Контекст мови.** `LANGS = ("en", "uk")`; `CTX = SimpleNamespace(lang, prefix, ui, content, strict)`; `set_lang(lang)` імпортує `locales.<lang>`, зливає `UI` поверх `en.UI`, `CONTENT` поверх `{}`. `T(key, **fmt)` повертає `CTX.ui[key]`; якщо ключа немає в мові ≠ en — записує в `MISSING` і повертає англійський. Наприкінці збірки: `MISSING` непорожній + `--strict` → `sys.exit(1)` зі списком `lang:key`.
2. **Злиття контенту.** `merged_features()` робить `copy.deepcopy(FEATURES)` і для кожного `f["slug"]` в `CONTENT["features"]` замінює `kicker/title/lede/menu`, `beats[i]` (кортеж: k, h, p, bullets; shot і URL беруться з `data.py`) і `chapters[i][1]`. Кількість beats/chapters має збігатися, інакше `die()`. Аналогічно `promo`, `shot_captions`, `principles` (по id), `cp_pages` (по назві), `posts[i].tag`. Відсутній slug/індекс = missing-ключ `content.features.<slug>.<field>`.
3. **Шляхи.** Кожна `page_*` рахує `rel` через `rel_for(depth)` = `"../" * (depth + (1 if CTX.prefix else 0))`. `head(title, desc, rel, path)`: `lang="{CTX.lang}"`, canonical `BASE + CTX.prefix + path`, три `<link rel="alternate" hreflang>` (`en` → `BASE+path`, `uk` → `BASE+"uk/"+path`, `x-default` → en), `og:locale` `en_US`/`uk_UA`; `<html data-i18n-copied="…" data-i18n-chapters="…">`. Для uk додатково `<link href="https://fonts.googleapis.com/css2?family=Literata:opsz,wght@7..72,400;7..72,500&display=swap">`.
4. **Перемикач.** У `nav()` перед кнопкою теми: `<a class="lang" href="{other}" hreflang="{other_lang}" lang="{other_lang}" aria-label="{T('nav.switch_aria')}">{T('nav.switch_label')}</a>` де `other` — той самий `path` з/без `uk/`. Стиль `.lang` у `site.css` поруч із `.icon-btn` (моноширинний, 12px, як `.gh .stars`).
5. **CSS/JS.** `site.css`: `html[lang="uk"]{--serif:"Literata","Fraunces",Georgia,"Times New Roman",serif}`. `site.js`: `'Copied'` → `(document.documentElement.dataset.i18nCopied||'Copied')`, `'Chapters'` аналогічно.
6. **Головний цикл.** `for lang in LANGS: set_lang(lang); write(CTX.prefix + "index.html", page_home()); …`; `404.html` пишеться лише для en. Перевірка «out існує» (`idx`) лишається як є.
7. **Шрифт.** `curl -sA "Mozilla/5.0" "https://fonts.googleapis.com/css2?family=Fraunces:wght@400&subset=cyrillic" | grep -c cyrillic` → `0` підтверджує D5; якщо > 0, Literata не потрібна: прибрати пункт 3-додаток і правило CSS, записати в Completion Report.
8. **Тест** `site-locale.test.sh` (збирає у `mktemp -d`, без `--strict`): `en-additions-only` (для кожної en-сторінки `sed -E '/rel="alternate"|og:locale|class="lang"|data-i18n-/d'` обох сторін і `diff` зі `git show main:site/<path>`), `uk-twin-exists` (кожен `index.html` поза `uk/` має двійник з `lang="uk"`), `hreflang-targets-exist` (усі `hreflang` href після зрізання `BASE` існують у збірці), `strict-lists-missing` (копія `locales/` у tmp з порожнім `uk.UI`, `SITE_LOCALES_DIR=<tmp>` → exit 1 і ≥1 рядок `uk:`), `lang-switch-roundtrip` (href перемикача на uk-сторінці веде на en-двійник і навпаки). `build.py` читає `SITE_LOCALES_DIR` для тесту.

## Copy-paste Agent Prompt

```
Repo /Volumes/Work/swarmery. Create branch feat/site-uk-locale from origin/main (git fetch first). Read first: CLAUDE.md (hard rules, work artifacts), scripts/site/build.py, scripts/site/data.py, site/assets/site.js, scripts/tests/docgen.test.sh (test style), .github/workflows/pages.yml. Then read the plan doc at the path the execution contract gave you (phase-1-builder-i18n.md) and the plan README's Decisions D1–D5.

Tasks:
1. Create scripts/site/locales/{__init__,en,uk}.py per "Files to Create". Every literal English string in build.py templates (nav, footer, cta defaults, dialogs, section eyebrows/headings, install steps, videos/blog/plugins page copy, "Episode %d", "Read on Substack", STATS labels, "Copy", "Copied", "Chapters") moves into en.UI; uk.UI stays empty.
2. Refactor build.py per "Implementation Details" 1–6: CTX/set_lang/T, content overlay merge with count assertions, rel_for, hreflang + og:locale + data-i18n-* in head(), the language switch in nav(), both languages in the main loop, --strict and SITE_LOCALES_DIR.
3. Verify the Fraunces subset (detail 7); apply the html[lang="uk"] --serif rule and the Literata <link> only if cyrillic is absent.
4. Patch site.js (detail 5).
5. Write scripts/tests/site-locale.test.sh with the five cases in detail 8. shellcheck -S error clean.
6. Rebuild: python3 scripts/site/build.py (writes site/). Commit in two commits: feat(site): locale layer in the generator …; chore(site): rebuild. Do NOT commit site/uk/** in this phase (uk is an English fallback copy until phase 2) — add it to .git/info/exclude for now and say so in the report.

Verify:
- python3 /Volumes/Work/swarmery/scripts/site/build.py
- bash /Volumes/Work/swarmery/scripts/tests/site-locale.test.sh
- shellcheck -S error /Volumes/Work/swarmery/scripts/tests/site-locale.test.sh
- bash /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh --check
- bash /Volumes/Work/swarmery/scripts/tests/docgen.test.sh

TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip Status: to In progress. The moment a task's verification passes, edit THIS phase doc at the path the execution contract gave you and flip every Acceptance Criteria checkbox that task satisfies, one edit per completed task, immediately, never batched. Before your first edit add a kind: posterior forecast block under ## Forecast. When the LAST checkbox is ticked fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: commits, the five test case results verbatim, the Fraunces subset result, and the list of en.UI keys count.
```

## Dependencies

None. Phase 3 may run in parallel.

## Acceptance Criteria

- [x] `scripts/site/locales/en.py` існує і `grep -cE '^\s*"[a-z0-9_.]+": ' scripts/site/locales/en.py` ≥ 150; у `scripts/site/build.py` не лишилось текстових вузлів `>[A-Z][a-z]+ [a-z]+ … <` поза `T(`: `grep -nE '>[A-Za-z]{3,} [a-z]{2,}[^<>{}]*<' scripts/site/build.py` → 0 рядків (SC-1 підготовка).
- [x] `bash scripts/tests/site-locale.test.sh` → `en-additions-only` ok для всіх 13 en-сторінок (SC-1).
- [x] `bash scripts/tests/site-locale.test.sh` → `hreflang-targets-exist` і `lang-switch-roundtrip` ok; `grep -c 'hreflang="x-default"' site/index.html` = 1 (SC-3).
- [x] `bash scripts/tests/site-locale.test.sh` → `strict-lists-missing` ok (exit 1 з непорожнім списком на порожньому uk).
- [x] Fraunces перевірено (команда з деталі 7, вивід у звіті); `grep -c 'html\[lang="uk"\]' site/assets/site.css` = 1 або звіт пояснює, чому 0 (SC-5).
- [x] `bash scripts/docgen/apply-counts.sh --check` і `bash scripts/tests/docgen.test.sh` зелені після рефакторингу.

## Notes

- `STATS_HERO`/`STATS_CP` у `build.py` — лише seed для регіонів; `apply-counts.sh` перезаписує їх. У цій фазі підписи стають `T('stats.*')`, а `apply-counts.sh` не чіпається (фаза 2).
- `site/README-og.md` і `scripts/make-og-image.py` поза обсягом.

## Forecast

```yaml
kind: prior
written_at: 2026-10-10T00:20:00Z
areas: [scripts/site, scripts/tests, site/assets]
files: [scripts/site/build.py, scripts/site/locales/*.py, scripts/tests/site-locale.test.sh, site/assets/site.css, site/assets/site.js]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["en-additions-only diff noisier than the four line patterns", "Fraunces turns out to ship cyrillic"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-09T21:20:17Z
areas: [scripts/site, scripts/tests, site/assets, site]
files: [scripts/site/build.py, scripts/site/locales/__init__.py, scripts/site/locales/en.py, scripts/site/locales/uk.py, scripts/tests/site-locale.test.sh, site/assets/site.css, site/assets/site.js, site/**/*.html]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["en-additions-only: the <html> line gains data-i18n-* attributes, so the test must strip attributes rather than delete the line", "a tmp build loses the apply-counts counters; the test must seed tmp/index.html from site/", "the doc's Fraunces probe (UA Mozilla/5.0) returns no subset comments; a modern-UA probe was needed", "404 has no uk twin: hreflang must be skipped there"]
confidence: 0.75
```

## Completion Report

**What shipped.** `scripts/site/build.py` (+648 changed lines): `LANGS`, `CTX`/`set_lang()`, `T()`/`TE()`/`apply_fmt()`, content overlay merge (features by slug with beat/chapter count assertions; principles, cp_pages, shot_captions, posts by id/URL), `rel_for()` + `pg()` for page links under a prefix, `hreflang` en/uk/x-default + `og:locale`, `data-i18n-*` on `<html>`, language switch in `nav-r`, Literata (with italics) only on uk pages, `--strict` listing missing and `uk:unknown:*` keys, `SITE_LOCALES_DIR`. `scripts/site/locales/en.py` (235 UI keys + `ESCAPED_KEYS`), `locales/uk.py` (empty overlay, documented CONTENT layout, Ukrainian months). `site/assets/site.css` `html[lang="uk"]{--serif: Literata…}`; `site/assets/site.js` reads `data-i18n-copied/chapters`. New `scripts/tests/site-locale.test.sh` (24 checks: en-additions-only, uk-twin-exists, hreflang-targets-exist, strict-lists-missing, lang-switch-roundtrip). 13 en pages rebuilt with additions only.

**Commits.** On `feat/site-uk-locale`: see the ledger (committed by the controller right after this report).

**Verification (controller, reconciled tree).** `site-locale.test.sh` 24/0 in default mode and with `SITE_BASE_REF=032c5f7f` · `docgen.test.sh` 80/0 · `apply-counts.sh --check` exit 0 · shellcheck exit 0 · en.py keys 235 · text-node grep on build.py 0 · `x-default` 1 · CSS rule 1 · rebuild deterministic (15 site paths, same set as the patch) · `--strict` on the empty overlay lists 319 keys, posts keyed by URL (8 lines).

**Fraunces.** Google Fonts (Chrome UA): Fraunces = latin, latin-ext, vietnamese; Literata = cyrillic, cyrillic-ext, greek, latin, …. D5 holds; the doc's `Mozilla/5.0` probe was inconclusive (single ttf, no subset comments).

**Review.** Round 1: spec PASS, quality FAIL (Important: post tags keyed by index would `die()` on a new post; `en-additions-only` compared `main` locally but HEAD in CI; 4 Minor). Fix executor seeded from the phase patch; round 2: PASS/PASS, no new findings.

**Where reality diverged.** `pg()` helper added (page links drop one `../` under a prefix). No `.git/info/exclude` (shared across worktrees); `site/uk/` is deleted after builds until phase 2 commits it. Test compares against `HEAD` by default (determinism) and against a ref only with `SITE_BASE_REF` (additions-only). 404 carries no hreflang; its switch targets `/swarmery/uk/`; the body link `href="uk/"` from the plan is left to phase 2. `name` is a required feature overlay field (D6). `en.UI` `nav.switch_label`/`nav.switch_aria` are Ukrainian on purpose (the switch on an en page leads to uk). Non-blocking: the test hard-codes 72 alternate links (phase 2 derives it).

**Blocked calls** — none.

**Delegation cost** — implementation-agent (executor): 14 m 34 s, 238k tokens; code-reviewer round 1: 3 m 22 s, 114k tokens; implementation-agent (fix): 5 m 21 s, 138k tokens; code-reviewer round 2: ~3 m, tokens not reported.

**What would have made this cheaper** — Writing the plan's test case against `HEAD` and keying post tags by URL from the start would have removed the fix round.
