package phaserun

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// The split-off answer to a criterion-impossible stop (plan decision D-2): the
// criteria the run could not close move into a NEW phase at the end of the plan
// that depends on the stopped one, keeping their class, so the stopped phase can
// finish without them and the moved work waits for whoever can do it. Four
// files change — the new phase doc, the README sequencing table, the plan
// manifest (when the plan has one) and the stopped phase's doc — and the
// workspace watcher indexes the new phase on its next rescan.

// answerSplitOff answers a criterion-impossible stop `split-off`. Under the
// locks of the stopped doc, the README and the manifest (in that order; nothing
// else holds two doc locks, so no order can deadlock against it) it plans the
// whole change from what is on disk (planSplitOff), then writes the new doc, the
// README, the manifest and last the stopped doc — whose rewrite carries the
// `D-n` line, so the doc never shows the answer before the plan holds the new
// phase. A failed write puts every earlier file back. Then the row is stamped
// decided. The caller holds answerMu.
func answerSplitOff(db *sql.DB, d store.Decision, rec stopRecord, docPath, note string, now time.Time) (store.Decision, error) {
	if d.PhaseID == nil {
		return store.Decision{}, ErrDecisionNotFound
	}
	var seq int
	if err := db.QueryRow(`SELECT seq FROM epic_phases WHERE id = ?`, *d.PhaseID).Scan(&seq); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Decision{}, ErrDecisionNotFound
		}
		return store.Decision{}, err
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
		return store.Decision{}, fmt.Errorf("read phase doc: %w", err)
	}
	body, err := os.ReadFile(docPath)
	if err != nil {
		return store.Decision{}, fmt.Errorf("read phase doc: %w", err)
	}
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		return store.Decision{}, fmt.Errorf("%w %q: the plan README is unreadable: %v", ErrDecisionBadOption, mdfence.StopOptionSplitOff, err)
	}
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return store.Decision{}, fmt.Errorf("read plan manifest: %w", err)
		}
		manifest = nil
	}
	plan, err := planSplitOff(splitOffInput{
		Seq: seq, DocName: filepath.Base(docPath), Doc: string(body), Readme: string(readme), Manifest: manifest,
		Reason: rec.Stop.Reason, Stored: rec.Stop.Criteria, DecisionID: d.DecisionID,
	})
	if err != nil {
		return store.Decision{}, err
	}
	answer := planAnswer(fmt.Sprintf("%s: phase-%d (%d %s)", mdfence.StopOptionSplitOff, plan.Seq, len(plan.Moved),
		criteriaWordUK(len(plan.Moved))), plan.Missing, note)
	source, err := stopAnswerDoc(plan.Source, d, rec, mdfence.StopOptionSplitOff, answer)
	if err != nil {
		return store.Decision{}, err
	}

	newPath := filepath.Join(planDir, plan.DocName)
	if err := writeNewFile(newPath, plan.Doc, st.Mode().Perm()); err != nil {
		return store.Decision{}, fmt.Errorf("split-off: create %s: %w", plan.DocName, err)
	}
	undo := []func(){func() { _ = os.Remove(newPath) }}
	rollback := func(cause error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		return cause
	}
	if err := wsingest.WriteDocAtomic(readmePath, plan.Readme); err != nil {
		return store.Decision{}, rollback(fmt.Errorf("split-off: write README: %w", err))
	}
	undo = append(undo, func() { _ = wsingest.WriteDocAtomic(readmePath, string(readme)) })
	if plan.Manifest != nil {
		if err := wsingest.WriteDocAtomic(manifestPath, string(plan.Manifest)); err != nil {
			return store.Decision{}, rollback(fmt.Errorf("split-off: write manifest: %w", err))
		}
		undo = append(undo, func() { _ = wsingest.WriteDocAtomic(manifestPath, string(manifest)) })
	}
	if err := wsingest.WriteDocAtomic(docPath, source); err != nil {
		return store.Decision{}, rollback(fmt.Errorf("write phase doc: %w", err))
	}
	log.Printf("phaserun: decision %s split %d criteria of phase %d into %s", d.DecisionID, len(plan.Moved), seq, plan.DocName)
	return decideStop(db, d, answer, now)
}

// writeNewFile creates path with content; an existing file is an error, never
// overwritten.
func writeNewFile(path, content string, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

// splitOffInput is what planSplitOff plans from: the stopped phase (its seq,
// doc basename and doc body), the plan's README and manifest (nil when the plan
// has none) and the stop (reason, stored criteria, decision id).
type splitOffInput struct {
	Seq        int
	DocName    string
	Doc        string
	Readme     string
	Manifest   []byte
	Reason     string
	Stored     []string
	DecisionID string
}

// splitOffPlan is the whole split-off, before anything is written.
type splitOffPlan struct {
	// Seq and DocName are the new phase's.
	Seq     int
	DocName string
	Doc     string
	Readme  string
	// Manifest is the extended manifest; nil when there is none to extend.
	Manifest []byte
	// Source is the stopped doc without the moved lines (no D-n line yet).
	Source string
	// Moved are the moved criterion lines as the new doc writes them; Missing the
	// stored criteria no longer open in the stopped doc.
	Moved   []string
	Missing []string
}

// phaseDocPrefixRe is the `phase-<n>-` / `step-<nn>-` prefix of a phase doc name.
var phaseDocPrefixRe = regexp.MustCompile(`(?i)^(?:phase|step)-\d+-?`)

// phaseTitleRe is a phase doc's H1, its `Phase N —` prefix captured apart.
var phaseTitleRe = regexp.MustCompile(`(?mi)^#\s+(?:(?:phase|step|фаза|крок)\s+\d+\s*[—–:-]\s*)?(.+?)\s*$`)

// headerCopyRe are the header lines a follow-up inherits as written. Covers
// rides along: the moved criteria serve the stopped phase's spec criteria, and a
// plan with a spec.md lints a phase doc that covers none.
var headerCopyRe = regexp.MustCompile(`(?i)^\s*\*\*(?:Covers|Verify|Review|Effort):\*\*`)

// planSplitOff plans a split-off from the files as read. Pure.
//
// The new phase is N = the highest seq the README table (or the manifest) knows
// + 1, named `phase-N-<stopped slug>-followup.md`; it depends on the stopped
// phase alone. Its doc inherits the stopped doc's Repo, Covers, Verify, Review
// and Effort header lines and its guard without the `allow:` list (scope granted to the
// stopped phase is not the follow-up's), says in plain words why it exists (the
// stop's reason), and carries the moved criteria verbatim — class included — as
// its acceptance criteria. ErrDecisionBadOption-wrapped refusals: no README
// sequencing table to extend, or none of the stored criteria still open.
func planSplitOff(in splitOffInput) (splitOffPlan, error) {
	refuse := func(why string) (splitOffPlan, error) {
		return splitOffPlan{}, fmt.Errorf("%w %q: %s", ErrDecisionBadOption, mdfence.StopOptionSplitOff, why)
	}
	rows, err := wsingest.ParsePlanTable(in.Readme)
	if err != nil {
		return refuse("the plan README has no phase sequencing table to add the new phase to")
	}
	found, missing := matchStoredCriteria(in.Doc, in.Stored)
	if len(found) == 0 {
		return refuse("none of the stop's criteria is still open in the phase doc")
	}

	var m *planManifest
	if in.Manifest != nil {
		if m, err = parsePlanManifest(in.Manifest); err != nil {
			// The README is the plan's source of truth and the manifest only mirrors
			// it (a planner regenerates it): a broken one is not made worse, and does
			// not stop the split.
			log.Printf("warning: phaserun: split-off leaves the plan manifest as it is: %v", err)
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
	p := splitOffPlan{Seq: n, DocName: fmt.Sprintf("phase-%d-%s-followup.md", n, slug), Missing: missing}

	lines := strings.Split(in.Doc, "\n")
	drop := make(map[int]bool, len(found))
	for _, c := range found {
		drop[c.Line] = true
		p.Moved = append(p.Moved, strings.TrimLeft(lines[c.Line], " \t"))
	}
	kept := make([]string, 0, len(lines))
	for i, l := range lines {
		if !drop[i] {
			kept = append(kept, l)
		}
	}
	p.Source = strings.Join(kept, "\n")

	title := src.Name
	if mt := phaseTitleRe.FindStringSubmatch(in.Doc); mt != nil {
		title = mt[1]
	}
	if title == "" {
		title = slug
	}
	title += " (follow-up)"
	repo := wsingest.ParseDocRepo(in.Doc)
	p.Doc = followupDoc(in, n, title, repo, p.Moved)

	if p.Readme, err = wsingest.AppendPlanTableRow(in.Readme, wsingest.PlanPhase{
		Seq: n, Name: title, Doc: p.DocName, DependsOn: []int{in.Seq}, Repo: src.Repo,
	}); err != nil {
		return refuse(err.Error())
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
			log.Printf("warning: phaserun: split-off leaves the plan manifest as it is: %v", err)
			p.Manifest = nil
		}
	}
	return p, nil
}

// followupDoc renders the new phase's doc.
func followupDoc(in splitOffInput, n int, title, repo string, moved []string) string {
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
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = "The run of phase " + strconv.Itoa(in.Seq) + " stopped without saying why."
	}
	fmt.Fprintf(&b, "\n## In plain words\n\n%s\n", reason)
	fmt.Fprintf(&b, "\n## Goal\n\nClose the acceptance criteria phase %d could not close: they were split off it by its stop decision %s (split-off).\n",
		in.Seq, in.DecisionID)
	b.WriteString("\n## Acceptance Criteria\n\n")
	for _, l := range moved {
		b.WriteString(l + "\n")
	}
	if guard, ok := mdfence.GuardBlockWithoutAllow(in.Doc); ok {
		fmt.Fprintf(&b, "\n## Guard\n\n```yaml\n%s\n```\n", guard)
	}
	b.WriteString("\n## Completion Report\n")
	return b.String()
}

// criteriaWordUK is «пункт» in the Ukrainian plural form for n.
func criteriaWordUK(n int) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return "пункт"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return "пункти"
	}
	return "пунктів"
}

// planManifest is a plan's manifest.json read with its top-level key order kept,
// so extending it changes only the phases list.
type planManifest struct {
	keys   []string
	vals   map[string]json.RawMessage
	phases []json.RawMessage
}

// manifestPhase is one manifest phase entry, in the planner's field order.
type manifestPhase struct {
	ID            int      `json:"id"`
	File          string   `json:"file"`
	Title         string   `json:"title"`
	Repos         []string `json:"repos"`
	DependsOn     []int    `json:"depends_on"`
	ParallelGroup *string  `json:"parallel_group"`
	Kind          string   `json:"kind"`
	ManualLegs    bool     `json:"manual_legs"`
}

// parsePlanManifest reads a manifest.json: a JSON object whose `phases`, when
// present, is a list.
func parsePlanManifest(raw []byte) (*planManifest, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("manifest.json is not a JSON object")
	}
	m := &planManifest{vals: map[string]json.RawMessage{}}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("manifest.json: %w", err)
		}
		key, _ := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("manifest.json: %w", err)
		}
		if _, dup := m.vals[key]; !dup {
			m.keys = append(m.keys, key)
		}
		m.vals[key] = v
	}
	if _, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	if _, err := dec.Token(); err == nil {
		return nil, errors.New("manifest.json carries data after its object")
	}
	if v, ok := m.vals["phases"]; ok {
		if err := json.Unmarshal(v, &m.phases); err != nil {
			return nil, fmt.Errorf("manifest.json phases: %w", err)
		}
	}
	return m, nil
}

// manifestEntry is the part of a phase entry split-off reads.
type manifestEntry struct {
	ID    int      `json:"id"`
	File  string   `json:"file"`
	Repos []string `json:"repos"`
}

func (m *planManifest) entries() []manifestEntry {
	out := make([]manifestEntry, 0, len(m.phases))
	for _, raw := range m.phases {
		var e manifestEntry
		_ = json.Unmarshal(raw, &e)
		out = append(out, e)
	}
	return out
}

// maxID is the highest phase id the manifest lists.
func (m *planManifest) maxID() int {
	n := 0
	for _, e := range m.entries() {
		n = max(n, e.ID)
	}
	return n
}

// reposOf is the repos of the entry for doc file, nil when none lists it.
func (m *planManifest) reposOf(file string) []string {
	for _, e := range m.entries() {
		if e.File == file && e.Repos != nil {
			return e.Repos
		}
	}
	return nil
}

// withPhase is the manifest with p appended to its phases, rendered with
// two-space indentation and the original top-level key order.
func (m *planManifest) withPhase(p manifestPhase) ([]byte, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	phases, err := json.Marshal(append(append([]json.RawMessage(nil), m.phases...), raw))
	if err != nil {
		return nil, err
	}
	keys := m.keys
	if _, ok := m.vals["phases"]; !ok {
		keys = append(append([]string(nil), keys...), "phases")
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		if k == "phases" {
			b.Write(phases)
		} else {
			b.Write(m.vals[k])
		}
	}
	b.WriteByte('}')
	var out bytes.Buffer
	if err := json.Indent(&out, b.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}
