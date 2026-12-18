# Retro follow-ups: summary

**Status:** shipped. All six fixes are merged together in PR #385. The plan also
served the evaluation plan `learning-loop-evaluation`: its six runs are the
effort comparison that plan needed.

## The task, in plain words

The review of the Opus 5.5 plan turned up six small things that were quietly
wrong or fragile. None was urgent on its own, but each had already cost time
once, or was waiting to:

- Broken test checks that nobody noticed, because they only run when you pay
  for them.
- An empty value that crashed the Plans page after an update.
- Lessons a restart could block for ever.
- A "the agent needs you" alert that was off by default.
- A board card's summary lost when the daemon restarted mid-run.
- A history replay that silently skipped your second Claude account.

## What was built

1. **Broken checks are caught for free.** CI now tries every test pattern
   without calling any model, so a pattern that can never work fails the build
   straight away.
2. **The Plans page can't be crashed by an empty list again.** A test now checks
   every list the dashboard reads and fails if any comes back empty-as-null.
3. **A restart no longer blocks lessons.** A lesson search the daemon was in
   the middle of when it restarted gets exactly one more try. A genuine failure
   is still not retried, so it never spends twice.
4. **You're told when a run needs you.** When a background run stops to ask you
   something, that now reaches your notifications by default, next to approval
   requests.
5. **Board cards keep their summary across a restart.** A card that was running
   when the daemon restarted gets its written report back, exactly as a phase run
   already did.
6. **The history replay covers every account.** `swarmery backfill` reads every
   `~/.claude*` account by default and prints which folders it used.

## What the runs showed (for the evaluation)

All six ran on their own and finished completely (every checklist item done),
with no nudges needed:

| Effort | Runs | Finished | Typical cost | Typical time |
|---|---|---|---|---|
| medium | 3 | 3 of 3 | $0.77 | about 2 min |
| high | 3 | 3 of 3 | $1.20 | about 3.5 min |

For small code tasks, `medium` did the same job for about a third less money.
The default stays `high` until there's more data, but small phases can ask for
`medium` in their doc.

## What's left, and your part

Nothing is left in this plan. The two changes you might notice: run-needs-you
alerts on your phone (if you use notifications), and `swarmery backfill` now
reading both accounts.
