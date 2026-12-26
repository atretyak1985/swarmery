package github

import (
	"context"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// A merged change request says where it was merged: a phase closed as landed
// through it checks that against its own base.
func TestStatusCarriesURLAndBase(t *testing.T) {
	f := &repoprovider.FakeExec{Out: map[string]string{
		"gh pr": `{"state":"MERGED","mergedAt":"2026-10-09T10:30:00Z","url":"https://github.com/acme/widgets/pull/8","baseRefName":"release/1"}`,
	}}
	st, err := New(f, nil).Status(context.Background(), repoprovider.Target{}, repoprovider.ChangeRef{Number: 8})
	if err != nil || st.URL != "https://github.com/acme/widgets/pull/8" || st.Base != "release/1" {
		t.Fatalf("Status = %+v, %v", st, err)
	}
}
