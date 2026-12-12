package worktree

// The plan document an executor works against lives in the private workspace,
// OUTSIDE the repository. The execution contract used to hand the agent that
// absolute path and tell it to "edit it in place (it is outside the repo)" —
// two lines after telling it "Work ONLY here".
//
// That contradiction is not a wording problem. An agent isolated to a worktree
// is REFUSED when it reaches outside it, and one retro window measured the
// result: 56 isolation errors, 4 plan-read refusals, 3 summaries written to
// scratch files the dashboard never reads, and an 81% error rate for the
// executor agent. The contract asked for something the sandbox forbids.
//
// So the document is lent INTO the worktree, exactly the way
// syncUntrackedConfig lends the project's config files, and for the same
// underlying reason: `git worktree add` only materializes committed files, and
// this file is not in git at all. The agent then has one root and everything it
// needs inside it.
//
// The difference from a config file is the return trip. The dashboard renders
// the WORKSPACE copy's `## Completion Report` and nothing else, so a report
// written to the lent copy has to come back or the operator sees "no summary of
// the work written" over work that shipped — the exact failure already recorded
// three times. ReturnPlanDoc is therefore not an optimisation; it is the half
// that makes lending safe.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

// PlanDocDir is where a lent document lands, relative to the worktree root.
// Dot-prefixed so it never collides with the project's own tree, and fixed so
// the contract can name it without interpolating anything.
const PlanDocDir = ".swarmery/plan"

// ReportPath is where a card WITHOUT a plan document writes its Completion
// Report, relative to the worktree root. Same dot-prefixed directory as a lent
// doc, and fixed for the same reason: the contract names it without
// interpolating anything.
//
// A docless card used to be told nothing about where its report should go, so
// its report landed in the reply — which the dashboard does not read. The
// destination has to exist for the instruction to be honest, which is what
// CollectReport is for.
const ReportPath = ".swarmery/report.md"

// maxReportBytes caps what CollectReport hands back. A Completion Report is a
// summary; anything past this is a log the agent pasted, and it would land in a
// board field that renders inline.
const maxReportBytes = 8192

// maxPlanDocBytes caps what ReturnPlanDoc copies back into the workspace. A
// phase doc is tens of kilobytes; anything near this is not a plan document.
const maxPlanDocBytes = 4 << 20

// CollectReport reads the worktree's ReportPath and returns its trimmed
// contents, or "" when the agent wrote nothing. Missing file, unreadable file
// and empty file are all "" with no error: this is the docless counterpart of
// ReturnPlanDoc, and like it, a run whose report never arrived is a run that
// still shipped its commits.
func CollectReport(worktreePath string) string {
	if worktreePath == "" {
		return ""
	}
	// The worktree is the repository's tree: a report path that resolves through
	// a symlink (or is not a plain file) is refused, never followed out of it.
	data, err := func() ([]byte, error) {
		if err := checkNoSymlink(worktreePath, ReportPath); err != nil {
			return nil, err
		}
		return readRegular(filepath.Join(worktreePath, ReportPath), maxReportBytes)
	}()
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("warning: worktree: report.md refused: %v", err)
		}
		return ""
	}
	if len(data) > maxReportBytes {
		data = append(data[:maxReportBytes], []byte("\n… (truncated)")...)
	}
	return string(bytes.TrimSpace(data))
}

// LendPlanDoc copies docPath into the worktree at PlanDocDir/<basename> and
// returns that path RELATIVE to the worktree root — the form the execution
// contract quotes, so the agent never sees an absolute path outside its root.
//
// An empty docPath returns "" with no error: a card without a plan document is
// the normal case, not a failure.
func LendPlanDoc(worktreePath, docPath string) (string, error) {
	// Runs even for a docless card (docPath == ""): ReportPath and the guard
	// log are lent into every worktree regardless of whether a plan document
	// exists, so git must be told to ignore them regardless too. Logged, not
	// fatal — a worktree that is not a git checkout at all (most of this
	// package's own unit tests) must still lend a document successfully.
	if worktreePath != "" {
		if err := ensureLentExcluded(worktreePath); err != nil {
			log.Printf("warning: worktree: could not exclude lent files from git add -A in %s: %v", worktreePath, err)
		}
	}
	if worktreePath == "" || docPath == "" {
		return "", nil
	}
	data, err := os.ReadFile(docPath)
	if err != nil {
		return "", fmt.Errorf("read plan doc %s: %w", docPath, err)
	}
	rel := LentPlanDocRel(docPath)
	dst := filepath.Join(worktreePath, rel)
	// Refuse a symlink anywhere on the way BEFORE MkdirAll (which would follow a
	// symlinked .swarmery and create directories at its target), again after it,
	// and once more at the open itself (O_NOFOLLOW): a link planted at dst is an
	// error, never a file to write through.
	if err := checkNoSymlink(worktreePath, rel); err != nil {
		return "", fmt.Errorf("lend plan doc into worktree: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", fmt.Errorf("create %s in worktree: %w", PlanDocDir, err)
	}
	if err := checkNoSymlink(worktreePath, rel); err != nil {
		return "", fmt.Errorf("lend plan doc into worktree: %w", err)
	}
	f, err := openNoFollowWrite(dst, 0o644)
	if err != nil {
		return "", fmt.Errorf("write plan doc into worktree: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return "", fmt.Errorf("write plan doc into worktree: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("write plan doc into worktree: %w", err)
	}
	return rel, nil
}

// LentPlanDocRel is where LendPlanDoc puts docPath, relative to the worktree
// root. It is exported for the callers that must find a lent copy WITHOUT the
// value LendPlanDoc returned — a run adopted after a daemon restart, whose
// in-memory docRel died with the previous process.
func LentPlanDocRel(docPath string) string {
	return filepath.Join(PlanDocDir, filepath.Base(docPath))
}

// DocCopyHash is the hex sha256 of the doc copy lent into worktreePath for
// docPath (LentPlanDocRel). A missing copy is an fs.ErrNotExist error, so a
// caller can tell "never lent / deleted" from "lent and differs".
func DocCopyHash(worktreePath, docPath string) (string, error) {
	if worktreePath == "" || docPath == "" {
		return "", fmt.Errorf("doc copy hash: worktree %q, doc %q: %w", worktreePath, docPath, os.ErrNotExist)
	}
	return FileHash(filepath.Join(worktreePath, LentPlanDocRel(docPath)))
}

// FileHash is the hex sha256 of the file at path.
func FileHash(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// RelendPlanDoc refreshes a doc copy ALREADY lent into worktreePath from the
// workspace document — the revise flow calls it after an apply rewrote docPath,
// so a worktree that outlived its run does not keep grading against the old
// text. A worktree that holds no copy is left alone (false, nil): lending into a
// directory that never had one would plant a .swarmery/ in an unrelated tree.
func RelendPlanDoc(worktreePath, docPath string) (bool, error) {
	if worktreePath == "" || docPath == "" {
		return false, nil
	}
	if _, err := os.Stat(filepath.Join(worktreePath, LentPlanDocRel(docPath))); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if _, err := LendPlanDoc(worktreePath, docPath); err != nil {
		return false, err
	}
	return true, nil
}

// ReturnPlanDoc copies the worktree's copy back over the workspace document
// when the agent actually changed it, and reports whether it wrote.
//
// Called on EVERY exit path — done, blocked, failed, cancelled — because the
// contract asks for a Completion Report on the blocked path too, and a report
// about why the work stopped is the one most worth not losing.
//
// It compares before writing. Copying back an untouched file would rewrite the
// workspace document's mtime on every run and make "was this phase touched?"
// unanswerable from the filesystem; worse, a run that never started would
// silently restamp a doc a human had edited in the meantime.
func ReturnPlanDoc(worktreePath, relPath, docPath string) (bool, error) {
	return ReturnPlanDocWith(worktreePath, relPath, docPath, ReturnOpts{})
}

// ReturnOpts are ReturnPlanDocWith's optional hooks.
type ReturnOpts struct {
	// Transform, when set, rewrites the lent copy's text before it is compared
	// with and written over the workspace document — the phase run's frozen
	// criteria (wsingest.FreezeCriteria) restore the lent labels here. The copy in
	// the worktree is left as the executor wrote it. Every other rule of the
	// return (symlinks, size cap, empty copy, untouched doc) applies to the
	// transformed text exactly as it does to an untransformed one.
	Transform func(string) string

	// Base is the text the workspace document and the lent copy last agreed on:
	// the doc as it was lent, or what the previous copy-back of the run took from
	// the lent copy. "" (an adopted run, whose lend snapshot died with the
	// previous daemon) is today's copy-back.
	Base string
	// Merge, when Base is set and the workspace document no longer equals it —
	// the operator, or the daemon answering a decision, edited it during the run —
	// merges the (transformed) lent copy into it (wsingest.MergeReturned). false
	// is a conflict: nothing is written and ReturnPlanDocWith returns
	// ErrDocConflict. Runs after Transform and before the untouched-doc check.
	Merge func(base, workspace, returned string) (string, bool)
}

// ErrDocConflict is a copy-back that could not merge the lent copy with edits
// made to the workspace document during the run. The workspace document is left
// as it was.
var ErrDocConflict = errors.New("the workspace plan doc changed during the run in the same section as the lent copy")

// ReturnPlanDocWith is ReturnPlanDoc with opts. ReturnOpts{} is ReturnPlanDoc.
func ReturnPlanDocWith(worktreePath, relPath, docPath string, opts ReturnOpts) (bool, error) {
	if worktreePath == "" || relPath == "" || docPath == "" {
		return false, nil
	}
	src := filepath.Join(worktreePath, relPath)
	// The workspace document is pushed to a remote: a lent copy that resolves
	// through a symlink, or is not a plain file, must never hand it the bytes of
	// a file outside the worktree.
	if err := checkNoSymlink(worktreePath, relPath); err != nil {
		return false, fmt.Errorf("lent plan doc %s refused: %w", src, err)
	}
	updated, err := readRegular(src, maxPlanDocBytes)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// The agent deleted it, or the worktree was already torn down.
			// Nothing to return, and nothing to complain about.
			return false, nil
		}
		return false, fmt.Errorf("read lent plan doc %s: %w", src, err)
	}
	if len(updated) > maxPlanDocBytes {
		return false, fmt.Errorf("lent plan doc %s exceeds %d bytes; refusing to copy it back", src, maxPlanDocBytes)
	}
	if opts.Transform != nil {
		updated = []byte(opts.Transform(string(updated)))
	}
	current, err := os.ReadFile(docPath)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("read workspace plan doc %s: %w", docPath, err)
	}
	if opts.Base != "" && opts.Merge != nil && err == nil && string(current) != opts.Base {
		merged, ok := opts.Merge(opts.Base, string(current), string(updated))
		if !ok {
			return false, fmt.Errorf("%w: %s", ErrDocConflict, docPath)
		}
		updated = []byte(merged)
	}
	if bytes.Equal(current, updated) {
		return false, nil
	}
	if len(bytes.TrimSpace(updated)) == 0 {
		// An empty copy is damage, not an edit. Never let it overwrite the
		// workspace document.
		return false, fmt.Errorf("lent plan doc %s came back empty; refusing to overwrite %s", src, docPath)
	}
	if err := os.WriteFile(docPath, updated, 0o644); err != nil {
		return false, fmt.Errorf("write plan doc back to %s: %w", docPath, err)
	}
	return true, nil
}

// ReturnPlanDocLogged is ReturnPlanDoc with the house logging, so every caller
// records which branch it took rather than each inventing its own phrasing.
// Best-effort by construction: a failed return is logged, never fatal — the
// work itself is already committed in the worktree's branch.
func ReturnPlanDocLogged(what, worktreePath, relPath, docPath string) {
	ReturnPlanDocLoggedWith(what, worktreePath, relPath, docPath, ReturnOpts{})
}

// ReturnPlanDocLoggedWith is ReturnPlanDocLogged with opts (ReturnPlanDocWith),
// returning what ReturnPlanDocWith did for a caller that acts on it (a
// conflict, ErrDocConflict).
func ReturnPlanDocLoggedWith(what, worktreePath, relPath, docPath string, opts ReturnOpts) (bool, error) {
	if relPath == "" || docPath == "" {
		return false, nil
	}
	wrote, err := ReturnPlanDocWith(worktreePath, relPath, docPath, opts)
	switch {
	case err != nil:
		log.Printf("warning: worktree: %s: plan doc not returned to %s: %v", what, docPath, err)
	case wrote:
		log.Printf("worktree: %s: returned the edited plan doc to %s", what, docPath)
	default:
		log.Printf("worktree: %s: plan doc unchanged in the worktree, %s left alone", what, docPath)
	}
	return wrote, err
}

// PlanSummaryName is the plan's closing summary. The plan contract asks the
// final phase to write plan/SUMMARY.md; a daemon run can only reach its own
// worktree, so it writes PlanDocDir/PlanSummaryName there (phase-guard.sh lends
// exactly that path to Write/Edit) and ReturnPlanSummary carries it into the
// plan directory. Before this, the contract demanded the file and the guard
// refused it, and one phase stopped five times in a row on that contradiction.
const PlanSummaryName = "SUMMARY.md"

// ReturnPlanSummary copies the worktree's PlanDocDir/SUMMARY.md into planDir
// when the run wrote one that differs from what is there, and reports whether
// it wrote. An existing planDir/SUMMARY.md is kept beside it as
// SUMMARY.md.bak-<unix> first, so a re-run never silently replaces a summary a
// human may have edited.
//
// No file, no plan dir or no worktree is (false, nil): most phases are not the
// final one. A source that resolves through a symlink, or a destination that is
// one, is ignored with an error — the bytes of a file outside the worktree must
// never reach the workspace, which is pushed to a remote.
func ReturnPlanSummary(worktreePath, planDir string) (bool, error) {
	if worktreePath == "" || planDir == "" {
		return false, nil
	}
	rel := filepath.Join(PlanDocDir, PlanSummaryName)
	src := filepath.Join(worktreePath, rel)
	if err := checkNoSymlink(worktreePath, rel); err != nil {
		return false, fmt.Errorf("plan summary %s ignored: %w", src, err)
	}
	updated, err := readRegular(src, maxPlanDocBytes)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("plan summary %s ignored: %w", src, err)
	}
	if len(updated) > maxPlanDocBytes {
		return false, fmt.Errorf("plan summary %s exceeds %d bytes; refusing to copy it", src, maxPlanDocBytes)
	}
	if len(bytes.TrimSpace(updated)) == 0 {
		return false, fmt.Errorf("plan summary %s is empty; refusing to copy it", src)
	}
	dst := filepath.Join(planDir, PlanSummaryName)
	fi, err := os.Lstat(dst)
	switch {
	case err == nil && fi.Mode()&fs.ModeSymlink != 0:
		return false, fmt.Errorf("%w: %s", ErrSymlinkInWorktree, dst)
	case err == nil && !fi.Mode().IsRegular():
		return false, fmt.Errorf("plan summary destination %s is not a regular file", dst)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return false, fmt.Errorf("stat plan summary %s: %w", dst, err)
	}
	if err == nil {
		current, rerr := os.ReadFile(dst)
		if rerr != nil {
			return false, fmt.Errorf("read plan summary %s: %w", dst, rerr)
		}
		if bytes.Equal(current, updated) {
			return false, nil
		}
		if berr := backupFile(dst, current, time.Now()); berr != nil {
			return false, berr
		}
	}
	if err := os.WriteFile(dst, updated, 0o644); err != nil {
		return false, fmt.Errorf("write plan summary to %s: %w", dst, err)
	}
	return true, nil
}

// backupFile writes data to <path>.bak-<unix>, never over an existing file:
// two returns within one second get -1, -2, … appended.
func backupFile(path string, data []byte, now time.Time) error {
	base := fmt.Sprintf("%s.bak-%d", path, now.Unix())
	for i := 0; i < 100; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("back up %s: %w", path, err)
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			return fmt.Errorf("back up %s: %w", path, err)
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("back up %s: %w", path, err)
		}
		return nil
	}
	return fmt.Errorf("back up %s: no free name after %s", path, base)
}

// ReturnPlanSummaryLogged is ReturnPlanSummary with the house logging of
// ReturnPlanDocLogged. Best-effort: a failed return is logged, never fatal.
// Silent when the run wrote no summary — that is every phase but the last.
func ReturnPlanSummaryLogged(what, worktreePath, planDir string) {
	if worktreePath == "" || planDir == "" {
		return
	}
	wrote, err := ReturnPlanSummary(worktreePath, planDir)
	switch {
	case err != nil:
		log.Printf("warning: worktree: %s: plan summary not returned to %s: %v", what, planDir, err)
	case wrote:
		log.Printf("worktree: %s: returned the plan summary to %s", what, filepath.Join(planDir, PlanSummaryName))
	}
}
