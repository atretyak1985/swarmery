---
description: Tidy the control-plane Inbox — decide lessons, advisor findings, plan reviews and retirements from evidence, and leave the rest to the operator with a reason
color: cyan
---

# Inbox Tidy

Arguments: $ARGUMENTS (optional — `--dry-run` prints the decision table and writes nothing; `--project <slug>` narrows the scoped sources; `--only <kind>[,<kind>…]` limits the kinds: `lesson`, `advisor`, `review`, `retire`)

## What this is

The swarmery dashboard's Inbox has no endpoint of its own: the page aggregates
several daemon lists client-side. This command reads the same lists, decides each
item from evidence the daemon and the repos already hold, and writes the decision
through the daemon's own write routes. It never invents an answer: an item without
an honest answer stays in the Inbox, named in the report with the reason.

## Transport (mandatory)

Every call goes through the daemon CLI, never raw `curl`:

```bash
swarmery api GET  '/api/lessons?status=candidate'
swarmery api POST /api/lessons/<id>/accept --data '{}'
```

`swarmery api` signs the request with the link token. The write routes are fenced
(`requireLocalOrigin`): an unsigned write without a dashboard Origin is refused.
Exit codes: `0` the daemon answered 2xx, `1` any other status (body on stdout),
`2` usage error or no daemon. On exit `2`, stop and report "daemon not reachable" —
do not fall back to anything else. If `swarmery` is not on `PATH`, try
`~/.swarmery/bin/swarmery`.

## Sources and write routes

| Kind | Read | Write |
| --- | --- | --- |
| lesson candidate | `GET /api/lessons?status=candidate` | `POST /api/lessons/{id}/accept` `{}` · `POST /api/lessons/{id}/dismiss` `{"reason":"…"}` · `POST /api/lessons/{id}/merge` `{"lessonId":N}` |
| lesson retirement | `GET /api/lessons/retirements` | `POST /api/lessons/retirements/{id}/confirm` · `POST /api/lessons/retirements/{id}/keep` |
| advisor finding | `GET /api/retro/recommendations?status=proposed` (scoped: `&projectId=<slug>`) | `PATCH /api/retro/recommendations/{id}` `{"status":"accepted"}` or `{"status":"dismissed"}` |
| plan review | `GET /api/reviews?scope=plan&unacked=1` | `POST /api/reviews/{id}/ack` |

Read-only here, never decided by this command:

- **Approvals** (`GET /api/approvals`) — they block a live session; the operator answers them in Needs you.
- **Agent-change proposals** (`GET /api/retro/proposals`) — approving one fires an apply/PR pipeline.
- **Alerts** (`GET /api/alerts`) — they are resolved by fixing the cause, not by a click.

List them in the report so the operator sees the whole Inbox.

## Hard rules

1. **No skip writes.** The Inbox "skip" button only moves to the next item; there is
   no skip route. Leaving an item undecided is the only way to "skip" it.
2. **Never `{"confirm": true}`** on a lesson accept. A 409 on accept means the
   candidate is low-confidence: leave it for the operator and say so.
3. **A recommendation status is `accepted` or `dismissed` only.**
4. **One write per decision, then re-read.** After the writes, re-read every
   source and report the before/after counts from the daemon, not from memory.
5. **Neutral output.** The report names items by id and title only; it quotes no
   transcript content beyond a one-line reason.

## Decision guide

### Lesson candidates

- **Accept** when the guidance states a durable fact about the codebase or the
  process (a real file, service or contract the agent would otherwise get wrong)
  and nothing active already says it. Check the cited paths exist with `ls`/`grep`.
- **Merge** into an active lesson that already says the same thing
  (`GET /api/lessons?status=active`), instead of dismissing a true duplicate.
- **Dismiss** with a one-line reason when it is: a one-off tied to named phase
  numbers or a single incident; contradicted by another lesson or by the code;
  about a bug in the tooling rather than a lesson for agents; already false.
- **Leave** when the accept answers 409 (low confidence) or you cannot verify it.

### Lesson retirements

- **Confirm** when the proposal's reason holds: the lesson was never relied on
  across many uses, or its area changed enough that it no longer applies.
- **Keep** when the lesson still names something true in the current code.

### Advisor findings

- **Accept** (track it) a recurring failure with real frequency that a change to
  an agent, hook, skill or environment could prevent.
- **Dismiss** a pattern produced by the agents' own probes or tests, or one whose
  cause is already fixed on `main` (cite the commit).

### Plan reviews

- **Ack** after reading the review: its verdict and findings are recorded either
  way; ack only removes it from the Inbox. If a finding is a real blocker, ack it
  and list it under "Blocked on me" in the report.

## Procedure

1. Read every source (respect `--project` and `--only`). Print the counts.
2. Decide each item with the guide above; collect `(kind, id, title, decision, reason)`.
3. Print the decision table. With `--dry-run`, stop here.
4. Write each decision with `swarmery api`. Record any non-2xx answer verbatim
   and leave that item undecided.
5. Re-read every source and print before/after counts.

## Output

```markdown
# Inbox tidy — <date>

Before: lessons 11 · retirements 1 · advisor 11 · reviews 1
After:  lessons 1 · retirements 0 · advisor 0 · reviews 0

| Kind | Id | Title | Decision | Reason |
| --- | --- | --- | --- | --- |
| lesson | 412 | Use the quote service for promotions | accepted | the old pricing method no longer exists |
| lesson | 415 | Rebase before forecasting | dismissed | contradicts the active base-branch lesson |

## Left for you
- lesson 418 — low confidence (accept answered 409)

## Not decided here
- approvals 2, agent-change proposals 1, alerts 0
```

---

Now tidy the Inbox: $ARGUMENTS

# How to use

## What it does

Works through the swarmery dashboard's Inbox for you. It reads the waiting lesson
candidates, lesson retirements, advisor findings and plan reviews, decides each one from evidence in the daemon and the repos, and writes
the decisions back through the daemon. Anything it cannot answer honestly stays in
the Inbox, listed with the reason.

## When to use it

- The Inbox has piled up and you want it cleared without clicking through every item.
- You want a written record of why each lesson was accepted or dismissed.

## When not to use it

- Answering a pending approval — do that in Needs you; this command never touches them.
- Approving an agent-change proposal — that starts an apply/PR pipeline and stays your call.
- When the daemon is not running — the command needs `swarmery api` to reach it.

## How to invoke

```
/inbox-tidy --dry-run
/inbox-tidy
/inbox-tidy --project <slug> --only lesson,advisor
```

Run `--dry-run` first: it prints the decision table and writes nothing.

## Inputs

- **`--dry-run`** — print decisions only — optional.
- **`--project <slug>`** — narrow advisor findings to one project — optional; lessons, retirements and reviews stay fleet-wide.
- **`--only <kinds>`** — comma-separated subset of `lesson`, `advisor`, `review`, `retire` — optional; default all.

## What you get back

A markdown report with before/after counts read back from the daemon, one table
row per decision with a one-line reason, the items left for you and why, and the
items the command does not decide (approvals, agent-change proposals, alerts).

## Worked example

```
/inbox-tidy --only lesson

Before: lessons 4
| lesson | 31 | Audit every dispatch call site | accepted | the dispatcher has three call sites; one was missed twice |
| lesson | 32 | Verify phases 25–27 merged first | dismissed | tied to specific phase numbers |
| lesson | 33 | Check lent node_modules | left | accept answered 409: low confidence |
| lesson | 34 | Use the quote service | merged → 12 | same guidance as active lesson 12 |
After: lessons 1
```

## Related

- `land` — closes a finished session; run `inbox-tidy` afterwards to clear what the session left in the Inbox.
- `dashboard` — local session stats; the Inbox itself lives in the swarmery control plane.
