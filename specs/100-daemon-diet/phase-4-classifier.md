# Phase 4 — Remove the shadow classifier
Status: Done
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-6
**Repo:** `swarmery` · **Depends on:** 3
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium

## In plain words

Класифікатор дав 18 353 відповіді, і жодна ні на що не вплинула, бо всі питання працювали лише для спостереження. Він вбудований у завершення фаз і планів, тому це найризикованіша фаза. Поведінка має лишитися рівно такою, якою вона є зараз без його відповіді.

## Goal

`internal/decide` is gone; a run that ends without finishing takes the deterministic path it takes today.

## Out of scope

- No change to stop decisions, continuations or the Inbox.
- `decisions`, `decision_evidence` and `decide_modes` keep their rows.

## Files

- Delete `tools/swarmery/internal/decide/`, `internal/lessons/cause.go`, `internal/api/decisions.go`, `cmd/swarmery/decide_cli.go`.
- Modify `internal/phaserun/service.go`, `internal/planrun/service.go`, `internal/api/retro_report.go`, `cmd/swarmery/main.go`, `internal/settings/`.
- Update `docs/guides/guide-decisions.md` and its Ukrainian copy.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in. Merge origin/main first (never rebase).
Read: CLAUDE.md, specs/100-daemon-diet/README.md, spec.md, research.md and this doc.
Do the Files section. Follow every compile error and every failing web test to its reader; remove the reader when it served only the removed function, and keep its other behaviour otherwise.
Verify from tools/swarmery: go vet ./... && go test ./... ; then in web/: npm run build && npm test.
From the repository root: bash scripts/docgen/apply-counts.sh (commit what it changes) and bash scripts/scan-flavor.sh.
Then tick the criteria below and fill the last section of this doc.
```

## Acceptance Criteria

- [x] Before the removal, tests pin what a phase run and a plan run do at each end state with a nil and with a shadow engine; the same tests pass after it.
- [x] A service that still sets `SWARMERY_DECIDE_*` starts and logs one line that names the variables.
- [x] `go test ./...` and web tests pass, and the total removed is at least 14,000 non-test lines (SC-2).

## Completion Report

The local classifier is gone from the daemon, the dashboard, the docs and the site; runs end exactly as before.

- **Removed:** `internal/decide`, `internal/lessons/cause.go`, `internal/api/decisions.go`, `swarmery decide eval`, the Advisor rules on session labels, the label chips on a session, every `SWARMERY_DECIDE_*` setting and the guide.
- **Proof that endings did not change:** before the removal the whole `phaserun` and `planrun` suites passed twice: with no engine, and with a shadow engine attached to every service that always answered "blocked" at 0.99. The same suites pass after it. The shadow harness was temporary and is not committed.
- **Notification:** only the classifier could send `run_needs_operator`, and only when it was allowed to act, so the event is gone. A saved event list that names it still works.
- **Old settings:** `SWARMERY_DECIDE_*` left in a service is named once in the log and ignored; `swarmery decide` says what happened to it.
- **Kept:** the tables `decisions`, `decision_evidence`, `decide_modes`, `session_labels` with their rows.
- **Left over:** nothing in the Learning and Needs you videos: both were redone without the removed parts, in English and Ukrainian. The Health video still shows an "Improve" button and a "triage running" note for a moment.
- **Size:** 17,912 lines of non-test Go removed over phases 1 to 4, 240 added (SC-2 asks for 14,000).
- **Checks:** `go vet` clean; Go tests pass apart from the three that need a non-root user and pass in CI; web type check, build, translations and 2,759 tests pass; the four repository gates are clean.
