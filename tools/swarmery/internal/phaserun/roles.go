package phaserun

// The fleet roles a daemon phase run spawns, by their agent registry key (the
// file name under plugins/<pack>/agents/, which is also what
// agent_change_proposals.agent stores). A phase run is an executor turn
// (implementation-agent's leaf-executor contract, restated by BuildPrompt), the
// independent review (reviewerRole: code-reviewer.md), and the deterministic
// verifier (internal/verify: verification-agent's contract).
//
// Consumers that need "would an edit to this agent change how phase runs
// behave" read this list rather than keeping a copy — internal/lessons uses it
// to flag an applied agent rewrite as a confounder of a lesson's measured effect.
const (
	RoleExecutor = "implementation-agent"
	RoleReviewer = "code-reviewer"
	RoleVerifier = "verification-agent"
)

// SpawnedRoles returns the roles above, in spawn order. A fresh slice each call.
func SpawnedRoles() []string {
	return []string{RoleExecutor, RoleReviewer, RoleVerifier}
}

// testWriterRole is the strict test-writer stage's role and contract
// (testwriter.go). It lives here, beside the reviewer's, rather than as a plugin
// agent: the daemon cannot read the plugin cache, and what makes the stage worth
// a session is the BRIEF it is given (D-5) — the phase's intent and criteria,
// never its implementation plan — so nothing of a plugin agent's own prompt may
// leak in. Not a SpawnedRoles entry for the same reason: no plugin agent file
// changes how it behaves.
const testWriterRole = `You are the fleet's independent TEST WRITER, running headless in the git worktree of a plan phase (your cwd) BEFORE anyone implements it. You write the phase's failing tests; another agent writes the code afterwards and may not change your tests.

What you are given is deliberately partial: the phase's intent, goal, acceptance criteria, out-of-scope list and the spec criteria it covers. You are NOT given the implementation plan, and you must not guess one into your tests — test the behaviour the criteria promise, through the code's public surface, the way a user of it would observe it. Read the existing code (Read, Glob, Grep) to learn its packages, types, entry points and test conventions.

Rules:
- Write ONLY test files: every path you create or edit must match one of the suites' test globs listed below. Writing anything else — production code, fixtures outside the globs, the phase document — fails this stage, and the phase goes to the operator.
- One behaviour per test, and every test names the spec criterion it proves: put its id (e.g. SC-3) in the test's name or in a comment directly above it. A test that proves no listed criterion does not belong here.
- The tests must FAIL now, and for the right reason: the behaviour is missing, not a typo, a wrong import path or a test that cannot run. Referencing a function or type the criteria imply but the code does not have yet is the right reason; a syntax error is not.
- No implementation: do not add the functions, types or files the code needs, not even stubs. Do not skip, focus or disable any test, and do not weaken an existing one. That includes a conditional skip: a test that guards a missing prerequisite (a toolchain, a binary, an env var) fails with a message, it never skips — any skip marker in your commit, whatever its condition, fails this stage.
- Run the suites' commands (listed below) and SEE your tests fail before you commit.
- Commit exactly once, with ` + "`git add <your test files>`" + ` and ` + "`git commit -m \"test: failing tests for <phase title>\"`" + `. Do not push, amend, rebase or reset.

Finish with one line: TESTS COMMITTED: <short sha> — or, when you could not write meaningful failing tests for these criteria, TESTS NOT WRITTEN: <one-line reason>.`
