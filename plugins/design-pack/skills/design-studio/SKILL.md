---
name: design-studio
description: "Use when the job is the design itself, not its handoff: judge how good and how distinctive an existing UI is, invent a new visual direction for a page or product, or redesign an existing screen so it stops looking like every other AI-built site. Triggers: \"review/critique/audit this design\", \"why does this look generic / like AI made it\", \"design a landing page / screen / site for…\", \"make it look unique, not template-y\", \"redesign this page\", /design-review, /design-new, /design-redesign. Three modes — review (read-only, scored, evidence per finding), new (subject-first direction → three contrasting routes → build), redesign (keep content and wiring, replace the visual system) — all ending in a slop scan, screenshots and a fresh-eyes review. NOT for pixel-matching an existing design export (use design-build / /design-implement), NOT for a one-property styling tweak, and NOT for functional UI testing with no design question (use browser-verification in core)."
version: "0.1.0"
owner: "swarmery-core"
docs:
  status: generated
---

# Purpose

Models design toward the average of everything they were trained on. Asked for "a modern
landing page" with nothing else, they return the same page every time: a purple-to-blue hero,
an eyebrow label over a gradient headline, three rounded feature cards with emoji icons,
invented social proof, Inter everywhere. Each choice is defensible in isolation; together they
say "nobody decided anything here".

This skill exists to make the decisions on purpose. Its premise is one sentence:

> **Distinctiveness comes from the subject, not from a style.** A design that could belong to
> any product says nothing about this one. A catalogue of trendy styles only moves the average
> somewhere else — the next generic look. So directions are mined from the product's own world
> (its materials, artefacts, vocabulary, era, users' rituals) and then pushed through a short
> list of hard constraints.

It runs in three modes that share one quality bar:

| Mode | Entry | Writes code? | Ends with |
|---|---|---|---|
| **review** | `/design-review` | never | a scored critique with evidence and a ranked fix list |
| **new** | `/design-new` | yes, after the direction is picked | a built page + `DESIGN.md` + scan + screenshots + fresh-eyes verdict |
| **redesign** | `/design-redesign` | yes, after the direction is picked | the same page, same content and wiring, new visual system, before/after |

Reference files, loaded only when the step that needs them runs:

- `references/slop-catalog.md` — the named defaults, tiered **floor / reflex / finish**, with the
  scanner's rule ids. Read it before judging or building anything.
- `references/direction-method.md` — subject mining, the five axes, three contrasting routes,
  the signature move, deriving palette and type from the subject.
- `references/critique-rubric.md` — eight scored dimensions, the brand-blind test, the report shape.
- `references/design-md-template.md` — the `DESIGN.md` a run leaves behind so the next session
  stays on-direction.

# Step 0 — Resolve the scripts and read the room

```bash
SCRIPTS_DIR="${CLAUDE_PLUGIN_ROOT:+${CLAUDE_PLUGIN_ROOT}/scripts}"
SCRIPTS_DIR="${SCRIPTS_DIR:-<this skill's directory>/scripts}"
```

Two helpers live there:

- `node "$SCRIPTS_DIR/slop-scan.mjs" <paths…> [--json] [--strict]` — static, no browser, no
  network. Exits 1 on any floor finding (with `--strict`, on reflex findings too).
- `node "$SCRIPTS_DIR/capture.mjs" --target <url|file|dir|zip> [--out .design-studio/shots]` —
  full-page screenshots at 1440, 768 and 390 wide plus `census.json` (families, sizes, colours,
  radii actually rendered). It uses the pack's pinned browser; the first run downloads it once.
  If it cannot run (exit 3, no network), say so and fall back to core's `browser-verification`
  skill or to reading the source — and record in the report that the critique is unrendered.

Then gather context, in this order, before any opinion:

1. **The project's `CLAUDE.md`** and, if it exists, **`DESIGN.md`** at the repo root (or the path
   the project's own docs name). An existing `DESIGN.md` is the direction of record: review
   checks drift against it, redesign changes it only with the operator's yes.
2. **`.claude/project.json` → `design` block, if present** — `design.tokensFile`,
   `design.componentsRoot`, `design.routesRoot`, `design.devUrl`, `design.devCommand`. This skill
   does not *require* the block (it is required only by `/design-implement`); when it is there,
   extend that token file and those components rather than inventing parallel ones.
3. **The stack** — framework, CSS approach, font loading, component library — from the manifest
   and a few representative files. A direction the stack cannot express is a bad direction.
4. **The brief.** Ask **one** message, only for what the files cannot tell you: who the visitor
   is, the one job the page must get them to do, the tone in three words, and what real
   material exists (product screenshots, photos, real numbers, real quotes). Anything skipped is
   inferred and **stated** as an assumption. Facts are never invented — see floor rule F-4.

# Mode: review

Read-only. Never edits a project file. Output is a report, in the chat and as
`.design-studio/review.md`.

1. **Capture.** `capture.mjs` on the URL (the project's `design.devUrl` route, a deployed page
   the operator named, or a local HTML file). Look at all three widths — the 390 shot is where
   most generic pages fall apart.
2. **Scan.** `slop-scan.mjs` over the files that render the page (route + the components it
   imports + the stylesheet / token file). Each finding is a *question*, not a verdict: a reflex
   finding with a written reason in `DESIGN.md` is a decision, not slop.
3. **Census.** From `census.json`: how many families, sizes, text colours, radii, shadows are in
   real use. Five font sizes used with intent beat eleven used by accident; four radii means
   nobody chose one.
4. **Score** with `references/critique-rubric.md`: eight dimensions, 0–4 each, every score tied
   to evidence (`file:line`, a screenshot region, a census number). Run the **brand-blind test**
   honestly — name the three competitors this page could be swapped with.
5. **Report**: the verdict in two sentences, the score table, the top three moves that would
   change the score most (not the longest list — the highest leverage), then the full findings
   ranked P0 (floor) → P3 (finish). End with which command would act on it: `/design-redesign`
   for a direction problem, targeted fixes for a craft problem.

Review mode stops there. It does not "just fix the small ones".

# Mode: new

1. **Mine the subject** (`direction-method.md` §1). List at least ten concrete things from the
   product's world — objects, documents, tools, places, sounds, rituals, vernacular type. Not
   adjectives. "Modern, clean, trustworthy" is not material; "the carbon-copy dispatch slip a
   courier signs" is.
2. **Three routes** (§2). Each route takes a different position on **at least three of the five
   axes** (type voice, colour strategy, density, structure, motion temperament), each names one
   **signature move** — the single thing a visitor would describe to a friend — and each states
   what it refuses. Three variations of one idea is one route.
3. **Pick.** Present the three as a compact block (name, the subject material it comes from,
   palette as hex, type pairing, signature move, one-line risk). In an interactive session the
   operator picks or redirects; headless or told to decide, pick the route that best serves the
   visitor's job and say why in one line. Never silently pick the safest.
4. **Write `DESIGN.md`** from `references/design-md-template.md` *before* building: tokens,
   type scale, the signature move, the reflexes this direction deliberately allows (with the
   reason), the do/don't list. It is the contract the build and every later session follow.
5. **Build**, hero first, in the project's stack. Tokens go into the project's token file (or a
   new one when the project has none) — colours and fonts in components come from tokens only
   (floor F-1). Real content; where material is missing, a clearly marked placeholder, never a
   plausible fake. Fonts are loaded properly, not assumed installed.
6. **Sweep** — see the shared sweep below.

# Mode: redesign

Same as **new**, with three changes:

- **Inventory first.** Before mining, list what must survive: every piece of content (copy,
  data, images), every behaviour (routes, forms, handlers, state, analytics hooks, test ids),
  and the accessibility the current page already has. Write it to `.design-studio/inventory.md`.
  A redesign that drops a form field or a `data-testid` is a regression, however good it looks.
- **Review first.** Run review mode on the current page, so the routes answer real findings
  and the before-score exists to compare against.
- **The direction may keep what is genuinely the product's own** — an established brand colour,
  a logo, a mascot. Keeping a brand asset is not slop; keeping a framework default is.

Then replace the visual system, not the behaviour: restyle, re-structure the layout and rewrite
markup where the direction needs it, but every inventory item is still present and wired at the
end. Ask before changing copy beyond what the direction needs (headline length, a removed
eyebrow); never change product facts.

Changing a **shared** component or a **global** token reaches screens outside this page. List
the other places that use it (grep `design.componentsRoot` / `design.routesRoot`, or the repo)
and get a yes before touching it; otherwise scope the change locally.

# Shared sweep (new and redesign)

Done is a loop, not a feeling:

1. `slop-scan.mjs --strict` on the changed files — zero floor findings, and every reflex finding
   either fixed or justified in `DESIGN.md` → *Deliberate exceptions*.
2. The project's own lint and type-check (from `design.verify` when present, otherwise the
   package scripts). Red means not done.
3. `capture.mjs` at three widths. Check by eye: headline + one sentence + primary action visible
   in the first 1280×800 viewport; nothing overflows at 390; focus is visible when tabbing.
4. **Fresh-eyes review.** Hand a reviewer **only** the screenshots, `DESIGN.md` and the rubric —
   not the build conversation, not your reasoning — and ask for the rubric scores and one word:
   `ship`, `fix`, or `rethink`. Use a subagent when the session can start one (this skill asks
   for it); otherwise re-read the screenshots cold after the build, rubric in hand, and say that
   the review was self-review. The builder acts on the word: `fix` → the listed fixes, then
   sweep again; `rethink` → back to the routes with the reason.
5. **Report**: what direction was built and why, before/after scores (redesign), screenshots,
   the scan summary, what is still placeholder, and what was not verified.

Budget: at most three sweep rounds unattended. A fourth means the direction is wrong or the
brief is missing something — stop and say which.

# Hard rules

- **Floor never ships** (`slop-catalog.md` → Floor): tokens-only colour and type, visible
  focus, reduced-motion path, no invented facts or social proof, readable contrast, no
  horizontal overflow at 390, primary action above the fold.
- **No style catalogue as a crutch.** Named aesthetics ("brutalist", "glassmorphism", "bento")
  are vocabulary for describing a route, never a substitute for mining the subject.
- **Do not copy a living brand.** Studying how a known site solves something is fine; shipping
  its palette, type, layout and signature move together under another name is a clone. A route
  that is recognisably someone else's product is rejected.
- **Review mode writes nothing** to the project. New and redesign never commit, branch or push
  — that stays with the operator.
- **No new dependency** (animation library, UI kit, font service) without saying so in the
  routes block and getting it past the pick step.

# How to use

## What it does

It is the design judgement half of design-pack. It can score an existing interface for quality and for how generic it looks, invent a new visual direction that comes from the product's own world instead of the usual AI defaults, or redesign an existing page while keeping its content and behaviour. Every mode backs its claims with a static slop scan, real screenshots at three widths, and a review by a reader who did not see the build.

## When to use it

- A page works but looks like every other AI-built site, and you want to know exactly why — `/design-review`.
- You need a new landing page, screen or small site and want a real direction, not the template — `/design-new`.
- You want an existing page to look and feel different without breaking its forms, routes or tests — `/design-redesign`.
- You want a `DESIGN.md` written so later sessions keep the same direction.

## When not to use it

- You already have a finished design export and need it implemented pixel-accurately — use `/design-implement` (the `design-build` skill).
- You want one property changed (a padding, a hover colour) — just ask for it.
- You want behaviour tested with no design question — use the `browser-verification` skill in core.

## How to invoke

```
/design-review   <url|path> [--route <path>]
/design-new      "<brief>" [--route <path>] [--out <dir>]
/design-redesign <path|route> [--keep-brand]
```

Or ask in plain words — "critique this page", "design a landing page for …", "redesign the pricing page so it doesn't look AI-made".

## Worked example

`/design-redesign src/app/pricing/page.tsx`: the skill reads `CLAUDE.md` and the `design` block, inventories the page (three plan cards, a toggle, a checkout handler, four test ids), reviews the current page (score 14/32, brand-blind: interchangeable with three named competitors; scan: purple gradient, eyebrow labels, `transition-all`, no reduced-motion path). It mines the product's world, proposes three routes that differ on type, colour, density, structure and motion, and waits for a pick. After the pick it writes `DESIGN.md`, rebuilds the page in the project's components and tokens, runs the strict scan, lint and type-check, captures three widths, and gets a fresh-eyes `ship`. The report shows before/after screenshots, 14 → 27, and that every inventory item is still wired.
