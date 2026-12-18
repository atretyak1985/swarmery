# Phase 3 — Lint rules & coverage metric

Status: Done
Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Branch: `feat/docs-lint`
Depends on: 2 · Blocks: 7 · Parallel with: 4
Estimate: 1d · Confidence: MEDIUM (rule additions follow `lint.go` exactly, but the summary-coverage query and the insights list are new shapes)

## Objective

Make "documented" a number the dashboard reports and CI can gate on. Five new linter
rules ride the existing `findings.Sync` lifecycle; `/api/system/summary` gains a docs
coverage block; the Insights tab gains an undocumented-items list. Nothing here is
advisory prose — every rule has a target, a severity and a resolve path.

## Design

### Modified: `tools/swarmery/internal/sysscan/lint.go`

New rule constants beside the existing seven (lint.go:36-44), added to `linterRules`
(line 48) so a rule that stops firing resolves its rows automatically:

```go
RuleDocsMissing   = "docs_missing"         // warn: no `# How to use` block
RuleDocsIncomplete = "docs_incomplete"     // warn: block present, a required section absent or too short
RuleDocsDuplicate = "docs_duplicate_block" // warn: more than one `# How to use` block
RuleDocsStale     = "docs_stale"           // info: docs.source_sha no longer matches the body
RuleDocsUnreviewed = "docs_unreviewed"     // info: docs.status is not `reviewed`
```

New `Config` field mirroring `MinSkillDescription` (sysscan.go:68) with the same
precedence (explicit > env > default): `MinDocsSection int`, defaulting via
`envInt(EnvMinDocsSection, DefaultMinDocsSection)` in `withDefaults`.

New method `lintDocs(byRule map[string][]lintFinding) error`, modelled on
`lintAgentContent` (lint.go:164) — it reads the CURRENT stored version content of
every live agent and skill, never disk:

```sql
SELECT a.id, a.file_path, COALESCE(v.content,'') FROM agents a
  LEFT JOIN agent_versions v ON v.id = a.current_version_id WHERE a.deleted = 0
```
…and the `skills`/`skill_versions`/`dir_path` twin. Targets are `agent:<id>` and
`skill:<id>`, matching the existing convention documented at lint.go:5-12.

Commands are **not** versioned (`registry.go:213`, no content column), so command
docs are linted from disk in the same pass: `SELECT id, name, file_path FROM commands
WHERE deleted = 0`, `os.ReadFile`, tolerate an unreadable file by skipping it and
logging a warn (the pattern `lintClaudeMD` already uses, lint.go:245-252). Target
`command:<id>` — already a documented target kind (lint.go:9).

Wire `lintDocs` into `Lint()` beside the other six calls (lint.go:125-142).

Messages must name the file and the concrete gap, e.g.
`"%s: no `# How to use` section — the dashboard shows this item with no usage guide"`
and `"%s: `# How to use` is missing required section(s): %s"`.

### Modified: `tools/swarmery/internal/api/system.go`

`systemSummaryDTO` (line 77) gains:

```go
type systemDocsCoverageDTO struct {
    Total      int64 `json:"total"`      // live agents + skills + commands
    Documented int64 `json:"documented"` // total minus distinct targets with docs_missing or docs_incomplete active
    Reviewed   int64 `json:"reviewed"`   // documented minus distinct targets with docs_unreviewed active
}
```
…as `Docs systemDocsCoverageDTO \`json:"docs"\``. Computed with COUNT queries in the
existing loop style (system.go:198-211) — one `SELECT COUNT(DISTINCT target) FROM
config_lint_findings WHERE resolved_at IS NULL AND rule IN (...)` per figure. No disk
IO: the summary is refetched on every WS `system_item_updated` (System.tsx:455-461).

`systemItemDTO` (line 88) gains `Documented bool \`json:"documented"\``, folded from
the SAME aggregate LEFT JOIN already in `systemItemSelect` (system.go:279-284) —
extend its inner `SELECT` with
`MAX(CASE WHEN rule IN ('docs_missing','docs_incomplete') THEN 1 ELSE 0 END) AS undoc`
and invert it in the row scan. **No per-row subquery** — the comment at system.go:265
makes that an explicit house rule. `systemItemSelectDetail` splices columns before
`\n\t\tFROM ` (system.go:545), so the new column must sit before that marker.

### Modified: `tools/swarmery/internal/api/system_insights.go`

Add an `undocumented` list to the insights payload following the existing list
shapes: item kind, id, name, scope, plugin, path, and `missing []string` from the
finding message. Keep it read-only and display-only, like every other insight.

### Tests

- `internal/sysscan/lint_test.go`: extend with `TestLintDocs` — the phase-1 fixtures
  give one clean agent, one stale+unreviewed agent, one incomplete skill. Assert the
  per-rule counts from `LintStats.PerRule`, then flip a fixture to complete, re-run,
  and assert the finding **resolves** (that is the lifecycle contract at lint.go:14-17).
- `internal/api/system_test.go`: assert `summary.docs.total/documented/reviewed` and
  that a list row carries `documented`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/docs-lint (branch off feat/docs-backend)

SHARED CHECKOUT — work in an isolated worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-docs-lint -b feat/docs-lint feat/docs-backend
Run everything from /Volumes/Work/swarmery-docs-lint/tools/swarmery.
Stage EXPLICIT paths only — never `git add -A`.

Read first, for conventions:
  tools/swarmery/internal/sysscan/lint.go        (rule constants, linterRules, findings.Sync lifecycle, lintAgentContent + lintClaudeMD shapes)
  tools/swarmery/internal/sysscan/lint_test.go   (how rules are asserted)
  tools/swarmery/internal/sysscan/docs.go        (ParseDocs — phase 2)
  tools/swarmery/internal/sysscan/sysscan.go:59-90 (Config.withDefaults precedence)
  tools/swarmery/internal/api/system.go:64-110,193-250,265-290,539-548 (summary DTO, COUNT loop, systemItemSelect, the splice marker)
  tools/swarmery/internal/api/system_insights.go (insight list shapes)

Tasks:
1. In internal/sysscan/lint.go add the five rule constants (docs_missing,
   docs_incomplete, docs_duplicate_block as warn; docs_stale, docs_unreviewed as
   info) and append all five to linterRules.
2. Add `MinDocsSection int` to sysscan.Config with the same explicit>env>default
   precedence as MinSkillDescription, defaulting through
   envInt(EnvMinDocsSection, DefaultMinDocsSection) in withDefaults.
3. Add `func (s *Scanner) lintDocs(byRule map[string][]lintFinding) error` that
   evaluates agents and skills from their CURRENT stored version content (never
   disk), and commands from disk via os.ReadFile (tolerating an unreadable file with
   a log warn and a skip, exactly like lintClaudeMD). Targets are agent:<id>,
   skill:<id>, command:<id>. Messages must name the file path and the concrete gap
   (for docs_incomplete, list the missing section names). Call it from Lint()
   alongside the other six lint passes.
4. In internal/api/system.go add systemDocsCoverageDTO and a `Docs` field on
   systemSummaryDTO, computed with COUNT(DISTINCT target) queries over
   config_lint_findings in the existing loop style. total = live agents + skills +
   commands.
5. Add `Documented bool json:"documented"` to systemItemDTO and populate it by
   extending the EXISTING aggregate LEFT JOIN inside systemItemSelect with a
   MAX(CASE WHEN rule IN ('docs_missing','docs_incomplete') ...) column, inverted in
   the row scan. Do NOT add a per-row subquery. Make sure the new column sits before
   the "\n\t\tFROM " marker systemItemSelectDetail splices on, and update every
   rows.Scan call site (list AND detail) so the column counts match.
6. Add an `undocumented` read-only list to internal/api/system_insights.go carrying
   kind, id, name, scope, plugin, path and the missing section names.
7. Extend internal/sysscan/lint_test.go with TestLintDocs asserting per-rule counts
   over the phase-1 fixtures, then asserting that fixing a fixture RESOLVES its
   finding on the next pass. Extend internal/api/system_test.go for summary.docs and
   the list row's documented flag.

Verification commands (from /Volumes/Work/swarmery-docs-lint/tools/swarmery):
  go vet ./...
  go test ./internal/sysscan/... ./internal/api/...
  go test -run 'TestLintDocs' ./internal/sysscan/ -v
  go run ./cmd/swarmery sysscan 2>&1 | tail -5     # the one-shot lint entrypoint
  go test -coverprofile=/tmp/cov.out ./... 2>/dev/null; grep -vE '/(cmd/swarmery|web|internal/docsfs)/' /tmp/cov.out > /tmp/cov.gated.out; go tool cover -func=/tmp/cov.gated.out | awk '/^total:/ {print "gated coverage:", $3}'
Do NOT run `make test` — it hangs locally on a pre-existing planrun TestHealStale bug.

TICK CONTRACT. The phase doc is
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/system-docs-tab/plan/phase-3-lint-coverage.md
At phase start, edit that file and flip its `Status: Pending` header line to
`Status: In progress`. Then, the moment a numbered task's verification passes, edit
that same file and flip every acceptance-criteria checkbox that task satisfies from
`- [ ]` to `- [x]` — one edit per completed task, never batched at the end. When the
phase's LAST checkbox is ticked, fill the doc's `## Completion Report` section (what
shipped, commits, verification output, deviations).

Report back: the LintStats line the sysscan entrypoint printed, the summary.docs JSON,
and the gated coverage number.
```

## Acceptance criteria

- [x] All five rule names appear in `linterRules` — `go test -run TestLintDocs ./internal/sysscan/ -v` passes
- [x] `docs_missing` and `docs_incomplete` are severity `warn`; `docs_stale` and `docs_unreviewed` are severity `info` — asserted in the test
- [x] A previously-firing docs rule **resolves** (`resolved_at` set) after the fixture is fixed — asserted by a named subtest
- [x] `SWARMERY_LINT_MIN_DOCS_SECTION=200 go test -run TestLintDocs ./internal/sysscan/` changes the `docs_incomplete` count, proving the env override is wired
- [x] `GET /api/system/summary` returns `docs: {total, documented, reviewed}` with `total` equal to live agents + skills + commands
- [x] `GET /api/system/agents` list rows carry `documented`, and no query in `listSystemItems` is per-row (grep the diff: no new `(SELECT` inside the row projection)
- [x] `GET /api/system/insights` returns an `undocumented` array with `missing` section names populated
- [x] `go vet ./...` and `go test ./internal/sysscan/... ./internal/api/...` exit 0
- [x] Gated Go coverage ≥ 70.0 — number recorded in the Completion Report

## Completion Report

**Shipped.** Five usage-guide lint rules, a docs-coverage headline on the summary, a
`documented` flag on agent/skill rows, and an `undocumented` insights list. Every rule is a
thin wrapper over phase 2's `ParseDocs` — no parsing logic was re-implemented.

Files (8 modified, +730/-8, uncommitted in the executor worktree
`/Volumes/Work/swarmery/.claude/worktrees/agent-adc1419d289542b25`, base `5547ed5`):

- `internal/sysscan/lint.go` (+184) — 5 rule constants + `linterRules`; exported
  `DocsMissingSectionsMarker`; `lintDocs` → `lintDocsVersioned` (agents/skills from stored
  version content) + `lintDocsCommands` (disk, tolerant) + pure `docsFindings`.
- `internal/sysscan/sysscan.go` (+7) — `Config.MinDocsSection`, `withDefaults` precedence.
- `internal/sysscan/lint_test.go` (+248) — `TestLintDocs` (9 subtests) + `TestLintDocsEnvOverride`.
- `internal/api/system.go` (+51) — `systemDocsCoverageDTO`, `Docs` on the summary,
  `Documented` on `systemItemDTO`, `undoc` column folded into the EXISTING aggregate JOIN.
- `internal/api/system_hub.go` (+5), `system_insights.go` (+99) — `undocumentedItems` +
  `missingSections`; `system_test.go` (+12), `system_docs_test.go` (+132) — 3 new tests.

Verification (all from the worktree's `tools/swarmery`):

- `go vet ./...` → exit 0; `go test ./internal/sysscan/... ./internal/api/...` → both `ok`.
- `go test -run TestLintDocs ./internal/sysscan/ -v` → 11 subtests PASS. Fixture counts:
  `docs_missing=11`, `docs_incomplete=1`, `docs_stale=1`, `docs_unreviewed=1`.
- `SWARMERY_LINT_MIN_DOCS_SECTION=200 go test -run TestLintDocs ./internal/sysscan/` → `ok`,
  logging `docs_incomplete: 1 at min=40, 3 at min=200`.
- `go test -run TestSourceSHAMatchesShellImplementation ./internal/sysscan/` → `ok` (parity intact).
- **Gated Go coverage: 80.9%** (floor 70.0; baseline 80.8). New funcs: `docsFindings` 94.4%,
  `lintDocsVersioned` 84.6%, `missingSections` 92.3%. Coverage files deleted.
- `cd web && npm ci && npm run build` → exit 0 (`tsc --noEmit` included; `web/src` untouched).
- Real-corpus smoke, throwaway DB: `swarmery sysscan --db /tmp/…` over `~/.claude` →
  `docs_missing=170 docs_incomplete=0 docs_duplicate_block=0 docs_stale=0 docs_unreviewed=0`
  across 54 agents + 91 skills + 25 commands — rules fire on real data, no noise, no crash.

Deviations: (1) an absent guide reports `docs_missing` ONLY — incomplete/stale/unreviewed are
suppressed for that item, mirroring `ParseDocs` leaving `Missing` empty when the block is
absent (otherwise every undocumented item would produce four findings). (2) §3's "`docs:`
without a guide" case rides `docs_missing` with a distinct message rather than a sixth rule.
(3) The API coverage tests live in `system_docs_test.go` (they reuse phase 2's `sysDocsServer`,
now seeded with the findings the linter would write); `system_test.go` got the
`total = agents+skills+commands` assertion on its own independent fixture.

Deferrals: `web/src/api/types.ts` mirrors of `docs`/`documented`/`undocumented` belong to
phase 4 (concurrent, out of bounds here). `systemCommandDTO` did not gain `documented` — no
criterion asked for it. Unrelated pre-existing flakes seen during the full `./...` coverage
run: `toolproc.TestStartParsesDashboardURL` (passes in isolation; no dependency on the
changed packages) and `go: no such tool "covdata"` on the excluded `web` package.

---

**Controller addendum (post-review).** An adversarial review found that the phase, as
built, would have wrecked the pre-existing lint signal. `docs_missing` is severity
`warn` (criterion 2 pins it), and `systemItemSelect`'s `sev` aggregate rolls up ALL
active rules with no rule filter — so with `docs_missing` firing on 170 of 170 items,
every agent and skill row would have rendered an amber lint dot, `?lint=warn` would
have returned essentially the whole list, and `summary.lint.warn` would have jumped by
~170. The docs work would have made the linter useless until phase 6 backfilled.

**Controller decision:** keep the severity the plan specifies — the findings list must
still say `warn` — and instead exclude the `docs_%` rules from the ROW-LEVEL severity
roll-up that drives `lintMax` / the lint dot / `?lint=`. The docs signal is carried by
the `documented` column, which already existed. One `docsRuleLike` literal
(`internal/api/system.go:45`) covers list, detail and hub, because all three splice the
same `systemItemSelect`; `systemSummary`'s roll-up got the same filter.

`TestDocsFindingsExcludedFromLintMax` pins it, and its control case is the part that
matters: a second agent whose only finding is `agent_no_description` (also `warn`)
still reports `lintMax: "warn"`, proving the filter is rule-scoped rather than
severity-scoped. Docs findings remain fully visible through `/api/system/insights`.

Also closed: `types.ts` had no mirror for `documented`, `summary.docs` or
`insights.undocumented` — three shipped API fields with no client type and no
renderer, which phase 3 deferred to phase 4 and phase 4 never picked up. All three are
now typed and rendered (System inventory line, item row meta, and an "Undocumented
components" section in the Insights tab).

Re-review verdict: spec compliance PASS, code quality PASS. Committed as `c076f13`
together with phase 4. Gated Go coverage **80.8%** (floor 70.0); `go vet` clean;
`TestLintDocs` 9 subtests + `TestLintDocsEnvOverride` pass; phase 2's Go/shell parity
contract still green.

**Follow-ups (not blockers, deliberately deferred):** `systemCommandDTO` has no
`documented` flag, so the Commands tab shows no undocumented markers while commands are
still counted in `docs.total`; `system_hub.go` `lintFindings` is a raw `COUNT(*)` that
will jump ~170 (confirmed not read by any component); `missingSections` recovers the
section list by re-parsing the finding's human-readable message; `lintDocsVersioned`
and `lintAgentContent` each read every agent's content separately.
