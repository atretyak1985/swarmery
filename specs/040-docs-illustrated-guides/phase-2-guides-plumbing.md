# Phase 2 — Guides plumbing: dir, Makefile, docOrder, rail groups

- **Repo:** `/Volumes/Work/swarmery/tools/swarmery` (branch: `feat/docs-guides-plumbing` off fresh `main`, isolated worktree; parallel to phase 1 — disjoint files)
- **Depends on:** —
- **Estimate:** 0.5 day

## Objective

Make room for guides end-to-end: a `docs/guides/` source dir that rides the existing snapshot pipeline into `/api/docs`, pinned nav ordering for the new slugs, and a two-group rail (Guides / Reference) in `Docs.tsx` — without touching the frozen API contract.

## Design

### Files

- Create: `tools/swarmery/docs/guides/guide-getting-started.md` (placeholder header only — content is phases 3/4; one `# Getting started` line so the pipeline is testable end-to-end).
- Modify: `tools/swarmery/Makefile` — `copy-docs` target (line 50–51).
- Modify: `tools/swarmery/internal/api/docs.go` — extend `docOrder`.
- Modify: `tools/swarmery/internal/api/docs_test.go` — ordering + grouping-precondition tests.
- Modify: `tools/swarmery/web/src/pages/Docs.tsx` — rail grouping.

### 1. Makefile (`copy-docs`)

Guides are flattened into the same embed root (the embed walk skips subdirs — `readDocs` ignores directories, so a flat copy is required). Filenames carry the `guide-` prefix, which is also the grouping key:

```make
copy-docs:
	cp $(DOCS_SRC)/ONBOARDING.md $(DOCS_SRC)/WORKFLOW.md $(DOCS_SRC)/EXTENDING.md $(DOCS_SRC)/NEUTRALITY.md $(DOCS_SRC)/PLUGINS.md docs/concepts.md docs/retro.md docs/usage.md docs/guides/guide-*.md $(DOCS_DST)/
```

(`docs/guides/guide-*.md` glob — new guides added later need no Makefile edit.)

### 2. `docs.go` — ordering

The frozen contract (`{slug,title,file}`) is untouched. Extend the pin map so guides sort first, in reading order, followed by the existing reference reading order:

```go
// docOrder pins the dashboard nav order: guides first (reading order), then
// the reference docs (onboarding → concepts → workflow → extending → neutrality),
// anything else alphabetically after them.
var docOrder = map[string]int{
	"guide-getting-started": 0, "guide-board": 1, "guide-plans": 2, "guide-sessions": 3,
	"onboarding": 10, "concepts": 11, "workflow": 12, "extending": 13, "neutrality": 14,
}
```

### 3. `Docs.tsx` — rail grouping (client-side, by slug prefix)

Replace the single `docs.map(...)` nav (lines ~93–115) with two labelled groups; the group header reuses the existing eyebrow style (`font-mono text-[10.5px] tracking-[0.14em] uppercase`):

```tsx
const guides = docs.filter((d) => d.slug.startsWith('guide-'));
const reference = docs.filter((d) => !d.slug.startsWith('guide-'));
// render: [{label:'Guides', items:guides},{label:'Reference', items:reference}]
//   .filter(g => g.items.length > 0)  ← zero-guide builds (fresh clone, CI) show the old single list under 'Reference'
```

Nav item markup stays exactly as today (title + mono file subline, active = `bg-surface2` + `text-brand`). The existing "Documentation" eyebrow becomes the pane label above both groups, or is replaced by the group labels — implementer's call, but the empty-embed state (`no docs published by the daemon`) must remain reachable and unchanged.

### 4. Tests

- `docs_test.go`: add a case seeding the test FS with `guide-board.md` + `onboarding.md` + `zzz.md` and asserting list order `guide-board, onboarding, zzz` (guides pin ahead of reference pins ahead of alphabetical).
- `web`: extend the dev-only pattern — a pure `groupDocs(docs)` helper exported from `Docs.tsx` (or a small `docsRail.ts`) with a vitest case: guides/reference split, empty-guides collapse.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery  Branch: feat/docs-guides-plumbing (create off fresh main, isolated git worktree — shared checkout has parallel agents)

Read first:
- Makefile:1-55                       — the copy-docs snapshot target you are extending
- internal/api/docs.go                — FROZEN response contract; only docOrder may change
- internal/api/docs_test.go           — test style to follow
- web/src/pages/Docs.tsx              — the rail you are grouping
- web/src/pages/system/docsSection.test.ts:1-11 — dev-only vitest pattern

Tasks:
1. Create docs/guides/guide-getting-started.md containing exactly: '# Getting started' + one sentence 'Content lands in the guides content phase.' (pipeline smoke content; overwritten by phase 3).
2. Extend the Makefile copy-docs cp line with docs/guides/guide-*.md (glob).
3. Extend docOrder in internal/api/docs.go per the phase doc (guides 0–3, reference 10–14).
4. Add the ordering test to internal/api/docs_test.go; run: go test ./internal/api -run TestDocs — green. Do NOT run make test (TestHealStale hangs locally, pre-existing).
5. Regroup the Docs.tsx rail into Guides/Reference by slug prefix 'guide-' per the phase doc; keep item markup, active styles, empty-docs state intact. Extract the split into a pure helper and cover it with a vitest case; run: cd web && npx vitest run (target file) — green.
6. Verify end-to-end: make copy-docs && ls internal/docsfs/content/ shows guide-getting-started.md; make dev → /docs shows the Guides group with the smoke guide first and Reference below.
7. cd web && npm run build — passes.
8. Commit only your files (Makefile, docs/guides/, internal/api/docs.go, internal/api/docs_test.go, web/src/pages/Docs.tsx + helper/test), message: feat(swarmery): ✨ docs guides plumbing — snapshot glob, nav order, rail groups

Report back: go test output, vitest output, and the /api/docs JSON list order from the running dev daemon.
```

## Acceptance criteria

- [x] `make copy-docs` lands `guide-getting-started.md` in `internal/docsfs/content/`; `/api/docs` lists it first.
- [x] `go test ./internal/api -run TestDocs` green, including the new ordering case (guides → pinned reference → alphabetical).
- [x] `/docs` rail shows two groups (Guides, Reference) with pinned order; with zero guides embedded the rail degrades to a single Reference list; the empty-embed state is unchanged. *(Proven by unit test + code; the live browser render is DEFERRED — see below.)*
- [x] API response shape unchanged (`{slug,title,file}` — no new fields; existing `docs_test.go` cases untouched and green).
- [x] `cd web && npm run build` passes; the pure grouping helper is covered by a vitest case.

## Completion Report

**Status: DONE.** Commit `6107366` on `swarm/plan-356`.

### What shipped

Guides now ride the existing snapshot pipeline end to end, and the rail is two
groups — with the frozen `/api/docs` contract untouched: the daemon still returns
`{slug,title,file}` and only pins the *order*; the Guides/Reference split is
derived client-side from the `guide-` slug prefix.

| File | Change |
|---|---|
| `docs/guides/guide-getting-started.md` | **new** — smoke content, so the pipeline is testable before phase 3 fills it |
| `Makefile` | `copy-docs` also copies `docs/guides/guide-*.md` into the flat embed root |
| `internal/api/docs.go` | `docOrder` banded — guides 0–3, reference 10–14; `docRank` fallback fixed (below) |
| `internal/api/docs_test.go` | **+`TestDocsGuidesOrder`** — pins the three-band order through the real handler |
| `web/src/pages/docsRail.ts` | **new** — pure `groupDocs()`; empty groups dropped |
| `web/src/pages/docsRail.test.ts` | **new** — 6 cases |
| `web/src/pages/Docs.tsx` | rail renders one labelled `role="group"` per group; item markup, active styles and the empty state unchanged |

### Verification

- `go test ./internal/api -run TestDocs` → **ok** (4 tests); `go vet ./internal/api` clean.
- `npx vitest run src/pages/docsRail.test.ts src/lib/markdown.test.tsx` → **24 passed (24)**.
- `cd web && npm run build` → **passes**.
- `make copy-docs` → content dir holds the guide plus the 8 reference docs, and stays gitignored.
- **End-to-end against the REAL embedded FS through the real HTTP handler** (throwaway test, since starting a second daemon would have shared the operator's live SQLite store): `/api/docs` returned `guide-getting-started, onboarding, concepts, workflow, extending, neutrality, plugins, retro, usage` — guide first, pinned reference band next, unpinned alphabetical last.
- Two independent reviews. Spec: **APPROVED**. Quality: NEEDS CHANGES → 2 Important, both fixed before commit.

### Deviation from the doc's design — one, and it was load-bearing

The doc's §2 showed only the extended `docOrder` map. Implementing exactly that
would have introduced a **regression**: `docRank` returned `len(docOrder)` for any
unpinned slug, which with the new banded map is **9** — *below* the reference band's
10–14. `plugins`, `retro` and `usage` would have silently jumped ahead of
`onboarding`/`concepts`/`workflow`/`extending`/`neutrality` in the nav. The fallback
is now `math.MaxInt`, with a comment saying why a count is not an upper bound.
`TestDocsGuidesOrder` was written to fail on exactly this (it seeds an
alphabetically-first unpinned `aaa.md`) and did fail before the fix. Both reviewers
independently classified the change as necessary and correct.

### Review findings fixed before commit

1. *Important* — the Makefile appended `docs/guides/guide-*.md` to the `cp` line. Make's shell has no nullglob, so an **empty** guides dir would hand `cp` the literal pattern, failing `copy-docs` and therefore `make build` and `make dev`. Guides are copied by `find … -exec cp` now: zero matches is a no-op, and adding a guide still needs no Makefile edit. Verified with a zero-match run.
2. *Important* — the two group eyebrows were plain `<div>`s, so a screen reader got one undifferentiated run of links where sighted users see two sections. Each group is now `role="group"` with `aria-labelledby` pointing at its eyebrow.

### Accepted, not fixed (recorded deliberately)

- A reference doc mis-named `guide-*.md` would silently land in the Guides group. The prefix *is* the contract (Makefile, `docOrder`, and `docsRail.ts` all key off it) and it is documented in all three; an allowlist would just duplicate `docOrder`.
- Flattening `docs/` and `docs/guides/` into one embed dir means a future basename collision would have `cp` silently overwrite. No collision exists today.

### Deferred

- **The live `/docs` browser check** (doc task 6, `make dev`) — headless run, no browser. The two-group rail, its pinned order and the zero-guide collapse are proven by unit tests and by reading the code, and the API order is proven end-to-end against the real embed; what remains unproven is only that it *looks* right in a page. A second daemon was deliberately **not** started: it would have written to the operator's live SQLite store.
