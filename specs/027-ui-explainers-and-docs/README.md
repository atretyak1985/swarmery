# In-UI explainers + concept documentation

**Started:** 2026-07-28 · **Status:** archived

**Task id:** `2026-07-28-ui-explainers-and-docs`
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`, plus the marketplace `docs/` tree)
**Branch:** `feat/ui-explainers-and-docs` (off `dev`)

---

## Objective

swarmery's control plane has accumulated ~25 pieces of vocabulary that are meaningless to anyone who
did not implement them: `Handoff`, run outcome, phase blockers, the verify knob, playbook stages,
plugin drift, attach/detach, proc badge. Today the explanation for each lives in one of three
inconsistent places — a bare `title="…"` attribute, a page-local `HOW_IT_WORKS` array duplicated
across pages, or nowhere at all.

This task establishes **one registry** of concept explanations, surfaces it in the UI through a
clickable `(?)` / `(!)` affordance, and backs it with committed documentation covering both the
control plane's concepts and how the plugin marketplace actually works.

The intent is not decoration. Every entry answers three questions in order: **what is this**, **what
should I do about it**, and **where do I read more**.

## Design decisions

| # | Decision | Grounding |
|---|----------|-----------|
| 1 | Content lives in a typed TS registry (`web/src/lib/glossary.ts`), not behind an API. | `internal/docsfs/content/` is **gitignored** (`internal/docsfs/docsfs.go:4-8`); a daemon-served glossary would render empty tooltips on any tree where `make copy-docs` has not run — CI, fresh clones, `mock` mode. |
| 2 | No markdown→TS codegen step. | Codegen buys one source of truth at the cost of a build step plus a CI "did you regenerate?" check. A single drift test (decision 8) buys the same guarantee with no new tooling. |
| 3 | `tone` (`explain` → `?`, `action` → `!`) is a **property of the concept in the registry**, never a component prop. | Makes "`!` is only for things demanding action" structurally unbreakable instead of a convention that erodes. A concept cannot be `?` on one page and `!` on another. |
| 4 | `<Explain>` is **click-only**, on a real `<button>`. | The existing `HoverTip` is deliberately pointer-only and documents why it needs no focus handling (`web/src/components/HoverTip.tsx:1-5`) — acceptable for dense data rows, wrong for an explainer the user is meant to deliberately open. Click gives keyboard access, Escape-to-close, and touch support for free. |
| 5 | `HoverTip`'s positioning math is extracted to `useAnchoredLayer`; `HoverTip` is rewritten on top of it and keeps its two `CallTree` call sites. | The portal + viewport-clamp logic (`HoverTip.tsx:55-65`) is the only non-trivial part and is needed identically by both. Duplicating it would be the third copy of a positioning routine in this tree. |
| 6 | Both page-local `HOW_IT_WORKS` arrays move into the registry as `steps[]`; the pages keep rendering them inline. | `web/src/pages/PlanningMode.tsx:46` and `web/src/pages/Playbooks.tsx:21` hold structurally identical arrays with a comment on each saying it exists so the page "doubles as the feature's documentation". The inline block is good onboarding on an empty screen — the duplication is the defect, not the placement. Once in the registry the same steps are also reachable as a popover from pages that have no room for the block (Board task drawer). |
| 7 | A bare `title=` is removed **only** on elements that receive an `<Explain>`. | Two tooltips on one element (native + ours, with different text) is worse than either alone. The remaining `title=` uses on Analytics/Retro/Serena/Memory/Approvals are out of scope — sweeping them would touch files this task has no other reason to open. |
| 8 | The glossary↔docs drift guard is a **Go test in `internal/docsfs`**, not vitest. | `tools/swarmery/web/package.json` has no JS test runner at all (`dev`/`build`/`preview`/`screenshots`); adding vitest for one assertion is disproportionate. `internal/docsfs` is one of three paths excluded from the CI coverage floor (`.github/workflows/swarmery-ci.yml:53`), so the test costs nothing in coverage math, and it runs under the existing `make test`. |
| 9 | Markdown headings become real `<h2>`–`<h5>` carrying `id={slug(text)}`, and `Docs.tsx` scrolls to `location.hash`. | `web/src/lib/markdown.tsx:164-179` renders every heading as a `<div>` with no `id`. Without this, the registry's `doc: { slug, anchor }` deep links land at the top of the page and the "Read more →" affordance is a lie. |
| 10 | All explainer copy is **English**; quoted UI labels stay verbatim in whatever language the button uses. | The UI, code comments and existing docs are English. `PlanningMode`'s steps quote two real Ukrainian button labels (`web/src/pages/planning/RunningPlanPanel.tsx:125,133`) — those stay as they are, because they are the literal strings on screen. |

## Content model

```ts
type Tone = 'explain' | 'action';

interface Concept {
  term: string;                                 // 'Handoff'
  short: string;                                // 1–2 sentences, always visible
  tone: Tone;
  actions?: string[];                           // "what to do"
  steps?: { title: string; body: string }[];    // absorbs both HOW_IT_WORKS arrays
  facts?: { label: string; value: string }[];   // thresholds, paths, env vars
  doc?: { slug: string; anchor: string };       // → /docs/{slug}#{anchor}
}

export const CONCEPTS = { /* … */ } satisfies Record<string, Concept>;
export type ConceptId = keyof typeof CONCEPTS;
```

`satisfies` + `keyof typeof` make an unknown id a compile error under the `tsc --noEmit` that already
gates `npm run build` — the reason a TS registry was chosen over a runtime-fetched one.

## Wave 1 coverage

**Ten** concepts — every one verified to exist on `dev`, and every one a thing a competent user
cannot infer from its label:

| Surface | Concepts |
|---------|----------|
| `SessionCard.tsx` (inside `HandoffChip`, `ContextBadge`) + `ProcBadge.tsx` | `handoff`, `fat-session`, `proc-badge` |
| `Sessions.tsx` (page header) | `kill-vs-stop` |
| `ProjectActions.tsx` | `attach-detach` |
| `SessionDetail.tsx` (beside `OutcomePicker`) | `session-outcome` |
| `Playbooks.tsx`, `PlaybookPicker.tsx` | `playbook-stages`, `verify-knob`, `worktree` |
| `PlanningMode.tsx` | `planning-mode` (steps) |

**Placement rule: an explainer must never become a column.** A concept whose chip renders in an
exceptional state can live on the row — `handoff` only appears when a brief exists, `proc-badge` only
when the process is orphaned or dead, `ContextBadge` only past 150k. A concept attached to a control
that renders on *every* row cannot: the Stop/Kill distinction is therefore explained once, in the
Sessions page header, not beside each row's button.

`proc-badge` is the **only** wave-1 concept with `tone: 'action'` — an orphaned or dead process is
the one state in this set that demands the operator do something (reattach or kill). Everything else
is reference.

### Deliberately excluded, with reasons

- **`plugin-drift`** — a concurrent session is building it right now on `feat/plugin-drift-visibility`
  (`internal/plugindrift/` landed at `104a588`; the UI has not). Explaining a component that does not
  exist yet would collide.
- **`run-outcome`, `phase-blockers`** — these live on `feat/phase-run-diagnostics`
  (`internal/phasediag` is **absent from `dev`**, confirmed by `ls tools/swarmery/internal`). They
  were in the first draft of this plan and are removed on that evidence: a plan may not document an
  API that is not on the base branch.

All three are wave 2's first entries, unblocked the moment their branches merge.

**Update at execution close:** `dev` was merged into this branch after the phases landed, which
brought both `HandoffChip` (`af89bf9`) and the plugin-drift UI (PR #132). `handoff` was placed at
that point, completing wave 1 at ten of ten. `plugin-drift` remains a wave-2 entry — it is now
placeable, but adding it here would have widened an already-reviewed scope.

Everything else in the vocabulary — retro scorecards, approval presets, `resolved_elsewhere`, cost
and usage windows, session tri-state, the plan tick contract, hooks, templates, memory — is
deliberately deferred to a second wave once the mechanics are proven on these ten.

## Documentation deliverables

- **`tools/swarmery/docs/concepts.md`** (new) — one `## <Term>` section per `ConceptId`. The tooltip
  is a *compression* of the section, not a copy: the doc carries the reasoning and the edge cases
  (for `Handoff`: the `RegrowthDelta` cooldown, the two-hour `ActivityWin`, the three-per-tick cap,
  `SWARMERY_HANDOFF_MODEL`), all sourced from `tools/swarmery/internal/handoff/handoff.go:23-41` and
  `tools/swarmery/cmd/swarmery/main.go:913-958`.
- **`docs/PLUGINS.md`, `docs/ONBOARDING.md`** — marketplace mechanics that currently exist only as
  tribal knowledge: `enabledPlugins` in a consumer's `.claude/settings.json`, why `plugin.json`
  semver must be bumped for `/plugin update` to reach consumers, the **cache vs `--plugin-dir`**
  distinction (edits under `plugins/**` are *not* what a session runs — it runs
  `~/.claude/plugins/cache`), the graduation rule, and the per-project toggles exposed by the
  dashboard.
- **Plumbing:** `tools/swarmery/Makefile:41` adds `docs/concepts.md` to `copy-docs` (it already
  copies `docs/retro.md`, so the pattern exists); `internal/api/docs.go:36` gains a `docOrder` entry
  so the new doc lands in a sensible nav position rather than alphabetically at the end.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Content model, `useAnchoredLayer`, `<Explain>` / `<HowItWorks>`, registry | `phase-1-glossary-registry-and-explain.md` | — |
| 2 | Wave-1 placement across the UI + `title=` migration | `phase-2-wave-1-ui-placement.md` | 1 |
| 3 | `concepts.md`, docs plumbing, heading anchors, drift test | `phase-3-concepts-doc-and-drift-guard.md` | 1 |
| 4 | Marketplace documentation | `phase-4-marketplace-docs.md` | — |

**Critical path:** 1 → 2 (or 1 → 3; phases 2 and 3 are independent of each other and can run in
parallel once phase 1 lands the registry). **Phase 4 touches only `docs/*.md` and shares no file
with any other phase — it can run at any time, including first.**

## Risks

| Risk | Mitigation |
|------|------------|
| The registry becomes a dumping ground and tooltips grow into essays. | `short` is the only required prose field; anything longer belongs in `concepts.md` behind "Read more →". Phase 1 sets a hard budget: `short` ≤ 220 characters, `actions[]` ≤ 4 entries. |
| `!` spreads to non-urgent concepts and stops meaning anything. | Decision 3 puts `tone` in the registry, so misuse is a visible one-line diff in a single reviewable file rather than a scattered prop. Wave 1 ships exactly one `action` concept (`proc-badge`). |
| The tree moves under the plan — another session is committing to this repo concurrently. | Observed during planning: the checkout switched from `feat/phase-run-diagnostics` to `feat/plugin-drift-visibility` mid-session, and `components/RunOutcomeModal.tsx` disappeared between two directory listings. Every phase doc therefore anchors on **grep-able strings**, not line numbers, and phase 2 opens by re-verifying each target still exists. |
| Heading-id changes in `markdown.tsx` regress existing doc rendering. | `markdown.tsx` is shared by `/docs`, the Handoff card, plan docs and memory views. Phase 3 keeps the visual classes byte-identical and changes only the element tag plus an added `id`, verified by `web/scripts/screenshot.mjs` in mock mode. |
| Docs and registry drift the moment someone adds a concept. | The bijection test (decision 8) fails the build in both directions — a concept with no doc section, and a doc section for a deleted concept. |
| The `<Explain>` popover is clipped or mispositioned inside the right rail. | It reuses `useAnchoredLayer`, i.e. the same portal + viewport clamp already proven by `HoverTip` in the rail's overflow context. |

## Definition of Done

- [x] `web/src/lib/glossary.ts` holds all ten wave-1 concepts; `ConceptId` is derived, not hand-written.
- [x] `<Explain id>` renders `?` for `explain` and `!` for `action`, opens on click and on `Enter`/`Space`, closes on `Escape` and on outside click, and exposes `aria-expanded` + `aria-controls`. (Corrected from `aria-describedby` during phase 1: the button *controls* a disclosure panel, it is not *described by* one.)
- [x] `HoverTip` and `<Explain>` share one positioning implementation; `CallTree`'s two call sites are unchanged in behaviour.
- [x] Neither `PlanningMode.tsx` nor `Playbooks.tsx` declares a local `HOW_IT_WORKS` array; both read from the registry and render identically to today.
- [x] Every wave-1 element carrying an `<Explain>` has had its overlapping `title=` removed.
- [x] `tools/swarmery/docs/concepts.md` exists with one section per `ConceptId` and is served at `/docs/concepts`.
- [x] "Read more →" scrolls to the correct heading — heading anchors resolve.
- [x] `docs/PLUGINS.md` and `docs/ONBOARDING.md` cover `enabledPlugins`, semver + `/plugin update`, cache vs `--plugin-dir`, the graduation rule, and dashboard toggles.
- [x] The drift test fails on a concept without a doc section **and** on a doc section without a concept (both directions proven by a deliberate temporary break).
- [x] `make test` passes; the gated coverage floor stays ≥ 70%.
- [x] `cd web && npm run build` passes (`tsc --noEmit` included).
- [x] New `docs/*.md` prose uses neutral placeholders (`apps/<mainApp>`, `<envAlias>`). Note this is a **review check, not an automated gate**: `scripts/scan-flavor.sh` scans `plugins/` only (`scripts/scan-flavor.sh:19-21`), and this task changes no file under `plugins/`.
