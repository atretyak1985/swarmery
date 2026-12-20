# Requirements checklist — Swarmery як десктопний застосунок для macOS і Windows

Самоперевірка `spec.md`. Позначено лише ті перевірки, які справді виконано; під кожною — як саме.

- [x] spec.md holds no implementation detail
  - Пошук у `spec.md` назв фреймворку, мов, рушіїв вебперегляду, шляхів до файлів, адрес API і механізмів браузера (`Tauri`, `Rust`, `cargo`, `WKWebView`, `WebView2`, `localStorage`, `hashchange`, `/api/`, `tools/`, розширення `.ts`/`.go`) не дав жодного збігу. Названо лише те, що бачить користувач: WSL2, link-токен, сторінка релізу, команда `swarmery open` у розділі Non-goals.
- [x] every FR-n is testable
  - Прочитано всі 28 вимог: кожна описує спостережувану поведінку або наявність артефакту, і кожну названо щонайменше в одному SC (звірено перелік посилань FR-1…FR-28 у розділі Acceptance criteria).
- [x] every SC-n is measurable and names its FR-n
  - Усі 34 рядки SC збігаються з шаблоном `- [ ] **SC-n** — … (FR-n[, FR-m])` (перевірено регулярним виразом, 34 з 34). Кожен критерій має перевірюваний результат: стан екрана, число, час до 5 секунд або запис у чеклісті.
- [x] every user story is testable on its own
  - Вісім історій, у кожної є рядок `**Independent test:**` (8 з 8), і жоден тест не вимагає, щоб інша історія вже була виконана, крім наявності самого застосунку.
- [x] no NEEDS CLARIFICATION marker is left
  - Пошук `NEEDS CLARIFICATION` у `spec.md` і `research.md` не дав збігів.
