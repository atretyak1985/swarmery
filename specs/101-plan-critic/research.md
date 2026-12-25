# Research

## The probe (2026-12-24)

Five plans already in the repository (001, 097-needs-you, 098, 099, 097-desktop-app) were read by five fresh sessions, one run each. Each had the plan without its phase docs, the code as it was, and the brief below. Defects known from later history were written down before the runs.

| Measure | Result |
|---|---|
| Points | 25 |
| Confirmed against the code | 19 |
| Found false | 0 |
| Judgement, or not fully checked | 6 |
| Of 15 defects recorded beforehand, named | 3 |
| Cost per plan | 152–198k tokens, 1–1.5 minutes |

One of its points was a live hole: an agent could discard a leftover worktree through an operator-only action. PR #1148 fixes it.

Limits: one run per plan, graded by the session that wrote the brief, on Opus 5.6. Dollars were not measured.

What follows: the critic finds real problems and misses most of what surfaces later. It is a second reader, not a gate.

## The brief that was used

It asked for the weakest point always, up to four more only if worth changing the plan for, evidence as file and line, the cost of leaving it, the change, a confidence, a "Not checked" part, and at most 500 words. Phase 1 starts from it.

## What the code gives already

- The wizard's stop: `onStageTurn` in `tools/swarmery/internal/planning/gates.go` moves a stage to `awaiting_review` with a compare-and-set. It is the one place where "this stage was just written" is known once.
- A read-only spawn: `verify.RunSpec` with `AllowedTools` runs in the `dontAsk` mode, where a tool outside the list is refused at once (`internal/verify/runner.go`).
- A session outside the resource pool: `Service.runGrant` in `internal/planning/service.go` shows the unpooled grant with its listing.
- The way back: `ReturnStage(projectID, remark)` and the review page's remark box.
- Pending sessions by uuid: `internal/api/session_pending.go` maps table and column to a kind, so a link to the critic's session works before its transcript is read.

## Alternatives not taken

- **Ask the planner to criticise itself.** It keeps the reasons it argued from; the probe's premise is the opposite.
- **Only a button.** It costs nothing until pressed, but the operator has to remember it, and the usefulness count would measure memory. The switch gives the same result.
- **A critic after the phases.** It would see more, but a changed decision then rewrites every phase doc.
