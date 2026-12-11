package spawncount

import (
	"context"
	"os/exec"
	"reflect"
	"sync"
	"testing"
)

func TestCommandCountsPerSite(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	Command("procwatch.info", "true")
	Command("procwatch.info", "true")
	CommandContext(context.Background(), "worktree.git", "true")

	snap := Snapshot()
	if got := snap.Sites["procwatch.info"]; got != 2 {
		t.Errorf("procwatch.info = %d, want 2", got)
	}
	if got := snap.Sites["worktree.git"]; got != 1 {
		t.Errorf("worktree.git = %d, want 1", got)
	}
	if snap.Total != 3 {
		t.Errorf("Total = %d, want 3", snap.Total)
	}
	if len(snap.Sites) != 2 {
		t.Errorf("Sites = %v, want exactly two sites", snap.Sites)
	}
	if snap.Since.IsZero() {
		t.Error("Since is zero: a snapshot must say when counting started")
	}
}

// The seam must only count: the returned command is exactly what exec.Command
// would have built, so no caller's Env/Dir/identity check changes behaviour.
func TestCommandOnlyCounts(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	got := Command("site", "echo", "a", "b")
	want := exec.Command("echo", "a", "b")
	if got.Path != want.Path {
		t.Errorf("Path = %q, want %q", got.Path, want.Path)
	}
	if !reflect.DeepEqual(got.Args, want.Args) {
		t.Errorf("Args = %v, want %v", got.Args, want.Args)
	}
	if got.Env != nil {
		t.Errorf("Env = %v, want nil (inherit, as exec.Command does)", got.Env)
	}
	if got.Dir != "" {
		t.Errorf("Dir = %q, want empty", got.Dir)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gotCtx := CommandContext(ctx, "site", "echo", "x")
	if gotCtx.Env != nil || gotCtx.Dir != "" {
		t.Errorf("CommandContext changed Env/Dir: env=%v dir=%q", gotCtx.Env, gotCtx.Dir)
	}
	if gotCtx.Cancel == nil {
		t.Error("CommandContext lost exec.CommandContext's Cancel hook")
	}
	out, err := Command("site", "echo", "hi").Output()
	if err != nil || string(out) != "hi\n" {
		t.Errorf("Output = %q, %v; want \"hi\\n\", nil", out, err)
	}
}

func TestAddIsRaceSafe(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	const workers, per = 32, 500
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			site := "even"
			if w%2 == 1 {
				site = "odd"
			}
			for i := 0; i < per; i++ {
				Add(site)
				_ = Snapshot()
			}
		}(w)
	}
	wg.Wait()
	snap := Snapshot()
	if snap.Sites["even"] != workers/2*per || snap.Sites["odd"] != workers/2*per {
		t.Errorf("Sites = %v, want %d each", snap.Sites, workers/2*per)
	}
	if snap.Total != workers*per {
		t.Errorf("Total = %d, want %d", snap.Total, workers*per)
	}
}

func TestSnapshotIsACopy(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	Add("a")
	snap := Snapshot()
	snap.Sites["a"] = 99
	if got := Snapshot().Sites["a"]; got != 1 {
		t.Errorf("mutating a snapshot leaked into the counter: a = %d, want 1", got)
	}
}

func TestSortedSites(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	Add("b")
	Add("a")
	Add("a")
	Add("c")
	got := Snapshot().Sorted()
	want := []SiteCount{{Site: "a", Count: 2}, {Site: "b", Count: 1}, {Site: "c", Count: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sorted = %v, want %v (count desc, then site asc)", got, want)
	}
}
