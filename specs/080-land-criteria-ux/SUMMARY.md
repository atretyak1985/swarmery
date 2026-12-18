# Land-criteria UX — підсумок

**Статус:** фази 1–5 злиті в main (#622 → `3ead5047`, #621 → `f0ff5e00`), демон встановлено `0.2.2-53-g3ead5047`, автоматичний гейт фази 6 — PASS. Живий [MANUAL]-прогін знайшов дефект SC-6, виправлення — на гілці `fix/awaiting-merge-doc-done` (`72673352`), ще не запушене.

## Що змінилося для оператора

- **Criteria:** під відкритим `[LAND]` — «Відкрити в Рев’ю →», «Push + open PR», посилання на відкритий PR або пояснення для фази без run-у.
- **Needs you:** новий пункт «Очікує злиття» (після фіксу — і для фаз з doc Status: Done).
- **Review:** примітка, коли `**Branch:**` у заголовку ≠ `swarm/phase-<id>`; кнопка «Find PR/MR».
- **landpoll:** сам знаходить PR/MR, відкритий поза дашбордом для run-гілки (≤ 5 фаз / 10 хв, ≤ 1 звернення на фазу на годину), злитий — тікає `[LAND]`; `landed_at` = час злиття.
- **Планувальник (core 3.15.0):** `[LAND] PR фази злито в main`, без назви гілки.

## Follow-ups

1. **[блокує SC-6] Злити PR #624 (`fix/awaiting-merge-doc-done`).** Фільтр `doc_status <> 'done'` ховав кожну реальну фазу «очікує злиття» (живий приклад: project-e `tutor-bot-contract` фаза 6, id 42340). Той самий коміт форматує `internal/api/handlers.go` (gofmt) — через нього `swarmery-ci` на main червоний після #620. Після злиття — `make install` і повторити [MANUAL] фази 6.
2. **Той самий фільтр у `manual_phase`** — виправлено в тому ж PR #624 за рішенням оператора.
3. **SC-13 текст 409.** У вебі «nothing found» рендерить `findMissSentence`; дослівний текст спеки «PR для <branch> не знайдено» не звірено на живому демоні.
4. **Busy-стан на рядок** (`LandCriterionAction.tsx`): дві відкриті `[LAND]` дають дві незалежні кнопки Push.
5. **Час у примітці Review** — «демон посадить X» у майбутньому часі показується й після злиття.
6. **Ручний Find з `not-authenticated`** пише `landing_error`, і банер авторизації тримається до наступної посадки.
7. **GitLab `merged_at`** не звірено з реальним виводом `glab`.
8. **Регекс eval** не ловить `feature/`, `release/` і гілки без слеша.
9. **[MANUAL] promptfoo** `npx promptfoo@latest eval --filter-pattern "criterion classes"` (потрібен `ANTHROPIC_API_KEY`).
10. **Notch** не показує «очікує злиття» (D4) — кандидат.
11. **`eval-regex-compile.test.sh`** у свіжому worktree без `evals/node_modules` друкує SKIP і exit 0 — нічого не доводить.

## Уроки прогону

- Фазові доки мали б перелічувати `web/src/mock/data.ts` разом із `types.ts` і справжні каталоги `.po`.
- `make build` робить `npm ci` — не запускати `npm test` паралельно в тому ж дереві.
- guard-pack блокує `cd`/`rm` за межами коренів проєкту — інтеграційні worktree тримати під `.claude/worktrees/`.
- Перевірка «doc done» у SQL була в самому плані (скопійована з `manual_phase`); рецензія й гейт за кодом її пропустили — знайшов лише живий прогін.
