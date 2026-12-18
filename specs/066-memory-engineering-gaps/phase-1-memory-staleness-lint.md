# Phase 1 — Stale-fact lint: package, CLI, API, R13
Status: Done
**Covers:** SC-1, SC-2, SC-3
Repo: `/Volumes/Work/swarmery` · Branch: `feat/memory-stale-lint` · Depends on: — · Estimate: M (90m-4h)

## Goal

A deterministic, git-backed check that finds auto-memory lines claiming a PR is still open when the
project's history already contains its merge, exposed as a CLI verb, an API route and advisor rule R13.

## Files to Create
- `tools/swarmery/internal/memlint/memlint.go` — `Claim`, `Finding`, `Report`, `Lint`, `LintDir`, `ParseClaims`, `MergedIn`.
- `tools/swarmery/internal/memlint/memlint_test.go` — fixture memory dir + a temp git repo with one merge-commit and one squash-commit.
- `tools/swarmery/internal/memlint/testdata/memory/{MEMORY.md,model-lineup.md,opus5.md,plugins.md,clean.md}`.
- `tools/swarmery/internal/advisor/rules_memlint.go` + `rules_memlint_test.go` — R13.
- `tools/swarmery/internal/api/memory_lint.go` + `memory_lint_test.go` — `GET /api/projects/{id}/memory/lint`.

## Files to Modify
- `tools/swarmery/cmd/swarmery/main.go` — `cmdMemory` (line ~947) routes `lint`; usage text at line ~244.
- `tools/swarmery/internal/advisor/advisor.go` — register `{"R13", …}` after R12 (line ~152); add `"R13": true` to `selfCheckingRules` (line ~204); `metricValue` case like R10 (line ~964).
- `tools/swarmery/internal/api/routes.go` — route beside line 448.
- `tools/swarmery/docs/retro.md` — R13 row in the rules table (line ~96) + a short section after R10.

## Implementation Details

```go
// memlint.go (shape — adjust names to the package's taste, keep the contract)
type Claim struct{ File, Line string; LineNo, PR int }
type Finding struct {
    File string `json:"file"`; LineNo int `json:"lineNo"`; PR int `json:"pr"`
    Claim string `json:"claim"`           // the line, trimmed, ≤200 runes
    MergeSHA string `json:"mergeSha"`; MergedAt string `json:"mergedAt"` // RFC3339 from %cI
}
type Report struct{ Dir, Project string; Files, Claims int; Findings []Finding }

var prRef = regexp.MustCompile(`(?:^|[\s(\[])#(\d{1,6})\b`)
var openMark = regexp.MustCompile(`\b(OPEN|open|UNMERGED|unmerged|needs? (?:a )?(?:review|merge|approval)|awaits|pending|not merged)\b`)
var closedMark = regexp.MustCompile(`\b(MERGED|merged|CLOSED|closed|DONE|SHIPPED|RESOLVED)\b`)

func ParseClaims(file string, content string) []Claim   // per line: has prRef AND openMark; drop PRs that
                                                         // appear in the same line within 12 runes before a closedMark
func MergedIn(repo string, pr int) (sha, at string, ok bool) // git -C repo log --all --max-count=1
                                                         //   --format=%H%x09%cI --fixed-strings
                                                         //   --grep="Merge pull request #<n> " --grep="(#<n>)"
                                                         // ok=false on any error or no .git (never an error to the caller)
func LintDir(dir, repo string) (Report, error)           // walks *.md in dir (NOT closed/), skips files it cannot read
func Lint(projectPath, claudeDir string) (Report, error) // dir = memconsolidate.AutoMemoryDirIn(claudeDir, projectPath)
```

Regex notes: `--grep` with `--fixed-strings` and two patterns is an OR; the trailing space after
`#<n>` in the merge-commit pattern and the parentheses in the squash pattern stop `#36` matching `#366`.
Pass `--end-of-options` is NOT applicable to `git log` flags here; instead never interpolate the
project path into a flag (always `-C repo`). Cache `MergedIn` results per (repo, pr) inside one `LintDir`.

R13 (`rules_memlint.go`): iterate `projects WHERE archived = 0` exactly as `r10MemoryIndex` does; call
`memlint.Lint(path, memconsolidate.ClaudeDir())`; skip `os.IsNotExist`; one finding per project with
`len(Findings) > 0`: `rule: "R13"`, `targetKind: "memory"`, `target: slug`,
`title: "Auto-memory states merged PRs as open: <slug>"`, `detail` = first 3 findings as
`"<file>:<line> says PR #<n> is open; it merged <date> (<sha7>)"`, `evidence` = `{window, counts{claims, stale}, findings[], index_path}`.
`metricValue` for R13 = stale count (falls to 0 when fixed → resolveVanished closes the row).

API: `GET /api/projects/{id}/memory/lint` → `memlint.Report` JSON; 404 on unknown project via
`projectMemoryRoots`' lookup pattern; never writes.

CLI: `swarmery memory lint --project <path> [--claude-dir <dir>] [--json]` and
`swarmery memory lint --all [--json]` (opens the DB read-only, lists non-archived project paths, prints
one block per project, exit code 0 even with findings — it is a report, not a gate). Text format:

```
memory lint /Volumes/Work/swarmery  (3 files, 7 claims, 3 stale)
  model-lineup-and-headless-pins.md:12  PR #366 claimed open — merged 2026-09-22 (21512428)
```

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — create and work ONLY in a fresh worktree:
  git worktree add /Volumes/Work/swarmery-wt/memory-stale-lint -b feat/memory-stale-lint main
Phase doc (tick it as you go): /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/07/memory-engineering-gaps/plan/phase-1-memory-staleness-lint.md
Read first for conventions: tools/swarmery/internal/memconsolidate/consolidate.go, tools/swarmery/internal/advisor/rules_memory.go,
tools/swarmery/internal/advisor/advisor.go (lines 140-210 and 950-990), tools/swarmery/internal/api/memory.go,
tools/swarmery/cmd/swarmery/main.go (lines 940-1010), tools/swarmery/docs/retro.md (R10 section).
Tasks:
1. Write the posterior forecast block into the phase doc's ## Forecast section before your first edit.
2. Create internal/memlint per the phase doc's Implementation Details. Fixtures: MEMORY.md plus three topic
   files whose lines reproduce "#366 UNMERGED (needs a review approval)", "PR #224 open 2026-08-11" and
   "PR #212 open: settings.local.json…", one clean file with "#340 … MERGED" and a URL "…/issues/12#issuecomment",
   and one mixed line "PR #340 … MERGED; #341 open". The test creates a temp git repo with commits
   "Merge pull request #366 from x/y", "fix: thing (#224)", and nothing for #212; it asserts exactly two
   findings (#366 merge-commit shape, #224 squash shape), #212 absent, #340/#12 never claimed, #341 claimed but not stale.
3. Add R13 (rules_memlint.go) + test driving it through a fixture project row and the fixture dir
   (use memconsolidate.SetClaudeDir in the test, restore after). Register in advisor.go, selfCheckingRules, metricValue.
4. Add GET /api/projects/{id}/memory/lint (memory_lint.go) + httptest test (200 with findings, 404 unknown project).
5. Add `swarmery memory lint` (--project | --all, --json, --claude-dir) to cmdMemory; update the usage text.
6. Document R13 in docs/retro.md (table row + section).
Verify (file-backed, run from the worktree):
  go test -C /Volumes/Work/swarmery-wt/memory-stale-lint/tools/swarmery ./internal/memlint/ ./internal/advisor/ ./internal/api/ -run 'Memlint|R13|MemoryLint|Advisor'
  go vet -C /Volumes/Work/swarmery-wt/memory-stale-lint/tools/swarmery ./...
  go build -C /Volumes/Work/swarmery-wt/memory-stale-lint/tools/swarmery ./cmd/swarmery/
  /Volumes/Work/swarmery-wt/memory-stale-lint/tools/swarmery/swarmery memory lint --project /Volumes/Work/swarmery
TICK CONTRACT: flip Status: to In progress at start; after each task's verification passes, edit the phase doc
and tick the matching checkbox immediately (one edit per task, never batched); when the last box is ticked fill
## Completion Report (what shipped, files, verification output, deviations, Blocked calls, Delegation cost,
What would have made this cheaper — ≤50 lines).
Report back: commit on the branch with a conventional message (do NOT push, do NOT open a PR), then list
files changed, test output tail, and the real `memory lint` output for /Volumes/Work/swarmery.
```

## Dependencies
None.

## Acceptance Criteria
- [x] `internal/memlint` fixture test passes: 2 stale findings (#366 merge-commit, #224 squash), #212 claimed-not-stale, #340 and `#12` never claimed, mixed line yields a claim only for #341 — `go test -C /Volumes/Work/swarmery-wt/memory-stale-lint/tools/swarmery ./internal/memlint/`.
- [x] R13 fires on the fixture project and is absent once the fixture line is rewritten; `selfCheckingRules["R13"]` is true — `go test -C /Volumes/Work/swarmery-wt/memory-stale-lint/tools/swarmery ./internal/advisor/ -run 'R13|SelfChecking'`.
- [x] `GET /api/projects/{id}/memory/lint` returns the report (200) and 404 for an unknown id — `go test -C /Volumes/Work/swarmery-wt/memory-stale-lint/tools/swarmery ./internal/api/ -run MemoryLint`.
- [x] `swarmery memory lint --project /Volumes/Work/swarmery` runs against the real index and prints its findings (paste the output in the report); `--all` lists every non-archived project without error.
- [x] `docs/retro.md` has an R13 table row and section; `go vet ./...` and `go build ./cmd/swarmery/` clean.

## Notes
The lint never edits a memory file. The three real stale notes in this repo are fixed by the operator
(or by the orchestrator after this phase) by hand — that is the design.

## Forecast

```yaml
kind: prior
written_at: 2026-10-07T10:30:00Z
areas: [tools/swarmery/internal/memlint, tools/swarmery/internal/advisor, tools/swarmery/internal/api, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/memlint/*.go, tools/swarmery/internal/advisor/rules_memlint.go, tools/swarmery/internal/api/memory_lint.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/docs/retro.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["git --grep pattern matches #36 inside #366 if the trailing delimiter is dropped", "advisor test harness needs a projects row with a real path"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-07T12:05:00Z
areas: [tools/swarmery/internal/memlint, tools/swarmery/internal/advisor, tools/swarmery/internal/api, tools/swarmery/cmd/swarmery, tools/swarmery/docs]
files: [tools/swarmery/internal/memlint/memlint.go, tools/swarmery/internal/memlint/memlint_test.go, tools/swarmery/internal/memlint/testdata/memory/*.md, tools/swarmery/internal/advisor/rules_memlint.go, tools/swarmery/internal/advisor/rules_memlint_test.go, tools/swarmery/internal/advisor/advisor.go, tools/swarmery/internal/api/memory_lint.go, tools/swarmery/internal/api/memory_lint_test.go, tools/swarmery/internal/api/routes.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/docs/retro.md]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["openMark regex: 'open' as a plain word fires on prose like 'open the file' — the fixture set has no such line, the real index might", "the real index's three stale lines use shapes the fixtures copy verbatim, so the live run is the only test of anything else", "--all reads the DB with query_only like triage check; a missing DB file is an error by OpenNoMigrate's contract, not an empty list"]
confidence: 0.8
```

## Completion Report

**What shipped** (branch `feat/memory-stale-lint`, one commit — sha in the executor report):
- `tools/swarmery/internal/memlint/` — `ParseClaims`, `MergedIn`, `LintDir`, `Lint`, `Claim/Finding/Report` (+ `Describe/MergedDate/ShortSHA`), fixtures in `testdata/memory/` (5 files + `closed/old.md`), 10 tests; `memlint/memlinttest/` holds the shared temp-git-repo + fixture-lines helper the advisor and api tests reuse (a drift test pins `testdata/` to it).
- Advisor R13 (`rules_memlint.go` + 8 tests): registered after R12, in `selfCheckingRules`, `metricValue` → `memory_stale_claims`.
- `GET /api/projects/{id}/memory/lint` (`api/memory_lint.go`, 3 httptests; route beside the memory routes).
- `swarmery memory lint (--project <path> | --all [--db]) [--claude-dir] [--json]` in `cmd/swarmery/memory_lint_cli.go`; `nonArchivedProjects(db)` is the reusable project-list helper for phase 4; usage text + header updated.
- `docs/retro.md`: R13 table row + section, §4 heading/note name it.

**Verification:** `go test ./internal/memlint/ ./internal/advisor/ ./internal/api/ -run 'Memlint|MemLint|R13|SelfChecking|MemoryLint'` → 3× ok; full `./internal/memlint/ ./internal/advisor/ ./cmd/swarmery/` → ok; `go vet ./...` clean; `go build ./cmd/swarmery/` clean; `gofmt -l` clean on every touched file.
Live: `memory lint --project /Volumes/Work/swarmery` → `(64 files, 13 claims, 12 stale)`; `--all` → 11 projects listed, no error.

**Deviations:**
1. **Clause-scoped markers instead of per-line + "12 runes before a closed marker".** The spec'd rule, run live, flagged 45 of 46 claims — nearly all false (`MERGED … (#348 …); no open tail`, `MERGED + deployed (#260, #261); OPEN: flip the guard`). The shipped rule cuts a line at `;`, `, `, `. `, spaced dashes and `|`, and a clause claims its refs only when it has an open marker and no closed marker (once per PR per line). Live result: 13 claims / 12 stale, every one checked by hand a genuine stale fragment (`PR #99 open`, `PR #481 OPEN`, `PRs #422–#425 (open, unmerged)`, `PR #211 open 2026-08-10` …). Fixture contract unchanged (2 stale, #212/#341 claimed-not-stale, #340/#12 never claimed); 10 extra `ParseClaims` cases copy the real lines. retro.md documents the clause rule.
2. The three notes the plan names (#366, #224, #212) were **already corrected in the live index** before this run (MEMORY.md:9/15/27 now say MERGED; `model-lineup…md:22` records the earlier error), so the live output shows 12 *other* stale lines, not those three.
3. API answers **200 with an empty report** (not 404) for a project with no memory dir — "nothing remembered" is healthy and the phase-2 panel should render it as such; 404 is reserved for an unknown id.
4. `clean.md`'s URL clause gained "is still open" so the `#issuecomment-1` guard is load-bearing.

**Blocked calls:** `git -C <worktree> checkout -b` and one python patch of `main.go` were refused by the worktree guard (re-run from cwd / applied with Edit); nothing needed the operator.
**Delegation cost:** none — single executor, no subagents.
**What would have made this cheaper:** running the spec'd regex against the real index *before* writing the phase (one `grep`) would have surfaced the per-line false-positive rate and saved the parser rewrite + retro.md re-edit; a note that the three example lines had already been fixed would have reset the live-output expectation.
