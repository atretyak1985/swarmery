package hoststat

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// WorktreesRefreshInterval bounds how often the worktrees-size walk runs: it
// is a filepath.WalkDir over potentially many gigabytes, never worth paying
// for on every request.
const WorktreesRefreshInterval = 10 * time.Minute

// Storage is Swarmery's own on-disk footprint.
type Storage struct {
	DBMB, WALMB        int
	WorktreesMB        int
	WorktreesSampledAt time.Time
}

// StorageSampler reads the DB+WAL size synchronously (cheap: two os.Stat
// calls) and the worktrees directory size from a cache refreshed at most
// every WorktreesRefreshInterval, in a background goroutine so a slow walk
// never blocks a request.
type StorageSampler struct {
	dbPath       string
	worktreesDir string
	interval     time.Duration
	now          func() time.Time
	walkDir      func(root string, fn fs.WalkDirFunc) error

	mu         sync.Mutex
	worktreeMB int
	sampledAt  time.Time
	refreshing bool
}

// NewStorageSampler builds a sampler for the sqlite file at dbPath (dbPath+
// "-wal" is its WAL) and the worktrees directory worktreesDir ("" = no
// worktrees size reported).
func NewStorageSampler(dbPath, worktreesDir string) *StorageSampler {
	return &StorageSampler{
		dbPath:       dbPath,
		worktreesDir: worktreesDir,
		interval:     WorktreesRefreshInterval,
		now:          time.Now,
		walkDir:      filepath.WalkDir,
	}
}

// Storage reads the DB/WAL size now and returns the cached worktrees size,
// kicking a background refresh when it is stale or has never run.
func (s *StorageSampler) Storage() Storage {
	st := Storage{DBMB: fileSizeMB(s.dbPath), WALMB: fileSizeMB(s.dbPath + "-wal")}
	s.mu.Lock()
	st.WorktreesMB, st.WorktreesSampledAt = s.worktreeMB, s.sampledAt
	stale := s.worktreesDir != "" && !s.refreshing && (s.sampledAt.IsZero() || s.now().Sub(s.sampledAt) >= s.interval)
	if stale {
		s.refreshing = true
	}
	s.mu.Unlock()
	if stale {
		go s.refresh()
	}
	return st
}

func (s *StorageSampler) refresh() {
	mb := dirSizeMB(s.worktreesDir, s.walkDir)
	now := s.now()
	s.mu.Lock()
	s.worktreeMB, s.sampledAt, s.refreshing = mb, now, false
	s.mu.Unlock()
}

func fileSizeMB(path string) int {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return int(fi.Size() >> 20)
}

// dirSizeMB sums regular-file sizes under root; symlinks are never followed
// (a worktree's node_modules is routinely a symlink into the main checkout,
// and following it would double-count — or infinite-loop on — shared space).
func dirSizeMB(root string, walkDir func(string, fs.WalkDirFunc) error) int {
	var total int64
	_ = walkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil //nolint:nilerr // best-effort: a vanished worktree mid-walk is not a failure
		}
		if d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return int(total >> 20)
}
