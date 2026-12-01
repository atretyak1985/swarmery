# Brief: what the verdicts showed

Outlet: Substack. Language: English, written first in Ukrainian
(`article.uk.md`). Length: 1,000 to 2,300 words (STYLE.md).
Direction: "what Swarmery took from Harness², what it rejected, and what two
weeks of verdicts showed."
Status (2026-12-01): research done, interview NOT held yet. No thesis, outline
or draft is approved. The slug `what-the-verdicts-showed` is a working name;
rename the directory if the author picks another angle.

## Thesis

Open. Candidates are the three angles below; the author picks one or merges.

## Reader

Proposed, to confirm in round 1: a developer who runs Claude Code daily, keeps
some kind of lessons or memory file for their agents, and has read this autumn
that agents can now "improve their own harness" (the Harness² coverage). They
do not know Swarmery. One paragraph says it is a local program that reads every
Claude Code session into a database, writes lessons from runs that surprised
it, injects them into later runs, and measures whether they helped.

## Angles for round 1

**A. "More than half of my lessons can't be judged."**
Claim: once every lesson's effect had to carry an honest verdict, 38 of 66
active lessons came back `confounded`; only 4 got a real verdict (2 helped,
1 hurt, 1 no effect). I kept the strict rule anyway, because the confounders
are real.
Against the landscape: answers the remio question "who verifies the improver
when no answer key exists?" with a measured count, and gives AlphaSignal's
"measure the worker" a number from a real setup.

**B. "One lesson or none."**
Claim: telling the lesson writer to give at most one lesson with a confidence,
or say why there is none, cut lessons per run from 1.14 to 0.41; "no lesson"
became the answer in 39% of runs, and every lesson I later threw away was one
the writer had already marked `low`.
Against the landscape: extends Harry Floyd's "Remembers Everything, Learns
Nothing" (storing more is not learning) with before/after numbers.

**C. "What I took from Google's Harness², and what I didn't."** (the planned
direction)
Claim: I took four ideas, not code (honest attribution, one-lesson
discipline, form before content, probe before apply), kept a human gate on
everything, and after a month two of the four have numbers and two never ran.
Against the landscape: the KDnuggets/remio/MindStudio coverage describes
Harness² from the outside; nobody has reported porting parts of it into a
working setup and measuring them.
Data caveat: improve and probe are n = 0 for the whole period (section 5 and 6
of `evidence/numbers.md`). The article must say so plainly or drop that leg.

## Outline

Not written. It follows the angle chosen in round 1.

## Landscape

Searched 2026-12-01 (web, then Substack). The Harness² coverage is from
October; the memory/lessons posts are older than a month.

- [Google Open-Sources Harness²: Self-Improving AI Agents Without Retraining](https://www.kdnuggets.com/google-open-sources-harness-self-improving-ai-agents-without-retraining),
  KDnuggets, Shittu Olumide, 2026-10-22. Harness² rewrites prompts, tools,
  memory, skills and scripts around fixed weights; after each task a reflector
  writes `EXPERIENCE.md` with a transferable lesson (cue, lesson, evidence,
  confidence) and an `INDEX.md` of cues.
- [Google Harness2 Open-Sources Agent Self-Improvement, but Verification Remains the Test](https://www.remio.ai/post/google-harness2-open-sources-agent-self-improvement-but-verification-remains-the),
  remio, Ethan Carter, 2026-10-21. Judging changes by comparing runs, without an
  answer key, can still be misled: "who verifies the improver when no answer
  key exists?"
- [Harness Squared: self-evolving agents](https://www.mindstudio.ai/blog/harness-squared-self-evolving-agents/),
  MindStudio, date not checked. Walkthrough of Propose, Probe, Compose.
- [10 Layers of Self-Improving Harness Stack](https://alphasignalai.substack.com/p/10-layers-of-self-improving-harness),
  AlphaSignal (Substack), 2026-06-16. Improve the harness, not the agent; layer
  9 "benefit measurement": measure the worker with the new harness, update
  quality is not a proxy. Does not mention Harness².
- [Remembers Everything, Learns Nothing](https://harryfloyd.substack.com/p/remembers-everything-learns-nothing),
  Harry Floyd (Substack), 2026-06-05. Counting stored lessons measures
  activity, not improvement; only a re-test shows whether a lesson helped.
- Paper: [Harness²: Recursive Agent Harnessing for an Open World](https://arxiv.org/abs/2610.14224),
  code at github.com/google-research/harness2 (Apache 2.0).

They agree that a harness can improve without new weights and that the hard
part is knowing whether a change helped. None of them reports what share of
lessons in a real, running setup could be attributed at all, or what a
one-lesson rule did to the volume. Angles A and B add exactly that; C adds the
port itself.

## Facts

Every number comes from `evidence/numbers.md` (a word-for-word copy of the
`harness2-live-review` phase 1 Completion Report, measured 2026-12-01). The
section number is given for each.

| Claim | Source |
| --- | --- |
| Changes went live on 2026-11-03 (migrations 0133 to 0136 at 10:02:07Z) | numbers §1 |
| Merges #704, #705, #706, #707, #709 (2026-11-02/03), #718 (2026-11-04) | numbers §1 |
| 66 active lessons: 38 confounded (57.6%), 24 insufficient, 2 helped, 1 hurt, 1 no effect | numbers §2 |
| Retired: 11 confounded, 45 insufficient | numbers §2 |
| All 38 confounded by another lesson in an overlapping area, 108 mentions | numbers §2 |
| Same-glob rule would leave 18 of 38 confounded, 27.3% of active | numbers §3 |
| Not narrowed: an overlapping glob means both lessons were really injected into the same runs; batch activations (three lessons in one second), broad globs like `apps/**,packages/**` | numbers §3 |
| Follow-up: derive the confounder from recorded co-injection (#792) | numbers §3 |
| 12 of 108 confounder mentions (5 lessons) cross projects; nothing filters by project | numbers §3 |
| Accept rate: 39 of 39 (100%) in the two weeks before; 9 of 9 (100%) in the two weeks after; 22 of 36 decided (61%) from 11-16 to 12-01; 69% over all 47 after | numbers §4 |
| `low` candidates: 19 after the change, 3 accepted (all in the first two weeks); all 14 dismissals were `low` | numbers §4 |
| Per run: 33 candidates from 29 runs before (1.14), 42 from 102 after (0.41); NO_ENTRY 40 times, 39% of runs | numbers §4 |
| Improve proposals: 10 ever, none since 2026-10-07; before/after n = 0; KEEP_BASE 0 | numbers §5 |
| Probes: 0 runs, $0 | numbers §6 |
| Lint: one false positive (#793); first request ~69,567 tokens median over 202 sessions against a 50,000 budget (#794) | numbers §7 |
| Verdict set helped/hurt/no_effect/confounded/insufficient; retirement only on no_effect or hurt; unmeasured lessons ranked by freshness | `CHANGELOG.md:38-53` |
| At most one lesson with a confidence and its reason, or a reason for none; a `low` one needs a second click | `CHANGELOG.md:38-53`; `tools/swarmery/internal/lessons/lessons.go:47` |
| Form ladder skill → script → subagent → hook → always-on, KEEP_BASE, procedure/knowledge lens | `CHANGELOG.md:38-53`; `tools/swarmery/internal/improve/prompt.go:53-55`, `parse.go:11` |
| Probe with the agent's promptfoo suite, blind judge only on ties, USD cap | `CHANGELOG.md:38-53`; `tools/swarmery/internal/probe/prompt.go:9` |
| Nothing activates a lesson or applies a proposal without the operator | `CHANGELOG.md:38-53` |
| Prompt wording close to Harness² carries an attribution; ideas, not code | `tools/swarmery/internal/probe/prompt.go:9`, `lessons/prompt.go:294`; plan README of `harness2-learning-upgrades` (private) |
| Lessons never use the `*` glob | `tools/swarmery/internal/lessons/prompt.go:287` |
| Confounder and injection use the same matcher | `tools/swarmery/internal/lessons/confound.go:152`, `inject.go:159`, `inject.go:268` |
| Not taken (deferred): cross-project lessons keyed by "shape of the situation", Harness²'s cue; conflicts with the never-`*` rule | plan README of `harness2-learning-upgrades`, "Follow-ups" (private) |
| The previous post promised this one as the next post | `articles/substack/where-the-tokens-went/article.uk.md`, last paragraphs |

Careful wording for angle B: the drop from 100% to 61% came in the second
fortnight after the change, not right after it. The first two weeks were still
9 of 9.

## Interview

Not held. This run was headless and the skill requires the author. The rounds
below are prepared for the interactive session; ask them in Ukrainian.

**Round 1, the frame (choices, AskUserQuestion fits).**

1. Кут: A «Понад половину моїх уроків неможливо оцінити», B «Один урок або
   жодного», C «Що я взяв із Harness², а що ні» (план), чи поєднання?
2. Improve і probe за весь період не запускались жодного разу (n = 0). Кажемо
   це прямо в статті чи прибираємо цю частину?
3. Читач: як описано вище в «Reader», чи інший?
4. Попередній пост для фінального рядка: «I Blamed 305 Background Sessions.
   They Cost $10.» уже на Substack? `published: false` у репозиторії, і в
   STYLE.md його немає в «Published so far».

**Round 2, the substance (plain numbered questions).**

1. 23 жовтня ти прочитав Harness². Що тоді в твоєму циклі уроків здалося
   нечесним, через що вирішив брати саме ці чотири ідеї?
2. Що з Harness² ти свідомо не взяв і чому: їхній код, автономний крок без
   людини, уроки між проєктами за «формою ситуації»?
3. 38 із 66 уроків вийшли `confounded`. Ти цього чекав? Що подумав, коли
   побачив, що справжній вердикт мають лише 4?
4. Правило перетину не звузив, хоч поріг 50% перейдено. Як би ти пояснив це
   рішення читачу одним реченням?

**Round 3, to follow the answers.**

1. 14 уроків з позначкою `low` ти відхилив. Що в них було не так, коли ти їх
   читав? Є приклад одного?
2. «Уроку немає» тепер у 39% прогонів. Це полегшення чи втрата?
3. Чому improve не запускався з 7 жовтня?
4. Що ти порадиш читачу, який веде свій файл уроків для агентів?

## Open

- Thesis, outline, reader, slug: wait for round 1.
- Whether "Previous post" is the tokens article or "Why I Don't Believe an
  Agent When It Says 'Done'".
- Images: not chosen. Candidates that need no UI screenshot: a bar of the 66
  verdicts; per-run lessons before/after (1.14 vs 0.41). Both can be drawn
  from `evidence/numbers.md` alone.
- The Harness² descriptions above come from third-party write-ups; read the
  paper or the repository before the article states what Harness² does.
