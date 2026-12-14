package phaserun

// The merged-before-verdict fix (plan phase 9, run-friction-from-blueprint):
// a phase whose change request merged before its own grade could confirm the
// work gets exactly one move — open a follow-up phase for the criteria the
// merge left unconfirmed. Four files change — the new phase doc, the README
// sequencing table, the plan manifest (when the plan has one) and the merged
// doc's own dated note — the same four split-off touches, reusing its plan
// writers (planManifest, wsingest.AppendPlanTableRow, lockDoc). Unlike
// split-off, the merged doc's criteria are NOT removed: the work already
// landed, and deleting a landed doc's own record of it would be a lie in the
// other direction.

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

var (
	// ErrFollowUpPhaseNotFound: no epic_phases row has the id.
	ErrFollowUpPhaseNotFound = errors.New("phaserun: phase not found")
	// ErrFollowUpNoCriteria: the request named no criterion index.
	ErrFollowUpNoCriteria = errors.New("phaserun: no criteria selected")
	// ErrFollowUpBadIndex: an index outside wsingest.ListCriteria(body)'s range —
	// wrapped with the offending index, e.g. "…: 9".
	ErrFollowUpBadIndex = errors.New("phaserun: unknown criterion index")
)

// FollowUpResult is what CreateFollowUp made.
type FollowUpResult struct {
	// TaskID is the follow-up's (and the source's) workspace task id.
	TaskID int64
	// Seq is the new phase's number in the plan.
	Seq int
	// DocName is the new phase doc's basename; DocPath its full path.
	DocName string
	DocPath string
	// Moved are the criteria text as the new doc writes them (class marker
	// included), in the order given.
	Moved []string
}

// CreateFollowUp opens a new phase at the end of phaseID's plan, depending on
// it alone, carrying the criteria at indexes (positions in
// wsingest.ListCriteria(body)'s order — the same order the Criteria tab lists
// them in) as fresh, unticked acceptance criteria plus a [LAND] line of its
// own. The source phase is marked done with verdict "superseded-by-follow-up"
// (an unrecognized value phasegate.Check already treats as a grade, same as
// pass or fail — neither "" nor "inconclusive" — so completion and the
// dependency gate both release) and gets a dated note instead of having the
// moved criteria removed: its own work already reached the base branch.
//
// now is the note's timestamp — a parameter so a test can pin it; callers pass
// time.Now().
func CreateFollowUp(db *sql.DB, phaseID int64, indexes []int, reason string, now time.Time) (FollowUpResult, error) {
	if len(indexes) == 0 {
		return FollowUpResult{}, ErrFollowUpNoCriteria
	}
	var (
		taskID  int64
		seq     int
		docPath string
	)
	err := db.QueryRow(`SELECT workspace_task_id, seq, doc_path FROM epic_phases WHERE id = ?`, phaseID).
		Scan(&taskID, &seq, &docPath)
	if errors.Is(err, sql.ErrNoRows) {
		return FollowUpResult{}, ErrFollowUpPhaseNotFound
	}
	if err != nil {
		return FollowUpResult{}, err
	}

	planDir := filepath.Dir(docPath)
	readmePath := filepath.Join(planDir, "README.md")
	manifestPath := filepath.Join(planDir, "manifest.json")
	for _, p := range []string{docPath, readmePath, manifestPath} {
		unlock := lockDoc(p)
		defer unlock()
	}

	st, err := os.Stat(docPath)
	if err != nil {
		return FollowUpResult{}, fmt.Errorf("read phase doc: %w", err)
	}
	body, err := os.ReadFile(docPath)
	if err != nil {
		return FollowUpResult{}, fmt.Errorf("read phase doc: %w", err)
	}
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		return FollowUpResult{}, fmt.Errorf("the plan README is unreadable: %w", err)
	}
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return FollowUpResult{}, fmt.Errorf("read plan manifest: %w", err)
		}
		manifest = nil
	}

	plan, err := planFollowUp(followUpInput{
		Seq: seq, DocName: filepath.Base(docPath), Doc: string(body), Readme: string(readme), Manifest: manifest,
		Reason: strings.TrimSpace(reason), Indexes: indexes, Now: now,
	})
	if err != nil {
		return FollowUpResult{}, err
	}

	newPath := filepath.Join(planDir, plan.DocName)
	if err := writeNewFile(newPath, plan.Doc, st.Mode().Perm()); err != nil {
		return FollowUpResult{}, fmt.Errorf("follow-up: create %s: %w", plan.DocName, err)
	}
	undo := []func(){func() { _ = os.Remove(newPath) }}
	rollback := func(cause error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		return cause
	}
	if err := wsingest.WriteDocAtomic(readmePath, plan.Readme); err != nil {
		return FollowUpResult{}, rollback(fmt.Errorf("follow-up: write README: %w", err))
	}
	undo = append(undo, func() { _ = wsingest.WriteDocAtomic(readmePath, string(readme)) })
	if plan.Manifest != nil {
		if err := wsingest.WriteDocAtomic(manifestPath, string(plan.Manifest)); err != nil {
			return FollowUpResult{}, rollback(fmt.Errorf("follow-up: write manifest: %w", err))
		}
		undo = append(undo, func() { _ = wsingest.WriteDocAtomic(manifestPath, string(manifest)) })
	}
	if err := wsingest.WriteDocAtomic(docPath, plan.Source); err != nil {
		return FollowUpResult{}, rollback(fmt.Errorf("follow-up: write phase doc: %w", err))
	}
	undo = append(undo, func() { _ = wsingest.WriteDocAtomic(docPath, string(body)) })

	detail := "superseded by follow-up: phase " + strconv.Itoa(plan.Seq) + " (" + plan.DocName + ")"
	if plan.Reason != "" {
		detail += " — " + plan.Reason
	}
	if _, err := db.Exec(`UPDATE epic_phases SET doc_status = 'done', verify_verdict = 'superseded-by-follow-up',
		verify_detail = ? WHERE id = ?`, detail, phaseID); err != nil {
		return FollowUpResult{}, rollback(fmt.Errorf("follow-up: stamp source phase: %w", err))
	}

	log.Printf("phaserun: phase %d opened follow-up phase %d (%s) with %d criteria", seq, plan.Seq, plan.DocName, len(plan.Moved))
	return FollowUpResult{TaskID: taskID, Seq: plan.Seq, DocName: plan.DocName, DocPath: newPath, Moved: plan.Moved}, nil
}

// followUpInput is what planFollowUp plans from.
type followUpInput struct {
	Seq      int
	DocName  string
	Doc      string
	Readme   string
	Manifest []byte
	Reason   string
	Indexes  []int
	Now      time.Time
}

// followUpPlan is the whole follow-up, before anything is written.
type followUpPlan struct {
	Seq      int
	DocName  string
	Doc      string
	Readme   string
	Manifest []byte
	// Source is the merged doc with its Status flipped to Done and a dated note
	// of the follow-up — its criteria are kept, never removed.
	Source string
	Reason string
	Moved  []string
}

// planFollowUp plans a follow-up from the files as read. Pure.
func planFollowUp(in followUpInput) (followUpPlan, error) {
	rows, err := wsingest.ParsePlanTable(in.Readme)
	if err != nil {
		return followUpPlan{}, fmt.Errorf("phaserun: follow-up: the plan README has no phase sequencing table to add the new phase to")
	}

	crits := wsingest.ListCriteria(in.Doc)
	seen := make(map[int]bool, len(in.Indexes))
	var sel []int
	for _, idx := range in.Indexes {
		if idx < 0 || idx >= len(crits) {
			return followUpPlan{}, fmt.Errorf("%w: %d", ErrFollowUpBadIndex, idx)
		}
		if !seen[idx] {
			seen[idx] = true
			sel = append(sel, idx)
		}
	}
	sort.Ints(sel)

	var m *planManifest
	if in.Manifest != nil {
		if m, err = parsePlanManifest(in.Manifest); err != nil {
			// The README is the plan's source of truth and the manifest only mirrors
			// it (a planner regenerates it): a broken one is not made worse, and does
			// not stop the follow-up.
			log.Printf("warning: phaserun: follow-up leaves the plan manifest as it is: %v", err)
			m = nil
		}
	}
	n := 0
	var src wsingest.PlanPhase
	for _, r := range rows {
		n = max(n, r.Seq)
		if r.Doc == in.DocName {
			src = r
		}
	}
	if m != nil {
		n = max(n, m.maxID())
	}
	n++

	slug := phaseDocPrefixRe.ReplaceAllString(strings.TrimSuffix(in.DocName, filepath.Ext(in.DocName)), "")
	if slug == "" {
		slug = "phase-" + strconv.Itoa(in.Seq)
	}
	p := followUpPlan{Seq: n, DocName: fmt.Sprintf("phase-%d-%s-follow-up.md", n, slug), Reason: in.Reason}

	for _, idx := range sel {
		c := crits[idx]
		label := c.Label
		if c.Class != "" {
			label = "[" + c.Class + "] " + label
		}
		p.Moved = append(p.Moved, label)
	}

	title := src.Name
	if mt := phaseTitleRe.FindStringSubmatch(in.Doc); mt != nil {
		title = mt[1]
	}
	if title == "" {
		title = slug
	}
	title += " (follow-up)"
	repo := wsingest.ParseDocRepo(in.Doc)
	p.Doc = followUpDoc(in, n, title, repo, p.Moved)

	if p.Readme, err = wsingest.AppendPlanTableRow(in.Readme, wsingest.PlanPhase{
		Seq: n, Name: title, Doc: p.DocName, DependsOn: []int{in.Seq}, Repo: src.Repo,
	}); err != nil {
		return followUpPlan{}, fmt.Errorf("phaserun: follow-up: %w", err)
	}
	if m != nil {
		repos := m.reposOf(in.DocName)
		if repos == nil {
			repos = []string{}
			if src.Repo != "" {
				repos = append(repos, strings.Trim(src.Repo, "` "))
			}
		}
		if p.Manifest, err = m.withPhase(manifestPhase{
			ID: n, File: p.DocName, Title: "Phase " + strconv.Itoa(n) + " — " + title, Repos: repos,
			DependsOn: []int{in.Seq}, Kind: "implementation", ManualLegs: strings.Contains(p.Doc, "[MANUAL]"),
		}); err != nil {
			log.Printf("warning: phaserun: follow-up leaves the plan manifest as it is: %v", err)
			p.Manifest = nil
		}
	}

	p.Source = sourceWithFollowUpNote(in.Doc, n, p.DocName, in.Reason, in.Now)
	return p, nil
}

// followUpDoc renders the new phase's doc: the merged doc's Repo/Covers/
// Verify/Review/Effort header lines, the reason in plain words, the moved
// criteria (unticked, class kept) and a [LAND] line of its own, and the
// merged doc's guard without its `allow:` list (scope granted to the merged
// phase is not the follow-up's) — the same shape splitoff.go's followupDoc
// renders.
func followUpDoc(in followUpInput, n int, title, repo string, moved []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Phase %d — %s\n", n, title)
	b.WriteString("Status: Pending\n")
	if repo != "" {
		fmt.Fprintf(&b, "**Repo:** %s · **Depends on:** %d\n", repo, in.Seq)
	} else {
		fmt.Fprintf(&b, "**Depends on:** %d\n", in.Seq)
	}
	header := strings.Split(in.Doc, "\n")
	for _, l := range header[:min(len(header), 40)] {
		if strings.HasPrefix(l, "## ") {
			break
		}
		if headerCopyRe.MatchString(l) {
			b.WriteString(strings.TrimSpace(l) + "\n")
		}
	}
	reason := in.Reason
	if reason == "" {
		reason = "Phase " + strconv.Itoa(in.Seq) + "'s change request merged before its own verification could confirm the work."
	}
	fmt.Fprintf(&b, "\n## In plain words\n\n%s\n", reason)
	fmt.Fprintf(&b, "\n## Goal\n\nClose the acceptance criteria phase %d's merge left unconfirmed.\n", in.Seq)
	b.WriteString("\n## Acceptance Criteria\n\n")
	for _, l := range moved {
		b.WriteString("- [ ] " + l + "\n")
	}
	b.WriteString("- [ ] [LAND] phase PR merged into main\n")
	if guard, ok := mdfence.GuardBlockWithoutAllow(in.Doc); ok {
		fmt.Fprintf(&b, "\n## Guard\n\n```yaml\n%s\n```\n", guard)
	}
	b.WriteString("\n## Completion Report\n")
	return b.String()
}

// sourceWithFollowUpNote is the merged doc with its `Status:` marker flipped
// to Done (wsingest.SetDocStatus — the same marker parseDocStatus reads) and a
// dated note of the follow-up inserted right before `## Completion Report`
// (at the end when the doc has none). Its criteria are left exactly as
// written: the work already reached the base branch, and deleting a landed
// doc's own record of it would be a lie in the other direction from the one
// this phase fixes.
func sourceWithFollowUpNote(doc string, seq int, docName, reason string, now time.Time) string {
	note := "\n_Follow-up: phase " + strconv.Itoa(seq) + " (`" + docName + "`) opened " + now.UTC().Format("2006-01-02") + "."
	if reason != "" {
		note += " " + reason
	}
	note += "_\n"
	doc = wsingest.SetDocStatus(doc, "Done")
	if idx := strings.Index(doc, "\n## Completion Report"); idx >= 0 {
		return doc[:idx] + note + doc[idx:]
	}
	return strings.TrimRight(doc, "\n") + "\n" + note
}
