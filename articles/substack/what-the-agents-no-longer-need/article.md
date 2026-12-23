---
title: "My Classifier Gave 18,353 Answers. None of Them Changed Anything"
description: "Anthropic says to strip the old harness around your agents. I checked mine against two months of data: what I threw out, what I kept, and what the numbers say."
tags: [claude-code, ai-agents, harness]
language: en
published: false
---

![Three parts of Swarmery over 60 days. Classifier: 18,353 answers, none affected a decision. Nightly triage: 3,361 verdicts, 3,360 of them graded the classifier. Improve: no trial runs at all.](assets/nobody-asked.png)

18,353 answers in two months, and none of them changed anything.

On December 8 Anthropic published an article called [Unhobbling agent harnesses](https://claude.dev/blog/unhobbling-agent-harnesses/). A harness is everything we build around the model: prompts, rules, roles, checks, limits. The idea of the article is simple: we added a lot of this because an older model couldn't do something. The new one can, but the rule stayed, it costs money and sometimes it gets in the way.

Many retellings came out after it, and the ones I read quote the same numbers from Anthropic's own toy example, a support desk. And I have a real system that works every day and records everything. So I gave the article to Claude and asked it to check Swarmery against it, and then I asked it to fix everything it found.

For those who haven't read the previous posts: [Swarmery](https://github.com/atretyak1985/swarmery) is a program that runs on my computer next to Claude Code and reads every session into its own database. It also carries out plans. A plan is split into phases, each phase is a separate document with criteria, and an agent does it without me.

In short:

- For two months nothing depended on three parts of the system. I removed them together with some smaller ones, that is 17,912 lines of code.
- The first request of a phase went down from 62 thousand tokens to 47.
- I kept two checkers that look like duplicates, because they find different mistakes.
- How much I saved in total, I don't know yet.

## How it was fitted to agents before

At one time the core of Swarmery had 42 agents. A separate one for architecture, a separate one for debugging, a separate one for the interface, like departments in a company. There was a lead agent that handed out work to them and was allowed to do almost nothing itself. The skills, which are instructions an agent loads for a task, had a section that said "check yourself before returning". And around all this stood guards that blocked commands or warned about them.

Part of this I took apart before this check. First the 42 agents became thirteen, and on December 20 seven were left. The ones that stayed really need a separate session, for example the reviewer, which is not allowed to change anything. The rest of the knowledge became skills. The reason was in the data: in two months, 20 of the 34 agents, counting the ones in the extra plugins, had not run once.

After the article I started to ask every part one question: what did it change in the last 60 days? And here it got unpleasant.

## Parts that nothing depended on

Swarmery had a classifier. A model answered questions like "why did this run stop and does it need a person". It worked in shadow mode: the answer is written down, but ordinary code makes the decision. People do this to see first whether the thing can be trusted. So it was meant to decide nothing. It was not meant to be an experiment that never ends. 18,353 answers in 60 days, and I never made the decision to turn it on or throw it out.

It gets better. Every night there was a triage run, an agent that was supposed to sort the queue of questions waiting for me. It gave 3,361 verdicts, and 3,360 of them graded that same classifier. This cost $75.65 at API prices. So every night one agent was grading another, and nobody used the answers of the one being graded.

Imagine an inspector who checks tickets every day on a bus that isn't going anywhere.

There was also a feature called Improve. It proposed changes to the agents' prompts and was supposed to test them with trial runs. In August I wrote [a whole post](https://swarmery.substack.com/p/retro-the-agent-system-that-improves) about it. Since October 7 it had proposed nothing new, in all its time I accepted three proposals, and there was not a single trial run. I have to say honestly: it didn't take root.

I removed all of this. Plans and phases work as before.

## Rules that got in the way

The lead agent was told: give edits, tests and searches to others, even when doing it yourself looks faster. The article advises exactly against forcing an agent to delegate. A helper starts from an empty place and first pays to read the context. Now the rule is different: delegate when the work runs in parallel, when it is large, or when it would flood your context. Otherwise do it yourself. One ban stayed: don't review your own work.

With the guards there were two different stories. Two of them only warned, one about an awkward shape of a command, the other about a badly chosen agent. The first printed 52,694 warnings in 60 days, and it turned out that Claude had never seen them. The hook wrote to the error stream and exited successfully, and that text doesn't reach the model.

Fifty-two thousand warnings that the model never saw.

The third guard really did block. In 60 days it refused 1,122 commands in phases. Of the fifteen that Claude looked at as a sample, twelve were just reading files. It was supposed to stop a phase from writing outside its limits, and in these cases it got in the way of reading. I deleted the first two, and the third one now lets through commands that only read.

## Context, effort and small calls

In the post about [my weekly limit](https://swarmery.substack.com/p/why-my-weekly-limit-ran-out-in-the) I counted that every answer reads the whole context again from the beginning. So it matters what a phase starts from. It had 62,348 tokens before the first line of work. In there were tools that a phase never calls, and my CLAUDE.md file, sent twice. And before that, my personal plugins, mail and chats were also getting into every phase.

![Two bars, the first request of a real phase: 62,348 tokens before the last change and 47,375 after. The target is 50,000.](assets/start-context.png)

47,375 tokens, a quarter less. This is one measurement before and one after, on two different phases.

Next is effort, the setting for how much the model thinks. My phases ran on high by default, because it seemed that more thinking is always better. In two months there were 727 runs. A run on Opus 5.5 that really did something cost $1.97 on medium and $4.76 on high.

![Two bars, the cost of a phase run on Opus 5.5: high $4.76, medium $1.97.](assets/effort.png)

Here I have to be careful. Harder phases could have landed on high. And only 13 phases on medium went through the verifier and only 9 through review, though none of them failed. So Claude also ran the same five small tasks two times each. All five together cost $2.92 on high and $2.13 on medium on average, and all tasks were done in both cases. The difference is smaller, but it points the same way. Now medium is the default, and high turns on when a phase fails a check. The newer model didn't win automatically: Opus 5.6, also on medium, cost $2.65 on the same tasks, so phases stayed on 5.5.

There are also small calls that nobody sees: a note for the next session, a lesson, a short retelling of a plan. In 30 days they cost $150, and $123 of that went into writing a cache that nobody read later. A cache pays off when the same text is read many times, and here there is one call. Now they run without tools and without the cache, and several kinds moved from Sonnet 5 to Haiku 5.5. First both models answered the same saved prompts, and other agents compared the answers without knowing whose they were. In fifteen notes they found 9 invented facts from Haiku and 33 from Sonnet. But Haiku couldn't grade how the agents work: its scores had no connection with Sonnet's scores. So the grading stayed on Sonnet.

## Where I didn't remove anything

The article says that extra review steps only add cost. Its example is a reviewer on every tool call, and I don't have that. But in my setup two work after a phase: the reviewer reads the changes, and the verifier goes through the criteria. On paper it looks like duplication, so the question is the same.

In [the previous post](https://swarmery.substack.com/p/everyone-wants-an-agent-swarm-nobody) I wrote about five cases where both looked at the same code and both said PASS, and I couldn't tell whether the work was good or they had simply agreed with the report. Now I looked wider, at all the phases in 60 days that went through both. There are 279.

![A bar of 279 phases: in 39 only the reviewer found a problem, in 20 only the verifier, in 16 both, 204 passed both.](assets/two-reviewers.png)

39 times only the reviewer saw the problem, 20 times only the verifier.

If I had removed the verifier as a duplicate, those 20 findings would never have reached me. The reviewer costs $0.93 per phase and the verifier $0.56, taking the median. Both stayed. I haven't checked how many of these findings were right, so some could have been false alarms. But you can see that they mostly look at different things: both failed the same phase only 16 times out of 75.

## What I had to add

If you take rules out of the prompt, real limits have to stay somewhere.

The first is a sandbox. The operating system lets a phase write only to its own folder and caches and reach only the allowed addresses. For now it is on only for Swarmery itself. The second is a limit of $30 per run, after which the phase stops and asks me. In two months, 10 of the 727 runs would have crossed that line.

And the third: when a plan is finished, an agent opens the application in a browser and tries it as a user. There is one more [Anthropic article](https://www.anthropic.com/research/harness-design-long-running-apps) about this, where checking is given to a separate agent. My first check like this took a little under six minutes and cost a dollar.

The same check turned up a mistake right away, only not in the plan but in Swarmery itself. An agent works in a separate copy of the project, and Swarmery lent it the packages folder as a link to mine. It ran `npm ci`, that command empties the folder first, and it emptied mine. Now every copy has its own folder, and that command doesn't reach mine.

## What I'm not claiming

I don't know how much I saved in total. The changes came out in two days, December 22 and 23, and there are still few new runs. The whole system costs about $6,900 in 30 days at API prices. This is a ruler and not my bill, because I pay for a subscription. The small calls were $150 of that, and the triage even less, so in the total you can hardly see it. Things like that are worth removing not for the money, but so that there is less in the system to understand and maintain. Effort and context can make a visible difference, but I will see that in a month at the earliest.

And the lessons. A lesson is a short piece of advice that the system writes after a run that surprised it and adds to the next ones. In the post about the swarm I wrote that of 66 active lessons four got a real answer. If I count the retired ones too, the effect could be measured in 13 of 130 cases: five helped, four did harm, four changed nothing. By my own question they are on the edge. I kept them for now, because unlike the classifier they really do get into the prompts, and I still have to learn how to measure them.

## Where you can start

I wouldn't start with the prompts. Take every part of your harness that records, advises or warns about something, and ask what decision it changed in the last 60 days. If you have nothing to answer from, start recording. I now count even which pages of the dashboard I open, so that next time I don't cut blindly.

And what looks like a duplicate, measure first. If I had applied the advice about reviews without looking, the verifier would be gone, and I wouldn't have learned about those 20 cases.

What in your system runs every day, and you don't remember when you last looked at it?

Swarmery's code is open on [GitHub](https://github.com/atretyak1985/swarmery), and where every number comes from is written [next to the article](https://github.com/atretyak1985/swarmery/tree/main/articles/substack/what-the-agents-no-longer-need/evidence).

Previous post: [Everyone Wants an Agent Swarm. Nobody Counts What It Costs](https://swarmery.substack.com/p/everyone-wants-an-agent-swarm-nobody)

## Sources

- [Unhobbling agent harnesses](https://claude.dev/blog/unhobbling-agent-harnesses/), Lance Martin, Anthropic
- [Harness design for long-running application development](https://www.anthropic.com/research/harness-design-long-running-apps), Prithvi Rajasekaran, Anthropic
