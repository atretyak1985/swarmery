package wsingest

import "testing"

// TestWorkspaceCodeNorms pins the fix for the second phase-1 daemon-self-cost
// hotspot: the heuristic-link loop called `normPath(workspaces[tc.wsIdx].codePath)`
// once per (session, card) pair — normPath resolves symlinks on every call, a
// real filesystem walk — even though the value only varies per workspace. On
// the live-sized copy (8926 sessions × 332 cards) that is up to ~3M redundant
// EvalSymlinks calls per wsingest tick; the after-profile attributed 58.72%
// cumulative CPU share to wsingest.normPath (phase-1-profile-after.txt).
// workspaceCodeNorms computes the normalized code path exactly once per
// workspace so the loop can index into the result instead.
func TestWorkspaceCodeNorms(t *testing.T) {
	workspaces := []*workspace{
		{slug: "a", codePath: "/work/a"},
		{slug: "b", codePath: ""},
		{slug: "c", codePath: "/work/a"}, // same codePath as a, still its own slot
	}
	got := workspaceCodeNorms(workspaces)
	if len(got) != len(workspaces) {
		t.Fatalf("len(workspaceCodeNorms(...)) = %d, want %d", len(got), len(workspaces))
	}
	for i, ws := range workspaces {
		if want := normPath(ws.codePath); got[i] != want {
			t.Errorf("workspaceCodeNorms(...)[%d] = %q, want %q", i, got[i], want)
		}
	}
	if got[1] != "" {
		t.Errorf("workspace with empty codePath should normalize to \"\", got %q", got[1])
	}
}
