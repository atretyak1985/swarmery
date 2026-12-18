# Opus 5.5 readiness and a learning loop: summary

**Status:** shipped, released as `swarmery-v0.2.1` (core 3.9.1) on 2026-09-24. The
evaluation half continues in the plan `learning-loop-evaluation`.

## The task, in plain words

Two problems, one plan.

1. **Swarmery wasn't ready for Opus 5.5.** The new model works differently, and
   the platform around it had quietly gone wrong:
   - Costs were under-reported: long-lived cache was billed at the cheap rate.
   - Background runs didn't say which model or how much effort to use, so
     some ran on whatever the account default happened to be.
   - A run that stopped halfway was marked "done".
   - A silent switch to a weaker model went unnoticed.
   - The agent prompts were written for older models.
2. **The agents never learned from their mistakes.** Every run started from
   zero. If a phase turned out bigger or harder than expected, nothing
   remembered that for next time.

## What was built

### 1. Honest runs on Opus 5.5
- **Costs are real.** Each cache write is priced at its actual rate. The last 30
  days were repriced: **+$451, +5.1%** that had been under-reported.
- **Every background run names its model and effort.** No more silent account
  defaults.
- **"Done" means done.** If a run stops while its checklist still has open
  items, the platform asks it to continue, at most twice. If it can't, the run
  must say why it's blocked. Before this, **56%** of "done" runs had actually
  stopped early. The first 5 runs since then: **0**.
- **Model switches are visible.** When a session drops to a weaker model, the
  dashboard shows a "fell back to …" badge.
- **Prompts retuned for 5.5, and effort set by measurement.** A test sweep showed
  that `medium` is enough for tech-lead, planner, code-reviewer and
  security-auditor (25–35% fewer tokens, same quality). implementation-agent
  keeps `high`. The debugger moved to Opus at `medium`.

### 2. A small local helper model ("System One")
A small model runs on your machine in LM Studio. Around each run it answers
simple questions: how did this run end? What kind of task was it? Why did it
diverge from the plan?

For now it only **watches**. Its answers are recorded and compared with the
truth, and it changes nothing. Once it proves ≥ 90% accurate on 50 examples per
question, it can be allowed to act.

### 3. The learning loop
How it works, step by step:

```
the plan predicts ─▶ the run does the work ─▶ the platform measures what really happened
        ▲                                                     │
        │                                                     ▼
   lessons are used        ◀── you accept a lesson ◀── big surprise → a lesson is proposed
   in the next runs
```

1. **Forecast.** Every phase now carries a short prediction: which areas it
   touches, how big it is, how long it takes, how it ends. The executor refines
   it after reading the code, before its first edit.
2. **Actuals.** After each run the platform records what really happened: which
   files changed, how big the change was, how long and how much it cost, how
   it ended.
3. **Surprise.** Comparing the two gives a 0–1 "surprise" score. A high score
   shows as a chip on the Plans page and can raise a notification.
4. **Lessons.** A surprising run whose report explains why reality diverged
   yields up to two proposed lessons. **Nothing is used until you accept it.**
5. **Using lessons.** Accepted lessons are added to later runs in the same area,
   within a small token budget. The platform tracks whether the run relied on
   them.
6. **Forgetting.** A lesson that doesn't help, goes stale or isn't used is
   proposed for retirement.
7. **Calibration.** Over time you can see how accurate each agent's, model's and
   effort level's predictions are.

## Where to see it in the dashboard

| Page | What you'll find |
|---|---|
| **Plans**: phase row | the surprise chip, "fell back to …", continuations |
| **Plans** → phase → "Forecast vs actual" | prediction vs reality, and why they diverged |
| **Insights → Lessons** | proposed lessons (accept / merge / dismiss), retirements, calibration |
| **Decisions** | the local model's answers. **Mark the correct answer here**; that's what lets it act later |
| **Sessions** | the model-switch badge |

## What's left, and your part

These parts wait on data, not code. They moved to the plan
`learning-loop-evaluation`, which a weekly routine (Thursdays, 09:00) checks on
its own:

- **Your part:**
  - mark the correct answers on the Decisions page;
  - accept or dismiss proposed lessons;
  - run plans as usual. Each new plan brings forecasts that the evaluation
    needs.
- **2026-10-01:** first-week summary of model switches.
- **2026-10-22 onwards:** the verdict on the learning loop: keep, reduce or cut
  each part, with numbers.

The per-phase reports below hold the full engineering detail.
