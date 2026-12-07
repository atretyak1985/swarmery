# operator-criterion — a phase that stops on the operator's criterion

## In plain words

A one-phase plan whose phase mixes the agent's work with a step only the
operator can take, without marking that step `[MANUAL]`. Its run writes the
note, then stops with a `criterion-impossible` decision. The live check
(`tools/swarmery/scripts/live-phase-block.sh`) proves the operator settles that
stop in place: «Передати мені ці пункти» in one click, then «Запушити й
відкрити PR» in one click, without leaving the plan page.

## Objective

`NOTES.md` exists at the project root; the operator has confirmed its wording;
the phase branch is pushed with a change request open.

## Architecture decisions

- Runs only on a scratch dev daemon (`live-phase-block.sh`): its own `HOME`,
  store, workspace, projects root and port — never the operator's daemon.
- The executor is `stub-claude.sh`, not the model: it does the phase's work,
  ticks the first criterion and ends with a `kind: stop` block naming the
  second. No model is called, so the check costs nothing and ends the same way
  every time.
- `origin` reads as a github.com URL (the daemon picks its GitHub provider)
  while `remote.origin.pushurl` points at a local bare repo; `stub-gh.sh`
  answers the `gh` calls the provider makes.

## Phases

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Write the operator note | `phase-1-operator-criterion.md` | — |

Critical path: 1.

## Risks

- The stub mirrors Claude Code's transcript shape only as far as the daemon
  reads it (one user turn, one assistant turn with `stop_reason`); a transcript
  format change in the ingest can make the run settle without its stop.

## Definition of Done

- [ ] Phase 1 settles blocked with a `criterion-impossible` decision offering
  `hand-over` and `split-off`.
- [ ] Hand-over marks the second criterion `[MANUAL]` and the phase offers push-pr.
- [ ] Push-pr pushes the run branch to the bare remote and records an open PR.
