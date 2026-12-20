package phaserun

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// docLocks holds one mutex per workspace phase doc (keyed by the cleaned path).
// The map only grows: there is one entry per phase doc the daemon ever wrote,
// which is bounded by the plans on disk.
var (
	docLocksMu sync.Mutex
	docLocks   = map[string]*sync.Mutex{}
)

// lockDoc takes the per-file lock of the workspace phase doc at path and returns
// its unlock. Every daemon-side read-modify-write of a phase doc holds it, so two
// writers (an answer to a decision, the run's copy-back) never both read the same
// body and lose one of the two edits on write.
func lockDoc(path string) (unlock func()) {
	key := filepath.Clean(path)
	docLocksMu.Lock()
	mu, ok := docLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		docLocks[key] = mu
	}
	docLocksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// appendReviewRound writes one review round into the workspace phase doc under
// the doc's lock. The review stage runs after the run's exit is stamped — the
// window in which an operator's answer to a phase decision is accepted — so its
// read-modify-write must not interleave with that answer's (R1-1).
func appendReviewRound(path string, block wsingest.ReviewBlock, round int, now time.Time) error {
	unlock := lockDoc(path)
	defer unlock()
	return wsingest.AppendReviewFindings(path, block, round, now)
}

// rewriteDoc is the one read-modify-write of a workspace phase doc: under
// lockDoc it reads the doc, applies edit, and writes the result atomically. An
// edit error leaves the doc untouched and is returned as is.
func rewriteDoc(path string, edit func(body string) (string, error)) error {
	unlock := lockDoc(path)
	defer unlock()
	return rewriteDocLocked(path, edit)
}

// rewriteDocLocked is rewriteDoc for a caller that already holds the doc's lock.
func rewriteDocLocked(path string, edit func(body string) (string, error)) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read phase doc: %w", err)
	}
	doc, err := edit(string(body))
	if err != nil {
		return err
	}
	if err := wsingest.WriteDocAtomic(path, doc); err != nil {
		return fmt.Errorf("write phase doc: %w", err)
	}
	return nil
}
