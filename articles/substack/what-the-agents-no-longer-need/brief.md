# Brief: what the agents no longer need

Outlet: Substack. Written in Ukrainian first (`article.uk.md`), published in
English (`article.md`).

Status (2026-12-23): the author asked for "a summary and an article": how
Swarmery was fitted to agents before, how it is now, which edits were needed,
and the results compared. Drafted from the repository, the measurements and the
author's published posts; no interview was held.

## Thesis

Most of what I had built around my agents changed nothing in 60 days, and the
way to find that out is to ask each part what decision it changed; the same
question also saved a checker that general advice would have removed.

## Reader

A developer who runs Claude Code daily with their own rules, hooks or agents,
and has seen the December advice to strip the harness. Does not know Swarmery.

## Landscape (searched 2026-12-23)

- [Unhobbling agent harnesses](https://claude.dev/blog/unhobbling-agent-harnesses/), Lance Martin, 2026-12-08. The source of the advice; numbers from a toy support-desk benchmark.
- [Agent harness audit](https://beyondsthepipeline.substack.com/p/agent-harness-audit), Vikas Rathi, 2026-12-09. Retells it with Microsoft's Freehand; no tests of the author's own.
- [Removing Old Agent Harness Rules Without Losing Control](https://officialdeepak.in/blog/removing-old-agent-harness-rules-without-losing-control), Deepak Kumar, 2026-12-11. The same benchmark numbers.
- [Harness design for long-running application development](https://www.anthropic.com/research/harness-design-long-running-apps), Prithvi Rajasekaran, 2026-03-24. Separate evaluator, drop parts as models improve.

None of the ones read reports what a harness in daily use had been doing. This
article adds that.

## Facts

`evidence/numbers.md`, one source per number.

## Open

- "13 of 130" is read as active and retired lessons together; the research table says only "effects".
- What the 3,360 grades said about the classifier was not looked up.
- How many of the 39 and 20 one-sided findings were right was not checked.
- First-hand moments only the author has: the reaction to 18,353, why the classifier stayed in shadow mode, why Improve did not take root.
- The month-long comparison of cost does not exist yet, and the article says so.
