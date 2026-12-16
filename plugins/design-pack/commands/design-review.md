---
description: Thin entry point for `/design-review <url|path> [--route <path>]` — read-only critique of an existing design. Validates the argument shape, then hands control to the `design-studio` skill in review mode. Writes no project file.
allowed-tools:
  - Bash
  - Read
  - Grep
  - Glob
---

# /design-review — score an existing design, honestly

## Usage

```
/design-review <url|path> [--route <path>]
```

Examples:

- `/design-review http://localhost:3000/pricing`
- `/design-review src/app/pricing/page.tsx`
- `/design-review ./mockups/landing.html`
- `/design-review . --route /pricing` — the project's own dev server, at that route

## What it does — and does not do

A **thin proxy**. It parses `$ARGUMENTS`, checks their shape, and delegates to
the `design-studio` skill (`plugins/design-pack/skills/design-studio/SKILL.md`)
in **review** mode. The skill captures the page at three widths, runs the slop
scan, reads the style census, scores eight dimensions with evidence and writes
`.design-studio/review.md`.

This command, and the review it starts, **never edit a project file**. A review
that "fixes the small ones along the way" is no longer a review: it ends with a
ranked list and the command that would act on it.

## Argument parsing

1. **`<url|path>`** (first positional, required) — exactly one of:
   - an `http(s)` URL that parses;
   - an existing file (`.html`, `.htm`, `.tsx`, `.jsx`, `.vue`, `.svelte`,
     `.astro`, `.css`) or directory.

   Missing → print usage and stop.
2. **`--route <path>`** — optional; must start with `/`. Meaningful with a
   directory argument: the skill serves the project (`design.devUrl` /
   `design.devCommand` when the project declares them) and opens that route.

```bash
case "$TARGET" in http://*|https://*) ;; *) [ -e "$TARGET" ] || echo "usage: /design-review <url|path> [--route /path]";; esac
```

## Delegation

Hand the target and route to `design-studio`, mode `review`. Nothing else is
decided here.

# How to use

## What it does

It gives you an honest, evidence-backed critique of a page that already exists: a score out of 32 across eight dimensions, a brand-blind test that names the competitors your page could be confused with, the slop scanner's findings, and the three changes that would move the score most. It never changes your code.

## When to use it

- A page works but feels generic or "AI-made", and you want to know exactly which choices cause that.
- Before a redesign, to get a baseline score and the findings the new direction has to answer.
- After a change, to check nothing slipped below the accessibility floor.

## When not to use it

- You want the page changed — use `/design-redesign` (it runs this review first anyway).
- You want to compare an implementation with a design export pixel by pixel — use the `design-verify` skill.

## How to invoke

```
/design-review <url|path> [--route <path>]
```

## Worked example

`/design-review http://localhost:3000` returns: total 13/32; brand-blind — could pass for three named project-management tools; P0: no reduced-motion path for the fade-ups; P1: purple-to-blue hero, eyebrow labels on five of six sections, three icon cards in a row, a "trusted by 10,000+ teams" line nobody can source. Top move: replace the template page order with one built around the visitor's first question. Next: `/design-redesign src/app/page.tsx`.
