# Proportional quality gates — SUMMARY

## Objective

Make how hard the daemon checks a phase's work proportional to its risk. Projects get
a `quality.level` (off | standard | strict | auto), each phase doc can raise its own
level with a `**Quality:**` header row, and a project with no `quality` block behaves
exactly as it did before (the no-change promise, SC-1).

## Shipped, per phase

Phase → PR mapping comes from `git log --first-parent origin/main`. The phase 10 run
had only its own phase doc in the worktree, so the phase numbers marked *(inferred)*
were matched from PR titles and commit subjects, not from the plan README.

| Phase | What shipped | PR |
|---|---|---|
| 1 | Quality level resolution (`internal/quality`), `**Quality:**` header row stored, level stamped at run start, the core `quality` project setting (auto for new projects), and the no-change baseline `TestNoChange` | #884 |
| 2 | Anti-gaming `hollow` check in the test-first runner, plus remedy text | #887 |
| 3 | Frozen acceptance criteria at phase-doc copy-back (`criteria_tampered` run event) | #885 |
| 4 | `spec` finding class: a bad doc goes to the operator, not into a fix loop | #889 |
| 5 | Planning-time lints `criterion_vague` and `out_of_scope_missing`, with `## Out of scope` handed to the executor | #888 |
| 6 | Planner proposes the quality level (one cheap question, only on a risk signal); the operator can raise a failing phase to strict | #899 |
| 7 | SC ↔ test traceability: `SC-n` tags in red-commit tests, verified/partial/none per criterion on the Spec tab | #904 |
| 8 | Strict test-writer stage before the executor (wired in, restart-healed, e2e-tested) | #911 (stage), #914 (wiring) |
| 9 | Quality in the dashboard: source chip, Quality tab, gates banner, restored-criterion marks, Needs-you entries | #927 |
| 12 *(inferred)* | **Decisions not in the doc** report field + the reviewer's `implicit_decisions` key | #909 |
| 13 | Pre-existing test churn: weakened old tests fail, changed old tests need a reason | #916 |
| 14/15 *(inferred)* | Attempt history on relaunch (`## Attempts`, archive ref); copy-back merges during a run with a doc-conflict decision; Settings → Daemon settings docs | #906, #911, #907 |
| 16 | A missing test-first verdict is never a dead end (sweep + **Check test-first**) | #917 |
| 10 | Docs (`plan-format.md`, `SKILL.md`, the Plans guide en + uk), core 3.43.0, extended no-change baseline `TestNoChangeExtended` | this run |

## Verification (phase 10, on top of origin/main 83a01a7c)

- `go test ./internal/quality/ -run TestNoChange` passes: `TestNoChange` (phase 1 golden) and `TestNoChangeExtended` (planner prompt, effective level across every size band, the level-gated lints, SC trace and test-writer gating, all for a project with no `quality` block).
- `make build`, `make test` (tools/swarmery), web `npm test`, `scan-flavor.sh`, `apply-counts.sh --check`, `check-coverage.sh`, `validate-agent-refs.sh` and `check-plugin-requirements.sh`: see the phase 10 Completion Report for each output.
- Open finding: phase 16 (#917, commit 44a871ca) edited one reason string in phase 1's `testdata/nochange/golden_test.go` (the `tddNeverChecked` gate message). That change is to the TDD gate's wording, which every project sees, not to quality behaviour. But it breaks the plan's "no phase 1 golden changes after phase 1" rule, so phase 10's first criterion stays unticked until the operator decides.

## Follow-ups (Next waves)

The plan README's `## Next waves` was not available to the phase 10 run, so it is not copied here. Known open items:

- [MANUAL] Live check: after `make install` from `.claude/worktrees/install-main`, run a `**Quality:** strict` phase on this repo and confirm the test-writer commit, a TDD `pass` and the per-SC states on the Spec tab.
- Decide on the phase 16 golden edit (accept it as an intended wording change to a gate every project sees, or restore the original string).
- [LAND] Merge phase 10's PR.
