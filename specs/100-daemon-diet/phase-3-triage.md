# Phase 3 — Remove the nightly triage, keep friction mutes
Status: Not started
**Covers:** SC-1, SC-2, SC-3, SC-5, SC-6
**Repo:** `swarmery` · **Depends on:** 2
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** medium

## In plain words

Нічний тріаж викликав модель, щоб оцінювати відповіді класифікатора: 3 360 вердиктів із 3 361. Коштував $75,65 за 60 днів. Фаза прибирає його, але зберігає приглушення тертя, бо це дія оператора, а не тріаж.

## Goal

`internal/triage`, its API, command and page parts are gone; muting and unmuting a friction group works as before.

## Out of scope

- `friction_mutes` keeps its rows and its behaviour.
- `triage_*` tables keep their rows.

## Files

- Move `tools/swarmery/internal/triage/mutes.go` and its test to a new `tools/swarmery/internal/frictionmute/`.
- Delete the rest of `tools/swarmery/internal/triage/`, `internal/api/triage*.go`, `cmd/swarmery/triage_cli.go`; modify `friction_triage.go`, `routes.go`, `server.go`, `main.go`.
- Remove the triage parts of `tools/swarmery/web/src/`.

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

- [ ] A muted friction group stays muted after the update, and unmute works (test on `frictionmute` and on the API).
- [ ] The daemon starts no `triage` run, and a routine that calls `swarmery triage` ends with a message that the command was removed.
- [ ] Go and web tests pass.

## Completion Report
