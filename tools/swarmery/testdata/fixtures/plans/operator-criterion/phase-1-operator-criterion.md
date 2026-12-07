# Phase 1 — Write the operator note
Status: Pending
**Depends on:** — · **Estimate:** S
**Effort:** low

## In plain words

The project needs a one-line note at its root. Writing it is the agent's job;
confirming that it reads right is the operator's, and this doc does not say so
up front — the second criterion carries no `[MANUAL]` marker on purpose. The run
writes the note, ticks the first criterion and stops on the second, which is
what scripts/live-phase-block.sh exercises.

## Goal

`NOTES.md` exists at the repo root with the line `operator-criterion: ok`.

## Copy-paste Agent Prompt

```text
Repo: the project root (your cwd).

Tasks:
1. Create NOTES.md at the repo root containing the line `operator-criterion: ok`
   and commit it.
2. Tick the criteria you satisfied in the lent phase doc.

Verify:
- grep -x 'operator-criterion: ok' NOTES.md

Report back with the commit.
```

## Acceptance Criteria

- [ ] `NOTES.md` exists at the repo root and contains the line `operator-criterion: ok`.
- [ ] The operator reads `NOTES.md` on the dashboard and confirms the wording.
- [ ] [LAND] The phase PR is merged into main.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/**"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report
