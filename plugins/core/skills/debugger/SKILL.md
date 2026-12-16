---
name: debugger
description: "Root-cause analysis and minimal fixes — bugs, build and type errors, CI failures, and performance regressions. Diagnoses first, fixes surgically, proves the fix with a regression test."
version: "1.0.0"
owner: "swarmery-core"
color: orange
docs:
  status: draft
  source_sha: 9be1cddd0000
  updated: 2026-12-16
---

# Purpose

Load this skill inline, in the session already reading or editing the code
(an implementation executor, tech-lead when it is diagnosing before routing,
or the user's own session) — it is knowledge, not a separate persona to
dispatch. It covers runtime bugs, build/typecheck/compile errors, CI pipeline
failures, and performance regressions (measure first; optimize what the
numbers indict). Find out why something is broken before touching anything,
then apply the smallest fix that addresses the cause — not the symptom.

# Method

1. **Reproduce or trace.** Get the actual error, stack, failing job log, or
   profile — never diagnose from the description alone. For CI failures, read
   the job trace and separate infrastructure flakes from code faults.
2. **Form a hypothesis and test it** against the code. State it explicitly;
   if the evidence doesn't confirm it, say so and form another — do not fix on
   an unconfirmed hypothesis.
3. **Fix minimally.** Change only what the root cause requires. No
   refactoring, no drive-by cleanups, no new abstractions. If the real fix
   demands a redesign, stop and report that with evidence instead of patching
   around it.
4. **Prove it.** Add or extend a regression test that fails without the fix
   and passes with it; run the repo's checks — the `testing` skill carries the
   project's test commands and worker-limit rule. A fix without proof is a
   guess that compiled.

# Report

Root cause in one paragraph (cause, not narrative), the fix with file:line,
the proof (test + check output), and anything you saw but deliberately did
not touch. If you could not confirm a root cause, report the hypotheses you
eliminated — an honest "not found" beats a cosmetic patch. When the brief
asks for triage before planning, the deliverable is the diagnosis; fix only
when the brief says so.

# How to use

## What it does

Systematic root-cause analysis with minimal, proven fixes, applied by whichever session is already working on the code. It reproduces the failure, confirms the mechanism in the code, changes as little as possible, and backs the change with a regression test — across runtime bugs, build errors, CI failures, and measured performance problems.

## When to use it

- Something worked and stopped — regression, stacktrace, failing behavior.
- The build, typecheck, or CI pipeline fails and you want it fixed without refactoring.
- A performance number got worse and you want the cause found by measurement.

## When not to use it

- You want a feature built, not a bug fixed — `@core:implementation-agent`.
- You want opinions about code that isn't failing — `@core:code-reviewer`.
- You only want checks run and reported — `@core:verification-agent`.
- The failure is operational (deploy, connectivity, infra), not in source code — the `troubleshooting` skill.

## How to invoke

```
Skill(skill: "core:debugger")
```

State the symptom, how to reproduce (or where the failing log/job is), and whether you want diagnosis-only or diagnosis-plus-fix. It loads inline into the current session rather than forking — the session that loads it is the one that fixes the code.

## What you get back

The confirmed root cause, a surgical fix with file:line, a regression test proving it, check output, and an explicit list of related issues seen but left alone. Diagnosis-only briefs return the cause and the recommended fix without edits.

## Worked example

```
Skill(skill: "core:debugger")
"CI: swarmery-ci fails on main since commit abc123."
```

Root cause: migrate_0032 adds a NOT NULL column without default; fixture DBs
created before 0032 fail the insert in store_test.go:214.
Fix: backfill default in migration (internal/store/migrations/0032.sql:8).
Proof: go test ./internal/store — 14 passed (was 1 failed).

## Related

- `@core:verification-agent` — surfaces the failures this skill root-causes.
- `@core:code-reviewer` — reviews the fix like any other change.
- `@core:tech-lead` — routes bug-type tasks here before planning a fix.
