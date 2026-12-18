# Inbox triage follow-up: what was done

## The problem in plain words
Inbox triage watches for errors that keep recurring and turns the fixable ones into fix cards on the board. Today three of those cards turned out to need no fix at all. Their errors came from temporary working copies that had already been deleted, or from half-finished branches that had been fixed before they merged. Once they were open, there was no honest way to close them. The card's checklist could only be ticked by a code commit, so all three were archived with an unticked box.

## What was built
1. **Triage now checks whether an error still has a source before it files a card.** If every file the error mentions lived in a deleted temporary working copy, or every session that hit it ran on a branch that no longer exists, triage still records the problem as a recommendation, but it does not create a fix card, and it writes down why. When in doubt it files the card as before, so a real bug is never hidden. All three of today's cases would now be caught.
2. **A card can now be closed as "no change needed" with evidence.**
   - The card's checklist now accepts either a commit or a written explanation of why no change was needed.
   - When an executor reports that the work was already done, its own words become that explanation.
   - Operators get a new "Close: no change needed" button on the card. They pick a reason (already fixed, not a defect, duplicate) and must write the evidence. The card then moves to Done and its checklist reads complete.

## Where to see it
- The board card's action bar has the new button. It does not appear on cards that are running or already done.
- In the triage recommendations list, a down-ranked error shows a "Down-ranked — no fix card" note with the reason.

## Headline numbers
- 3 phases, all done. 14 commits in one pull request (#667), not merged.
- Every check passes: 120 Go packages and 1,304 web tests.
- An independent review found 4 problems on the first pass. All were fixed and the second pass approved.

## What is left, and what you need to do
- Review and merge pull request #667, then reinstall the daemon (`make install`). Neither has been done.
- Optional: after the next triage run, look at a down-ranked recommendation and check its reason.
- Known limit: a project spread across several repositories may occasionally have a fix card withheld for an error on a live branch in another repository. The recommendation is still filed.
