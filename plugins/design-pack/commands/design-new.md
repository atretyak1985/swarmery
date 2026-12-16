---
description: Thin entry point for `/design-new "<brief>" [--route <path>] [--out <dir>]` — design a new page or screen with a direction mined from the product's own world. Validates the argument shape, then hands control to the `design-studio` skill in new mode.
allowed-tools:
  - Bash
  - Read
  - Grep
  - Glob
  - Edit
  - Write
---

# /design-new — a new design that could only belong to this product

## Usage

```
/design-new "<brief>" [--route <path>] [--out <dir>]
```

Examples:

- `/design-new "landing page for a neighbourhood bakery's pre-order app" --route /`
- `/design-new "settings screen for the admin area" --route /admin/settings`
- `/design-new "one-page site for a jazz trio" --out ./site` — no project yet, a standalone page

## What it does — and does not do

A **thin proxy**. It parses `$ARGUMENTS` and delegates to the `design-studio`
skill (`plugins/design-pack/skills/design-studio/SKILL.md`) in **new** mode:
mine the subject, propose three contrasting routes, pick one (the operator, in
an interactive session), write `DESIGN.md`, build in the project's stack, then
sweep — strict slop scan, lint and type-check, screenshots at three widths and a
fresh-eyes review.

It does not commit, branch or push, and it does not add a dependency (UI kit,
animation library, font service) without naming it in the routes block first.

## Argument parsing

1. **`"<brief>"`** (required) — free text, at least a few words. Missing or
   empty → print usage and stop. The skill asks one follow-up message for
   what the brief and the repository cannot tell it.
2. **`--route <path>`** — optional; must start with `/`. Where the page lives in
   the project.
3. **`--out <dir>`** — optional. Build a standalone page (HTML + CSS) in that
   directory instead of inside a project. Mutually exclusive with `--route`.

```bash
[ -n "$BRIEF" ] || echo 'usage: /design-new "<brief>" [--route /path] [--out dir]'
```

## Delegation

Hand the brief, route and out directory to `design-studio`, mode `new`.

# How to use

## What it does

It designs a new page or screen from a short brief. Instead of reaching for the usual template, it lists concrete things from the product's own world, turns them into three visual routes that differ in type, colour, density, structure and motion, and lets you pick. Then it records the direction in `DESIGN.md`, builds the page in your stack, and checks it with the slop scanner, your lint and type-check, real screenshots and an independent review.

## When to use it

- You need a landing page, screen or small site and want it to look like this product and nothing else.
- You are starting a project and want a design direction written down before the UI grows.
- You want three genuinely different options to choose from, not three variations of one.

## When not to use it

- You already have a finished design export — use `/design-implement`.
- The page exists and you want it to look different — use `/design-redesign`, which keeps its content and wiring.

## How to invoke

```
/design-new "<brief>" [--route <path>] [--out <dir>]
```

## Worked example

`/design-new "pre-order app for a neighbourhood bakery" --route /` mines kraft paper, the paper order ticket on a spike, chalkboard menus and 5 a.m. ovens, and proposes "Order Ticket" (mono type, ticket-pink signal colour, prices on perforated tickets), "Chalkboard" (dark ground, hand-lettered display face, dense menu) and "Shop Window" (big photography, one serif, very sparse). You pick "Order Ticket"; it writes `DESIGN.md`, builds the page, passes the strict scan, and reports screenshots and a fresh-eyes `ship`.
