# Inbox triage fixes: summary

**Status:** merged and deployed (2026-10-01). All code is on `main`: #438 (phases 1–6), #439 (phase 7) and #440 (the projects.slug fix that was #428). The live daemon runs `e01563ee` with migrations up to 0093. What remains is manual: the plugin repair, the cache sync, the shadow-agreement revision and the 7-day R3 check.

## The task, in plain words
A manual pass over the Inbox (295 items) showed four kinds of trouble:
- the session classifier was confidently wrong — it called most finished one-shot sessions "abandoned";
- when an account broke (logged out, out of quota, subscription disabled), the run engines kept launching runs into it — ten phase runs failed on one cause in one day;
- a phase could start on a tree that did not contain the work it depended on, and a blocked phase could be re-run again and again with nothing changed;
- a few small gaps: the secrets guardrail blocked harmless template and scratch files, the outage of Claude Code's own permission checker was invisible, and plugin drift seemed under-counted.

## What was built
### 1. A way to measure the classifier, and rules that answer the easy cases
- **A replay command** re-asks the classifier about every session you already labelled and scores it, without writing anything.
- **Deterministic rules** now answer what the transcript already decides: an account or API failure message, a phase run that ticked every box, a one-shot question that got its answer. They are right 93–100% of the time where they apply; rule answers no longer land in your Inbox labelling queue.
- **Result on your triage labels (348 sessions):**

| Question | Before | Now | Target |
|---|---|---|---|
| How did it end (outcome) | 26% | **90%** | 85% ✅ |
| What was the cause (failure) | 80% | **91%** | 90% ✅ |
| What kind of task | 70% | **86%** | 90% ❌ |

Failure went from 88% to 91% after the 2026-10-01 fix (`c35049bf`), which counts "login problem" as agreeing with an older "blocked on operator" label and "API error" with "tool error". Task type at 86% is accepted as a deviation. Model answers for it never auto-apply (`d2.task_type=1.01`), so they stay in the Inbox.

### 2. An account circuit breaker
- One login or quota failure now **pauses that account** for every engine; other accounts keep running.
- Before the first run after a quiet period, the daemon **checks the account once** (a login check plus a tiny test prompt), so a volley of runs does not start on a broken account.
- A quota pause **lifts itself** at the reset time; a login pause waits for you. It appears in the Inbox with a **"Probe & resume"** button, and board cards show "account paused" instead of a red error.

```
run request ─► quota gate ─► account breaker ──open──► refused, card waits, Inbox alert
                                   │closed / verdict stale
                                   ▼
                          one shared check per account ──fails──► breaker opens
                                   │ok
                                   ▼
                                run starts
```

### 3. Phases start on the right tree, and blocked phases are not re-run blindly
- A phase whose dependencies are not merged yet **starts on top of its dependency's branch** when that is unambiguous; otherwise it is **refused with the list of branches to merge first**. The daemon never merges anything.
- Re-running a **blocked phase whose situation has not changed** is refused for 24 hours unless you force it (the dashboard has no button for that yet — API only).

### 4. Smaller fixes
- The secrets guardrail now allows `.env.example`-style template files and lock files inside the OS temp folder; real secrets stay blocked. (This is already live on this machine — see below.)
- **Health page** shows when Claude Code's permission checker stops answering, and a burst raises **one** Inbox alert.

### 5. Plugin drift: detector kept, behaviour pinned
The investigation found that Claude Code picks the *first* matching install in its list, not the most specific one, so the detector already reports what actually loads. You chose to keep it (option 1, 2026-10-01). A regression test now pins that rule, and the success criterion was reworded to match. Only the five live findings need repairing.

## Where to see it
| Page / command | What you'll find |
|---|---|
| `swarmery decide eval --llm --truth-since 2026-09-29T00:00:00Z` | the classifier score on your labels |
| Inbox | account-paused and permission-checker alerts |
| Board | "account paused" on held cards |
| Health page | the permission-checker row |
| Phase run refusals | "merge these branches first" / "blocked and unchanged" messages |

## What's left, and your part
- **Plugin repair (7.4), then health 0/0 (7.5, 8.6):**
  - here (swarmery): `claude plugin update accounts-pack@swarmery`;
  - WorkCo: install `graft-pack` and `review-pack`;
  - ProjectA/scripts: `claude plugin update <id> --scope project` for `core`, `infra-pack` and `uav-pack`.
- **Cache sync (8.5):** `scripts/sync-cache.sh`. Consumers also need `/plugin update` to get the fixed hook.
- **Optional:** put `SWARMERY_DECIDE_THRESHOLDS=d2.outcome=0.9,d2.failure_cause=0.9,d2.task_type=1.01` into the daemon plist. It isn't applied now; the live daemon runs `d2=shadow(0.60)`.
- **Shadow-agreement review (8.7): done 2026-10-01.** Outcome and task type stay in shadow. Failure cause qualifies at 91%, but promoting it only matters once outcome is promoted too, and it needs more of your labels first.
- **One week after** consumers update core: check that the guardrail's R3 recommendation is gone (8.8). Don't archive the plan before that.
- Note: the guardrail change reached this machine's plugin cache early, through the repository's automatic cache sync on commit.
