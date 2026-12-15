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
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	// The phase's existing follow-ups, each under its own lock (taken last, after
	// the three above): an open one takes the moved criteria.
	followups := map[string]string{}
	if rows, err := wsingest.ParsePlanTable(string(readme)); err == nil {
		slug := splitOffSlug(filepath.Base(docPath), seq)
		for _, r := range rows {
			if !isFollowupOf(r.Doc, slug) || r.Doc != filepath.Base(r.Doc) {
				continue
			}
			fp := filepath.Join(planDir, r.Doc)
			unlock := lockDoc(fp)
			defer unlock()
			if b, err := os.ReadFile(fp); err == nil {
				followups[r.Doc] = string(b)
			}
		}
	}
	plan, err := planSplitOff(splitOffInput{
		Seq: seq, DocName: filepath.Base(docPath), Doc: string(body), Readme: string(readme), Manifest: manifest,
		Reason: rec.Stop.Reason, Stored: rec.Stop.Criteria, DecisionID: d.DecisionID,
		Followups: followups, NoCommit: rec.Stop.NoCommit,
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
	var undo []func()
	if plan.Existing {
		prev := followups[plan.DocName]
		if err := wsingest.WriteDocAtomic(newPath, plan.Doc); err != nil {
			return store.Decision{}, fmt.Errorf("split-off: extend %s: %w", plan.DocName, err)
		}
		undo = append(undo, func() { _ = wsingest.WriteDocAtomic(newPath, prev) })
	} else {
		if err := writeNewFile(newPath, plan.Doc, st.Mode().Perm()); err != nil {
			return store.Decision{}, fmt.Errorf("split-off: create %s: %w", plan.DocName, err)
		}
		undo = append(undo, func() { _ = os.Remove(newPath) })
	}
	rollback := func(cause error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		return cause
	}
	if plan.Readme != string(readme) {
		if err := wsingest.WriteDocAtomic(readmePath, plan.Readme); err != nil {
			return store.Decision{}, rollback(fmt.Errorf("split-off: write README: %w", err))
		}
		undo = append(undo, func() { _ = wsingest.WriteDocAtomic(readmePath, string(readme)) })
	}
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
	// Followups are the bodies of the plan's existing follow-ups of this phase
	// (README rows named `phase-N-<slug>-followup.md`), by doc name; an open one
	// takes the moved criteria instead of a new phase.
	Followups map[string]string
	// NoCommit: the stopped run made no commit (StopPayload.NoCommit).
	NoCommit bool
}

// splitOffPlan is the whole split-off, before anything is written.
type splitOffPlan struct {
	// Seq and DocName are the new phase's — or, when Existing, the open
	// follow-up's that takes the moved criteria (README and manifest unchanged).
	Existing bool
	Seq      int
	DocName  string
	Doc      string
	Readme   string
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

	slug := splitOffSlug(in.DocName, in.Seq)
	p := splitOffPlan{Seq: n, DocName: fmt.Sprintf("phase-%d-%s-followup.md", n, slug), Missing: missing}

	lines := strings.Split(in.Doc, "\n")
	drop := make(map[int]bool, len(found))
	for _, c := range found {
		drop[c.Line] = true
	}
	// A shell: after the move only [MANUAL]/[LAND] stay open, and the run made
	// no commit — so the stopped phase has no PR to land, its [LAND] can never be
	// ticked, and a follow-up that waited on it would wait for ever. The
	// follow-up takes the [LAND] (its PR is the one that lands) and waits on the
	// shell's own dependencies instead.
	shell := false
	if in.NoCommit {
		shell = true
		var land []int
		for _, c := range wsingest.ListCriteria(in.Doc) {
			if c.Done || drop[c.Line] {
				continue
			}
			switch c.Class {
			case wsingest.ClassLand:
				land = append(land, c.Line)
			case wsingest.ClassManual:
			default:
				shell = false
			}
		}
		if shell {
			for _, l := range land {
				drop[l] = true
			}
		}
	}
	for i, l := range lines {
		if drop[i] {
			p.Moved = append(p.Moved, strings.TrimLeft(l, " \t"))
		}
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

	// The phase's follow-up is still open: a second split-off of the same phase
	// adds to it rather than starting a twin with an overlapping purpose.
	if row, body, ok := openFollowup(rows, slug, in.Followups); ok {
		p.Existing, p.Seq, p.DocName = true, row.Seq, row.Doc
		p.Readme, p.Manifest = in.Readme, nil
		p.Doc = extendFollowup(body, p.Moved, in.DecisionID, in.Reason)
		return p, nil
	}

	deps := []int{in.Seq}
	if shell {
		deps = append([]int{}, src.DependsOn...)
	}
	repo := wsingest.ParseDocRepo(in.Doc)
	p.Doc = followupDoc(in, n, title, repo, deps, p.Moved)

	if p.Readme, err = wsingest.AppendPlanTableRow(in.Readme, wsingest.PlanPhase{
		Seq: n, Name: title, Doc: p.DocName, DependsOn: deps, Repo: src.Repo,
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
			DependsOn: deps, Kind: "implementation", ManualLegs: strings.Contains(p.Doc, "[MANUAL]"),
		}); err != nil {
			log.Printf("warning: phaserun: split-off leaves the plan manifest as it is: %v", err)
			p.Manifest = nil
		}
	}
	return p, nil
}

// followupDoc renders the new phase's doc.
func followupDoc(in splitOffInput, n int, title, repo string, deps []int, moved []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Phase %d — %s\n", n, title)
	b.WriteString("Status: Pending\n")
	dep := "—"
	if len(deps) > 0 {
		ds := make([]string, len(deps))
		for i, d := range deps {
			ds[i] = strconv.Itoa(d)
		}
		dep = strings.Join(ds, ", ")
	}
	if repo != "" {
		fmt.Fprintf(&b, "**Repo:** %s · **Depends on:** %s\n", repo, dep)
	} else {
		fmt.Fprintf(&b, "**Depends on:** %s\n", dep)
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

// splitOffSlug is the stopped doc's name without its `phase-N-` prefix and
// extension: what its follow-ups are named after.
func splitOffSlug(docName string, seq int) string {
	slug := phaseDocPrefixRe.ReplaceAllString(strings.TrimSuffix(docName, filepath.Ext(docName)), "")
	if slug == "" {
		slug = "phase-" + strconv.Itoa(seq)
	}
	return slug
}

// isFollowupOf reports whether doc is named as a follow-up of the phase whose
// doc slug is slug: `phase-N-<slug>-followup.md`.
func isFollowupOf(doc, slug string) bool {
	rest, ok := strings.CutSuffix(doc, "-"+slug+"-followup.md")
	if !ok || !strings.HasPrefix(rest, "phase-") {
		return false
	}
	_, err := strconv.Atoi(strings.TrimPrefix(rest, "phase-"))
	return err == nil
}

// followupOpen reports whether a follow-up doc still holds work: not marked
// done or skipped, and with an open criterion.
func followupOpen(body string) bool {
	switch wsingest.DocStatusOf(body) {
	case "done", wsingest.DocStatusSkipped:
		return false
	}
	for _, c := range wsingest.ListCriteria(body) {
		if !c.Done {
			return true
		}
	}
	return false
}

// openFollowup is the first README row that names an open follow-up of the
// phase whose doc slug is slug, with its body.
func openFollowup(rows []wsingest.PlanPhase, slug string, bodies map[string]string) (wsingest.PlanPhase, string, bool) {
	for _, r := range rows {
		if !isFollowupOf(r.Doc, slug) {
			continue
		}
		if body, ok := bodies[r.Doc]; ok && followupOpen(body) {
			return r, body, true
		}
	}
	return wsingest.PlanPhase{}, "", false
}

// extendFollowup adds the moved criterion lines after the follow-up's last
// criterion, and one line naming the new stop under its `## In plain words`.
func extendFollowup(body string, moved []string, decisionID, reason string) string {
	lines := strings.Split(body, "\n")
	at := len(lines)
	if crits := wsingest.ListCriteria(body); len(crits) > 0 {
		at = crits[len(crits)-1].Line + 1
	}
	lines = slices.Insert(lines, at, moved...)

	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "the run stopped again without saying why."
	}
	note := decisionID + ": " + reason
	plain, next := -1, -1
	for i, l := range lines {
		if !strings.HasPrefix(l, "## ") {
			continue
		}
		if plain >= 0 {
			next = i
			break
		}
		if strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(l, "## ")), "In plain words") {
			plain = i
		}
	}
	switch {
	case plain >= 0 && next >= 0:
		k := next
		for k > plain+1 && strings.TrimSpace(lines[k-1]) == "" {
			k--
		}
		lines = slices.Insert(lines, k, "", note)
	case plain >= 0:
		lines = append(lines, "", note)
	default:
		first := len(lines)
		for i, l := range lines {
			if strings.HasPrefix(l, "## ") {
				first = i
				break
			}
		}
		lines = slices.Insert(lines, first, "## In plain words", "", note, "")
	}
	return strings.Join(lines, "\n")
}

// splitOffCannotHelp reports whether a split-off of the stopped phase would
// only park the same blocked work again: the stop names one of the phase
// guard's `stop_if` preconditions, and the phase already has an open follow-up
// (the first split-off of the same blocker). The stop then offers waiting.
func splitOffCannotHelp(reason, docName, doc, readme string, followups map[string]string) bool {
	if !stopNamesPrecondition(reason, doc) {
		return false
	}
	rows, err := wsingest.ParsePlanTable(readme)
	if err != nil {
		return false
	}
	_, _, ok := openFollowup(rows, splitOffSlug(docName, 0), followups)
	return ok
}

// splitOffCannotHelpOnDisk is splitOffCannotHelp read from the stopped doc's
// plan directory. Any read failure offers split-off as before.
func splitOffCannotHelpOnDisk(reason, docPath string) bool {
	if docPath == "" {
		return false
	}
	doc, err := os.ReadFile(docPath)
	if err != nil {
		return false
	}
	planDir := filepath.Dir(docPath)
	readme, err := os.ReadFile(filepath.Join(planDir, "README.md"))
	if err != nil {
		return false
	}
	followups := map[string]string{}
	if rows, err := wsingest.ParsePlanTable(string(readme)); err == nil {
		slug := splitOffSlug(filepath.Base(docPath), 0)
		for _, r := range rows {
			if isFollowupOf(r.Doc, slug) && r.Doc == filepath.Base(r.Doc) {
				if b, err := os.ReadFile(filepath.Join(planDir, r.Doc)); err == nil {
					followups[r.Doc] = string(b)
				}
			}
		}
	}
	return splitOffCannotHelp(reason, filepath.Base(docPath), string(doc), string(readme), followups)
}

// stopNamesPrecondition reports whether reason names one of the doc guard's
// `stop_if` entries: every token of the entry that carries a digit (a decision
// id such as D-84) appears in the reason, or — for an entry without one — at
// least 60% of its words of four letters or more do.
func stopNamesPrecondition(reason, doc string) bool {
	g, perr := mdfence.ParseGuard(doc)
	if perr != nil {
		return false
	}
	have := map[string]bool{}
	for _, w := range stopWords(reason) {
		have[w] = true
	}
	for _, entry := range g.StopIf {
		var ids, words []string
		for _, w := range stopWords(entry) {
			switch {
			case strings.IndexFunc(w, unicode.IsDigit) >= 0:
				ids = append(ids, w)
			case utf8.RuneCountInString(w) >= 4:
				words = append(words, w)
			}
		}
		if len(ids) > 0 {
			if !slices.ContainsFunc(ids, func(w string) bool { return !have[w] }) {
				return true
			}
			continue
		}
		hit := 0
		for _, w := range words {
			if have[w] {
				hit++
			}
		}
		if len(words) > 0 && hit*10 >= len(words)*6 {
			return true
		}
	}
	return false
}

// stopWords are text's lower-cased words: runs of letters, digits and inner
// hyphens.
func stopWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-'
	})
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
