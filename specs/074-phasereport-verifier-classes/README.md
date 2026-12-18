# phasereport: класи верифікатора лише для inconclusive

**Started:** 2026-10-18 · **Status:** active

## Objective

`swarmery phase-report` (і `GET /api/phaseruns/report`) показує рядки «verifier on phases · class …», щоб пояснити, **чому верифікатор не дійшов висновку**. Зараз у ці класи потрапляють і `fail`/`error` рядки: `fail` id 27 (`phase:…`, 2026-10-1x) дав клас «- **Nothing new on the branch:** `git log 5b13144..HEAD` …», бо detail fail-вердикту не має префікса `<class>: `. Класи мають рахуватися лише з `status = 'inconclusive'`, де `internal/verify/service.go` штампує `<class>: <detail>`.

Знайдено під час перевірки SC-11 плану `2026-10-09-phaserun-outcomes-review`. План також є першим живим раном тиру M після PR #562 (SC-5 того плану): фаза 2 не має `**Model:**` і prior-прогнозу, тож роутер вибирає sonnet.

## Architecture decisions

| # | Decision | Grounding |
|---|---|---|
| D1 | Клас = лише `inconclusive`. `fail` і `error` лишаються в лічильниках за вердиктом (`verifier_phase_fail`, `verifier_phase_error`), але не в класах. | `tools/swarmery/internal/phasereport/report.go` `builder.verifier()`: умова `status != "pass" && status != "running"` |
| D2 | Ключі рядків (`verifier_class:<c>`) не змінюються — змінюється лише набір рядків. | `report.go` `b.add(Row{Key: "verifier_class:" + c, …})` |

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Діагноз: де класи збирають fail-рядки | `phase-1-diagnose.md` | — |
| 2 | Класи лише з inconclusive + тест | `phase-2-fix.md` | 1 |

Critical path: 1 → 2.

## Risks

- `report_test.go` фікстура очікує класи `tests`/`env`/`unspecified`; частина з них може походити від fail-рядків — тест треба оновити свідомо, а не підганяти.

## Definition of Done

- Класи у звіті походять лише з inconclusive-рядків; регресійний тест із fail-рядком, detail якого не має префікса, проходить.
- `go test ./internal/phasereport/...` і `make test` зелені; PR відкрито.
