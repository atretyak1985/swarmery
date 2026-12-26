package api

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

const otherPRURL = "https://github.com/acme/widgets/pull/817"

// closedPRFixture is a finished phase, only its [LAND] criterion open, whose own
// PR #77 was closed without merging.
func closedPRFixture(t *testing.T) *phaseLandingFixture {
	t.Helper()
	f := prOpenFixture(t)
	f.landOnly(t)
	f.attachClose(t)
	if _, err := f.db.Exec(`UPDATE epic_phases SET pr_status = '{"state":"closed","ci":"none","review":"none"}' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	return f
}

// useOtherPR answers every `gh pr view` with one PR (#817) in state, into base.
func useOtherPR(t *testing.T, state, base string) *repoprovider.FakeExec {
	t.Helper()
	mergedAt := ""
	if state == "MERGED" {
		mergedAt = "2026-10-09T11:30:00Z"
	}
	fake := &repoprovider.FakeExec{Out: map[string]string{
		"git remote":       "git@github.com:acme/widgets.git\n",
		"git symbolic-ref": "origin/main\n",
		"gh pr": `{"state":"` + state + `","isDraft":false,"mergedAt":"` + mergedAt + `","reviewDecision":"","statusCheckRollup":[],"url":"` +
			otherPRURL + `","baseRefName":"` + base + `"}`,
	}}
	useFakePhaseLand(t, fake)
	return useFakeLandStatus(t, fake)
}

func (f *phaseLandingFixture) closeAs(t *testing.T, body string) (*http.Response, map[string]any) {
	t.Helper()
	return landingJSON(t, http.MethodPost, f.url(f.phaseID, "close"), body)
}

// The phase that could not be closed at all: its PR is closed, its branch is
// deleted, and the work went in through #817.
func TestCloseAsChange_BranchGoneLandsAsTheNamedPR(t *testing.T) {
	f := closedPRFixture(t)
	gitFixture(t, f.repo, "branch", "-D", landTestBranch)
	useOtherPR(t, "MERGED", "main")

	_, st := f.state(t, f.phaseID)
	if code, next, enabled := blockerAndNext(t, st); code != "pr-open" || next != "landed-as" || !enabled {
		t.Fatalf("state = %s/%s enabled=%v, want pr-open/landed-as", code, next, enabled)
	}
	resp, body := f.closeAs(t, `{"changeRequest":"#817"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if code, _, _ := blockerAndNext(t, body); code != "done" {
		t.Errorf("state after = %s, want done", code)
	}
	for col, want := range map[string]string{
		"landing_state": landingMerged, "pr_number": "817", "pr_url": otherPRURL, "landed_at": "2026-10-09T11:30:00Z",
	} {
		if got := phaseCol(t, f.db, f.phaseID, col); got != want {
			t.Errorf("%s = %q, want %q", col, got, want)
		}
	}
	doc, err := os.ReadFile(f.docPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "- [x] [LAND] PR merged into main") {
		t.Errorf("[LAND] not ticked:\n%s", doc)
	}
}

func TestCloseAsChange_Refusals(t *testing.T) {
	cases := []struct {
		name, state, base, body, code string
		status                        int
	}{
		{"open", "OPEN", "main", `{"changeRequest":"817"}`, codeChangeNotMerged, http.StatusConflict},
		{"closed unmerged", "CLOSED", "main", `{"changeRequest":"817"}`, codeChangeNotMerged, http.StatusConflict},
		{"another base", "MERGED", "release/1", `{"changeRequest":"817"}`, codeChangeOtherBase, http.StatusConflict},
		{"another repository", "MERGED", "main", `{"changeRequest":"https://github.com/acme/gadgets/pull/817"}`, "", http.StatusBadRequest},
		{"not a number", "MERGED", "main", `{"changeRequest":"--web"}`, "", http.StatusBadRequest},
		{"unlanded branch", "MERGED", "main", `{"changeRequest":"817"}`, codeBranchNotLanded, http.StatusConflict},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := closedPRFixture(t)
			useOtherPR(t, c.state, c.base)
			resp, body := f.closeAs(t, c.body)
			if resp.StatusCode != c.status || (c.code != "" && body["code"] != c.code) {
				t.Fatalf("status = %d body %v, want %d %s", resp.StatusCode, body, c.status, c.code)
			}
			if c.code == codeBranchNotLanded {
				if paths, _ := body["paths"].([]any); len(paths) == 0 {
					t.Errorf("no paths named: %v", body)
				}
			}
			if got := phaseCol(t, f.db, f.phaseID, "pr_url"); got != landTestPRURL {
				t.Errorf("pr_url = %q after a refusal, want the phase's own", got)
			}
			if !branchExists(t, f.repo, landTestBranch) {
				t.Error("a refusal deleted the run branch")
			}
		})
	}
}

// The operator's word (dropBranch) lands it with the branch still there; the
// link form names the same change request.
func TestCloseAsChange_DropBranchLands(t *testing.T) {
	f := closedPRFixture(t)
	useOtherPR(t, "MERGED", "main")
	resp, body := f.closeAs(t, `{"changeRequest":"`+otherPRURL+`/files","dropBranch":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingMerged {
		t.Errorf("landing_state = %q, want merged", got)
	}
}

// While the phase's own change request is open, another one cannot stand in.
func TestCloseAsChange_OwnChangeRequestStillOpen(t *testing.T) {
	f := closedPRFixture(t)
	if _, err := f.db.Exec(`UPDATE epic_phases SET pr_status = '{"state":"open","ci":"success"}' WHERE id = ?`, f.phaseID); err != nil {
		t.Fatal(err)
	}
	fake := useOtherPR(t, "MERGED", "main")
	resp, body := f.closeAs(t, `{"changeRequest":"817"}`)
	if resp.StatusCode != http.StatusConflict || body["code"] != codeNotClosable || fake.Ran("gh pr") {
		t.Fatalf("status = %d body %v calls %v, want 409 not-closable without asking the host", resp.StatusCode, body, fake.Calls)
	}
}

// The branch is still there and main already holds its content: a plain close
// finishes the phase, and the closed PR is not kept as the one that landed it.
func TestPhaseClose_ClosedPRWithLandedContent(t *testing.T) {
	f := closedPRFixture(t)
	f.squash(t)

	_, st := f.state(t, f.phaseID)
	if code, next, enabled := blockerAndNext(t, st); code != "already-landed" || next != "close-phase" || !enabled {
		t.Fatalf("state = %s/%s enabled=%v, want already-landed/close-phase", code, next, enabled)
	}
	resp, body := f.close(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	if got := phaseCol(t, f.db, f.phaseID, "landing_state"); got != landingMerged {
		t.Errorf("landing_state = %q, want merged", got)
	}
	if got := phaseCol(t, f.db, f.phaseID, "pr_url"); got != "" {
		t.Errorf("pr_url = %q, want none: the closed PR landed nothing", got)
	}
	if branchExists(t, f.repo, landTestBranch) {
		t.Error("the run branch survived the close")
	}
}
