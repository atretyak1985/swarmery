# Data model — Swarmery як десктопний застосунок

Застосунок не має бази даних. Його модель — це стан у пам'яті ядра (`tools/desktop/core`), один файл налаштувань і дані, які він читає з демона. Усі сутності нижче живуть у `core/` і не залежать від Tauri.

## Entities

### DaemonTarget — де живе демон

| Поле | Тип | Опис |
|---|---|---|
| `kind` | `local` \| `wsl` | `local` на macOS, `wsl` на Windows |
| `distro` | рядок, лише для `wsl` | назва дистрибутива WSL2 |
| `port` | 1…65535 | з `SWARMERY_PORT`, типово 7777 |
| `origin` | рядок | завжди `http://127.0.0.1:<port>` |
| `bin` | шлях | `~/.swarmery/bin/swarmery` у домашньому каталозі цілі |

`DaemonTarget` визначає, як запускати команди демона: напряму або через `wsl.exe -d <distro>`. HTTP-запити завжди йдуть на `origin`.

### DaemonProbe — що відповів демон

| Поле | Тип | Джерело |
|---|---|---|
| `installed` | bool | чи існує `bin` |
| `reachable` | bool | чи відповів `GET /api/health` за 3 с |
| `version` | рядок | `version` з `/api/health`, лише для показу |
| `build` | рядок | `build` з `/api/health`, лише для показу |
| `bridge` | ціле, 0 якщо поля немає | `desktopBridge` з `/api/health` |

Сумісний демон: `bridge >= 1`.

### AppState — стан застосунку

Один активний стан; `ui/` показує екран для кожного, крім `Dashboard`.

| Стан | Коли | Що бачить оператор |
|---|---|---|
| `Starting` | запуск, повторна перевірка | індикатор |
| `WslMissing` | Windows, `wsl.exe` немає або WSL2 не встановлено | пояснення і кроки встановлення WSL2 |
| `DistroChoice` | Windows, дистрибутивів із демоном не один | список дистрибутивів |
| `DaemonMissing` | `installed = false` | дія «встановити» |
| `Installing` | триває встановлення | перебіг: вивід сценарію і реєстрації сервісу |
| `InstallFailed` | встановлення не вдалося | причина і наступний крок |
| `DaemonDown` | `installed = true`, `reachable = false` | причина, команда перевірки, «спробувати знову» |
| `DaemonOutdated` | `reachable = true`, `bridge < 1` | `version`, `build`, кроки оновлення демона |
| `Unlocking` | беремо адресу з квитком | індикатор |
| `Dashboard` | вікно показує SPA | дашборд |
| `Quitting` | вихід; на Windows із попередженням | попередження про зупинку фонової роботи |

`InstallFailed.cause`: `rate_limited` (GitHub API обмежив запити), `network`, `checksum`, `no_systemd` (Windows, у дистрибутиві немає користувацького systemd), `service` (реєстрація сервісу повернула помилку), `timeout` (демон не відповів після встановлення).

### UnlockUrl — адреса з квитком

Рядок, надрукований `swarmery open --print`. Приймається лише якщо починається з `DaemonTarget.origin` і має фрагмент `swarmery-unlock=`. Живе тільки в пам'яті до переходу вікна; не логується, не зберігається, не передається через міст.

### NeedsYouSnapshot і TrayState

`NeedsYouSnapshot` — результат одного опитування: `kinds: [рядок]` (поле `kind` кожного запису `items`) або `unreachable`.

| Поле `TrayState` | Тип | Правило |
|---|---|---|
| `count` | ціле ≥ 0 | довжина `items` |
| `urgent` | bool | серед `kinds` є `approval` або `question` |
| `daemon` | `up` \| `down` | `down` після двох поспіль невдалих опитувань |
| `update` | версія або порожньо | з `UpdateInfo` |

Іконка: `down` має пріоритет над рештою; інакше основа `urgent` або звичайна, поверх неї число (1…9, далі `9+`; нуль не малюється).

### UpdateInfo

| Поле | Тип | Опис |
|---|---|---|
| `latest` | semver | найновіший тег `desktop-v*` |
| `url` | рядок | сторінка цього релізу на GitHub |
| `checkedAt` | час | коли перевіряли |

Підказка показується, якщо `latest` більша за версію застосунку. Помилка перевірки нічого не показує.

### Settings — файл налаштувань

Формат — `contracts/settings-file.md`. Поля: `locale`, `wslDistro`, `lastUpdateCheck`.

### Locale

`en` або `uk`. Правило: якщо в `Settings.locale` є значення — воно; інакше мова системи, якщо вона українська, то `uk`, у решті випадків `en`. `Settings.locale` записується, коли дашборд повідомляє мову через міст.

### BridgeMessage

Повідомлення між сторінкою і оболонкою — `contracts/desktop-bridge.md`.

## Relations

- `AppState` обчислюється з `DaemonTarget` і `DaemonProbe`; на Windows `DaemonTarget.distro` береться з `Settings.wslDistro` або з пошуку.
- `TrayState` обчислюється з `NeedsYouSnapshot` і `UpdateInfo`; опитування йде в будь-якому стані, де `DaemonTarget` відомий.
- `Locale` залежить від `Settings` і мови системи; від неї залежать тексти `ui/`, меню трею і підказка про оновлення.
- `UnlockUrl` існує лише в переходах `Unlocking → Dashboard` і `Dashboard → Dashboard` (повторне розблокування).

## State transitions

```
Starting ──(Windows, немає WSL2)────────────────► WslMissing ──«перевірити знову»──► Starting
Starting ──(Windows, дистрибутив не визначено)──► DistroChoice ──вибір──► Starting
Starting ──(installed = false)──────────────────► DaemonMissing ──«встановити»──► Installing
Installing ──успіх──► Starting
Installing ──помилка──► InstallFailed ──«спробувати знову»──► Installing
Starting ──(installed, не відповідає)───────────► DaemonDown ──«спробувати знову»──► Starting
Starting ──(відповідає, bridge < 1)─────────────► DaemonOutdated ──«перевірити знову»──► Starting
Starting ──(відповідає, bridge ≥ 1)─────────────► Unlocking
Unlocking ──адресу отримано──► Dashboard
Unlocking ──команда не вдалася──► DaemonDown
Dashboard ──сигнал dashboard_locked──► Dashboard   (нова адреса, перехід фрагментом)
Dashboard ──три невдалі розблокування за 60 с──► DaemonDown
будь-який ──«вийти»──► Quitting
```

Правила:

- `Installing` досяжний лише з `DaemonMissing`. З жодного стану, де `installed = true`, встановлення не запускається.
- Одночасно виконується не більше однієї спроби розблокування; сигнали `dashboard_locked`, що надійшли під час неї, зливаються в одну наступну.
- Закриття вікна не змінює `AppState`: вікно ховається, застосунок лишається в треї.
- На Windows дочірній процес, що тримає дистрибутив живим, стартує, щойно відомий `DaemonTarget.distro`, і завершується лише в `Quitting`.
- Зміна `Settings.wslDistro` з меню трею повертає в `Starting` і перезапускає процес утримання для нового дистрибутива.
