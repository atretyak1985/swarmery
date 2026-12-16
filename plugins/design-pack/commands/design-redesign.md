---
description: Thin entry point for `/design-redesign <path|route> [--keep-brand]` — replace an existing page's visual system while keeping its content and wiring. Validates the argument shape, then hands control to the `design-studio` skill in redesign mode.
allowed-tools:
  - Bash
  - Read
  - Grep
  - Glob
  - Edit
  - Write
---

# /design-redesign — same page, same behaviour, a direction of its own

## Usage

```
/design-redesign <path|route> [--keep-brand]
```

Examples:

- `/design-redesign src/app/pricing/page.tsx`
- `/design-redesign /pricing` — resolved under `design.routesRoot` when the project declares it
- `/design-redesign src/pages/index.astro --keep-brand`

## What it does — and does not do

A **thin proxy**. It parses `$ARGUMENTS` and delegates to the `design-studio`
skill (`plugins/design-pack/skills/design-studio/SKILL.md`) in **redesign**
mode: inventory everything that must survive (content, routes, forms,
handlers, test ids, existing accessibility), review the current page for a
baseline score, propose three routes that answer the review's findings, then
rebuild the visual system and sweep — strict slop scan, lint and type-check,
before/after screenshots, a fresh-eyes review, and a check that every inventory
item is still present and wired.

It asks before touching a shared component or a global token used elsewhere,
never changes product facts in the copy, and does not commit, branch or push.

## Argument parsing

1. **`<path|route>`** (required) — an existing file or directory, or a route
   starting with `/`. Missing → print usage and stop.
2. **`--keep-brand`** — optional flag. The established brand assets (logo,
   brand colour, brand typeface) are fixed inputs to every route rather than
   candidates for change.

```bash
case "$TARGET" in /*) ;; *) [ -e "$TARGET" ] || echo "usage: /design-redesign <path|/route> [--keep-brand]";; esac
```

## Delegation

Hand the target and the flag to `design-studio`, mode `redesign`.

# How to use

## What it does

It gives an existing page a new visual direction without breaking it. First it lists everything the page must keep — copy, data, forms, routes, handlers, test ids — and scores the current design. Then it proposes three routes drawn from the product's own world, rebuilds the page's look in your stack after you pick one, and proves the result: slop scan, lint and type-check, before/after screenshots, an independent review, and every inventory item still wired.

## When to use it

- A page works but looks like a template or like every other AI-built site.
- A review (`/design-review`) said the problem is the direction, not a few details.
- You want the visual system replaced but cannot afford to lose a form field, an analytics hook or a test id.

## When not to use it

- You only need a few fixes from a review — make them directly.
- You have a finished design export to match — use `/design-implement`.
- There is no page yet — use `/design-new`.

## How to invoke

```
/design-redesign <path|route> [--keep-brand]
```

## Worked example

`/design-redesign src/app/pricing/page.tsx --keep-brand` inventories three plan cards, a monthly/yearly toggle, a checkout handler and four test ids; scores the current page 14/32; keeps the logo and brand green; proposes three routes; and after your pick rebuilds the page. It reports 14 → 27, before/after screenshots at three widths, a clean strict scan, and that all inventory items are still present.
