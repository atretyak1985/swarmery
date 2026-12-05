package landpoll

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// fakeNeeds is an in-memory AccessNeeds.
type fakeNeeds struct {
	mu       sync.Mutex
	open     []ExternalNeed
	resolved []ExternalNeed
	listErr  error
}

func (f *fakeNeeds) OpenExternalNeeds() ([]ExternalNeed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ExternalNeed(nil), f.open...), f.listErr
}

func (f *fakeNeeds) ResolveExternalNeed(n ExternalNeed, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, o := range f.open {
		if o == n {
			f.open = append(f.open[:i], f.open[i+1:]...)
			f.resolved = append(f.resolved, n)
			return true, nil
		}
	}
	return false, nil
}

// A merged change request closes its external need; an open one, one on another
// host and one that is not a change request stay open; a failing read stays open
// and is logged once per hour.
func TestRunOnceResolvesMergedExternalNeeds(t *testing.T) {
	h := newHarness(t)
	id := h.phase(1, StateNone, "", 0, "")
	needs := &fakeNeeds{open: []ExternalNeed{
		{DecisionRowID: 1, TaskID: h.taskID, PhaseID: id, Index: 0, Ref: "https://github.com/acme/api/pull/114"},
		{DecisionRowID: 1, TaskID: h.taskID, PhaseID: id, Index: 1, Ref: "https://github.com/acme/api/pull/115"},
		{DecisionRowID: 1, TaskID: h.taskID, PhaseID: id, Index: 2, Ref: "https://gitlab.com/acme/api/-/merge_requests/3"},
		{DecisionRowID: 1, TaskID: h.taskID, PhaseID: id, Index: 3, Ref: "https://github.com/acme/api/issues/9"},
		{DecisionRowID: 1, TaskID: h.taskID, PhaseID: id, Index: 4, Ref: "https://github.com/acme/api/pull/116"},
		{DecisionRowID: 2, TaskID: h.taskID, PhaseID: id + 99, Index: 0, Ref: "https://github.com/acme/api/pull/114"},
	}}
	h.poller.AccessNeeds = needs
	h.reply(114, reply{out: prJSON("MERGED", "2026-10-09T11:00:00Z", "APPROVED", runOK)})
	h.reply(115, reply{out: prJSON("OPEN", "", "REVIEW_REQUIRED", runPending)})
	h.reply(116, reply{stderr: "HTTP 502: bad gateway"})

	checked, changed := h.runOnce()
	if checked != 3 || changed != 1 {
		t.Fatalf("checked/changed = %d/%d, want 3/1 (114, 115, 116 read; 114 closed)", checked, changed)
	}
	if len(needs.resolved) != 1 || needs.resolved[0].Ref != "https://github.com/acme/api/pull/114" {
		t.Fatalf("resolved = %+v", needs.resolved)
	}
	// The change request lives in another repository than the phase's own: the
	// read names that repository.
	calls := strings.Join(h.viewCalls(), "\n")
	if !strings.Contains(calls, "gh pr view 114 --repo acme/api") {
		t.Errorf("view calls = %q, want the ref's own repository", calls)
	}
	if strings.Contains(calls, "merge_requests") || strings.Contains(calls, "issues") {
		t.Errorf("a ref on another host or of another shape was read: %q", calls)
	}
	if h.publishedCount() != 1 {
		t.Errorf("published %d times, want 1", h.publishedCount())
	}
	countErrLogs := func() int {
		h.mu.Lock()
		defer h.mu.Unlock()
		n := 0
		for _, l := range h.logs {
			if strings.Contains(l, "external need 4 left open") {
				n++
			}
		}
		return n
	}
	if countErrLogs() != 1 {
		t.Fatalf("logs = %q, want one line for the failing need", h.logs)
	}

	// The next tick within the hour reads it again but does not log again; an
	// hour later it logs once more.
	h.mu.Lock()
	h.now = t0.Add(10 * time.Minute)
	h.mu.Unlock()
	h.runOnce()
	if countErrLogs() != 1 {
		t.Errorf("failing need logged again within the hour: %q", h.logs)
	}
	h.mu.Lock()
	h.now = t0.Add(NeedErrorLogEvery + time.Minute)
	h.mu.Unlock()
	h.runOnce()
	if countErrLogs() != 2 {
		t.Errorf("failing need not logged again after the hour: %q", h.logs)
	}
}

func TestRunOnceNeedsWithoutHookOrRemote(t *testing.T) {
	h := newHarness(t)
	id := h.phase(1, StateNone, "", 0, "")
	if c, ch := h.runOnce(); c != 0 || ch != 0 {
		t.Fatalf("no hook: %d/%d", c, ch)
	}
	// No origin remote: nothing to compare the host with — the need stays open.
	h.mu.Lock()
	h.remote = ""
	h.mu.Unlock()
	needs := &fakeNeeds{open: []ExternalNeed{{DecisionRowID: 1, TaskID: h.taskID, PhaseID: id, Ref: "https://github.com/acme/api/pull/114"}}}
	h.poller.AccessNeeds = needs
	if c, ch := h.runOnce(); c != 0 || ch != 0 || len(needs.open) != 1 {
		t.Fatalf("no remote: %d/%d open %d", c, ch, len(needs.open))
	}
	// A failing listing is the tick's error.
	needs.listErr = errors.New("store gone")
	if _, _, err := h.poller.RunOnce(t.Context()); err == nil {
		t.Fatal("RunOnce with a failing listing: nil error")
	}
}

func TestChangeRequestOn(t *testing.T) {
	for _, tc := range []struct {
		ref, host string
		kind      repoprovider.Kind
		owner     string
		repo      string
		number    int
		ok        bool
	}{
		{"https://github.com/acme/api/pull/114", "github.com", repoprovider.KindGitHub, "acme", "api", 114, true},
		{"https://GitHub.com/acme/api/pull/114/files#diff", "github.com", repoprovider.KindGitHub, "acme", "api", 114, true},
		{"https://ghe.corp:8443/acme/api/pull/7", "ghe.corp", repoprovider.KindGitHub, "acme", "api", 7, true},
		{"https://gitlab.example.com/group/sub/proj/-/merge_requests/12", "gitlab.example.com", repoprovider.KindGitLab, "group/sub", "proj", 12, true},
		{"https://gitlab.example.com/g/p/-/merge_requests/12/diffs", "gitlab.example.com", repoprovider.KindGitLab, "g", "p", 12, true},
		{"https://github.com/acme/api/pull/114", "gitlab.com", repoprovider.KindGitHub, "", "", 0, false},
		{"http://github.com/acme/api/pull/114", "github.com", repoprovider.KindGitHub, "", "", 0, false},
		{"https://github.com/acme/api/pull/x", "github.com", repoprovider.KindGitHub, "", "", 0, false},
		{"https://github.com/acme/api/pull/0", "github.com", repoprovider.KindGitHub, "", "", 0, false},
		{"https://github.com/acme/api/issues/1", "github.com", repoprovider.KindGitHub, "", "", 0, false},
		{"https://gitlab.example.com/p/-/merge_requests/1", "gitlab.example.com", repoprovider.KindGitLab, "", "", 0, false},
		{"https://gitlab.example.com/g/p/-/merge_requests", "gitlab.example.com", repoprovider.KindGitLab, "", "", 0, false},
		{"https://github.com/acme/api/pull/114", "github.com", repoprovider.Kind("bitbucket"), "", "", 0, false},
		{"https://u@github.com/acme/api/pull/114", "github.com", repoprovider.KindGitHub, "", "", 0, false},
		{"https://github.com/acme/api/pull/114", "", repoprovider.KindGitHub, "", "", 0, false},
	} {
		r, n, ok := changeRequestOn(tc.ref, tc.host, tc.kind)
		if ok != tc.ok || n != tc.number || r.Owner != tc.owner || r.Repo != tc.repo {
			t.Errorf("changeRequestOn(%q, %q, %s) = %+v %d %v, want %s/%s %d %v",
				tc.ref, tc.host, tc.kind, r, n, ok, tc.owner, tc.repo, tc.number, tc.ok)
		}
	}
}
