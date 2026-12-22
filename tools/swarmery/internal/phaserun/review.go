package phaserun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/workaround"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The review stage (decision D4): a phase doc carrying `**Review:** on` gets a
// second, read-only headless session after its run settles done|partial and before
// the verifier grades it. The reviewer reads the phase doc and the run's diff and
// answers with code-reviewer's contract (findings, a `kind: review` block, one
// VERDICT line). Every PASS, FAIL and incomplete review is written into the doc as
// a `kind: review` block under `## Review` (wsingest.AppendReviewFindings, D42).
// A FAIL starts ONE fix re-run, followed by a second review round that is given
// only the first round's findings, its scope_left and the diff since (round2.go).
// At most two automatic rounds: a review that is incomplete (D20, incomplete.go)
// or still failing after the second round opens an operator decision — repeat the
// review or accept it as is (review_rounds.go). Every review is a row in
// phase_reviews.
//
// Read-only-ness is established twice, independently, because `claude` may change
// its tool set between versions: on the argv (Edit, Write, MultiEdit, NotebookEdit
// AND Bash denied — reviewDeniedTools on top of verify's read-only set, one flag)
// and after the fact (the worktree fingerprinted before and after; any change is
// an inconclusive `reviewer-mutated-tree` and the tree is restored).

// Review classes. Like verify's, an inconclusive detail is "<class>: <detail>".
const (
	// ClassReviewerMutatedTree — the worktree differed after the review from what
	// it was before it. The verdict is void whatever it said, and the tree has been
	// restored so the verifier grades what the executor left.
	ClassReviewerMutatedTree = "reviewer-mutated-tree"
	classReviewerNotStarted  = "reviewer-did-not-start"
	classReviewerTimedOut    = "reviewer-timed-out"
	classReviewerNoVerdict   = "reviewer-produced-no-verdict"
	classReviewCouldNot      = "could-not-conclude"
	classReviewUnverifiable  = "not-verifiable"
)

// reviewDeniedTools are denied on top of verify's read-only set: the verifier may
// run checks, a reviewer only reads (code-reviewer.md: "no write tools, no shell").
var reviewDeniedTools = []string{"Bash"}

// reviewDenials is what a reviewer spawn denies on top of verify's read-only set:
// reviewDeniedTools, then the verifier's daemon-API rules for s.DaemonPort. With
// Bash denied whole the rules change nothing today; they keep the reviewer off the
// daemon's API should that denial ever narrow, and they are the verifier's list.
// docPath, when set, adds lentDocDenials: the phase reviewer is shown the doc
// through graderDoc and must not read the unstripped copies around it.
func (s *Service) reviewDenials(docPath string) []string {
	out := append(append([]string(nil), reviewDeniedTools...), verify.DaemonDenyPatterns(s.DaemonPort)...)
	return append(out, lentDocDenials(docPath)...)
}

// reviewerPreamble is reviewerRole followed by the daemon-API rule for port: the
// opening of both the phase and the plan branch review prompt.
func reviewerPreamble(daemonPort int) string {
	return reviewerRole + "\n\n" + verify.DaemonAPINotice(daemonPort)
}

// reviewBudgetLine tells a reviewer the hard timeout it runs under, or "" when the
// service was given none. Whole minutes, rounded DOWN, as the verifier's
// budgetLine: the process is killed at the exact budget, and a killed review
// leaves nothing behind.
func reviewBudgetLine(budget time.Duration) string {
	if budget < time.Minute {
		return ""
	}
	return fmt.Sprintf("\n\nTIME BUDGET: %d minutes from your start. At the limit the process is killed and everything unwritten is lost. "+
		"Read the riskiest changes first. If you cannot cover the whole scope in time, stop reading while you can still write: "+
		"finish with the kind: review block (complete: false, the rest in scope_left) and the VERDICT line.", int(budget/time.Minute))
}

// reviewModel is the reviewer's model: code-reviewer's own (opus), pinned to the
// verifier's full ID. "" would inherit the account default, which is not the
// agent's model and may cost twice as much.
const reviewModel = verify.DefaultModel

const (
	// reviewFindingsCap bounds phase_reviews.findings (the migration's 64 KB).
	reviewFindingsCap = 64 << 10
	// reviewDiffMaxBytes bounds the diff inlined into the prompt. The prompt is an
	// argv element, and ARG_MAX (1 MB on macOS) covers the whole argv + env.
	reviewDiffMaxBytes = 256 << 10
	// maxHashedUntracked bounds how many untracked files the fingerprint reads.
	maxHashedUntracked = 2000
	// maxHashedFileBytes: a larger untracked file is fingerprinted by size+mtime.
	maxHashedFileBytes = 4 << 20
)

// reviewerRole is code-reviewer.md's role and output contract
// (plugins/core/agents/code-reviewer.md, "Role" + "Output" + "Bounds"), restated
// for a headless run: the daemon cannot read the plugin cache, and the verdict line
// is the one verify.ParseVerdict already reads. The `kind: review` block contract
// (mdfence.ParseReviews) is restated verbatim; its fence keeps the block's
// `verdict:` key out of ParseVerdict's reach, which skips fenced lines.
const reviewerRole = `You are the fleet's independent code reviewer, running headless and READ-ONLY in the git worktree of a finished plan-phase run (your cwd). You read code and judge it; you never fix it. You have Read, Glob and Grep; every write tool and the shell are denied, and the worktree is fingerprinted before and after you run — any change to it voids your verdict.

Review the change below against the phase document it was meant to implement. Lenses:
- Correctness — will this break? Trace the failure scenario concretely (inputs/state → wrong output) before claiming a bug.
- Silent failures — swallowed errors, empty catches, missing propagation, fail-open paths.
- Contract alignment — do the layers agree (schema ↔ types ↔ validation ↔ API ↔ client)? Name the exact mismatch.
- Plan conformance — compare what shipped against the phase document: scope drift, criteria ticked but not met, unapproved dependencies.
- Quality — only findings a maintainer would act on; style nits without consequence are noise.

Output: list only problems you would block the merge for — for each, file:line, one sentence on why it is wrong, and how to show it fails. Rank them by severity (P0 blocking / P1 must-fix). Zero findings is a legitimate result; say so plainly. At most one extra line for a non-blocking note, marked as non-blocking. When a verdict would need a build or test run, say so — the verifier runs after you. Verify each finding before reporting it: a plausible-sounding false positive erodes the whole gate's trust.

When the prompt carries a BLAST RADIUS line — the phase document's list of who calls what the phase changes — read those call sites against the change, and list each one you read in checked_callers.

Immediately before the verdict line, restate the review as one fenced ` + "```yaml" + ` block with kind: review — the machine copy appended to the phase document's ## Review section (one block per round):

` + "```yaml" + `
kind: review
round: 1                 # the REVIEW ROUND line below: 1, 2, … or plan
verdict: FAIL            # the same word as the VERDICT line
complete: true           # false when you stopped before covering the scope
scope_left: []           # with complete: false — the files/areas you did not read
findings:                # the merge-blocking findings above, same order; [] for none
  - id: R1-1             # R<round>-<n>; RP-<n> on the plan round
    type: silent-failure # correctness | silent-failure | contract | plan-conformance | quality | spec
    file: src/lib/export/writer.ts
    line: 84
    criterion: "upload failure is reported"   # the acceptance criterion it breaks, if any
    test_caught: false   # true only when an existing test fails because of it
    evidence: "catch {} swallows the putObject error"
    note: "fail the upload in a test: the handler still returns 200"
resolves: []             # ids of earlier rounds' findings you confirmed fixed
ids: []                  # - {id: <symbol/key the change relies on>, evidence: <file:line | missing>}
drift: []                # - {criterion: <ticked but not true>, file: <path>, note: <why>}
checked_callers: []      # call sites you read for a changed signature (file:line)
` + "```" + `

round and verdict are required; keep every other key, writing [] when it is empty. Quote any value containing ": ", " #", or starting with *, [ or {. When you stopped early — a turn limit, a scope too large to finish — say complete: false and list what is left in scope_left; never present a partial review as a whole one. The non-blocking line stays out of the block.

type spec — the phase document itself is wrong, not the code: a criterion is unfalsifiable, contradicts another criterion or the Goal, or cannot be met inside the phase's scope; name it in criterion. A FAIL whose findings are all spec goes to the operator, not into a fix round, so use spec only when no change to the code could satisfy the document. A decided D-n is not a finding: a spec finding may say a criterion contradicts a D-n, never re-open the D-n itself.

End with exactly one final line, nothing after it:
VERDICT: PASS | FAIL | INCONCLUSIVE
FAIL when any P0/P1 stands; INCONCLUSIVE only when you genuinely could not assess (missing files, no diff) — name what was missing.`

// verdictRuleAnchor opens reviewerRole's closing paragraph — the verdict line's
// rule. Level-gated paragraphs are inserted right before it.
const verdictRuleAnchor = "\n\nEnd with exactly one final line"

// implicitDecisionsParagraph asks the reviewer, from quality standard up, for
// the behaviours the change fixes that the doc does not state (proportional
// quality gates, phase 12). The reviewer never sees the executor's Completion
// Report (graderDoc), so the two lists are independent; the daemon matches them.
const implicitDecisionsParagraph = `implicit_decisions — add one more key to the kind: review block: every behaviour this change fixes that the phase document does not state — an edge case, error handling, a data shape, a default value, an ordering, concurrency, a migration choice. Only behaviour a user or a caller can observe, at most 10 items, each {what, file, line} at the place the change fixes it:

` + "```yaml" + `
implicit_decisions:      # [] when the document states everything the change does
  - {what: "an empty export returns 204, not an empty file", file: src/lib/export/handler.ts, line: 41}
  - {what: "a retried upload overwrites the earlier object instead of failing", file: src/lib/export/writer.ts, line: 97}
` + "```" + `

They are not findings: they never change the verdict, and they stay out of the findings list.`

// reviewerRoleAt is reviewerRole at a phase's effective quality level: from
// standard up with implicitDecisionsParagraph before the verdict rule; at off
// (or an unknown level) reviewerRole byte for byte.
func reviewerRoleAt(level quality.Level) string {
	if !quality.AtLeast(level, quality.Standard) {
		return reviewerRole
	}
	return strings.Replace(reviewerRole, verdictRuleAnchor, "\n\n"+implicitDecisionsParagraph+verdictRuleAnchor, 1)
}

// reviewPrompt renders the reviewer's prompt: the guard check's summary FIRST when
// it found anything (GuardResult.Summary — the reviewer reads what the run did to
// protected paths before anything the run says about itself), the role and the
// daemon-API rule for daemonPort, reviewerInputNote, the review round (1 for a
// phase's first review, 2 for the review after its fix re-run — the `round` of the
// reviewer's `kind: review` block), the phase doc as it stands now through
// graderDoc (the executor's ticks kept, its report and the review rounds not), the
// places the run's agent said it changed course (lookFirst; the section is absent
// when there are none), the accepted lessons for the phase's areas (checkFirst,
// rendered by lessons.ReviewerSection; "" for none), and the run's diff.
func reviewPrompt(guardSummary, title, doc, diff string, daemonPort, round int, lookFirst workaround.PhaseHits, checkFirst string) string {
	return reviewPromptWithDecisions(guardSummary, title, doc, diff, "", daemonPort, round, lookFirst, checkFirst)
}

// reviewPromptWithDecisions is reviewPrompt with the plan's decided D-n
// (planDecisionsBrief; "" for none) between the blast radius and the phase doc.
func reviewPromptWithDecisions(guardSummary, title, doc, diff, decisions string, daemonPort, round int, lookFirst workaround.PhaseHits, checkFirst string) string {
	return reviewPromptAt(quality.Off, guardSummary, title, doc, diff, decisions, daemonPort, round, 0, lookFirst, checkFirst)
}

// reviewPromptAt is reviewPromptWithDecisions at the phase's effective quality
// level: the role is reviewerRoleAt(level), and budget is the reviewer's hard
// timeout (reviewBudgetLine). At off with no budget it renders
// reviewPromptWithDecisions' prompt byte for byte (testdata/review_prompt_off.golden).
func reviewPromptAt(level quality.Level, guardSummary, title, doc, diff, decisions string, daemonPort, round int, budget time.Duration, lookFirst workaround.PhaseHits, checkFirst string) string {
	// The doc a grader sees: no Completion Report, no posterior, no earlier review
	// rounds (grader_doc.go) — the reviewer judges the diff against the criteria,
	// not against anyone's account of it.
	doc, _ = graderDoc(doc)
	var b strings.Builder
	if g := strings.TrimSpace(guardSummary); g != "" {
		b.WriteString(g)
		b.WriteString("\n\n")
	}
	b.WriteString(reviewerRoleAt(level) + "\n\n" + verify.DaemonAPINotice(daemonPort))
	b.WriteString(reviewBudgetLine(budget))
	b.WriteString("\n\n")
	b.WriteString(reviewerInputNote)
	b.WriteString("\n\nREVIEW ROUND: ")
	b.WriteString(strconv.Itoa(round))
	b.WriteString("\n\nPHASE: ")
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString(blastRadiusBrief(doc))
	if decisions != "" {
		b.WriteString("\n\n")
		b.WriteString(decisions)
	}
	b.WriteString("\n\nPHASE DOCUMENT:\n----------------------------------------\n")
	b.WriteString(strings.TrimRight(doc, "\n"))
	b.WriteString("\n----------------------------------------\n\n")
	b.WriteString(lookFirstSection(lookFirst))
	b.WriteString(checkFirst)
	b.WriteString(diff)
	return b.String()
}

// blastRadiusBrief repeats the phase doc's `Blast radius:` line — the planner's
// list of who calls what the phase changes (wsingest.ParseBlastRadius, core
// workspace-plans resources/blast-radius.md) — on its own line of the brief, so
// the reviewer reads those call sites and lists them in checked_callers rather
// than having to find the line inside the doc. A doc without one says so.
func blastRadiusBrief(doc string) string {
	line := wsingest.ParseBlastRadius(doc)
	if line == "" {
		return "BLAST RADIUS: the phase document declares none — list in checked_callers any call site you read for a changed signature."
	}
	// ParseBlastRadius matched the prefix case-insensitively; it is ASCII, so its
	// length is the same whatever the case. Drop it and any bold marker after it.
	rest := strings.TrimSpace(strings.TrimLeft(line[len("blast radius:"):], "*"))
	return "BLAST RADIUS: " + rest + "\nRead these call sites against the diff; list each one you read, as file:line, in the block's checked_callers."
}

// reviewDecisionsCap bounds the plan's `## Decisions` block in the prompt (the
// prompt is one argv element; see reviewDiffMaxBytes).
const reviewDecisionsCap = 16 << 10

// planDecisionsBrief is the plan README's `## Decisions` block (the README beside
// the phase doc), verbatim, under the line telling the reviewer that a decided
// D-n is not a finding — a reviewer that re-litigates settled decisions inflates
// the spec count. "" when there is no README or it has no such section.
func planDecisionsBrief(docPath string) string {
	if docPath == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(docPath), "README.md"))
	if err != nil {
		return ""
	}
	sec := wsingest.Section(string(raw), "Decisions")
	if sec == "" {
		return ""
	}
	if len(sec) > reviewDecisionsCap {
		sec = strings.ToValidUTF8(sec[:reviewDecisionsCap], "") + "\n[… decisions truncated; read the rest in the plan README]"
	}
	return "PLAN DECISIONS (the plan README's ## Decisions, verbatim) — these are decided; decided D-n are not findings. " +
		"A spec finding may say a criterion contradicts a D-n; it may not re-open the D-n itself.\n" +
		"----------------------------------------\n" + sec + "\n----------------------------------------"
}

// lookFirstMax bounds the list in the prompt; the phase card shows them all.
const lookFirstMax = 20

// lookFirstSection lists the run's workaround hits (D23) — where the executor
// said "instead", "for now", "pre-existing"… — so the reviewer checks those
// places in the diff first. Advisory: a hit is a pointer, not a finding.
func lookFirstSection(h workaround.PhaseHits) string {
	if len(h.Hits) == 0 && h.Total == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Look first — the agent changed course here:\n")
	b.WriteString("(the executor's own words, matched against the workaround-words list; each is a place to check in the diff, not a finding by itself)\n")
	for i, hit := range h.Hits {
		if i == lookFirstMax {
			break
		}
		fmt.Fprintf(&b, "- %q — %s\n", hit.Word, hit.Sentence)
		if hit.Before != "" {
			fmt.Fprintf(&b, "    before: %s\n", hit.Before)
		}
		if hit.After != "" {
			fmt.Fprintf(&b, "    after: %s\n", hit.After)
		}
	}
	if more := h.Total - min(len(h.Hits), lookFirstMax); more > 0 {
		fmt.Fprintf(&b, "- … and %d more on the phase card.\n", more)
	}
	b.WriteString("\n")
	return b.String()
}

// lookFirst reads the run session's workaround hits for the review prompt. The
// ingest tail stores them as the run's transcript lands; a read failure is
// logged and leaves the section out — it never blocks the review.
func (s *Service) lookFirst(phaseID int64, runUUID string) workaround.PhaseHits {
	if s.DB == nil || runUUID == "" {
		return workaround.PhaseHits{}
	}
	h, err := workaround.ForPhase(s.DB, phaseID, runUUID)
	if err != nil {
		log.Printf("warning: phaserun: phase=%d workaround hits unreadable: %v", phaseID, err)
		return workaround.PhaseHits{}
	}
	return h
}

// checkFirst reads the reviewer's «Check first» list (Service.CheckFirst). A
// panic in the hook is logged and leaves the section out — it never blocks the
// review.
func (s *Service) checkFirst(phaseID int64) (text string) {
	if s.CheckFirst == nil {
		return ""
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("warning: phaserun: phase=%d check-first lessons panicked: %v", phaseID, r)
			text = ""
		}
	}()
	return s.CheckFirst(phaseID)
}

// reviewRecorded tells Service.ReviewRecorded a review was recorded; a panic in
// the hook is logged, never propagated.
func (s *Service) reviewRecorded(phaseID int64) {
	if s.ReviewRecorded == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("warning: phaserun: phase=%d review-recorded hook panicked: %v", phaseID, r)
		}
	}()
	s.ReviewRecorded(phaseID)
}

// reviewGit is the git the review stage shells out to in the run's worktree: the
// service's seam when wired (the daemon wires worktree.Manager's), the real binary
// otherwise. Unlike base resolution, the review has no "unknown" fallback — a
// worktree it cannot read is a review it cannot vouch for.
func (s *Service) reviewGit() worktree.Git {
	if s.Git != nil {
		return s.Git
	}
	return worktree.ExecGit{}
}

// reviewDiff renders the diff section of the prompt: `git diff base...HEAD --stat`
// and the full diff of at most verify.DefaultMaxDiffFiles files, capped at
// reviewDiffMaxBytes. base is the run's recorded start point; without one there is
// no honest range, and the prompt says so instead of diffing the branch against
// itself.
func (s *Service) reviewDiff(dir, base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return "DIFF: unavailable — this run recorded no start point, so there is no honest base to diff against. Review the commits on HEAD that the phase document describes."
	}
	return s.diffSection(dir, []string{base + "...HEAD"})
}

// diffSection renders `git diff --stat <rng>` and the full diff of at most
// verify.DefaultMaxDiffFiles files, capped at reviewDiffMaxBytes. rng is one
// range (`base...HEAD`) or two tree-ish (round 2: the previous round's tree and
// this one's).
func (s *Service) diffSection(dir string, rngArgs []string) string {
	g := s.reviewGit()
	rng := strings.Join(rngArgs, " ")
	stat, err := g.Run(dir, append([]string{"diff", "--stat"}, rngArgs...)...)
	if err != nil {
		return fmt.Sprintf("DIFF: unavailable — `git diff --stat %s` failed: %v", rng, err)
	}
	names, err := g.Run(dir, append([]string{"diff", "--name-only"}, rngArgs...)...)
	if err != nil {
		return fmt.Sprintf("DIFF: unavailable — `git diff --name-only %s` failed: %v", rng, err)
	}
	var files []string
	for _, l := range strings.Split(names, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			files = append(files, l)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "DIFF STAT (git diff --stat %s):\n%s\n", rng, strings.TrimRight(stat, "\n"))
	if len(files) == 0 {
		b.WriteString("\nThe run's range holds no changed files.\n")
		return b.String()
	}
	shown := files
	if len(shown) > verify.DefaultMaxDiffFiles {
		shown = shown[:verify.DefaultMaxDiffFiles]
		fmt.Fprintf(&b, "\nThe change spans %d files; the full diff below covers the first %d. Read the rest from the tree.\n",
			len(files), len(shown))
	}
	args := append(append([]string{"diff"}, rngArgs...), "--")
	full, err := g.Run(dir, append(args, shown...)...)
	if err != nil {
		fmt.Fprintf(&b, "\nFULL DIFF: unavailable — %v\n", err)
		return b.String()
	}
	if len(full) > reviewDiffMaxBytes {
		full = full[:reviewDiffMaxBytes] + "\n[… diff truncated at " + strconv.Itoa(reviewDiffMaxBytes>>10) + " KB; read the rest from the tree]"
	}
	fmt.Fprintf(&b, "\nFULL DIFF:\n----------------------------------------\n%s\n----------------------------------------\n",
		strings.TrimRight(full, "\n"))
	return b.String()
}

// worktreeFingerprint identifies the CONTENT of a worktree — committed and not.
//
// worktree.Manager.TreeHash alone is `rev-parse HEAD^{tree}`: the tree of the HEAD
// commit. An edit the reviewer did not commit (the only kind it could make) is
// invisible to it. So a clean worktree is fingerprinted by exactly that tree id,
// and a dirty one by the tree id plus a hash of `git status --porcelain`, the
// tracked changes against HEAD (`git diff HEAD --binary`) and the content of every
// untracked, non-ignored file. Equal before and after ⇒ the review changed nothing
// git can see.
func (s *Service) worktreeFingerprint(dir string) (string, error) {
	if s.treeFingerprint != nil {
		return s.treeFingerprint(dir)
	}
	g := s.reviewGit()
	out, err := g.Run(dir, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return "", err
	}
	tree := strings.TrimSpace(out)
	status, err := g.Run(dir, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(status) == "" {
		return tree, nil
	}
	h := sha256.New()
	_, _ = io.WriteString(h, status)
	diff, err := g.Run(dir, "diff", "HEAD", "--binary")
	if err != nil {
		return "", err
	}
	_, _ = io.WriteString(h, diff)
	others, err := g.Run(dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", err
	}
	n := 0
	for _, rel := range strings.Split(others, "\x00") {
		if rel = strings.TrimSpace(rel); rel == "" {
			continue
		}
		if n++; n > maxHashedUntracked {
			break
		}
		hashUntracked(h, filepath.Join(dir, rel), rel)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	return tree + "+dirty:" + sum[:16], nil
}

// hashUntracked folds one untracked path into h: a symlink by its target, a small
// regular file by its bytes, anything else (a big file, a directory, an unreadable
// path) by what Lstat says about it.
func hashUntracked(h io.Writer, abs, rel string) {
	_, _ = io.WriteString(h, "\x00"+rel+"\x00")
	fi, err := os.Lstat(abs)
	if err != nil {
		_, _ = io.WriteString(h, "missing")
		return
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		target, _ := os.Readlink(abs)
		_, _ = io.WriteString(h, "link:"+target)
	case fi.Mode().IsRegular() && fi.Size() <= maxHashedFileBytes:
		if b, err := os.ReadFile(abs); err == nil {
			_, _ = h.Write(b)
			return
		}
		fallthrough
	default:
		fmt.Fprintf(h, "%s:%d:%d", fi.Mode(), fi.Size(), fi.ModTime().UnixNano())
	}
}

// restoreTree puts a worktree the reviewer changed back to HEAD: tracked files
// checked out, untracked files removed. Gitignored paths (the lent dependency
// symlinks) are left alone — `clean -fd` without -x does not touch them.
func (s *Service) restoreTree(dir string) error {
	g := s.reviewGit()
	if _, err := g.Run(dir, "checkout", "--", "."); err != nil {
		return err
	}
	_, err := g.Run(dir, "clean", "-fd")
	return err
}

// reviewOutcome is one review's record, the phase_reviews row in waiting.
type reviewOutcome struct {
	sessionUUID, treeBefore, treeAfter string
	verdict, detail, findings          string
	// block is the reviewer's own `kind: review` block (the last one that parses
	// in its output); nil when it wrote none readable. On the plan review it is
	// the last `round: plan` block (planRoundBlock).
	block *mdfence.Review
	// blocks are all the parsable `kind: review` blocks of the output and
	// blockErrs counts the ones that did not parse (ClassifyReview).
	blocks    []mdfence.Review
	blockErrs int
	// prior is a round-2 review's input: the previous round's open findings
	// (unaddressedFindings checks the answer against them). fullDiff: the
	// round-2 diff base was unknown, so the brief carried the run's whole diff.
	prior    []mdfence.Finding
	fullDiff bool
	// guard is the run's guard check, recorded as phase_reviews.guard_json.
	guard GuardResult
	// inputs is what the reviewer was shown, recorded as phase_reviews.inputs_json
	// (migration 0139). The zero value ("{}") for a review that never started.
	inputs runcore.GraderInputs
}

// reviewerBlock is the last parsable `kind: review` block of the reviewer's
// output — the contract asks for it right before the VERDICT line — or nil.
func reviewerBlock(output string) *mdfence.Review {
	rs, _ := reviewerBlocks(output)
	if len(rs) == 0 {
		return nil
	}
	return &rs[len(rs)-1]
}

// reviewerBlocks is every `kind: review` block of the reviewer's output that
// parses, and how many did not.
func reviewerBlocks(output string) ([]mdfence.Review, int) {
	rs, errs := mdfence.ParseReviews(output)
	return rs, len(errs)
}

// reviewRun is the review stage of a finished phase run. It returns the verdict
// ("" when no review ran) and whether a fix re-run must be started — which the
// CALLER does, after the run's slot is released (startReviewFix).
//
// Skipped (silently) unless the stage is wired, the doc opted in, the run ended
// done|partial (a run that stopped mid-edit is measuring the interruption) and the
// worktree is known. Every other failure is recorded as an inconclusive review and
// never changes the run's own outcome.
func (s *Service) reviewRun(phaseID int64, info phaseInfo, acq worktree.Acquired, endState string, guard GuardResult) (verdict string, fix bool) {
	if s.Review == nil || info.ReviewMode != wsingest.ReviewOn || acq.Path == "" ||
		(endState != "done" && endState != "partial") {
		return "", false
	}
	round, runUUID := s.reviewState(phaseID)
	return s.reviewCycle(phaseID, info, acq, round, runUUID, false, guard)
}

// reviewCycle runs one review round and decides what follows it. fixRound is
// review_fix_round: 0 before the fix re-run (this is round 1 of the cycle), 1
// after it (round 2, given the round-2 brief), maxAutoReviewRounds once the
// cycle handed over to the operator. manual marks a review the operator asked
// for (repeat-review): it never starts a fix re-run and never uses the brief.
//
// guard is the run's guard check (guard.go): its summary opens the reviewer's
// prompt and it is recorded on the phase_reviews row. A repeated review has no
// run of its own, so it passes the zero GuardResult.
func (s *Service) reviewCycle(phaseID int64, info phaseInfo, acq worktree.Acquired, fixRound int, runUUID string, manual bool, guard GuardResult) (verdict string, fix bool) {
	started := s.ts()
	// review_fix_round counts fix re-runs (0 before the first); the block's round
	// counts reviews, so the first review is round 1 — and never one the doc
	// already carries.
	reviewRound := wsingest.NextReviewRound(info.DocPath, fixRound+1)
	second := !manual && fixRound == 1
	out := s.recoveredReview(phaseID, info, acq, reviewRound, second, guard)
	out.guard = guard
	if out.inputs.V != 0 {
		out.inputs.Round, out.inputs.Manual = reviewRound, manual
	}

	// D20 first: an incomplete review is never a PASS or a FAIL of record.
	rawVerdict := out.verdict
	sub, incomplete := ClassifyReview(out, out.blocks)
	var reason string
	switch {
	case incomplete:
		reason = incompleteReason(sub)
		out.verdict, out.detail = string(verify.VerdictInconclusive), incompleteDetail(sub, out.detail)
	case second && out.block != nil:
		// D42: a previous finding the round neither resolved nor re-reported is
		// added back by the daemon, and the round fails on it.
		if added := unaddressedFindings(out.prior, out.block, reviewRound); len(added) > 0 {
			b := *out.block
			b.Findings = append(append([]mdfence.Finding(nil), b.Findings...), added...)
			out.block = &b
			out.verdict = string(verify.VerdictFail)
			out.detail = strings.TrimSpace(out.detail + fmt.Sprintf("\n%d finding(s) of round %d unaddressed — added by the daemon",
				len(added), reviewRound-1))
		}
	}
	if second && out.fullDiff {
		out.detail = strings.TrimSpace(out.detail + "\n" + DetailRound2FullDiff)
	}

	// PASS, FAIL and incomplete alike become a `kind: review` block in the doc;
	// the row keeps the same block text (or, when the reviewer wrote none, its
	// whole output). A reviewer that broke its contract (mutated tree) or never
	// started writes nothing: that is INCONCLUSIVE, not a round.
	var block wsingest.ReviewBlock
	recorded := incomplete || out.verdict == string(verify.VerdictPass) || out.verdict == string(verify.VerdictFail)
	now := s.clock()
	if recorded {
		blockVerdict := strings.ToUpper(out.verdict)
		if incomplete {
			// The reviewer's own word when it said one; INCONCLUSIVE when it did not.
			blockVerdict = strings.ToUpper(rawVerdict)
		}
		block = wsingest.ReviewBlock{Review: out.block, Verdict: blockVerdict, Prose: out.findings, Incomplete: reason}
		if rawVerdict != string(verify.VerdictFail) {
			block.Prose = "" // a PASS without a block records the round, not the prose
		}
		if out.block != nil {
			if text, err := wsingest.RenderReviewBlock(block, reviewRound, now); err == nil {
				out.findings = text
			}
		}
	}
	s.recordReview(phaseID, info, runUUID, fixRound, started, out)
	// The epic payload carries the phase's reviews: refetch it now, not after the
	// verifier (which may take minutes) reaches the defer's own notify.
	s.notify(info.WorkspaceTaskID)
	log.Printf("phaserun: phase=%d review %s (fix round %d, review round %d, manual %v) %s",
		phaseID, out.verdict, fixRound, reviewRound, manual, out.detail)

	var appendErr error
	if recorded {
		if appendErr = appendReviewRound(info.DocPath, block, reviewRound, now); appendErr != nil {
			log.Printf("error: phaserun: phase=%d review %s could not be written into %s: %v",
				phaseID, out.verdict, info.DocPath, appendErr)
		}
	}
	// Repeated findings become lesson candidates (verify-not-trust phase 8): the
	// hook only schedules the grouping, after the next scan projects this block.
	s.reviewRecorded(phaseID)

	switch {
	case incomplete:
		// D20: no fix re-run on a review nobody can vouch for — the operator
		// decides whether to repeat it or accept it as is.
		s.handOverReview(phaseID, info, reviewRound, reason, HandoverIncomplete)
	case out.verdict == string(verify.VerdictPass):
		// A pass closes the fix cycle: a later review may start a fix again.
		s.setReviewFixRound(phaseID, 0)
	case out.verdict == string(verify.VerdictFail):
		// Every finding blames the phase doc, not the code (type spec).
		allSpec := out.block != nil && mdfence.AllSpec(out.block.Findings)
		if manual || fixRound > 0 {
			// The automatic rounds are spent (or the operator asked for this one)
			// and the review still fails: recorded above, handed over. The
			// verifier still grades the run.
			cause := HandoverExecutor
			if allSpec {
				cause = HandoverSpec
			}
			s.handOverReview(phaseID, info, reviewRound,
				fmt.Sprintf("the review still fails after round %d", reviewRound), cause)
			return out.verdict, false
		}
		if appendErr != nil {
			// No findings in the doc ⇒ a re-run would not know what to fix.
			log.Printf("error: phaserun: phase=%d review FAIL without findings in the doc — no fix re-run", phaseID)
			return out.verdict, false
		}
		if allSpec && s.qualityAtLeast(phaseID, quality.Standard) {
			// A fix round cannot repair a doc: the operator revises it. At quality
			// off the fix round runs as before; only the type is recorded.
			s.handOverReview(phaseID, info, reviewRound, HandoverSpecReason, HandoverSpec)
			return out.verdict, false
		}
		// Read now, not from the info loaded at run start: the change request may
		// have merged while the run or its review was working, and a fix round on a
		// merged phase lands nowhere (StartWith would refuse it anyway). The verdict
		// stays recorded above; open findings are a follow-up phase's business.
		if s.phaseMergedNow(phaseID) {
			log.Printf("phaserun: phase=%d review FAIL on a phase whose change request is already merged — no fix re-run, the findings stay in the doc", phaseID)
			return out.verdict, false
		}
		s.setReviewFixRound(phaseID, 1)
		return out.verdict, true
	}
	return out.verdict, false
}

// phaseMergedNow reports whether the phase's landing_state is merged at this
// moment. A read failure is logged and reads false: StartWith's own guard still
// refuses the fix start on a merged phase.
func (s *Service) phaseMergedNow(phaseID int64) bool {
	var state string
	if err := s.DB.QueryRow(`SELECT COALESCE(landing_state, '') FROM epic_phases WHERE id = ?`, phaseID).Scan(&state); err != nil {
		log.Printf("warning: phaserun: phase=%d read landing_state: %v", phaseID, err)
		return false
	}
	return state == landingMerged
}

// guardedReviewRun is reviewRun as runAndHandle's defer calls it: a panic anywhere
// in the review stage is logged and read as an inconclusive review that asks for no
// fix, so the verifier, the worktree removal and the slot release after it still run.
func (s *Service) guardedReviewRun(phaseID int64, info phaseInfo, acq worktree.Acquired, endState string, guard GuardResult) (verdict string, fix bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("error: phaserun: phase=%d review stage panicked: %v — read as inconclusive (%s)",
				phaseID, r, classReviewerNotStarted)
			verdict, fix = string(verify.VerdictInconclusive), false
		}
	}()
	return s.reviewRun(phaseID, info, acq, endState, guard)
}

// recoveredReview is review with a panic turned into an inconclusive
// `reviewer-did-not-start` outcome, so the review is still recorded and the run's
// exit path carries on.
func (s *Service) recoveredReview(phaseID int64, info phaseInfo, acq worktree.Acquired, reviewRound int, second bool, guard GuardResult) (o reviewOutcome) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("error: phaserun: phase=%d reviewer panicked: %v", phaseID, r)
			o = reviewOutcome{
				verdict: string(verify.VerdictInconclusive),
				detail:  fmt.Sprintf("%s: the review panicked: %v", classReviewerNotStarted, r),
			}
		}
	}()
	return s.review(phaseID, info, acq, reviewRound, second, guard)
}

// review runs the reviewer and classifies what came back. The fingerprint is taken
// on both sides of the spawn and compared FIRST: a mutated tree voids any verdict.
// second asks for the round-2 brief (round2.go) instead of the phase doc and the
// run's whole diff.
func (s *Service) review(phaseID int64, info phaseInfo, acq worktree.Acquired, reviewRound int, second bool, guard GuardResult) reviewOutcome {
	inconclusive := func(o reviewOutcome, class, detail string) reviewOutcome {
		o.verdict, o.detail = string(verify.VerdictInconclusive), class+": "+detail
		return o
	}
	var o reviewOutcome
	doc, err := os.ReadFile(info.DocPath)
	if err != nil {
		return inconclusive(o, classReviewUnverifiable, "the phase doc is unreadable: "+err.Error())
	}
	o.treeBefore, err = s.worktreeFingerprint(acq.Path)
	if err != nil {
		return inconclusive(o, classReviewUnverifiable, "could not fingerprint the worktree before the review: "+err.Error())
	}

	o.sessionUUID = s.UUID()
	s.parkReviewSession(phaseID, o.sessionUUID)
	var (
		prompt  string
		summary = guard.Summary()
		hints   graderHints
		in      = runcore.GraderInputs{V: runcore.GraderInputsVersion, Grader: runcore.GraderReview, Model: reviewModel}
	)
	hints.guardSummary = strings.TrimSpace(summary) != ""
	// The copy-back restored criteria the executor reworded (criteria_freeze.go):
	// the reviewer reads that next to the guard's findings, before anything the
	// run says about itself. "" for a run that changed none.
	if tamper := s.criteriaTamperSection(phaseID); tamper != "" {
		summary = strings.TrimSpace(strings.TrimSpace(summary) + "\n\n" + tamper)
	}
	if second {
		brief := s.buildRound2Brief(phaseID, info, acq, reviewRound-1, o.treeBefore)
		o.prior, o.fullDiff = brief.findings, brief.fullDiff
		prompt = round2Prompt(summary, info.Name, brief, s.DaemonPort, reviewRound, s.ReviewTimeout)
		// The brief replaces the phase doc: nothing of it was shown, so nothing
		// of it was stripped.
		in.DocStripped, in.DiffBase = []string{}, brief.diffBase
		hints.round2Brief = true
	} else {
		var runUUID string
		if s.DB != nil {
			_, runUUID = s.reviewState(phaseID)
		}
		lookFirst, checkFirst := s.lookFirst(phaseID, runUUID), s.checkFirst(phaseID)
		clean, stripped := graderDoc(string(doc))
		in.DocStripped, in.DocSHA256 = stripped, runcore.SHA256Hex(clean)
		in.DiffBase = strings.TrimSpace(acq.StartPoint)
		hints.lookFirst = lookFirstSection(lookFirst) != ""
		hints.checkFirst = strings.TrimSpace(checkFirst) != ""
		hints.blastRadius = wsingest.ParseBlastRadius(clean) != ""
		level := quality.Off // no store, no stamped level: the prompt stays as it was
		if s.DB != nil {
			level = quality.Level(s.qualityLevelOf(phaseID))
		}
		// From standard up the reviewer also reads the test-first check's churn
		// list: every edit to a test that existed before the run (phase 13).
		// Placed after the lessons, before the diff the entries point into.
		if quality.AtLeast(level, quality.Standard) {
			checkFirst += preexistingTestsSection(s.stampedChurn(phaseID))
		}
		prompt = reviewPromptAt(level, summary, info.Name, string(doc), s.reviewDiff(acq.Path, acq.StartPoint),
			planDecisionsBrief(info.planDocPath()), s.DaemonPort, reviewRound, s.ReviewTimeout, lookFirst, checkFirst)
	}
	in.Hints, in.PromptSHA256 = hints.list(), runcore.SHA256Hex(prompt)
	// Recorded from here on: the prompt exists, so whatever the reviewer does
	// next, this is what it was (or would have been) shown.
	o.inputs = in
	resolution := claudeacct.Resolve(info.ProjectPath)
	spec := verify.RunSpec{
		Prompt:      prompt,
		SessionUUID: o.sessionUUID,
		Cwd:         acq.Path,
		Model:       reviewModel,
		// Account and estate come from the PROJECT path, never from the worktree,
		// exactly as the verifier resolves them.
		Resolution:      resolution,
		SettingsFile:    runsettings.Compose("review", resolution, runsettings.Inputs{}),
		DisallowedTools: append(s.reviewDenials(info.DocPath), branchDocDenials(info)...),
		// Least privilege: dontAsk with the read tools only (the reviewer never
		// runs a command), on the reviewers' own knob.
		AllowedTools:  verify.ReadOnlyTools(),
		PermissionEnv: verify.ReviewPermEnv,
		// Inside the phase's reservation — the run's own slot, or the one a
		// repeated review was admitted with — still held here (stageGrant).
		Grant: s.stageGrant(phaseID, o.sessionUUID),
	}
	log.Printf("phaserun: phase=%d reviewing worktree=%q", phaseID, acq.Path)
	// context.Background(): the run's own context is already cancelled (the defer's
	// cancel() fired); the reviewer is a new run with its own timeout.
	run, rerr := s.Review.Run(context.Background(), spec)

	o.treeAfter, err = s.worktreeFingerprint(acq.Path)
	if err != nil {
		return inconclusive(o, classReviewUnverifiable, "could not fingerprint the worktree after the review: "+err.Error())
	}
	if run != nil {
		o.findings = capFindings(run.Output)
		o.blocks, o.blockErrs = reviewerBlocks(run.Output)
		if len(o.blocks) > 0 {
			o.block = &o.blocks[len(o.blocks)-1]
		}
	}
	if o.treeAfter != o.treeBefore {
		detail := o.treeBefore + "→" + o.treeAfter
		switch {
		case strings.Contains(o.treeBefore, "+dirty:"):
			// The executor left uncommitted work in the tree; `checkout -- . &&
			// clean -fd` would wipe that too, and the verifier would grade HEAD
			// instead of what the run produced. Leave the tree as it is and let
			// the verdict carry the breach.
			detail += " (not restored: the worktree was already dirty before the review)"
			log.Printf("warn: phaserun: phase=%d reviewer mutated an already-dirty worktree; left as is", phaseID)
		default:
			if err := s.restoreTree(acq.Path); err != nil {
				detail += " (restoring the worktree failed: " + err.Error() + ")"
				log.Printf("error: phaserun: phase=%d reviewer mutated the worktree and it could not be restored: %v", phaseID, err)
			}
		}
		return inconclusive(o, ClassReviewerMutatedTree, detail)
	}
	return concludeReview(o, run, rerr)
}

// preexistingTestsCap bounds the churn entries the brief lists one by one; the
// rest is a count (the prompt is one argv element; see reviewDiffMaxBytes).
const preexistingTestsCap = 60

// preexistingTestsSection renders the churn list for the round-1 brief, or ""
// when there is none. Tests cannot say whether their own changes were needed
// (Osmani, "Comprehension debt"), so the reviewer is asked to: each entry is
// either required by a criterion or a D-n, or it is a `quality` finding.
func preexistingTestsSection(entries []tddcheck.ChurnEntry) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("PRE-EXISTING TESTS CHANGED — this run edited tests that existed before it (the test-first check's churn list). ")
	b.WriteString("For EACH entry, either cite the acceptance criterion or the D-n that requires the change, ")
	b.WriteString("or raise a finding of type `quality` naming the file and line: a test changed to fit the code is the change this list exists to catch.\n")
	for i, e := range entries {
		if i == preexistingTestsCap {
			fmt.Fprintf(&b, "- … and %d more (read the diff of the test files)\n", len(entries)-i)
			break
		}
		fmt.Fprintf(&b, "- %s:%d (%s): `%s` → `%s`\n", e.File, e.Line, e.Kind, e.Old, e.New)
	}
	b.WriteString("\n")
	return b.String()
}

// stampedChurn is the churn list of the phase's stamped TDD detail; nil when
// the phase carries none (no check, quality off, nothing changed).
func (s *Service) stampedChurn(phaseID int64) []tddcheck.ChurnEntry {
	if s.DB == nil {
		return nil
	}
	var detail string
	if err := s.DB.QueryRow(`SELECT COALESCE(tdd_detail, '') FROM epic_phases WHERE id = ?`, phaseID).Scan(&detail); err != nil || detail == "" {
		return nil
	}
	var d tddDetailDTO
	if err := json.Unmarshal([]byte(detail), &d); err != nil {
		log.Printf("warning: phaserun: phase=%d tdd_detail unparsable for the review brief: %v", phaseID, err)
		return nil
	}
	return d.Churn
}

// concludeReview turns what the runner returned into the outcome's verdict and
// detail. Shared by the phase review and the plan branch review (plan_review.go)
// so the two can never read one reviewer output differently. Callers run the
// mutated-tree check first: a mutated tree voids any verdict.
func concludeReview(o reviewOutcome, run *verify.Run, rerr error) reviewOutcome {
	inconclusive := func(o reviewOutcome, class, detail string) reviewOutcome {
		o.verdict, o.detail = string(verify.VerdictInconclusive), class+": "+detail
		return o
	}
	switch {
	case rerr != nil:
		return inconclusive(o, classReviewerNotStarted, rerr.Error())
	case run == nil:
		return inconclusive(o, classReviewerNotStarted, "the runner returned no run")
	case run.TimedOut:
		return inconclusive(o, classReviewerTimedOut, "killed by the hard timeout before it reported a verdict")
	}
	v, reasons := verify.ParseVerdict(run.Output)
	switch v {
	case verify.VerdictPass, verify.VerdictFail:
		o.verdict, o.detail = string(v), reasons
		return o
	}
	if !verify.HasVerdictLine(run.Output) {
		return inconclusive(o, classReviewerNoVerdict, fmt.Sprintf("the reviewer wrote %d bytes (exit code %d) but no VERDICT: line",
			len(run.Output), run.ExitCode))
	}
	return inconclusive(o, classReviewCouldNot, reasons)
}

// capFindings trims the reviewer's output to reviewFindingsCap, keeping the TAIL —
// the findings closest to the verdict line.
func capFindings(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= reviewFindingsCap {
		return s
	}
	return s[len(s)-reviewFindingsCap:]
}

// reviewState reads the phase's fix round and the session of the run under review.
func (s *Service) reviewState(phaseID int64) (round int, runUUID string) {
	if err := s.DB.QueryRow(`SELECT review_fix_round, COALESCE(run_session_uuid, '') FROM epic_phases WHERE id = ?`,
		phaseID).Scan(&round, &runUUID); err != nil {
		log.Printf("warning: phaserun: phase=%d review state unreadable: %v", phaseID, err)
	}
	return round, runUUID
}

// parkReviewSession records the reviewer's session on the phase row at spawn
// (migration 0128), the way run_session_uuid records the executor's. The
// phase_reviews row only lands after the reviewer exits, so without this the
// review stage is invisible while it runs — to the stalled-phase detector
// (internal/stall) and to GET /api/sessions/{uuid} before the transcript exists.
// Best-effort: a lost stamp must not stop the review.
func (s *Service) parkReviewSession(phaseID int64, uuid string) {
	if _, err := s.DB.Exec(`UPDATE epic_phases SET review_session_uuid = ?, review_started_at = ? WHERE id = ?`,
		uuid, s.ts(), phaseID); err != nil {
		log.Printf("warning: phaserun: phase=%d park review session: %v", phaseID, err)
	}
}

func (s *Service) setReviewFixRound(phaseID int64, round int) {
	if _, err := s.DB.Exec(`UPDATE epic_phases SET review_fix_round = ? WHERE id = ?`, round, phaseID); err != nil {
		log.Printf("error: phaserun: phase=%d review_fix_round=%d: %v", phaseID, round, err)
	}
}

// recordReview writes the phase_reviews row, guard_json included (the run's guard
// check, '{}'-shaped when the run had none to make) and inputs_json (what the
// reviewer was shown, '{}' when it never started). Best-effort: a lost record
// must not change the run's outcome, so a failure is logged.
func (s *Service) recordReview(phaseID int64, info phaseInfo, runUUID string, round int, started string, o reviewOutcome) {
	if _, err := s.DB.Exec(`
		INSERT INTO phase_reviews
			(scope, phase_id, workspace_task_id, session_uuid, run_session_uuid,
			 tree_before, tree_after, verdict, detail, findings, fix_round,
			 started_at, finished_at, guard_json, inputs_json)
		VALUES ('phase', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		phaseID, strconv.FormatInt(info.WorkspaceTaskID, 10), o.sessionUUID, runUUID,
		o.treeBefore, o.treeAfter, o.verdict, o.detail, o.findings, round,
		started, s.ts(), guardJSON(o.guard), o.inputs.JSON()); err != nil {
		log.Printf("error: phaserun: phase=%d record review: %v", phaseID, err)
	}
}

// startReviewFix starts the ONE fix re-run a FAIL review asked for. Called from
// the tail of runAndHandle's defer, after the slot was released. A refused start
// (no free slot, a quota gate, …) is logged: the findings are already in the doc,
// so the next start of the phase still sees them.
func (s *Service) startReviewFix(phaseID int64) {
	uuid, err := s.StartWith(phaseID, StartOptions{Returned: true, ReviewFix: true})
	if errors.Is(err, ErrPhaseMerged) {
		// The merge landed between the review's decision and this start: expected,
		// not a fault.
		log.Printf("phaserun: phase=%d review fix re-run not started: %v — the findings stay in the doc", phaseID, err)
		return
	}
	if err != nil {
		log.Printf("warning: phaserun: phase=%d review fix re-run refused: %v — the findings stay in the doc", phaseID, err)
		return
	}
	log.Printf("phaserun: phase=%d review fix re-run started uuid=%s", phaseID, uuid)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
