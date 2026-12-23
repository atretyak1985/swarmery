# Research — what the daemon does that nobody uses

Source: the daemon's database and logs on the operator's machine, read only, 24 October to 23 December 2026; the code at `debb5b9`.

| Function | What happened in 60 days | Go lines without tests | Decision |
|---|---|---|---|
| `internal/decide` | 18,353 answers, none acted on: every question is in shadow mode, in all of its history too | 3,569 | remove |
| `internal/triage` and its API | 62 runs, 3,361 verdicts of which 3,360 grade the classifier; no new verdict accepted by the operator; $75.65 | 2,435 + about 2,100 | remove |
| `internal/improve`, `internal/probe` and their API | no new proposal since 7 October; 3 accepted in all history; 0 trial runs ever | 4,610 + about 650 | remove |
| `internal/retroanalysis` and its API | 7 analyses, the last on 14 September | 591 + 270 | remove |
| `internal/evals`, `internal/replyextract` | `eval_*` and `reply_extracts` are empty | 624 | remove |
| `internal/lessons` | used 3,485 times; 13 of 130 effects could be measured: 5 helped, 4 hurt, 4 neutral | 4,969 | keep, measure |
| Watchdog | 289 commands stopped, 164 of them for memory | — | keep |
| Review and verification | 72 of 338 and 67 of 455 failed | — | keep |
| Recommendations | 49 of 238 accepted | — | keep |

## What the code adds to the data

- `internal/triage/mutes.go` stores the friction mutes (19 rows) that `internal/api/friction_triage.go` applies to the friction list. Only triage creates them, there is no route for the operator, and every one has expired: they go with triage.
- `internal/phaserun/service.go` and `internal/planrun/service.go` ask the classifier what to do when a run ends without finishing (D1). In shadow mode the answer is recorded and the deterministic path is taken. Removal must leave exactly that path.
- `internal/lessons/cause.go` asks the classifier why a run diverged from its forecast. In shadow mode nothing is stored.
- `internal/probe` is not the project configuration probe (`internal/api/project_config_probe.go`), which stays.

## What the data cannot show

The daemon keeps no request log, so "no trace in the database" does not prove that a page is never opened. This is why pages wait for the counter.
