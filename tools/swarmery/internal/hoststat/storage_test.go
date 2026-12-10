package hoststat

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageSampler_DBAndWAL(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "swarmery.db")
	if err := os.WriteFile(db, make([]byte, 3<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db+"-wal", make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewStorageSampler(db, "")
	st := s.Storage()
	if st.DBMB != 3 || st.WALMB != 1 {
		t.Errorf("storage = %+v", st)
	}
}

func TestStorageSampler_NoWAL(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "swarmery.db")
	if err := os.WriteFile(db, make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewStorageSampler(db, "")
	if st := s.Storage(); st.WALMB != 0 {
		t.Errorf("WALMB = %d, want 0 when no -wal file exists", st.WALMB)
	}
}

func TestStorageSampler_WorktreesRefreshesOnceThenCaches(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "swarmery.db")
	os.WriteFile(db, nil, 0o644)

	calls := make(chan struct{}, 10)
	s := NewStorageSampler(db, "/fake/worktrees")
	fixedNow := time.Now()
	s.now = func() time.Time { return fixedNow }
	s.walkDir = fakeWalkDir(calls, 42<<20)

	// First call: no cache yet, kicks a refresh.
	s.Storage()
	waitForCall(t, calls)
	waitUntilNotRefreshing(t, s)

	st := s.Storage()
	if st.WorktreesMB != 42 {
		t.Fatalf("worktrees mb = %d, want 42", st.WorktreesMB)
	}
	if st.WorktreesSampledAt.IsZero() {
		t.Error("WorktreesSampledAt not set after refresh")
	}

	// Second call within the interval: cached, no new walk.
	s.Storage()
	select {
	case <-calls:
		t.Fatal("walkDir called again before the refresh interval elapsed")
	case <-time.After(50 * time.Millisecond):
	}
}

// fakeWalkDir stands in for filepath.WalkDir: it reports one call on calls
// and one fake regular file of size totalBytes.
func fakeWalkDir(calls chan struct{}, totalBytes int64) func(string, fs.WalkDirFunc) error {
	return func(root string, fn fs.WalkDirFunc) error {
		calls <- struct{}{}
		return fn(root+"/file.bin", fakeDirEntry{size: totalBytes}, nil)
	}
}

type fakeDirEntry struct{ size int64 }

func (f fakeDirEntry) Name() string               { return "file.bin" }
func (f fakeDirEntry) IsDir() bool                { return false }
func (f fakeDirEntry) Type() fs.FileMode          { return 0 }
func (f fakeDirEntry) Info() (fs.FileInfo, error) { return fakeFileInfo(f), nil }

type fakeFileInfo fakeDirEntry

func (f fakeFileInfo) Name() string       { return "file.bin" }
func (f fakeFileInfo) Size() int64        { return f.size }
func (f fakeFileInfo) Mode() fs.FileMode  { return 0 }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return false }
func (f fakeFileInfo) Sys() any           { return nil }

func waitForCall(t *testing.T, calls chan struct{}) {
	t.Helper()
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("walkDir was not called")
	}
}

func waitUntilNotRefreshing(t *testing.T, s *StorageSampler) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		done := !s.refreshing
		s.mu.Unlock()
		if done {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("refresh never finished")
}

func TestDirSizeMB_SkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "real.bin"), make([]byte, 2<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "shared.bin"), make([]byte, 50<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "node_modules")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	mb := dirSizeMB(dir, filepath.WalkDir)
	if mb != 2 {
		t.Errorf("dirSizeMB = %d, want 2 (symlinked dir must not be followed)", mb)
	}
}
