package repoprovider

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestCheckMergeRequest(t *testing.T) { // SC-5
	for _, c := range []struct {
		req     MergeRequest
		method  string
		headErr bool
		anyErr  bool
	}{
		{MergeRequest{HeadSHA: "abc123"}, MergeSquash, false, false},
		{MergeRequest{HeadSHA: "ABC123", Method: MergeSquash}, MergeSquash, false, false},
		{MergeRequest{HeadSHA: strings.Repeat("f", 40), Method: MergeCommit}, MergeCommit, false, false},
		{MergeRequest{HeadSHA: strings.Repeat("0", 64), Method: MergeRebase}, MergeRebase, false, false},
		{MergeRequest{}, "", true, true},
		{MergeRequest{HeadSHA: "abc"}, "", true, true},
		{MergeRequest{HeadSHA: strings.Repeat("a", 65)}, "", true, true},
		{MergeRequest{HeadSHA: "--admin"}, "", true, true},
		{MergeRequest{HeadSHA: "abc12g"}, "", true, true},
		{MergeRequest{HeadSHA: "abc123", Method: "ff"}, "", false, true},
	} {
		got, err := CheckMergeRequest(c.req)
		if (err != nil) != c.anyErr || errors.Is(err, ErrMergeHeadMoved) != c.headErr || got != c.method {
			t.Errorf("CheckMergeRequest(%+v) = %q, %v", c.req, got, err)
		}
	}
}

func TestClassifyMerge(t *testing.T) { // SC-5
	rules := []MergeRule{
		{Sentinel: ErrMergeDraft, Needles: []string{"still a draft"}},
		{Sentinel: ErrMergeBlocked, Needles: []string{"protected branch"}},
	}
	fail := errors.New("exit status 1")
	if ClassifyMerge("anything", nil, rules) != nil {
		t.Fatal("nil err classified as a failure")
	}
	if err := ClassifyMerge("PR is STILL A DRAFT", fail, rules); !errors.Is(err, ErrMergeDraft) || !errors.Is(err, fail) {
		t.Fatalf("draft = %v", err)
	}
	// A merge rule wins over the shared table (protected branch is
	// ErrNoPushAccess for a push, a blocked merge here).
	if err := ClassifyMerge("protected branch rules", fail, rules); !errors.Is(err, ErrMergeBlocked) || errors.Is(err, ErrNoPushAccess) {
		t.Fatalf("blocked = %v", err)
	}
	// No rule matches: the shared classification, never success.
	if err := ClassifyMerge("HTTP 401: Bad credentials", fail, rules); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("auth = %v", err)
	}
	if err := ClassifyMerge("weird", fail, rules); err == nil || errors.Is(err, ErrMergeDraft) {
		t.Fatalf("unclassified = %v", err)
	}
	missing := &exec.Error{Name: "gh", Err: exec.ErrNotFound}
	if err := ClassifyMerge("still a draft", missing, rules); !errors.Is(err, ErrBinaryMissing) {
		t.Fatalf("missing binary = %v", err)
	}
	// The detail is redacted.
	tok := "ghp_" + strings.Repeat("Q", 36)
	if err := ClassifyMerge("still a draft "+tok, fail, rules); strings.Contains(err.Error(), tok) {
		t.Fatalf("token leaked: %v", err)
	}
}
