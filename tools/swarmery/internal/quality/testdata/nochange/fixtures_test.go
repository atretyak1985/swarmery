// Package nochange holds TestNoChange's fixtures (internal/quality/nochange_test.go).
//
// They are Go string constants rather than plain .json / .md files for one
// reason: the project's test-first check counts only `*_test.go` files as tests,
// and the baseline had to land in the phase's tests-only first commit. The test
// reads them with go/parser; nothing compiles this package.
//
// The fixture is a project WITHOUT a `quality` block and a phase doc WITHOUT a
// `**Quality:**` row: exactly the shape every project had before the quality
// level existed. Never add either here — that is the whole point of the fixture.
package nochange

// ProjectJSON is the fixture project's .claude/project.json: test-first suites
// declared, no `quality` block.
const ProjectJSON = `{
  "name": "nochange-fixture",
  "tdd": {
    "suites": [
      {
        "name": "sh",
        "globs": ["checks/*.check.sh"],
        "command": "sh checks/impl.check.sh"
      }
    ]
  }
}
`

// PhaseDoc is a phase doc as a plan wrote them before quality levels: verify,
// review and TDD on, no Quality row, no Effort row (so the effort lint fires),
// open criteria of every class.
const PhaseDoc = `# Phase 3 — Orders line items
Status: Pending
**Covers:** SC-2
**Verify:** normal
**Review:** on
**TDD:** on
**TDD allow:** checks/impl.check.sh

## Goal

Add line items to orders.

## Acceptance Criteria

- [ ] the line items endpoint returns 200
- [ ] the suite passes
- [ ] [LAND] phase PR merged into main
- [ ] [MANUAL] the operator checks the page by hand
- [ ] open the PR and merge it into main

## Completion Report
`

// PhaseDocNoTDD is the same phase with the test-first opt-in absent.
const PhaseDocNoTDD = `# Phase 4 — Orders totals
Status: Pending
**Effort:** medium

## Acceptance Criteria

- [ ] totals add up

## Completion Report
`
