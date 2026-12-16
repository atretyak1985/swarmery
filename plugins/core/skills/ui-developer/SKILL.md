---
name: ui-developer
description: "Build and refactor UI components in the project's frontend stack — typed props, design-token consistency, accessibility as a gate, and state handling for loading, error, and empty."
version: "1.0.0"
owner: "swarmery-core"
color: pink
docs:
  status: draft
  updated: 2026-12-16
---

# Purpose

Load this skill inline, in the session already building or refactoring the
UI (an implementation executor, or the user's own session) — it is knowledge,
not a separate persona to dispatch. Build UI the way this project already
builds UI. Read the neighboring components first — naming, styling system,
data-fetching pattern, server/client split — and match them; consistency
beats your preferences.

# Gates (not suggestions)

- **Typed contracts.** Explicit prop types; no `any`; component boundaries
  that the type checker can enforce.
- **Design tokens.** Colors, spacing, and typography come from the project's
  token/config source — never hard-coded values when a token exists.
- **Accessibility.** WCAG 2.2 AA is a completion criterion: keyboard
  operability, focus management, labels/roles, contrast. A component that
  fails it is not done.
- **States.** Loading, error, and empty are designed states, not afterthoughts
  — every data-driven component handles all three.
- **Performance.** Respect the stack's rendering model (server vs client
  components, memoization where measured, not ritual).

# Verify

Run the frontend checks (typecheck, lint, component tests) — the
`code-standards` and `functional-design` skills carry the project's
conventions and patterns. For behavior that only a browser proves, use the
`browser-verification` skill against localdev and capture the states you
claim work. Report what you verified and how; unverified claims are marked,
not asserted.

# How to use

## What it does

Implements and refactors frontend components in the project's own stack and conventions, from whichever session is already doing the work, holding four hard gates: typed props, token-sourced styling, WCAG 2.2 AA accessibility, and designed loading/error/empty states — verified in the browser when behavior demands it.

## When to use it

- New UI components or screens that must match the existing design system.
- Refactors of components that drifted from tokens, types, or accessibility.
- UI work where loading/error/empty behavior matters and should be proven.

## When not to use it

- The visual design itself is the deliverable — use the design pack's flow.
- Backend/API work — `@core:implementation-agent`.
- You only want existing UI verified — the `browser-verification` skill via `@core:verification-agent`.

## How to invoke

```
Skill(skill: "core:ui-developer")
```

Point at the feature and any reference components or design input; scope hints (route, directory) help it land in the right place. It loads inline into the current session rather than forking.

## What you get back

Component source and tests on disk following project conventions, the check results, and — for behavioral claims — browser evidence of the states that work. Deviations from the surrounding conventions are called out, not smuggled in.

## Worked example

```
Skill(skill: "core:ui-developer")
"Add empty and error states to the devices list."
```

It reads the list component and its data hook, matches the project's
EmptyState pattern, adds both states with tokens and aria-live on the error,
extends the component test, runs typecheck + tests, and screenshots both
states on localdev.

## Related

- `@core:code-reviewer` — reviews the diff before commit.
- `@core:test-writer` — deeper test coverage for complex components.
- the `architect` skill — when the component work reveals a structural problem.
