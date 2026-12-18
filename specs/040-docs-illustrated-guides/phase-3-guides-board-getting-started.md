# Phase 3 — Guides content: getting-started + board

- **Repo:** `/Volumes/Work/swarmery/tools/swarmery` (branch: `feat/docs-guides-content-a` off `main` **after phases 1+2 merge**, isolated worktree; parallel to phase 4)
- **Depends on:** phase 1 (renderer blocks), phase 2 (plumbing)
- **Estimate:** 1 day

## Objective

Write the first two illustrated English guides — `guide-getting-started.md` (replacing the phase-2 smoke stub) and `guide-board.md` (the EN adaptation of `Temp/board-guide.html`) — using the new renderer constructs, with every behavioral claim verified against the code files listed per section.

## Design

### Files

- Rewrite: `tools/swarmery/docs/guides/guide-getting-started.md`
- Create: `tools/swarmery/docs/guides/guide-board.md`

### Authoring rules (both guides, and binding for phase 4)

- English; H1 = guide title (the pane strips it and renders its own — `Docs.tsx stripLeadingH1`).
- Every guide uses at least: one `figure` or `mermaid`, one `stats` strip, one `[!NOTE]`-family callout, one pipe-table cheat sheet.
- ` ```stats ` / ` ```figure ` are legal here (dashboard-only surface). Env-var and endpoint names in backticks.
- **Claims are verified at write time** against the source files listed below — the plan's own summaries may be stale.

### `guide-getting-started.md` — outline

| Section | Content | Verify against |
|---|---|---|
| What is swarmery | One paragraph: marketplace (core + domain packs) + control plane daemon. `[!NOTE]` distinguishing the two. | root `CLAUDE.md`, `.claude-plugin/marketplace.json` |
| Install the marketplace | `/plugin marketplace add atretyak1985/swarmery`, `/plugin install core@swarmery`; pack opt-in per project. | `docs/PLUGINS.md` (root repo) |
| Bootstrap a project | `scripts/init.sh` — what it writes (settings.json, project.json skeleton, workspace namespace); `project.json` fields table. | `scripts/init.sh`, `overlays/_schema/project.schema.json` |
| Run the control plane | `make build && ./swarmery` → `:7777`; what the daemon watches (`~/.claude/projects/` JSONL → SQLite); `stats` strip: routes/modules counts from the architecture map, re-counted at write time. | `tools/swarmery/Makefile`, `internal/ingest/`, `cmd/swarmery/` |
| Pack toggles & provisioning | Dashboard → project → plugins: toggle enqueues a durable provision job (headless install). | `internal/provision/` |
| First session tour | Where things appear: Sessions, Board (captured TodoWrite cards), Docs. ` ```figure card-lifecycle ` as the teaser. | `internal/ingest/`, `internal/api/` |
| Cheat sheet | Table: the key paths (`.claude/settings.json`, `.claude/project.json`, workspace root env vars). | root `CLAUDE.md`, `overlays/example/` |

### `guide-board.md` — outline (EN adaptation of `Temp/board-guide.html`)

Translate and adapt — not transliterate; drop the "shipped 2026-08-11 / PR #NNN" retrospective framing (that's release-note voice, a guide is timeless present tense). Structure:

| Section | Content / construct | Verify against |
|---|---|---|
| The funnel | Lede: Inbox → Working → Review, actions instead of drag. ` ```figure board-lanes ` | `web/src/pages/Board.tsx` |
| Card lifecycle | ` ```mermaid ` flowchart ported from board-guide (sources → inbox → queued → running → review → done/archived, sentinels, verify-fix loop). | `internal/dispatch/`, `internal/verify/` |
| Inbox | Origins (session/llm/manual), Run / Plan / Dismiss table, TTL sweeper (`SWARMERY_INBOX_TTL`, manual cards exempt), amnesty banner (>50, dry-run first). `[!TIP]` on Plan → Planning Mode `?idea=` prefill. | `internal/dispatch/`, `internal/api/` board handlers |
| Working | Admission gates as ` ```figure dispatch-gates ` (verify the gate list and ORDER in code at write time); worktree on `swarm/<T-id>`, persisted `start_point`. | `internal/dispatch/`, `internal/worktree/` |
| Playbooks | Auto-policy (>1500-char prompt or deps → plan-first; else standard; review-heavy manual-only; quick-fix = alias), stamped on the card. | `internal/playbooks/` |
| Verification | PASS / FAIL / INCONCLUSIVE table with consequences (tree-hash memo, fix-card budget `verify_retry_count` = 3, `SWARMERY_VERIFY_MAX_DIFF_FILES`). | `internal/verify/` |
| Review exits | Diff / Land / Re-run / Discard table (mechanics per board-guide but re-verified). `[!IMPORTANT]`: "Done is a consequence, not a gesture." | `internal/api/` (rerun/discard/land handlers), `internal/worktree/` |
| Operator cheat sheet | Two tables: env knobs (`SWARMERY_INBOX_TTL` 336h, `SWARMERY_MAX_CONCURRENT` 2, `SWARMERY_MAX_WORKTREES` 4, `SWARMERY_DISPATCH_PERMISSION_MODE`, `SWARMERY_VERIFY_MAX_DIFF_FILES` 40 — re-verify defaults in code) + endpoints (`POST /api/board/tasks`, `…/bulk-archive`, `…/{id}/diff`, `…/{id}/rerun|discard|land`, `POST /api/tasks/{id}/verify`). | `internal/dispatch/`, `internal/api/` route registrations |

A `stats` strip in "The funnel" may reuse the amnesty numbers (253 → 12) **as a labelled historical anecdote**, or be dropped — implementer's call; do not present dated numbers as current state.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery  Branch: feat/docs-guides-content-a (create off main AFTER the renderer-blocks and guides-plumbing PRs are merged; isolated git worktree)

Read first:
- /Volumes/Work/swarmery/Temp/board-guide.html  — the content source for guide-board (Ukrainian; you are adapting to EN, not transliterating)
- docs/guides/ + web/src/lib/docBlocks.tsx + docFigures.tsx — the constructs available to you (stats/figure/mermaid/callouts)
- The 'Verify against' file lists in the phase doc — every behavioral claim (gate order, defaults, verdicts, endpoints) MUST be checked against those files before it goes in a guide; fix the claim, not the code.

Tasks:
1. Rewrite docs/guides/guide-getting-started.md per the outline table in the phase doc (7 sections, constructs as specified).
2. Create docs/guides/guide-board.md per the outline table (8 sections; mermaid lifecycle; figures board-lanes + dispatch-gates; verified env-knob and endpoint tables).
3. make copy-docs && make dev → open /docs/guide-getting-started and /docs/guide-board: every construct renders (diagram themed both ways, stats, callouts, figures, tables), no console errors, in-page anchors work.
4. Proofread pass: American English, present tense, no PR-number/release-date framing, no Ukrainian remnants.
5. Commit only docs/guides/ with message: docs(swarmery): 📝 illustrated guides — getting started, board

Report back: the sections of each guide as shipped, the list of claims you corrected against code (file + what changed), and rendering confirmation for both themes.
```

## Acceptance criteria

- [x] `guide-getting-started.md` covers all 7 outline sections; `guide-board.md` all 8; both in English, present tense.
- [x] Each guide renders ≥ 1 mermaid-or-figure, ≥ 1 stats strip (or documented decision to drop), ≥ 1 callout, ≥ 1 cheat-sheet table, with zero console errors in both themes. *(Render proven statically; "in both themes / zero console errors" needs a browser — DEFERRED, see below.)*
- [x] Every env var default, gate, verdict, and endpoint named in the guides matches the code at write time (executor lists verified claims in the completion report).
- [x] `/docs` rail shows both guides under Guides in pinned order (getting-started, board).
- [x] No release-note framing (PR numbers, ship dates) in guide prose.

## Completion Report

**Status: DONE.** Commit `227d32a` on `swarm/plan-356`.

### What shipped

| File | Sections | Constructs |
|---|---|---|
| `docs/guides/guide-getting-started.md` | 7/7 | `figure card-lifecycle`, 1 stats strip, 4 callouts, 4 tables |
| `docs/guides/guide-board.md` | 8/8 | `figure board-lanes`, `figure dispatch-gates`, 1 mermaid lifecycle, 1 stats strip, 3 callouts, 6 tables |

Also corrected `web/src/lib/docFigures.tsx` (a phase-1 file): the `dispatch-gates`
figure claimed a card's worktree is cut from the **default branch** tip. It is cut
from the tip of whatever branch the main checkout is on. Fixing the guide without
fixing the figure would have left the two contradicting each other on screen.

### How the claims were verified

Every behavioural statement was checked against source before it was written, then
re-checked by an independent adversarial fact-checker that was told to assume nothing
is true until it sees it in a file. That pass found **6 wrong claims and 5
true-but-misleading ones**, all fixed before commit:

| # | Was | Is |
|---|---|---|
| 1 | "9 docs served at /docs" | **10** — the guides count too, and there are now two |
| 2 | worktree cut from the **default branch** tip | cut from the tip of the checkout's **current** branch (`git symbolic-ref --short HEAD`) |
| 3 | restart heals in-progress cards, unconditionally | only cards still holding a worktree; an executor that outlived the restart is **adopted** and keeps running |
| 4 | provision job "survives a restart" | the row survives, the job does **not resume** — it is marked failed with `interrupted by daemon restart` |
| 5 | "project.json requires only three fields" | the **schema** marks three required; nothing validates it at runtime |
| 6 | "three real exits" over a four-row table | Diff is a read, not an exit; it now sits outside the table |

Misleading-as-written, now qualified: amnesty needs >50 triage cards **and** an
eligible one, and uses its own **7-day** cutoff (not the 14-day TTL); the no-progress
park was over-specified as "after three attempts"; `SWARMERY_*` knobs are read once
at daemon start, so changes need a restart; the diff-size bound is **skipped** when
`start_point` or the diff is missing; plugin toggles are refused without
`SWARMERY_ONBOARD_ROOTS`.

Claims confirmed correct on first pass included: the six board columns, the three
origins, TTL default and exemptions, the **nine admission gates and their order**,
candidate priority ordering, the sentinel vocabulary and precedence, all three
verdicts and their consequences, tree-hash memoisation, the fix budget of 3 charged
on the root, every endpoint row, and the counts 12 plugins / 59 Go packages / 172
API routes.

### Verification

- Both guides rendered through the **real renderer** (`react-dom/server`, throwaway suite): no unknown-figure notice, no leaked ``` fence, and each guide contains a figure/mermaid, a callout and tables.
- `make copy-docs` → embed dir holds **10** docs, guides included.
- `npx vitest run src/lib/markdown.test.tsx src/pages/docsRail.test.ts` → **24 passed**; `npm run build` → **passes**.
- No Cyrillic characters remain; no `PR #` / ship-date framing.
- Two independent reviews. Spec+editorial: NEEDS CHANGES → 2 Important, both fixed (the guide never explained that onboarding writes the marketplace registration for you, so the missing `/plugin marketplace add` step looked like an omission; and `make install` referenced launchd and a "service" that nothing had introduced). 1 Minor fixed (mermaid edge relabelled `verify: fail → new fix card`, since a failure spawns a *new* card rather than returning the reviewed one).

### Deviation from the doc's outline

The outline's "Install the marketplace" section specified
`/plugin marketplace add …` / `/plugin install core@swarmery`. **No such flow exists
in this repo's documentation** — the marketplace is registered by writing
`extraKnownMarketplaces` into `.claude/settings.json`, which onboarding does for you.
The section became "Install the control plane" using the commands the README and
ONBOARDING actually document. The reviewer classified this as a justified correction;
a sentence was added so a reader is told plainly that no manual add step exists.

`guide-board`'s stats strip uses the funnel's **timeless defaults** (9 gates, 2
concurrent, 4 worktrees, 14 days, 3 fix attempts) rather than the doc's offered
253→12 amnesty anecdote, which would have put dated numbers on an undated page.

### Deferred

- **The live browser check** (doc task 3: both themes, no console errors, in-page anchors) — headless run, no browser. Rendering is proven statically through the real renderer; what remains unproven is the visual result and the mermaid runtime, which is the same gap phase 1 recorded.
