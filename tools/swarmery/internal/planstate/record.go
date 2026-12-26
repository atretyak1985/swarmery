package planstate

// The record of a merged plan (phase 14, SC-21).
//
// The daemon's own edits of a plan already in the default branch — a revision,
// a [LAND] tick, an edit made on the dashboard, a lend-mode phase's returned
// document — land in the plan's overlay (OverlayDir): the whole file, outside
// git, read by the dashboard at once (PhaseDoc's order). FlushRecord carries
// them into the plan's record branch plan/<id>-record — cut from the default
// branch, one commit per flush under specs/<id>/ only, a plain push, one PR —
// which the operator merges when it suits them. A record branch whose PR was
// closed is not reused: the next flush takes plan/<id>-record-2, and so on. No
// push here is ever forced and no remote branch is ever deleted.
//
// The record's state — its branch, its PR, when the overlay was last written
// and last flushed — is kept beside the overlay in <id>.json, so it travels
// with the project's service workspace and needs no database.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// Record states (recordState.State). Stable wire values: the API returns them.
const (
	recordOpen   = "open"   // the PR is open
	recordPushed = "pushed" // the branch is pushed, opening its PR failed
	recordMerged = "merged" // the PR merged
	recordClosed = "closed" // the PR was closed without merging
)

// flushSecondsEnv is how long after the overlay's last write the poller
// flushes it on its own; 0 leaves the flush to the button.
const flushSecondsEnv = "SWARMERY_PLAN_RECORD_FLUSH_SECONDS"

// RecordFlushDelay is SWARMERY_PLAN_RECORD_FLUSH_SECONDS as a duration; 0 =
// only by hand.
func RecordFlushDelay() time.Duration {
	n := settings.Int(flushSecondsEnv)
	if n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

// deferredDirName holds the writes waiting for a phase's next run, under the
// overlays' dir (not a plan id, so no overlay is ever named so).
const deferredDirName = ".deferred"

// recordState is <overlay root>/<id>.json.
type recordState struct {
	Branch    string `json:"branch,omitempty"`
	State     string `json:"state,omitempty"`
	PRNumber  int    `json:"prNumber,omitempty"`
	PRURL     string `json:"prUrl,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Error     string `json:"error,omitempty"`
	LastWrite string `json:"lastWrite,omitempty"`
	FlushedAt string `json:"flushedAt,omitempty"`
	// Bases is, per overlay file, the copy its first edit started from.
	Bases map[string]docBase `json:"bases,omitempty"`
}

// docBase names the copy an overlay file was made from: its content's sum, and
// the run whose document it was when a phase had run.
type docBase struct {
	Sum    string `json:"sum"`
	Repo   string `json:"repo,omitempty"`
	Branch string `json:"branch,omitempty"`
}

func docSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// recordFetchTimeout bounds the fetch a daemon write to the record starts with.
const recordFetchTimeout = 20 * time.Second

// RecordStatus is what the dashboard knows about a merged plan's record.
type RecordStatus struct {
	// Pending are the plan's files (relative to its dir) holding an edit the
	// default branch does not have yet — in the overlay or on the record
	// branch. Sorted.
	Pending []string
	// Branch is the record branch the next flush pushes to.
	Branch   string
	State    string
	PRNumber int
	PRURL    string
	Error    string
}

func overlaysRoot(h planhome.Home) string {
	return filepath.Join(planhome.ServiceWorkspace(h.ProjectPath), overlayDirName)
}

func recordStatePath(h planhome.Home, planID string) string {
	return filepath.Join(overlaysRoot(h), planID+".json")
}

// recordLocks serialises the writers of one plan's record in this process.
var recordLocks sync.Map // state path → *sync.Mutex

func lockRecord(h planhome.Home, planID string) func() {
	v, _ := recordLocks.LoadOrStore(recordStatePath(h, planID), &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func readRecordState(h planhome.Home, planID string) recordState {
	var st recordState
	if h.ProjectPath == "" {
		return st
	}
	raw, err := os.ReadFile(recordStatePath(h, planID))
	if err != nil {
		return st
	}
	_ = json.Unmarshal(raw, &st)
	return st
}

func writeRecordState(h planhome.Home, planID string, st recordState) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(recordStatePath(h, planID), append(raw, '\n'))
}

// writeAtomic writes data to p through a temp file in its dir and a rename,
// making the dir first.
func writeAtomic(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if fi, err := os.Lstat(p); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("planstate: %s is a symlink", p)
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-"+filepath.Base(p)+"-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, p); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// ─── the overlay ───────────────────────────────────────────────────────────

// WriteRecord puts content as relPath of plan planID's overlay — the whole
// file — and stamps the record's last write, which starts the flush delay. base
// is the copy the edit started from (RecordBase) and run the phase's run; both
// are remembered when this write makes the overlay file.
func WriteRecord(ctx context.Context, h planhome.Home, planID, relPath string, base, content []byte, run RunRef) error {
	if h.ProjectPath == "" {
		return errors.New("planstate: the plan's project has no path for its overlay")
	}
	rel, err := planRel(relPath)
	if err != nil {
		return err
	}
	unlock := lockRecord(h, planID)
	defer unlock()
	ExcludeServiceDir(h)
	p := filepath.Join(OverlayDir(h, planID), filepath.FromSlash(rel))
	_, statErr := os.Lstat(p)
	if err := writeAtomic(p, content); err != nil {
		return fmt.Errorf("planstate: write the overlay copy of %s: %w", rel, err)
	}
	st := readRecordState(h, planID)
	if errors.Is(statErr, fs.ErrNotExist) {
		if st.Bases == nil {
			st.Bases = map[string]docBase{}
		}
		st.Bases[rel] = docBase{Sum: docSum(base), Repo: run.Repo, Branch: run.Branch}
	}
	st.LastWrite = time.Now().UTC().Format(time.RFC3339Nano)
	return writeRecordState(h, planID, st)
}

// TouchRecord stamps plan planID's record as written now — for a writer that
// put files into the overlay itself (an applied revision) — which starts the
// flush delay.
func TouchRecord(h planhome.Home, planID string) error {
	if h.ProjectPath == "" {
		return nil
	}
	unlock := lockRecord(h, planID)
	defer unlock()
	ExcludeServiceDir(h)
	st := readRecordState(h, planID)
	st.LastWrite = time.Now().UTC().Format(time.RFC3339Nano)
	return writeRecordState(h, planID, st)
}

// HasRecord reports, without reading git, whether plan planID has a record to
// show: an overlay dir or a record state.
func HasRecord(h planhome.Home, planID string) bool {
	if h.ProjectPath == "" {
		return false
	}
	if _, err := os.Stat(OverlayDir(h, planID)); err == nil {
		return true
	}
	_, err := os.Stat(recordStatePath(h, planID))
	return err == nil
}

// RecordBase is what a write of relPath to the record starts from: the
// overlay's copy when it has one; else the run's, while the default branch does
// not have it yet; else the default branch's (as last fetched — the mirror the
// plan is read from may lag behind it); else the plan's own (info.Dir).
func RecordBase(ctx context.Context, h planhome.Home, info Info, relPath string, run RunRef) ([]byte, error) {
	rel, err := planRel(relPath)
	if err != nil {
		return nil, err
	}
	planID := filepath.Base(info.Dir)
	if h.ProjectPath != "" {
		if b, err := readCapped(filepath.Join(OverlayDir(h, planID), filepath.FromSlash(rel))); err == nil {
			return b, nil
		}
	}
	if b, _, ok := runDoc(ctx, h, planID, rel, run); ok && !landedDoc(ctx, h, planID, rel, run, b) {
		return b, nil
	}
	if h.RepoRoot != "" {
		if ref, _, ok := defaultBranch(ctx, h.RepoRoot); ok {
			if b, ok := catBlob(ctx, h.RepoRoot, ref, path.Join("specs", planID, rel)); ok {
				return b, nil
			}
		}
	}
	return readCapped(filepath.Join(info.Dir, filepath.FromSlash(rel)))
}

// awaitsLanding reports whether overlay file rel was made on top of a run's
// document that is still only on the run's branch: sent now, it would carry the
// phase's own progress into the default branch ahead of the phase's PR and
// conflict with it.
func awaitsLanding(ctx context.Context, h planhome.Home, planID, rel string, st recordState) bool {
	base, ok := st.Bases[rel]
	if !ok || base.Branch == "" {
		return false
	}
	run := RunRef{Repo: base.Repo, Branch: base.Branch}
	b, _, ok := runDoc(ctx, h, planID, rel, run)
	return ok && docSum(b) == base.Sum && !landedDoc(ctx, h, planID, rel, run, b)
}

// overlayFiles lists the overlay's regular files, slash-separated and relative
// to it, sorted; temp files and backups are skipped.
func overlayFiles(h planhome.Home, planID string) ([]string, error) {
	root := OverlayDir(h, planID)
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || name == ".backups") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(name, ".tmp-") || strings.HasPrefix(name, ".") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out, err
}

// ─── what is pending ───────────────────────────────────────────────────────

type pendingSet map[string]bool

func (p pendingSet) has(rel string) bool { return p[rel] }

func (p pendingSet) list() []string {
	out := make([]string, 0, len(p))
	for k := range p {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// PendingRecord lists the files of plan planID (relative to its dir) holding
// an edit the default branch does not have yet: an overlay file whose content
// differs from the default branch's, and a file the record branch changed that
// the default branch does not have as the record has it. Empty for a plan with
// no record, or a repository without a default branch.
func PendingRecord(ctx context.Context, h planhome.Home, planID string, deps Deps) ([]string, error) {
	p, err := pendingRecord(ctx, h, planID)
	return p.list(), err
}

func pendingRecord(ctx context.Context, h planhome.Home, planID string) (pendingSet, error) {
	out := pendingSet{}
	if h.RepoRoot == "" || h.ProjectPath == "" {
		return out, nil
	}
	repo := h.RepoRoot
	files, err := overlayFiles(h, planID)
	if err != nil {
		return out, fmt.Errorf("planstate: list the overlay of %s: %w", planID, err)
	}
	st := readRecordState(h, planID)
	if len(files) == 0 && st.Branch == "" {
		return out, nil
	}
	ref, _, ok := defaultBranch(ctx, repo)
	if !ok {
		return out, nil
	}
	prefix := "specs/" + planID + "/"
	for _, rel := range files {
		content, err := readCapped(filepath.Join(OverlayDir(h, planID), filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		if main, ok := catBlob(ctx, repo, ref, prefix+rel); !ok || !bytes.Equal(main, content) {
			out[rel] = true
		}
	}
	if st.Branch != "" && (st.State == recordOpen || st.State == recordPushed) {
		tip := ""
		for _, r := range []string{"refs/remotes/origin/" + st.Branch, "refs/heads/" + st.Branch} {
			if sha, err := revParse(ctx, repo, r); err == nil && sha != "" {
				tip = sha
				break
			}
		}
		if tip != "" {
			for _, rel := range recordChanges(ctx, repo, ref, tip, prefix) {
				onRecord, okR := catBlob(ctx, repo, tip, prefix+rel)
				onMain, okM := catBlob(ctx, repo, ref, prefix+rel)
				if okR != okM || !bytes.Equal(onRecord, onMain) {
					out[rel] = true
				}
			}
		}
	}
	return out, nil
}

// recordChanges lists the files under prefix (relative to it) that tip
// changed since it forked from ref.
func recordChanges(ctx context.Context, repo, ref, tip, prefix string) []string {
	mb, err := git(ctx, repo, "merge-base", ref, tip)
	if err != nil {
		return nil
	}
	out, err := git(ctx, repo, "diff", "--name-only", "--no-renames", strings.TrimSpace(mb), tip, "--", prefix)
	if err != nil {
		return nil
	}
	var rels []string
	for _, line := range strings.Split(out, "\n") {
		if rel, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok && rel != "" {
			rels = append(rels, rel)
		}
	}
	return rels
}

// catBlob is the file treePath at rev in repo; ok=false when rev lacks it.
func catBlob(ctx context.Context, repo, rev, treePath string) ([]byte, bool) {
	out, err := git(ctx, repo, "cat-file", "blob", rev+":"+treePath)
	if err != nil || len(out) > maxPhaseDocBytes {
		return nil, false
	}
	return []byte(out), true
}

// isAncestor reports whether a is an ancestor of (or equal to) b in repo.
func isAncestor(ctx context.Context, repo, a, b string) bool {
	_, err := git(ctx, repo, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// ReadRecord is plan planID's record as the dashboard shows it.
func ReadRecord(ctx context.Context, h planhome.Home, planID string) (RecordStatus, error) {
	p, err := pendingRecord(ctx, h, planID)
	st := readRecordState(h, planID)
	return statusOf(ctx, h, planID, st, p), err
}

func statusOf(ctx context.Context, h planhome.Home, planID string, st recordState, p pendingSet) RecordStatus {
	s := RecordStatus{Pending: p.list(), State: st.State, Error: st.Error, Branch: st.Branch}
	if st.State == recordOpen || st.State == recordPushed {
		s.PRNumber, s.PRURL = st.PRNumber, st.PRURL
	} else {
		s.Branch = RecordBranch(ctx, h, planID)
	}
	return s
}

// RecordBranch is the record branch of plan planID the next flush pushes to:
// the open record's branch, else the first plan/<id>-record[-n] the host has
// no unmerged copy of.
func RecordBranch(ctx context.Context, h planhome.Home, planID string) string {
	st := readRecordState(h, planID)
	if st.Branch != "" && (st.State == recordOpen || st.State == recordPushed) {
		return st.Branch
	}
	if h.RepoRoot != "" {
		if ref, _, ok := defaultBranch(ctx, h.RepoRoot); ok {
			if base, err := revParse(ctx, h.RepoRoot, ref); err == nil {
				if name, _, err := pickRecordBranch(ctx, h.RepoRoot, base, planID, st); err == nil {
					return name
				}
			}
		}
	}
	return recordBranchName(planID, 0)
}

// recordBranchName is the i-th name of plan planID's record branch:
// plan/<id>-record, plan/<id>-record-2, …
func recordBranchName(planID string, i int) string {
	if i == 0 {
		return "plan/" + planID + "-record"
	}
	return fmt.Sprintf("plan/%s-record-%d", planID, i+1)
}

// maxRecordNames bounds the search for a free record branch name.
const maxRecordNames = 100

// pickRecordBranch is the branch a flush commits onto and the commit it
// builds on: the open record's branch at its tip on the host; else the first
// name — from the last record's on — the host has no copy of, or whose copy
// the default branch already contains (merged: a commit on top of the default
// branch fast-forwards it), skipping the one whose PR was closed.
func pickRecordBranch(ctx context.Context, repo, base, planID string, st recordState) (branch, parent string, err error) {
	if st.Branch != "" && (st.State == recordOpen || st.State == recordPushed) {
		if tip, err := revParse(ctx, repo, "refs/remotes/origin/"+st.Branch); err == nil && tip != "" {
			return st.Branch, tip, nil
		}
		return st.Branch, base, nil
	}
	start := 0
	if st.Branch != "" {
		for i := 0; i < maxRecordNames; i++ {
			if recordBranchName(planID, i) == st.Branch {
				start = i
				break
			}
		}
	}
	for i := start; i < start+maxRecordNames; i++ {
		name := recordBranchName(planID, i)
		if name == st.Branch && st.State == recordClosed {
			continue
		}
		tip, err := revParse(ctx, repo, "refs/remotes/origin/"+name)
		if err != nil || tip == "" {
			return name, base, nil
		}
		if isAncestor(ctx, repo, tip, base) {
			return name, base, nil
		}
	}
	return "", "", fmt.Errorf("planstate: no free record branch name for %s", planID)
}

// ─── flush and prune ───────────────────────────────────────────────────────

// FlushRecord sends what plan planID's overlay holds that the default branch
// does not: one commit `docs(specs): record plan <id> edits` touching only
// specs/<id>/, on top of the open record branch or of the default branch for a
// new one, pushed through deps.Provider (never forced), and — for a new
// branch, or an open one whose PR failed to open — its PR. The operator's
// checkout is not touched: the commit is built in a temporary index and lands
// on the local branch plan/<id>-record[-n] by update-ref. Nothing to send is
// no error.
func FlushRecord(ctx context.Context, h planhome.Home, planID string, deps Deps) (RecordStatus, error) {
	if _, _, ok := planhome.ParseDirName(planID); !ok {
		return RecordStatus{}, fmt.Errorf("%w: %q", ErrNotAPlan, planID)
	}
	if h.RepoRoot == "" || !hasOrigin(ctx, h.RepoRoot) {
		return RecordStatus{}, ErrNoOrigin
	}
	if deps.Provider == nil {
		return RecordStatus{}, ErrNoProvider
	}
	repo := h.RepoRoot
	unlock := lockRecord(h, planID)
	defer unlock()
	if err := fetch(ctx, repo); err != nil {
		deps.logf("planstate: fetch before flushing the record of %s: %v", planID, err)
	}
	ref, baseName, ok := defaultBranch(ctx, repo)
	if !ok {
		return RecordStatus{}, ErrNoDefaultBranch
	}
	base, err := revParse(ctx, repo, ref)
	if err != nil {
		return RecordStatus{}, fmt.Errorf("planstate: resolve %s: %w", ref, err)
	}
	st := refreshRecordPR(ctx, repo, readRecordState(h, planID), deps)

	files, err := overlayFiles(h, planID)
	if err != nil {
		return RecordStatus{}, fmt.Errorf("planstate: list the overlay of %s: %w", planID, err)
	}
	prefix := "specs/" + planID + "/"
	changes := map[string][]byte{}
	waiting := false
	for _, rel := range files {
		if awaitsLanding(ctx, h, planID, rel, st) {
			waiting = true // sent by a later flush, once the phase landed
			continue
		}
		content, err := readCapped(filepath.Join(OverlayDir(h, planID), filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		if main, ok := catBlob(ctx, repo, ref, prefix+rel); ok && bytes.Equal(main, content) {
			continue // the default branch has it already
		}
		changes[prefix+rel] = content
	}
	now := deps.now().UTC().Format(time.RFC3339Nano)
	done := func(st recordState, err error) (RecordStatus, error) {
		if werr := writeRecordState(h, planID, st); werr != nil && err == nil {
			err = werr
		}
		p, perr := pendingRecord(ctx, h, planID)
		if perr != nil {
			deps.logf("planstate: %v", perr)
		}
		return statusOf(ctx, h, planID, st, p), err
	}
	if waiting {
		now = st.FlushedAt // not all sent: the poller comes back for the rest
	}
	if len(changes) == 0 {
		st.FlushedAt = now
		return done(st, nil)
	}

	branch, parent, err := pickRecordBranch(ctx, repo, base, planID, st)
	if err != nil {
		return done(st, err)
	}
	if wt := worktreeOf(ctx, repo, branch); wt != "" {
		return done(st, fmt.Errorf("planstate: the record branch %s is checked out in %s", branch, wt))
	}
	commit, changed, err := commitFiles(ctx, repo, parent, changes, "docs(specs): record plan "+planID+" edits")
	if err != nil {
		return done(st, err)
	}
	if changed {
		if _, err := git(ctx, repo, "update-ref", "refs/heads/"+branch, commit); err != nil {
			return done(st, fmt.Errorf("planstate: point %s at the record commit: %w", branch, err))
		}
		if err := deps.Provider.Push(ctx, targetFor(ctx, repo), branch); err != nil {
			st.Error = redact(err)
			return done(st, err)
		}
	}
	needPR := st.Branch != branch || st.State != recordOpen || (st.PRURL == "" && st.PRNumber == 0)
	st.Branch, st.Error, st.FlushedAt = branch, "", now
	if needPR {
		title, body := recordPRText(planID, changes)
		cr, err := repoprovider.OpenOrAdoptChangeRequest(ctx, deps.Provider, targetFor(ctx, repo), repoprovider.ChangeRequest{
			Head: branch, Base: baseName, Title: title, Body: body,
		})
		if err != nil {
			st.State, st.PRNumber, st.PRURL, st.Error = recordPushed, 0, "", redact(err)
			return done(st, err)
		}
		st.PRNumber, st.PRURL, st.Provider = cr.Number, cr.URL, string(cr.Provider)
	}
	st.State = recordOpen
	return done(st, nil)
}

// refreshRecordPR asks the host about an open record PR: closed or merged
// moves the state on, so the next flush does not add to a PR nobody will merge.
func refreshRecordPR(ctx context.Context, repo string, st recordState, deps Deps) recordState {
	if st.State != recordOpen || deps.Provider == nil || (st.PRURL == "" && st.PRNumber == 0) {
		return st
	}
	cs, err := deps.Provider.Status(ctx, targetFor(ctx, repo), repoprovider.ChangeRef{
		URL: st.PRURL, Number: st.PRNumber, Provider: repoprovider.Kind(st.Provider),
	})
	if err != nil {
		deps.logf("planstate: status of the record PR %s: %v", st.PRURL, err)
		return st
	}
	switch cs.State {
	case repoprovider.StateMerged:
		st.State = recordMerged
	case repoprovider.StateClosed:
		st.State = recordClosed
	}
	return st
}

// recordPRText is the record PR's title and body.
func recordPRText(planID string, changes map[string][]byte) (title, body string) {
	title = "Plan " + planID + " — edits recorded by the dashboard"
	var b strings.Builder
	b.WriteString("## Plan edits\n\n")
	b.WriteString("Edits the dashboard made to a plan already in the default branch — applied revisions, " +
		"[LAND] ticks, operator edits and answers — collected for one review.\n\n## Files\n\n")
	names := make([]string, 0, len(changes))
	for p := range changes {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		fmt.Fprintf(&b, "- `%s`\n", p)
	}
	fmt.Fprintf(&b, "\n---\n\nPlan: specs/%s/\n", planID)
	return title, b.String()
}

// PruneRecord drops from plan planID's overlay every file the default branch
// (as last fetched) now holds as the overlay does — what a merged record PR
// leaves behind — and the overlay dir once it is empty.
func PruneRecord(ctx context.Context, h planhome.Home, planID string, deps Deps) error {
	if h.RepoRoot == "" || h.ProjectPath == "" {
		return nil
	}
	unlock := lockRecord(h, planID)
	defer unlock()
	ref, _, ok := defaultBranch(ctx, h.RepoRoot)
	if !ok {
		return ErrNoDefaultBranch
	}
	files, err := overlayFiles(h, planID)
	if err != nil {
		return err
	}
	root := OverlayDir(h, planID)
	prefix := "specs/" + planID + "/"
	for _, rel := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		content, err := readCapped(p)
		if err != nil {
			continue
		}
		if main, ok := catBlob(ctx, h.RepoRoot, ref, prefix+rel); ok && bytes.Equal(main, content) {
			if err := os.Remove(p); err != nil {
				deps.logf("planstate: prune %s: %v", p, err)
			}
		}
	}
	removeEmptyDirs(root)
	return nil
}

// removeEmptyDirs removes root and every dir below it that holds nothing.
func removeEmptyDirs(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i]) // fails on a dir that is not empty
	}
}

// ─── committing without a checkout ─────────────────────────────────────────

// commitFiles builds, in a temporary index, the tree of parent with files
// (tree paths → content) written over it, and commits it with message on top
// of parent. changed=false (and no commit) when the tree is parent's.
func commitFiles(ctx context.Context, repo, parent string, files map[string][]byte, message string) (commit string, changed bool, err error) {
	tmp, err := os.MkdirTemp("", "swarmery-plan-index-*")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(tmp)
	env := append(gitEnv(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
	run := func(stdin []byte, args ...string) (string, error) {
		out, err := gitEnvIn(ctx, repo, env, stdin, args...)
		return strings.TrimSpace(out), err
	}
	if _, err := run(nil, "read-tree", parent); err != nil {
		return "", false, fmt.Errorf("planstate: %w", err)
	}
	names := make([]string, 0, len(files))
	for p := range files {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		if !validTreePath(p) {
			return "", false, fmt.Errorf("planstate: %q is not a path inside the repository", p)
		}
		sha, err := run(files[p], "hash-object", "-w", "--stdin")
		if err != nil {
			return "", false, fmt.Errorf("planstate: %w", err)
		}
		if _, err := run(nil, "update-index", "--add", "--cacheinfo", "100644,"+sha+","+p); err != nil {
			return "", false, fmt.Errorf("planstate: %w", err)
		}
	}
	tree, err := run(nil, "write-tree")
	if err != nil {
		return "", false, fmt.Errorf("planstate: %w", err)
	}
	parentTree, err := run(nil, "rev-parse", parent+"^{tree}")
	if err != nil {
		return "", false, fmt.Errorf("planstate: %w", err)
	}
	if tree == parentTree {
		return "", false, nil
	}
	commit, err = run(nil, "commit-tree", tree, "-p", parent, "-m", message)
	if err != nil {
		return "", false, fmt.Errorf("planstate: %w", err)
	}
	return commit, true, nil
}

// validTreePath reports whether p is a clean, relative, slash-separated path.
func validTreePath(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && path.Clean(p) == p && !strings.HasPrefix(p, "../") && p != ".."
}

// gitEnvIn runs git in dir with env and stdin and returns its stdout.
func gitEnvIn(ctx context.Context, dir string, env []string, stdin []byte, args ...string) (string, error) {
	return gitWith(ctx, dir, env, stdin, args...)
}

// ─── the run branch ────────────────────────────────────────────────────────

// ErrNoRunBranch: the run branch a write was meant for is not in the
// repository.
var ErrNoRunBranch = errors.New("planstate: the run branch is not in the repository")

// CommitRunBranch applies edit to treePath (specs/<id>/<doc>) on branch of
// repo and commits it — that file alone — with message: in the worktree that
// has the branch checked out when there is one (git commit --only, hooks
// skipped, the rest of its tree and index left alone), else as a commit built
// in a temporary index on top of the branch's tip and moved onto it by a
// compare-and-swap update-ref. Returns the file as written; changed=false when
// edit left it as it was.
func CommitRunBranch(ctx context.Context, repo, branch, treePath string, edit func([]byte) ([]byte, error), message string) ([]byte, bool, error) {
	if !validTreePath(treePath) {
		return nil, false, fmt.Errorf("planstate: %q is not a path inside the repository", treePath)
	}
	if !localBranchExists(ctx, repo, branch) {
		return nil, false, fmt.Errorf("%w: %s", ErrNoRunBranch, branch)
	}
	if wt := worktreeOf(ctx, repo, branch); wt != "" {
		cur, err := readInTree(wt, treePath)
		if err != nil {
			return nil, false, fmt.Errorf("planstate: read %s in %s: %w", treePath, wt, err)
		}
		next, err := edit(cur)
		if err != nil {
			return nil, false, err
		}
		if bytes.Equal(cur, next) {
			return cur, false, nil
		}
		if err := writeAtomic(filepath.Join(wt, filepath.FromSlash(treePath)), next); err != nil {
			return nil, false, err
		}
		if _, err := git(ctx, wt, "add", "--", treePath); err != nil {
			return nil, false, fmt.Errorf("planstate: %w", err)
		}
		if _, err := git(ctx, wt, "commit", "--quiet", "--no-verify", "--only", "-m", message, "--", treePath); err != nil {
			return nil, false, fmt.Errorf("planstate: %w", err)
		}
		return next, true, nil
	}
	old, err := revParse(ctx, repo, "refs/heads/"+branch)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %s", ErrNoRunBranch, branch)
	}
	cur, ok := catBlob(ctx, repo, old, treePath)
	if !ok {
		return nil, false, fmt.Errorf("planstate: %s holds no %s", branch, treePath)
	}
	next, err := edit(cur)
	if err != nil {
		return nil, false, err
	}
	if bytes.Equal(cur, next) {
		return cur, false, nil
	}
	commit, changed, err := commitFiles(ctx, repo, old, map[string][]byte{treePath: next}, message)
	if err != nil || !changed {
		return cur, false, err
	}
	if _, err := git(ctx, repo, "update-ref", "refs/heads/"+branch, commit, old); err != nil {
		return nil, false, fmt.Errorf("planstate: move %s to the new commit: %w", branch, err)
	}
	return next, true, nil
}

// ─── writes deferred to a phase's next run ─────────────────────────────────

func deferredPath(h planhome.Home, planID, rel string) string {
	return filepath.Join(overlaysRoot(h), deferredDirName, planID, filepath.FromSlash(rel))
}

// TakeDeferred hands over (and forgets) the write waiting for the next run of
// the phase whose document is relPath of plan planID: the document as the
// write left it. ok=false when none waits.
func TakeDeferred(h planhome.Home, planID, relPath string) (content []byte, ok bool, err error) {
	if h.ProjectPath == "" {
		return nil, false, nil
	}
	rel, err := planRel(relPath)
	if err != nil {
		return nil, false, err
	}
	p := deferredPath(h, planID, rel)
	b, err := readCapped(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := os.Remove(p); err != nil {
		return nil, false, err
	}
	removeEmptyDirs(filepath.Join(overlaysRoot(h), deferredDirName))
	return b, true, nil
}

// ─── one read-modify-write ─────────────────────────────────────────────────

// Rewrite applies edit to relPath of the plan info at t — WriteTarget's
// answer — and returns the file as written (changed=false when edit left it
// as it was):
//
//   - DestWorkdir: the plan's dir, atomically;
//   - DestPlanBranch: the plan branch's working copy, then that file committed
//     there and the branch pushed through deps.Provider (when set);
//   - DestRunBranch: committed on the run's branch (CommitRunBranch), or —
//     Deferred — kept for the phase's next run (TakeDeferred);
//   - DestRecordBranch: the overlay (WriteRecord), starting from RecordBase.
func Rewrite(ctx context.Context, h planhome.Home, info Info, t Target, relPath string, edit func([]byte) ([]byte, error), message string, deps Deps) ([]byte, bool, error) {
	rel, err := planRel(relPath)
	if err != nil {
		return nil, false, err
	}
	planID := filepath.Base(info.Dir)
	switch t.Dest {
	case DestWorkdir, DestPlanBranch:
		p := filepath.Join(t.Dir, filepath.FromSlash(rel))
		cur, err := readCapped(p)
		if err != nil {
			return nil, false, err
		}
		next, err := edit(cur)
		if err != nil {
			return nil, false, err
		}
		if bytes.Equal(cur, next) {
			return cur, false, nil
		}
		if err := writeAtomic(p, next); err != nil {
			return nil, false, err
		}
		if t.Dest == DestPlanBranch {
			if err := CommitPlanBranch(ctx, t.Dir, rel, t.Branch, message, deps); err != nil {
				deps.logf("planstate: %v", err)
			}
		}
		return next, true, nil
	case DestRunBranch:
		if t.Deferred {
			p := deferredPath(h, planID, rel)
			cur, err := readCapped(p)
			if err != nil {
				if cur, err = readCapped(filepath.Join(info.Dir, filepath.FromSlash(rel))); err != nil {
					return nil, false, err
				}
			}
			next, err := edit(cur)
			if err != nil {
				return nil, false, err
			}
			ExcludeServiceDir(h)
			if err := writeAtomic(p, next); err != nil {
				return nil, false, err
			}
			return next, true, nil
		}
		repo := t.Run.Repo
		if repo == "" {
			repo = h.RepoRoot
		}
		return CommitRunBranch(ctx, repo, t.Branch, path.Join("specs", planID, rel), edit, message)
	case DestRecordBranch:
		// The [LAND] tick follows a merge on the host the daemon may not have
		// fetched yet. Best effort: without it the run's copy is the base.
		if h.RepoRoot != "" && hasOrigin(ctx, h.RepoRoot) {
			fctx, cancel := context.WithTimeout(ctx, recordFetchTimeout)
			if err := fetch(fctx, h.RepoRoot); err != nil {
				deps.logf("planstate: fetch before writing the record of %s: %v", planID, err)
			}
			cancel()
		}
		cur, err := RecordBase(ctx, h, info, rel, t.Run)
		if err != nil {
			return nil, false, err
		}
		next, err := edit(cur)
		if err != nil {
			return nil, false, err
		}
		if bytes.Equal(cur, next) {
			return cur, false, nil
		}
		if err := WriteRecord(ctx, h, planID, rel, cur, next, t.Run); err != nil {
			return nil, false, err
		}
		return next, true, nil
	}
	return nil, false, fmt.Errorf("planstate: unknown write destination %q", t.Dest)
}

// CommitPlanBranch commits rel of the plan dir planDir — the working copy of
// a plan under review — in that working copy, and pushes branch through
// deps.Provider when one is set. Nothing to commit is no error.
func CommitPlanBranch(ctx context.Context, planDir, rel, branch, message string, deps Deps) error {
	top, err := git(ctx, planDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("planstate: the plan branch's working copy: %w", err)
	}
	wt := strings.TrimSpace(top)
	treePath, err := filepath.Rel(wt, filepath.Join(planDir, filepath.FromSlash(rel)))
	if err != nil || !filepath.IsLocal(treePath) {
		return fmt.Errorf("planstate: %s is outside the plan branch's working copy", rel)
	}
	treePath = filepath.ToSlash(treePath)
	st, err := git(ctx, wt, "status", "--porcelain", "--untracked-files=all", "--", treePath)
	if err != nil {
		return fmt.Errorf("planstate: %w", err)
	}
	if strings.TrimSpace(st) == "" {
		return nil
	}
	if _, err := git(ctx, wt, "add", "--", treePath); err != nil {
		return fmt.Errorf("planstate: %w", err)
	}
	if _, err := git(ctx, wt, "commit", "--quiet", "--no-verify", "--only", "-m", message, "--", treePath); err != nil {
		return fmt.Errorf("planstate: %w", err)
	}
	if deps.Provider != nil && branch != "" {
		if err := deps.Provider.Push(ctx, targetFor(ctx, wt), branch); err != nil {
			return fmt.Errorf("planstate: push %s: %w", branch, err)
		}
	}
	return nil
}

// ExcludeServiceDir keeps the project's service dir — where the overlays
// live — out of `git status` in the plans home when nothing ignores it yet:
// through the repository's own info/exclude, never a tracked .gitignore, so
// the operator's checkout stays clean. Best effort.
func ExcludeServiceDir(h planhome.Home) {
	if h.RepoRoot == "" || h.ProjectPath == "" {
		return
	}
	rel, err := filepath.Rel(h.RepoRoot, planhome.ServiceRoot(h.ProjectPath))
	if err != nil || !filepath.IsLocal(rel) {
		return
	}
	rel = filepath.ToSlash(rel) + "/"
	ctx := context.Background()
	if _, err := git(ctx, h.RepoRoot, "check-ignore", "-q", "--", rel); err == nil {
		return
	}
	out, err := git(ctx, h.RepoRoot, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return
	}
	excl := strings.TrimSpace(out)
	if !filepath.IsAbs(excl) {
		excl = filepath.Join(h.RepoRoot, excl)
	}
	if err := os.MkdirAll(filepath.Dir(excl), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(excl, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString("\n/" + rel + "\n")
}
