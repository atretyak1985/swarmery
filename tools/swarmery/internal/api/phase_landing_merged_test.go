package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

const mergedTestPRURL = "https://github.com/acme/widgets/pull/76"

// mergedPRFake is a host where PR #76 of the run branch is merged at head.
func mergedPRFake(head string) *repoprovider.FakeExec {
	return &repoprovider.FakeExec{
		Out: map[string]string{"git remote": "git@github.com:acme/widgets.git\n"},
		Fn: func(_ string, _ []string, name string, args []string) (string, string, error, bool) {
			if name != "gh" || len(args) < 2 || args[0] != "pr" {
				return "", "", nil, false
			}
			switch args[1] {
			case "list":
				return fmt.Sprintf(`[{"number":76,"url":%q,"mergedAt":"2026-10-09T11:00:00Z","headRefOid":%q}]`, mergedTestPRURL, head), "", nil, true
			case "view":
				return ghPRView("MERGED", "2026-10-09T11:00:00Z", "APPROVED", ghCheckOK), "", nil, true
			case "create":
				return landTestPRURL + "\n", "", nil, true
			}
			return "", "", nil, false
		},
	}
}

// The branch is exactly what #76 merged: no second PR, the phase lands as #76.
func TestLandPhaseMergedBranchOpensNoSecondPR(t *testing.T) {
	for _, action := range []string{"pr", "push"} {
		f := newPhaseLandingFixture(t, "done")
		fake := mergedPRFake(strings.TrimSpace(gitFixture(t, f.repo, "rev-parse", landTestBranch)))
		useFakePhaseLand(t, fake)
		useFakeLandStatus(t, fake)

		resp, body := f.land(t, `{"action":"`+action+`"}`)
		if resp.StatusCode != http.StatusOK || body["alreadyMerged"] != true {
			t.Fatalf("%s: status = %d, want 200 alreadyMerged (body %v)", action, resp.StatusCode, body)
		}
		if fake.Ran("git push") || fake.Ran("gh pr create") {
			t.Errorf("%s: a merged branch was landed again: %v", action, fake.Calls)
		}
		if l := landingOf(t, body); l["state"] != landingMerged || l["prUrl"] != mergedTestPRURL || l["landedAt"] == nil {
			t.Errorf("%s: landing = %v, want merged as #76 with its merge time", action, l)
		}
	}
}

// One commit of real work past the merge is a new change request, as before.
func TestLandPhaseNewWorkAfterMergeOpensPR(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	head := strings.TrimSpace(gitFixture(t, f.repo, "rev-parse", landTestBranch))
	gitFixture(t, f.repo, "checkout", "-q", landTestBranch)
	if err := os.WriteFile(filepath.Join(f.repo, "later.txt"), []byte("more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, f.repo, "add", "later.txt")
	gitFixture(t, f.repo, "commit", "-qm", "later work")
	gitFixture(t, f.repo, "checkout", "-q", "main")
	fake := mergedPRFake(head)
	useFakePhaseLand(t, fake)

	resp, body := f.land(t, `{"action":"pr"}`)
	if resp.StatusCode != http.StatusOK || !fake.Ran("git push") || !fake.Ran("gh pr create") {
		t.Fatalf("status = %d calls = %v, want a push and a new PR", resp.StatusCode, fake.Calls)
	}
	if l := landingOf(t, body); l["prUrl"] != landTestPRURL {
		t.Errorf("landing = %v, want the new PR", l)
	}
}

func TestNothingNewSince(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	head := strings.TrimSpace(gitFixture(t, f.repo, "rev-parse", landTestBranch))
	const doc = "specs/101-demo/phase-2.md"
	gitFixture(t, f.repo, "checkout", "-q", landTestBranch)
	if err := os.MkdirAll(filepath.Join(f.repo, "specs/101-demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.repo, doc), []byte("- [x] done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, f.repo, "add", "-A")
	gitFixture(t, f.repo, "commit", "-qm", "docs(specs): record phase 2 progress")
	gitFixture(t, f.repo, "checkout", "-q", "main")

	for _, c := range []struct {
		name string
		head string
		own  []string
		want bool
	}{
		{"only the phase's own doc", head, []string{doc}, true},
		{"a file that is not its own", head, nil, false},
		{"a merged head this clone lacks", strings.Repeat("a", 40), []string{doc}, false},
	} {
		if got := nothingNewSince(f.repo, c.head, landTestBranch, c.own); got != c.want {
			t.Errorf("%s: nothingNewSince = %v, want %v", c.name, got, c.want)
		}
	}
}
