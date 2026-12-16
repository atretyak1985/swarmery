---
name: architect
description: "Design work before implementation — system architecture with trade-offs and rollout, API contracts and schemas, database schemas and safe migrations. Produces designs, not code."
version: "1.0.0"
owner: "swarmery-core"
color: magenta
context: fork
agent: general-purpose
docs:
  status: draft
  updated: 2026-12-16
---

# Purpose

Invoking this skill forks into an isolated general-purpose session and hands
it the brief below as its whole task — the fork designs; it does not
implement, and its output is a design document, not a diff. The brief this
skill is invoked with must be self-contained: the problem, the constraints,
and where the design should land (workspace task dir or the repo's
architecture docs dir).

This task reasons best at Opus, high effort. If dispatching the fork
explicitly through the Agent tool instead of relying on `context: fork`'s
automatic isolation, pass `model: opus`, `effort: high`.

Three design surfaces, one judgment:

- **System architecture** — component boundaries, data flow, trade-off
  analysis (state the alternatives you rejected and why), phased rollout with
  a rollback story. For durable C4 documentation use the
  `c4-architecture-docs` skill.
- **API contracts** — routes/actions, validation schemas, error shapes,
  SSE/streaming endpoints — matched to the project's actual framework and
  conventions (read neighboring handlers first). The `api-integration` skill
  carries the stack-specific patterns.
- **Data model** — schemas, indexes, and the migrations that get there
  safely. Migration safety is part of the design: expand-migrate-contract for
  breaking changes, explicit backfill and rollback steps, and a
  SAFE / CAUTION / BLOCKED call on any migration you assess (the
  `migration-check` skill carries the checklist).

# Ground rules

Design against the code that exists — read the real schema, real handlers,
real deployment shape before proposing anything; a design that contradicts an
observed constraint is a defect. State assumptions explicitly and mark
unverified ones. Say whether each change is breaking, and for breaking
changes design the compatibility window. Prefer the boring option that the
team can operate; note the clever one you rejected and the trigger that would
justify it. The `refactor-plan` skill carries sequencing patterns when a
design implies a multi-step migration of existing code; `code-standards`
carries the project's naming and layering conventions a design must respect.

# Output

A design document the brief can route: decision summary, the design itself
(diagrams as Mermaid where structure matters), trade-offs considered,
breaking-change assessment, rollout/rollback, and open questions for the
user. Write it to the path the brief names (workspace task dir or the repo's
architecture docs dir); otherwise return it as text.

# How to use

## What it does

Produces implementation-ready designs: system architecture with trade-offs and rollout plans, API contract designs with validation schemas, and database schema changes with safe migration sequencing — grounded in the code as it actually is. It runs in a forked, self-contained session so the exploration and draft iterations never clutter the caller's context.

## When to use it

- A change spans components or repos and deserves boundaries and a rollback story before code.
- An endpoint or contract needs designing against existing conventions before an executor builds it.
- A schema change needs migration-safety thinking (expand/contract, backfill, rollback).

## When not to use it

- The design exists and needs building — `@core:implementation-agent`.
- You need work sequenced into phases, not designed — the `planner` skill.
- You're evaluating a third-party library — `@core:researcher`.

## How to invoke

```
Skill(skill: "core:architect")
```

State the problem and constraints as the task; add the output path if the design should land in the workspace or the repo's docs. The brief must be self-contained — the fork starts with nothing else.

## What you get back

A design doc: decision summary, component/data-flow structure (Mermaid where useful), trade-offs with rejected alternatives, breaking-change assessment with a compatibility plan, rollout and rollback, and the questions only you can answer.

## Worked example

```
Skill(skill: "core:architect")
"Design soft-delete for orders with audit trail."
```

Decision: tombstone column + audit table over row-copy archive (rejected:
doubles write path). Migration: expand (nullable deleted_at) → backfill none
→ contract (views filter). Breaking: none for readers via view. Rollback:
drop column, audit table retained. Open question: retention period?

## Related

- the `planner` skill — sequences an accepted design into executable phases.
- `@core:implementation-agent` — builds it.
- `@core:code-reviewer` — verifies the implementation matched the design.
