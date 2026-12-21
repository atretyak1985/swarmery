# Summary — Swarmery як десктопний застосунок для macOS і Windows

**Виконано:** 2026-12-20, усі дев'ять фаз в одній гілці (`claude/project-thread-golic2`), один PR. Фазові документи написано в тому ж PR: план прийшов без стадії `phases`.

## Що тепер є

- **`tools/desktop/`** — оболонка на Tauri 2. `core/` містить усю логіку без графічних залежностей і 67 тестів. `src-tauri/` прив'язує її до вікна, трею, сповіщень і діалогів. `ui/` — власні екрани застосунку, `strings/` — англійська й українська.
- **Вікно** відкриває дашборд демона вже розблокованим через `swarmery open --print`. Воно лишається лише на походженні `http://127.0.0.1:<port>`: інші сайти йдуть у системний браузер, решта схем відхиляється. Нативні команди відповідають лише цьому походженню. Замкнена сесія розблоковується сама, зміною фрагмента, без банера і без перезавантаження.
- **Перший запуск**: автомат станів і по екрану на кожен стан (демон відсутній, встановлення, помилка з причиною, не відповідає, застарий, немає WSL2, вибір дистрибутива). Встановлення в один клік бере вшиту копію `scripts/install.sh`, потім виконує `swarmery install` і чекає `/api/health`. Встановлений демон застосунок не замінює ніколи.
- **Трей**: число записів «Потребує вас» (опитування раз на 5 с), бурштинова іконка для погоджень і питань, сіре кільце, коли демон недоступний, і підказка про новий `desktop-v*`.
- **Міст у дашборді**: `web/src/lib/desktopBridge.ts` — єдиний файл, що знає про оболонку. Через нього йдуть сповіщення, `dashboard_locked`, мова і перехід за кліком. `/api/health` віддає `desktopBridge: 1`.
- **Windows**: демон живе у WSL2. Розбір `wsl.exe -l -v` у UTF-16 і UTF-8, вибір дистрибутива за D-12, утримання дистрибутива живим, перевірка systemd перед реєстрацією сервісу, попередження під час виходу.
- **`scripts/install.sh`** бере найновіший `swarmery-v*` зі списку релізів, а не «latest» репозиторію. У Git Bash на Windows він веде на застосунок.
- **CI і реліз**: `desktop-ci.yml` (macOS і Windows: тести, clippy, збірка) і `desktop-release.yml` за тегом `desktop-v*` (універсальний dmg, NSIS-інсталятор, `SHA256SUMS`, `--latest=false`).
- **Документація**: `tools/desktop/README.md`, абзац у кореневому README, виняток і команди в CLAUDE.md, набір `desktop` у `tdd.suites`.

## Перевірки

| Що | Результат |
|---|---|
| `cargo test --manifest-path core/Cargo.toml` | 67 тестів, 0 падінь |
| `cargo clippy --workspace --all-targets -- -D warnings` | чисто |
| `cargo check … --target x86_64-pc-windows-gnu` | чисто |
| `cargo build --workspace`, `npx tauri build --no-bundle` (Linux) | збирається |
| `tools/swarmery/web`: `npm test`, `npm run lint`, `tsc --noEmit` | 2834 тести зелені, lint і tsc чисті |
| `go test ./internal/api/...` | ok |
| `make test` (Go, увесь модуль) | падіння лише відомі для root-контейнера (phaserun, accountprune, ingest, cmd); два флейки під навантаженням (`TestTermResizeControl`, `TestCloseReapsForegroundJobOnRealPTY`) окремо проходять |
| `scripts/tests/install-release-pick.test.sh` | 7/7; на старому `install.sh` 0/7 |
| `swarmery plan-check --constitution` | OK |
| `scripts/scan-flavor.sh` | ✓ clean |

Критерії spec, доведені автоматично й позначені: SC-7, SC-8, SC-10, SC-13, SC-30.

## Що лишається за оператором

- **[MANUAL] частина A `quickstart.md` на Mac**: SC-1…SC-6, SC-9, SC-11, SC-12, SC-14…SC-22. Логіку кожного з них покривають тести, але поведінку справжнього вікна, трею і сповіщень видно лише на машині.
- **[MANUAL] частина B на Windows 11 з WSL2**: SC-23…SC-29, SC-31…SC-33. Першим іде **B1.1**: чи відповідає демон з Windows за `127.0.0.1` у режимі NAT. Якщо відповідає лише `localhost`, потрібне рішення оператора (ризик «Адреса на Windows»).
- **[LAND]**: злиття PR і зелений `desktop-ci.yml` на обох ОС.
- **Тег `desktop-v0.1.0`** ставить оператор.

## Відхилення і знахідки

- **SC-19, друга половина.** Сповіщення про погодження, вирішене деінде, на macOS і Windows не зникає: `tauri-plugin-notification` (під ним notify-rust) не вміє зняти показане сповіщення на цих ОС, на Linux уміє. Сторінка надсилає `close_notification`, оболонка викликає `remove_active`. Для нативного зняття (UNUserNotificationCenter / ToastNotificationHistory) потрібна окрема фаза.
- **AD-4.** Можливість для дашборду додається під час роботи, саме для `http://127.0.0.1:<port>/*`, а не статичним `capabilities/dashboard.json`, бо порт береться з `SWARMERY_PORT`.
- **CRLF.** Windows-checkout перетворив би `install.sh` на CRLF, і вшитий сценарій зламався б у `bash -s`. Тому додано `.gitattributes` (`*.sh eol=lf`), тест ядра і крок CI.
- **Колізія номера 097** з `specs/097-needs-you-redesign/` не розв'язана, як і написано в Constitution check README.
