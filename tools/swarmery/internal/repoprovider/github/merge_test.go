package github

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// SC-5: the daemon merges a pull request only at the head it checked, through
// `gh pr merge`, with no force, admin or auto-merge flag.

var mergeTarget = repoprovider.Target{
	RepoDir:    "/repo",
	RemoteName: "origin",
	Remote:     repoprovider.Remote{Host: "github.com", Owner: "o", Repo: "r", Protocol: "ssh"},
}

var mergeRef = repoprovider.ChangeRef{URL: "https://github.com/o/r/pull/42", Number: 42, Provider: repoprovider.KindGitHub}

func assertNoForbiddenMergeFlags(t *testing.T, call string) {
	t.Helper()
	for _, bad := range []string{"--admin", "--auto", "--force", "--delete-branch", " -d"} {
		if strings.Contains(call, bad) {
			t.Fatalf("merge argv carries %q: %q", bad, call)
		}
	}
}

func TestMergeArgvPerMethod(t *testing.T) { // SC-5
	cases := []struct {
		method string
		want   string
	}{
		{repoprovider.MergeSquash, "gh pr merge 42 --repo o/r --squash --match-head-commit abc123"},
		{"", "gh pr merge 42 --repo o/r --squash --match-head-commit abc123"}, // squash is the default
		{repoprovider.MergeCommit, "gh pr merge 42 --repo o/r --merge --match-head-commit abc123"},
		{repoprovider.MergeRebase, "gh pr merge 42 --repo o/r --rebase --match-head-commit abc123"},
	}
	for _, c := range cases {
		f := &repoprovider.FakeExec{}
		p := New(f, storeEnv)
		err := p.Merge(context.Background(), mergeTarget, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123", Method: c.method})
		if err != nil {
			t.Fatalf("Merge(%q) = %v", c.method, err)
		}
		if len(f.Calls) != 1 {
			t.Fatalf("Merge(%q) made %d calls: %q", c.method, len(f.Calls), f.Calls)
		}
		if f.Calls[0] != c.want {
			t.Fatalf("Merge(%q) call = %q, want %q", c.method, f.Calls[0], c.want)
		}
		assertNoForbiddenMergeFlags(t, f.Calls[0])
		if f.Dirs[0] != "/repo" || len(f.Envs[0]) == 0 || !strings.HasPrefix(f.Envs[0][0], "GH_TOKEN=") {
			t.Fatalf("Merge(%q) dir/env: %q %v", c.method, f.Dirs[0], f.Envs[0])
		}
	}
	if repoprovider.MergeSquash != "squash" || repoprovider.MergeCommit != "merge" || repoprovider.MergeRebase != "rebase" {
		t.Fatalf("method constants: %q %q %q", repoprovider.MergeSquash, repoprovider.MergeCommit, repoprovider.MergeRebase)
	}
}

func TestMergeRefusesWithoutHeadSHA(t *testing.T) { // SC-5
	f := &repoprovider.FakeExec{}
	err := New(f, storeEnv).Merge(context.Background(), mergeTarget, mergeRef, repoprovider.MergeRequest{Method: repoprovider.MergeSquash})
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
		{"flag smuggled as sha", mergeRef, repoprovider.MergeRequest{HeadSHA: "--admin", Method: repoprovider.MergeSquash}},
		{"unknown method", mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123", Method: "fast-forward"}},
		{"no reference", repoprovider.ChangeRef{}, repoprovider.MergeRequest{HeadSHA: "abc123"}},
	}
	for _, c := range cases {
		f := &repoprovider.FakeExec{}
		if err := New(f, storeEnv).Merge(context.Background(), mergeTarget, c.ref, c.req); err == nil {
			t.Errorf("%s: Merge succeeded", c.name)
		}
		if len(f.Calls) != 0 {
			t.Errorf("%s: calls = %q, want none", c.name, f.Calls)
		}
	}
}

func TestMergeClassifiesHostRefusals(t *testing.T) { // SC-5
	cases := []struct {
		name   string
		stderr string
		want   error
	}{
		{"draft", "GraphQL: Pull Request is still a draft (mergePullRequest)", repoprovider.ErrMergeDraft},
		{"closed", "GraphQL: Pull Request is closed (mergePullRequest)", repoprovider.ErrMergeClosed},
		{"conflict", "X Pull request o/r#42 is not mergeable: the merge commit cannot be cleanly created.", repoprovider.ErrMergeConflict},
		{"head moved", "GraphQL: Head branch was modified. Review and try the merge again. (mergePullRequest)", repoprovider.ErrMergeHeadMoved},
		{"branch protection", "X Pull request o/r#42 is not mergeable: the base branch policy prohibits the merge.\n" +
			"To have the pull request merged after all the requirements have been met, add the `--auto` flag.\n" +
			"To use administrator privileges to immediately merge the pull request, add the `--admin` flag.", repoprovider.ErrMergeBlocked},
	}
	all := []error{repoprovider.ErrMergeDraft, repoprovider.ErrMergeClosed, repoprovider.ErrMergeConflict, repoprovider.ErrMergeHeadMoved, repoprovider.ErrMergeBlocked}
	for _, c := range cases {
		f := &repoprovider.FakeExec{Errs: map[string]string{"gh pr": c.stderr}}
		err := New(f, storeEnv).Merge(context.Background(), mergeTarget, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123"})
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
	f := &repoprovider.FakeExec{Errs: map[string]string{"gh pr": "something unexpected happened"}}
	err := New(f, storeEnv).Merge(context.Background(), mergeTarget, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123"})
	if err == nil {
		t.Fatal("an unclassified gh failure read as success")
	}
	for _, s := range []error{repoprovider.ErrMergeDraft, repoprovider.ErrMergeClosed, repoprovider.ErrMergeConflict, repoprovider.ErrMergeHeadMoved, repoprovider.ErrMergeBlocked} {
		if errors.Is(err, s) {
			t.Fatalf("unclassified failure matched %v", s)
		}
	}
	// An auth failure keeps the shared classification.
	f2 := &repoprovider.FakeExec{Errs: map[string]string{"gh pr": "HTTP 401: Bad credentials (https://api.github.com/graphql)"}}
	err = New(f2, storeEnv).Merge(context.Background(), mergeTarget, mergeRef, repoprovider.MergeRequest{HeadSHA: "abc123"})
	if !errors.Is(err, repoprovider.ErrNotAuthenticated) {
		t.Fatalf("auth failure = %v, want ErrNotAuthenticated", err)
	}
}
