package gitlab

import (
	"context"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

func TestFindMergedChange(t *testing.T) {
	f := &repoprovider.FakeExec{Out: map[string]string{"glab mr": `[
		{"iid":8,"web_url":"https://gitlab.example.com/group/sub/widgets/-/merge_requests/8","merged_at":"2026-10-19T10:00:00Z","sha":"aaa"},
		{"iid":6,"web_url":"https://gitlab.example.com/group/sub/widgets/-/merge_requests/6","merged_at":"2026-10-20T10:00:00Z","sha":"bbb"}]`}}
	m, found, err := New(f, storeEnv).FindMergedChange(context.Background(), target, "swarm/phase-7")
	if err != nil || !found || m.Ref.Number != 6 || m.HeadSHA != "bbb" || m.Ref.Provider != repoprovider.KindGitLab {
		t.Fatalf("got %+v found=%v err=%v, want the latest merge, !6 at bbb", m, found, err)
	}
	if !f.Ran("glab mr list --source-branch swarm/phase-7 --merged --output json") {
		t.Errorf("calls = %v", f.Calls)
	}
	f = &repoprovider.FakeExec{Out: map[string]string{"glab mr": "[]"}}
	if _, found, err := New(f, storeEnv).FindMergedChange(context.Background(), target, "swarm/phase-7"); err != nil || found {
		t.Errorf("empty list: found=%v err=%v", found, err)
	}
}
