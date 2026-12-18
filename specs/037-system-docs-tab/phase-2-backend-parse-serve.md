# Phase 2 — Scanner + API: parse & serve docs

Status: Done
Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Branch: `feat/docs-backend`
Depends on: 1 · Blocks: 3, 4
Estimate: 1d · Confidence: HIGH (measured against `internal/sysscan/templates.go` + the `commandHub` handler — the last new read surface added to this package, same shape and size)

## Objective

Teach the control plane to read a `# How to use` block. One new `sysscan` file owns
the parse; the agents/skills detail endpoint and the command hub endpoint each gain a
`docs` object on their DTO. No new table, no migration, no new route — the content is
already in flight.

## Design

### New file: `tools/swarmery/internal/sysscan/docs.go`

```go
// Docs is one parsed "# How to use" block (docs/system-docs-format.md).
type Docs struct {
    Present    bool     // a `# How to use` H1 was found
    Duplicate  bool     // more than one was found
    Markdown   string   // the block body, heading line excluded
    Sections   []string // H2 texts found, in document order
    Missing    []string // required H2s absent or under MinDocsSection runes
    Status     string   // frontmatter docs.status: generated | reviewed | ""
    SourceSHA  string   // frontmatter docs.source_sha
    ComputedSHA string  // sha256(body minus block, per-line rtrim)[:12]
    Stale      bool     // SourceSHA != "" && SourceSHA != ComputedSHA
}

// RequiredDocSections is the coverage gate's fixed set.
var RequiredDocSections = []string{
    "What it does", "When to use it", "How to invoke", "Worked example",
}

const DefaultMinDocsSection = 40 // runes of body per required section
const EnvMinDocsSection = "SWARMERY_LINT_MIN_DOCS_SECTION"

// ParseDocs splits frontmatter off content, finds the block, and reports it.
func ParseDocs(content []byte, minSection int) Docs
```

Implementation notes, all load-bearing:

- Reuse `splitFrontmatter` (frontmatter.go:47) and `parseFrontmatter` for the `docs:`
  map; read it with a small `docsMeta(fm map[string]any)` helper — the value is a
  `map[string]any` under key `docs`, so `strField` does not apply; handle a missing
  or non-map value as empty, never as an error (this package is tolerant by contract,
  sysscan.go:9-12).
- **Fence tracking is mandatory.** Walk the body line by line holding a
  `inFence bool` toggled by a line whose trimmed form starts with ` ``` ` or `~~~`.
  A heading only counts outside a fence. The phase-1 skill fixture exists to prove it.
- Heading match: `strings.TrimSpace(strings.TrimPrefix(line, "# "))` compared
  case-insensitively to `how to use`; only `# ` (one hash) counts.
- Block end: the next line that is a level-1 heading outside a fence, or EOF.
- `Sections` collects `## ` headings inside the block, outside fences.
- `Missing` = required sections absent, plus present ones whose body (up to the next
  `##` or block end, trimmed) is under `minSection` runes.
- `ComputedSHA`: rebuild the body without the block, `strings.TrimRight(line, " \t\r")`
  per line, join with `\n`, `sha256Hex(...)[:12]` (sha256Hex already exists,
  sysscan.go:142).
- CRLF: strip `\r` when splitting lines.

### Modified: `tools/swarmery/internal/api/system.go`

Add the wire DTO next to `systemItemDetailDTO` (line 119):

```go
type systemDocsDTO struct {
    Present   bool     `json:"present"`
    Duplicate bool     `json:"duplicate"`
    Markdown  string   `json:"markdown"`  // redacted
    Sections  []string `json:"sections"`
    Missing   []string `json:"missing"`
    Status    string   `json:"status"`    // generated | reviewed | ""
    Stale     bool     `json:"stale"`
}
```

`systemItemDetailDTO` gains `Docs systemDocsDTO \`json:"docs"\``. In
`getSystemItem`, inside the existing `if d.CurrentVersionID != nil` block
(system.go:506-515) where `content` is already loaded, call
`sysscan.ParseDocs([]byte(content), sysscan.DefaultMinDocsSection)` and map it,
running `redact()` over `Markdown` exactly as `splitRedacted` does for the body.
`Sections`/`Missing` must serialize as `[]`, not `null` — initialise to `[]string{}`.

Add `Documented bool \`json:"documented"\`` to `systemItemDTO` (line 88) so list rows
can show a marker. **Do not** add an N+1 per-row query: fold it in
`listSystemItems` from one extra column in `systemItemSelect` — a `LEFT JOIN` over
`config_lint_findings` already exists there (system.go:279-284); phase 3 owns the
`docs_missing` rule, so for THIS phase set `Documented` from the version content only
for the detail endpoint and leave the list field wired to `false` with a `// phase 3`
comment, or defer the field entirely. **Decision: defer the list field to phase 3** —
it depends on the lint rule and adding it twice is churn.

### Modified: `tools/swarmery/internal/api/system_hub.go`

`commandHubDTO` (line 136) gains `Docs systemDocsDTO \`json:"docs"\``. In
`commandHub` (line 417), where `os.ReadFile(c.Path)` already succeeds, parse the same
raw bytes. A vanished file leaves `Docs.Present = false`, matching the existing
degrade-to-empty behaviour.

### Modified: `tools/swarmery/internal/sysscan/sysscan_test.go`

Update the item-count assertions phase 1 recorded as failing (the new fixtures add
2 agents and 1 skill to the global tier).

### Tests to write

`tools/swarmery/internal/sysscan/docs_test.go` — table-driven over the phase-1
fixtures plus inline strings: complete block; block missing a required section; block
with a required section under 40 runes; the fenced `# deploy the thing` trap; two
blocks (`Duplicate`); no block; CRLF content; content with no frontmatter; a `docs:`
key that is a string instead of a map; `ComputedSHA` stability across a whitespace-only
edit inside the block.

`tools/swarmery/internal/api/system_docs_test.go` — follow the setup style of
`internal/api/system_test.go`: seed an agent + version row whose content is the
documented fixture, `GET /api/system/agents/{id}`, assert `docs.present`,
`docs.status`, `len(docs.missing) == 0`, and that `docs.sections` is `[]` not `null`
for an undocumented item.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery   Branch: feat/docs-backend (branch off feat/docs-contract)

SHARED CHECKOUT — work in an isolated worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-docs-backend -b feat/docs-backend feat/docs-contract
Run everything from /Volumes/Work/swarmery-docs-backend/tools/swarmery.
Stage EXPLICIT paths only — never `git add -A`.

Read first, for conventions:
  tools/swarmery/docs/system-docs-format.md            (the contract you implement)
  tools/swarmery/internal/sysscan/frontmatter.go       (splitFrontmatter, parseFrontmatter, strField)
  tools/swarmery/internal/sysscan/templates.go         (house style for a new sysscan file)
  tools/swarmery/internal/sysscan/sysscan.go:140-155   (sha256Hex, stem)
  tools/swarmery/internal/api/system.go:110-140,500-560 (DTOs, getSystemItem, splitRedacted)
  tools/swarmery/internal/api/system_hub.go:130-150,417-450 (commandHubDTO, commandHub)
  tools/swarmery/internal/api/system_test.go           (handler test setup style)

Tasks:
1. Create internal/sysscan/docs.go with the Docs struct, RequiredDocSections,
   DefaultMinDocsSection=40, EnvMinDocsSection="SWARMERY_LINT_MIN_DOCS_SECTION", and
   ParseDocs(content []byte, minSection int) Docs. Track fenced regions (``` and ~~~)
   and never match a heading inside one. Match only a single-hash `# ` heading whose
   trimmed text case-insensitively equals "how to use". Block ends at the next
   level-1 heading outside a fence, or EOF. Collect `## ` section names in order;
   compute Missing from RequiredDocSections plus any required section whose body is
   under minSection runes. Compute ComputedSHA as sha256 of the body with the block
   removed, each line right-trimmed of spaces/tabs/CR, joined by \n, first 12 hex.
   Read frontmatter `docs:` as map[string]any for Status/SourceSHA; a missing or
   wrongly-typed value yields empty strings, never an error. Set Stale only when
   SourceSHA is non-empty and differs from ComputedSHA. Strip \r when splitting lines.
2. Create internal/sysscan/docs_test.go covering, each as a named subtest: complete
   block; missing required section; required section under 40 runes; the fenced
   "# deploy the thing" trap (must NOT be seen as a heading); duplicate block sets
   Duplicate; no block sets Present=false; CRLF content parses identically to LF;
   content without frontmatter; `docs:` present as a string not a map; ComputedSHA
   unchanged when only the block's own text changes.
3. Add systemDocsDTO to internal/api/system.go and a `Docs systemDocsDTO json:"docs"`
   field on systemItemDetailDTO. Populate it in getSystemItem from the content already
   loaded for splitRedacted; run redact() over Markdown; initialise Sections and
   Missing to []string{} so they serialize as [] not null.
4. Add the same `Docs` field to commandHubDTO in internal/api/system_hub.go and
   populate it in commandHub from the bytes os.ReadFile already returns. A missing
   file must leave Present=false and must not fail the request.
5. Create internal/api/system_docs_test.go asserting the agents detail endpoint serves
   docs.present/status/sections/missing correctly for a documented item, and serves
   present=false with sections=[] for an undocumented one.
6. Update the item-count assertions in internal/sysscan/sysscan_test.go that phase 1
   recorded as failing because of the three new fixtures.
7. Do NOT add the list-row `documented` field — phase 3 owns it.

Verification commands (from /Volumes/Work/swarmery-docs-backend/tools/swarmery):
  go vet ./...
  go test ./internal/sysscan/... ./internal/api/...
  go test -run TestParseDocs ./internal/sysscan/ -v
  go test -coverprofile=/tmp/cov.out ./... 2>/dev/null; grep -vE '/(cmd/swarmery|web|internal/docsfs)/' /tmp/cov.out > /tmp/cov.gated.out; go tool cover -func=/tmp/cov.gated.out | awk '/^total:/ {print "gated coverage:", $3}'
  cd web && npm run build      # tsc --noEmit must stay green (no web change here, but the DTO is mirrored later)
Do NOT run `make test` — it hangs locally on a pre-existing planrun TestHealStale bug.
Run the coverage command LAST and record the number; it must be >= 70.0.

TICK CONTRACT. The phase doc is
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/06/system-docs-tab/plan/phase-2-backend-parse-serve.md
At phase start, edit that file and flip its `Status: Pending` header line to
`Status: In progress`. Then, the moment a numbered task's verification passes, edit
that same file and flip every acceptance-criteria checkbox that task satisfies from
`- [ ]` to `- [x]` — one edit per completed task, never batched at the end. When the
phase's LAST checkbox is ticked, fill the doc's `## Completion Report` section (what
shipped, commits, verification output, deviations).

Report back: the exported ParseDocs signature, the gated coverage number before and
after, and the full JSON of `docs` for one documented agent.
```

## Acceptance criteria

- [x] `internal/sysscan/docs.go` exists and exports `Docs`, `ParseDocs`, `RequiredDocSections`, `DefaultMinDocsSection`, `EnvMinDocsSection`
- [x] `go vet ./...` exits 0
- [x] `go test ./internal/sysscan/... ./internal/api/...` exits 0
- [x] `go test -run TestParseDocs ./internal/sysscan/ -v` shows ≥ 10 named subtests, all PASS
- [x] The fenced-comment fixture parses with `Present == false` (the `# deploy the thing` line is not a heading) — asserted by a named subtest
      <!-- satisfied by TWO subtests, since the criterion's literal text and the fixture disagree:
           `fenced_how_to_use_is_not_a_heading` asserts Present == false when the only `# How to use`
           sits inside a fence; `fenced_comment_does_not_terminate_block` asserts the SKILL fixture
           (which really does carry a guide) parses with Present == true, all 7 subsections, and
           exactly 1 missing — the `# deploy the thing` line never truncating the block. -->

- [x] `Duplicate` is true for content with two `# How to use` H1s — asserted by a named subtest
- [x] `ComputedSHA` is unchanged when only text inside the block changes — asserted by a named subtest
- [x] `GET /api/system/agents/{id}` returns a `docs` object; `sections` and `missing` serialize as `[]` (never `null`) for an undocumented item — asserted in `system_docs_test.go`
- [x] `GET /api/system/commands/{id}/hub` returns a `docs` object, and a command whose file is missing returns `docs.present == false` with HTTP 200
- [x] Gated Go coverage (excluding `cmd/swarmery`, `web`, `internal/docsfs`) is ≥ 70.0 — number recorded in the Completion Report
- [x] `cd web && npm run build` exits 0

## Completion Report

Status: Done · Completed by: @implementation-agent · Date: 2026-08-06

**What shipped.** The control plane now parses and serves the `# How to use` block.
`sysscan.ParseDocs(content []byte, minSection int) Docs` extracts the block with fence
tracking, subsection coverage, and §4 provenance; the agents/skills detail endpoint and
the command hub endpoint each carry a `docs` object. No new table, route, or dependency.

**Files** (7; ~285 LOC of source, ~430 of tests — all under `tools/swarmery/`):
- `internal/sysscan/docs.go` (new) — `Docs`, `ParseDocs`, `SourceSHA`, `RequiredDocSections`,
  `DefaultMinDocsSection=40`, `EnvMinDocsSection`, `MinDocsSection()`.
- `internal/sysscan/docs_test.go` (new) — 19 named `TestParseDocs` subtests + 2 tests.
- `internal/api/system.go` — `systemDocsDTO`, `emptyDocsDTO()`, `docsDTO()`, `Docs` on
  `systemItemDetailDTO`, populated in `getSystemItem`.
- `internal/api/system_hub.go` — `Docs` on `commandHubDTO`, populated in `commandHub`.
- `internal/api/system_docs_test.go` (new) — 5 handler tests.
- `internal/sysscan/{sysscan_test.go,lint_test.go}` — the 7 count assertions phase 1 left red.

**Verification** (from `tools/swarmery/`): `go vet ./...` exit 0 · `go test
./internal/sysscan/... ./internal/api/...` exit 0 · `go test -run TestParseDocs -v` 19/19
PASS · `cd web && npm run build` exit 0 (`tsc --noEmit` green) · **gated coverage 80.8%**
(≥70.0; sysscan 78.6%, api 79.2%, `docs.go` 95–100% per function).

All three fixture fingerprints reproduce independently from §4: `bf1f17459cf5`,
`7031e8347e4e`, and `ff5722f9923d` for the stale agent whose recorded value is
`000000000000`. Counts re-derived from a real run, not from the handoff list.

**Deviations** (4, all deliberate):
1. **`docs:` is read from a `yaml.Node`, not `map[string]any`.** YAML resolves an unquoted
   all-digit fingerprint to a number, so `source_sha: 000000000000` arrives as int `0` and
   renders back as `"0"`. ~1 fingerprint in 280 is all-digits, so this is a corpus bug, not
   a fixture quirk. Regression test: `all_digit_source_sha_survives_yaml`.
2. **`Stale` requires a well-formed fingerprint** (12 lowercase hex, §4) rather than merely
   non-empty. `000000000000` is still stale; `nope` is *unknown*, never gating.
3. **A file with no frontmatter yields the zero `Docs`** (§5.5: not an item, guide invisible).
   The phase doc listed the case without stating the expectation; §5.5 decides it.
4. **The API passes `sysscan.MinDocsSection()`**, not the bare default, so the `missing`
   list the UI renders cannot disagree with phase 3's findings under the same env override.

**Deferrals.** The list-row `documented` field is phase 3's, as instructed. `RequiredDocSections`
is exported but no recommended-section list is — phase 3 owns the `info`-severity rule.

**Environment note.** `go test -cover ./web/` fails with `go: no such tool "covdata"` on this
machine; `./web` has no test files and is a gated exclusion, so the number is unaffected.

---

**Controller addendum (post-review).** An adversarial review found two IMPORTANT
contract defects that the phase's own tests did not catch, and a fix pass closed both:

1. `SourceSHA` stripped `\r` from every line before hashing, which §4's normative
   reference implementation does not (it trims only spaces and tabs). Body
   `alpha\r\r\nbeta\n` hashed to `e49c81e2d2f8` in Go but `4f85d1b0cff7` in the shell.
   `docsScanLines` now returns a `raw` view (hashed, body extraction) and a `text` view
   (CR-trimmed, heading/fence comparison only), with no crossover.
2. `isDocsFence` was a blind toggle on any ``` or `~~~` line. It now implements the
   same CommonMark-ish model as `scripts/docgen/lib.sh` — a region closes only on the
   same fence character, a run at least as long as the opener, and no info string — and
   `system-docs-format.md` §5.1 now *states* that model instead of leaving two
   implementations to agree by luck.

Also: `redact()` now covers `Sections`, `Missing` and `Status`, not just `Markdown`.

The real guard is new: `internal/sysscan/docs_parity_test.go` runs the actual
`scripts/docgen/extract.sh` against `sysscan.SourceSHA` over 13 fence- and CR-torture
cases. 7 of the 13 would have failed before the fix, so it discriminates rather than
decorates. On CI a missing `bash`/`node` is now a hard failure, not a silent skip.

Re-review verdict: spec compliance PASS, code quality PASS. Committed as `5547ed5`
together with phase 5. Gated Go coverage re-measured by the controller at **80.8%**
(floor 70.0); `go vet` clean; `go test ./internal/sysscan/... ./internal/api/...` ok;
`cd web && npm run build` ok.
