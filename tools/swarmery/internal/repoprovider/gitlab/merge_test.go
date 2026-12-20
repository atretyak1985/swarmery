package gitlab

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// SC-5: the daemon merges a merge request only at the head it checked, through
// `glab mr merge`, with no force or admin flag and with glab's auto-merge
// (merge-when-pipeline-succeeds) default switched off.

var mergeRef = repoprovider.ChangeRef{URL: "https://" + host + "/group/sub/widgets/-/merge_requests/7", Number: 7, Provider: repoprovider.KindGitLab}

func assertNoForbiddenMergeFlags(t *testing.T, call string) {
	t.Helper()
	for _, bad := range []string{"--admin", "--force", "--remove-source-branch", " -d", "--auto-merge=true"} {
		if strings.Contains(call, bad) {
			t.Fatalf("merge argv carries %q: %q", bad, call)
		}
	}
	// glab's --auto-merge defaults to true: a merge that is not explicitly
	// switched off would queue instead of merging now.
	if !strings.Contains(call, "--auto-merge=false") {
		t.Fatalf("merge argv leaves glab's auto-merge default on: %q", call)
	}
}

func TestMergeArgvPerMethod(t *testing.T) { // SC-5
	cases := []struct {
		method     string
		squash     bool
		rebase     bool
		methodName string
	}{
		{repoprovider.MergeSquash, true, false, "squash"},
		{"", true, false, "default"},
		{repoprovider.MergeCommit, false, false, "merge"},
		{repoprovider.MergeRebase, false, true, "rebase"},
	}
	for _, c := range cases {
		f := &repoprovider.FakeExec{}
		p := New(f, storeEnv)
		err := p.Merge(context.Background(), target, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123", Method: c.method})
		if err != nil {
			t.Fatalf("%s: Merge = %v", c.methodName, err)
		}
		if len(f.Calls) != 1 {
			t.Fatalf("%s: %d calls: %q", c.methodName, len(f.Calls), f.Calls)
		}
		call := f.Calls[0]
		for _, want := range []string{"glab mr merge 7 ", "--sha abc123", "--yes", "-R " + host + "/group/sub/widgets"} {
			if !strings.Contains(call, want) {
				t.Errorf("%s: call %q lacks %q", c.methodName, call, want)
			}
		}
		if got := strings.Contains(call, "--squash"); got != c.squash {
			t.Errorf("%s: --squash present = %v, want %v (%q)", c.methodName, got, c.squash, call)
		}
		if got := strings.Contains(call, "--rebase"); got != c.rebase {
			t.Errorf("%s: --rebase present = %v, want %v (%q)", c.methodName, got, c.rebase, call)
		}
		assertNoForbiddenMergeFlags(t, call)
		if f.Dirs[0] != "/repo" || !slices.Contains(f.Envs[0], "GITLAB_HOST="+host) || !strings.HasPrefix(f.Envs[0][0], "GITLAB_TOKEN=") {
			t.Errorf("%s: dir/env: %q %v", c.methodName, f.Dirs[0], f.Envs[0])
		}
	}
}

func TestMergeRefusesWithoutHeadSHA(t *testing.T) { // SC-5
	f := &repoprovider.FakeExec{}
	err := New(f, storeEnv).Merge(context.Background(), target, mergeRef, repoprovider.MergeRequest{Method: repoprovider.MergeSquash})
	if err == nil {
		t.Fatal("Merge without a head SHA succeeded")
	}
	if !errors.Is(err, repoprovider.ErrMergeHeadMoved) {
		t.Fatalf("err = %v, want ErrMergeHeadMoved", err)
	}
	if len(f.Calls) != 0 {
		t.Fatalf("calls = %q, want none", f.Calls)
	}
}

func TestMergeRefusesBadInputsBeforeAnyCall(t *testing.T) { // SC-5
	cases := []struct {
		name string
		ref  repoprovider.ChangeRef
		req  repoprovider.MergeRequest
	}{
		{"flag smuggled as sha", mergeRef, repoprovider.MergeRequest{HeadSHA: "--yes", Method: repoprovider.MergeSquash}},
		{"unknown method", mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123", Method: "fast-forward"}},
		{"no reference", repoprovider.ChangeRef{}, repoprovider.MergeRequest{HeadSHA: "abc123"}},
	}
	for _, c := range cases {
		f := &repoprovider.FakeExec{}
		if err := New(f, storeEnv).Merge(context.Background(), target, c.ref, c.req); err == nil {
			t.Errorf("%s: Merge succeeded", c.name)
		}
		if len(f.Calls) != 0 {
			t.Errorf("%s: calls = %q, want none", c.name, f.Calls)
		}
	}
}

func TestMergeIIDFromURL(t *testing.T) { // SC-5
	f := &repoprovider.FakeExec{}
	ref := repoprovider.ChangeRef{URL: mergeRef.URL, Provider: repoprovider.KindGitLab}
	if err := New(f, storeEnv).Merge(context.Background(), target, ref, repoprovider.MergeRequest{HeadSHA: "abc123"}); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 1 || !strings.HasPrefix(f.Calls[0], "glab mr merge 7 ") {
		t.Fatalf("calls = %q", f.Calls)
	}
}

func TestMergeClassifiesHostRefusals(t *testing.T) { // SC-5
	cases := []struct {
		name   string
		stderr string
		want   error
	}{
		{"draft", "this merge request is still a draft. Run `glab mr update 7 --ready` to mark it as ready for review.", repoprovider.ErrMergeDraft},
		{"closed", "this merge request has been closed.", repoprovider.ErrMergeClosed},
		{"conflict", "there are merge conflicts. Resolve the conflicts and try again, or merge locally.", repoprovider.ErrMergeConflict},
		{"head moved", "PUT https://" + host + "/api/v4/projects/group%2Fsub%2Fwidgets/merge_requests/7/merge: 409 {message: SHA does not match HEAD of source branch: def456}", repoprovider.ErrMergeHeadMoved},
		{"branch protection", "PUT https://" + host + "/api/v4/projects/group%2Fsub%2Fwidgets/merge_requests/7/merge: 405 {message: 405 Method Not Allowed}", repoprovider.ErrMergeBlocked},
	}
	all := []error{repoprovider.ErrMergeDraft, repoprovider.ErrMergeClosed, repoprovider.ErrMergeConflict, repoprovider.ErrMergeHeadMoved, repoprovider.ErrMergeBlocked}
	for _, c := range cases {
		f := &repoprovider.FakeExec{Errs: map[string]string{"glab mr": c.stderr}}
		err := New(f, storeEnv).Merge(context.Background(), target, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123"})
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
			continue
		}
		for _, other := range all {
			if other != c.want && errors.Is(err, other) {
				t.Errorf("%s: err also matches %v", c.name, other)
			}
		}
		if len(f.Calls) != 1 {
			t.Errorf("%s: %d calls, want exactly 1 (no retry, no fallback flag)", c.name, len(f.Calls))
		}
	}
}

func TestMergeUnclassifiedFailureIsAnError(t *testing.T) { // SC-5
	f := &repoprovider.FakeExec{Errs: map[string]string{"glab mr": "something unexpected happened"}}
	err := New(f, storeEnv).Merge(context.Background(), target, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123"})
	if err == nil {
		t.Fatal("an unclassified glab failure read as success")
	}
	for _, s := range []error{repoprovider.ErrMergeDraft, repoprovider.ErrMergeClosed, repoprovider.ErrMergeConflict, repoprovider.ErrMergeHeadMoved, repoprovider.ErrMergeBlocked} {
		if errors.Is(err, s) {
			t.Fatalf("unclassified failure matched %v", s)
		}
	}
	f2 := &repoprovider.FakeExec{Errs: map[string]string{"glab mr": "GET https://" + host + "/api/v4/user: 401 {message: 401 Unauthorized}"}}
	err = New(f2, storeEnv).Merge(context.Background(), target, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123"})
	if !errors.Is(err, repoprovider.ErrNotAuthenticated) {
		t.Fatalf("auth failure = %v, want ErrNotAuthenticated", err)
	}
}
