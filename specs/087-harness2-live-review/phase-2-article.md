# Phase 2 — Substack article with phase-1 numbers
Status: Moved
**Covers:** SC-2
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `docs/h2-8-article` · **Depends on:** 1 · **Estimate:** S (draft) + [MANUAL] reading and publishing
**Earliest:** 2026-11-06
**Verify:** off
**Review:** off
**Effort:** low

Moved here on 2026-11-04 from phase 8 of `working/2026/10/23/harness2-learning-upgrades`. The old plan's phase 7 is phase 1 of THIS plan (`phase-1-live-verdict-review.md`). "Phase 7" survives only in the History section below, which records runs made under the old numbering. "D16" is the old plan's decision. Run this phase interactively: the write-article interview needs the author.

## In plain words

This phase is about finally writing the public article that was promised back in September: a piece on what the team learned from a related effort ("Harness²") and what the verdict-review process actually showed over two weeks. It can't be written yet because the numbers it needs are supposed to come from an earlier phase in the same plan, and that earlier phase hasn't actually produced results — its report is empty, even though its checkboxes were mistakenly marked done ahead of time.

Two automated attempts to run this phase already failed for that reason: there's nothing real to write about yet, and the article also needs a live conversation with the author (an interview), which can't happen in an unattended run anyway.

Once unblocked and done, the team gets a finished, author-reviewed article — in both the author's native language and English — published to Substack, with every number traceable to real results rather than guesses, and the site's outstanding "we owe you this post" note cleared.

**Depends on:** the earlier phase actually completing with real evidence (expected around mid-November).
**Needs a human:** the write-up requires an interactive interview with the author, and the final read-through and publishing step are manual.

## Goal

`articles/STYLE.md` still owes readers "a post on lessons and forecasts with results" (promised 2026-09-28 and 2026-09-29). Phase 1 of this plan (the old phase 7) produces exactly those results. Write the article through `.claude/skills/write-article` with the direction "what Swarmery took from Harness², what it rejected, and what two weeks of verdicts showed", following `articles/STYLE.md` (D16).

## Steps

1. Run `/write-article` with the direction above and `substack`. The interview is in Ukrainian; the author is the source of why and what went wrong, the repo and the Completion Report of phase 1 of this plan (`phase-1-live-verdict-review.md`) are the source of every number.
2. Output in `articles/substack/<slug>/`: `brief.md`, `article.uk.md` (what the author reads and edits), `article.md` (English, published), `evidence/`, `assets/` as in `where-the-tokens-went`.
3. Voice rules beyond STYLE.md that apply to the Ukrainian version: plain spoken sentences with everyday connectors ("ну і", "а так як… тому", "причина проста:", "я поясню чому"), questions the author answers himself, small digressions, past tense for what happened and present tense only for how things work now, no transliterated English jargon, and no em dashes anywhere in the text.
4. No Swarmery UI screenshots in this regular post; illustrations and diagrams are fine.
5. Private project names stay out.

## Acceptance Criteria

- [ ] Draft in `articles/substack/<slug>/` with `article.uk.md` and `article.md`, following STYLE.md and the voice rules above
- [ ] Every number in the draft traces to the phase-1 Completion Report (`phase-1-live-verdict-review.md`, listed in `evidence/`); none invented
- [ ] Opens on a caption line, ends with the next-post line, the GitHub line and "Previous post: <title>"
- [ ] [MANUAL] Author read and edited `article.uk.md`; edits carried into `article.md`
- [ ] [MANUAL] Published via `publish-substack`; URL recorded and STYLE.md "Published so far" + "Still owed" updated

## History (old phase 8)

Two runs of the old phase 8 stopped as blocked before anything was written, because the old phase 7 had been ticked without numbers. Their reports are kept here; they are not this phase's Completion Report.

### Guard decisions from the old plan


- **D-6** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-7** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-10** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-13** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

### Blocked-run reports (2026-11-03, 2026-11-04)

**Blocked, no criteria ticked (re-run 2026-11-03, leaf executor).** No draft, branch, commit or PR was made.

The previous run blamed its worktree for not seeing the Phase 7 report. That was not the real cause. The real cause is that **the Phase 7 Completion Report has no numbers in it at all**:

- `phase-7-live-verdict-review.md` ends with an empty `## Completion Report

**Moved, not done (2026-12-01).** Phase 1 is Done; this phase needs an interactive author session, so it moved to its own task `working/2026/12/01/harness2-article` (`plan/phase-1-article.md`, SC-2 → its SC-1) and this plan was archived. No draft was written here.` heading. There is no `evidence/` directory anywhere under the task dir, and no other workspace file has Phase 7 numbers. A grep for `harness2` across the workspace finds only the plan docs and `INDEX.md`.
- All seven Phase 7 `[MANUAL]` boxes were ticked on 2026-11-02 between 19:03:10Z and 19:03:16Z (the seven files in `plan/.backups/`, one per tick). That was before Phase 1 merged (#704, 2026-11-02T23:00+02:00). It was also before the doc's own date, "On or after 2026-11-06".
- The two weeks of verdicts have not happened yet. On main, Phases 1–5 merged between 2026-11-02 and 2026-11-03 (#704, #705, #706, #707, #709). Phase 6 is `Not started` with 6 open criteria. Phases 1 and 5 still say `In progress` and Phase 4 says `In review`.

Criterion 2 (every number traces to the Phase 7 report) can't be met, and so can't the third leg of the direction ("what two weeks of verdicts showed"), without making numbers up or doing Phase 7 early from the live DB. Both are outside this phase. The write-article skill also needs an author interview, which a headless executor can't hold.

**To unblock:** untick the Phase 7 boxes, which look like a mis-tick. Run Phase 7 on or after its date, ideally about 2 weeks after the Phase 1 and 4 merges (around 2026-11-17), with Phase 6 Done or deferred, and write its numbers with their queries into its Completion Report. Then re-run this phase interactively with the author for the interview.

**Where reality diverged:** stopped before writing anything. The input the phase depends on does not exist yet.

**Blocked calls:** one `git -C <worktree>` call was refused by the worktree guard (the same command without `-C` ran). One python heredoc that wrote this report was refused because its text mentioned git; the Edit tool was used instead.
**Delegation cost:** none, no subagents spawned.
**What would have made this cheaper:** a dependency check that refuses to dispatch a phase whose upstream Completion Report is empty, even when its boxes are ticked.

---

**Re-checked 2026-11-04 (leaf executor, re-run).** Still blocked, nothing ticked. `git log --oneline --all | grep -i "phase 7\|phase-7\|harness2\|live.verdict"` on main shows only Phases 1–4 of the `harness2-learning-upgrades` plan (#704, #705, #706, plus an unrelated migration commit) — no Phase 7 merge. `articles/STYLE.md` still carries the same unmet "still owed" line (promised 2026-09-28/29), unchanged from the prior run. Today is 2026-11-04, still short of the ~2026-11-17 window the prior run recommended waiting for. No new evidence exists to source the article's numbers from, and the write-article skill's author interview still cannot run headlessly. Not implemented: SC-10 — blocked on Phase 7 producing a populated Completion Report with sourceable numbers, and on an interactive run for the author interview.

## Completion Report
