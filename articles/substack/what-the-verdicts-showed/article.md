---
title: "More Than Half of My Lessons Can't Be Judged"
description: "I made every lesson my agents receive carry an honest verdict on whether it helped. Of 66 lessons, four have an answer. Here is why, and why I kept the rule strict."
tags: [claude-code, ai-agents, learning-loop]
language: en
published: false
---

![A bar of 66 active lessons: 38 confounded, 24 insufficient data, 2 helped, 1 hurt, 1 no effect.](assets/verdicts.png)

Of 66 lessons, four have an answer.

In [Why I Don't Believe an Agent When It Says "Done"](https://swarmery.substack.com/p/why-i-dont-believe-an-agent-when) I promised a post on lessons and forecasts, with results. The results are in. They are not the ones I expected when I made the promise.

For those who haven't read the earlier posts: [Swarmery](https://github.com/atretyak1985/swarmery) is a program that runs on my computer next to Claude Code. It reads every session into a local database, and it can also run a plan phase by phase: each phase is a separate document with checkboxes, and an agent carries it out without me. One phase carried out by an agent is what I'll call a run.

Before each phase the agent writes a forecast: which parts of the code it will work in, how big the change will be, how long it will take and whether it will finish. After the phase Swarmery compares the forecast with what happened and computes a surprise, a number from 0 to 1. If the surprise is high and the agent explained in its report where reality went off the plan, a cheap model reads that and may propose a lesson, a candidate for now: one sentence of guidance and the path masks it applies to, for example `tools/swarmery/internal/**`. A lesson does nothing until I accept it. An accepted lesson goes into the prompt of every later agent that works in that part of the code.

So does a lesson help? Swarmery measures it simply. It takes up to ten runs in that part of the code from before I accepted the lesson and up to ten from after, and compares the median surprise. If either side has fewer than five runs, there is no answer. If the surprise dropped by at least 0.05, the lesson helped. Ten runs is not a lot, so even a real verdict is a rough one.

And for a long time that was the whole story: the surprise dropped, so the lesson helped.

In October Google open-sourced Harness², a system in which an agent improves not its weights but everything around itself: prompts, tools, memory, skills. [As KDnuggets describes it](https://www.kdnuggets.com/google-open-sources-harness-self-improving-ai-agents-without-retraining), after each task a separate agent writes down a lesson that can carry over to other tasks, with a confidence and evidence. And [a post on remio](https://www.remio.ai/post/google-harness2-open-sources-agent-self-improvement-but-verification-remains-the) asked a question that was about me directly: who verifies the improver when there is no right answer to check against?

I didn't take any code from Harness². I took a few ideas, and where the wording in my prompts is close to theirs, the code links to them. Two of those ideas matter for this post. The first: a verdict on a lesson has to say honestly what it doesn't know. The second: the agent that writes lessons gives at most one, with a confidence of high, medium or low and a reason, or explains why there is none.

The first one means this. A drop in surprise after a lesson is a drop after everything that changed in the same period. Say you started two different pills on Monday and your fever broke on Wednesday. Which one worked? You can't tell. So now Swarmery checks three things for every lesson. Did I accept another lesson for the same part of the code in the same period. Did I apply a change to the agent's own instructions. Did the model most runs used change. If any of these happened, the verdict is "confounded", and the lesson gets neither credit nor blame.

There are five verdicts in all: "helped", "hurt", "no effect", "confounded" and "insufficient data". Only the first two rank a lesson by its effect. Only "no effect" or "hurt" can put a lesson up for retirement. A lesson without a verdict is not thrown out; it just waits its turn by freshness.

This went live on November 3. On December 1 I looked at what came of it.

There are 66 active lessons. 38 are "confounded", which is 57.6%. 24 have "insufficient data". And four have an honest answer: two helped, one hurt, one had no effect. Among the lessons I had already retired there are 11 more "confounded" and 45 more "insufficient data".

More than half of my lessons can't be judged.

What confounded them? Not the model, and not changes to the agents. All 38 are confounded by other lessons, and there are 108 such entries in total. When I looked closer, there were two reasons. I accepted lessons in batches, sometimes three lessons in one second. And some lessons have very broad masks, like `apps/**,packages/**`, so they go into every run under `apps/` and overlap with almost everything.

For this case I had a rule written down in advance: if "confounded" went above 50%, narrow what counts as an overlap. I simulated it. If only identical masks counted as an overlap, 18 lessons would stay "confounded", which is 27.3% of the active ones. The number would look better.

But I didn't narrow the rule. The reason is simple: Swarmery decides what overlaps with the same code it uses to decide which prompt a lesson goes into. If the masks overlap, both lessons really were in the same runs. A narrower rule would start printing "helped" or "hurt" where the same effect could have come from the lesson next to it. So I would get a nicer number that can't be trusted.

The wider rule says "I don't know" too often. The narrower one would say "helped" when it doesn't know.

What I want to do instead is in [issue #792](https://github.com/atretyak1985/swarmery/issues/792): stop inferring the overlap from masks and take from the database which lessons actually went into the same run's prompt. That issue also has a finding I wasn't looking for. Neither the code that puts lessons into prompts nor the confounding check looks at the project. 12 of the 108 mentions, five lessons, cross the line between projects.

Now the second idea, "one lesson or none". Here the numbers exist, and they are clear.

![Two bars: 1.14 lesson candidates per run before the change, 0.41 after; after the change "no lesson" was the answer in 39% of runs.](assets/lessons-per-run.png)

In the two weeks before the change, 29 runs produced 33 candidates, 1.14 per run, and the model never once said there was no lesson. After the change, 102 runs produced 42 candidates, 0.41 per run. "No lesson" became the answer in 39% of runs.

And how did I accept these candidates myself? Here I have to be careful with the numbers, because the effect did not come right after the change. In the two weeks before it I accepted 39 of 39. In the first two weeks after it, 9 of 9, and three of those were marked `low`. From November 16 to December 1 I decided on 36 candidates and accepted 22, which is 61%. 16 candidates in that period were marked `low`, and I accepted none of them. All 14 I rejected were `low`.

So since mid-November no lesson marked `low` has become active. To be fair, the same change also made a `low` lesson take a second click to accept, so I can't say whether the mark did it or the extra click.

And one more thing I have to say plainly. I took two more ideas from Harness². An agent that proposes a change to another agent first has to pick the cheapest form for it, from a skill up to a hook or a rule that is always on, and it is allowed to say that it's better to change nothing. And before I apply a change, it can be tested against that agent's tests next to the old version. Both are built. But over the whole period not a single change proposal appeared: the last one was on October 7, and nothing runs that process on a schedule now. Tests run: zero, $0 spent. So about these two ideas I have nothing to say except that they never ran once.

What I'm not claiming. I'm not saying lessons don't work. Four verdicts are far too few to say anything about lessons in general. I'm saying something else: the way I accepted lessons, in batches and with broad masks, made most of them impossible to check. The metric only showed it.

If you also keep a lessons or memory file for your agents, at least write down the date you added each lesson. Without it, a week later you can't tell what caused what. And don't add several lessons to the same part of the code on the same day, because then you can't check any of them.

The next post will be about where my tokens went, and why the expensive sessions were not the ones I thought. Swarmery's code is open on [GitHub](https://github.com/atretyak1985/swarmery), and where every number in this post comes from is [next to the article](https://github.com/atretyak1985/swarmery/tree/main/articles/substack/what-the-verdicts-showed/evidence).

Previous post: [Why I Don't Believe an Agent When It Says "Done"](https://swarmery.substack.com/p/why-i-dont-believe-an-agent-when)
