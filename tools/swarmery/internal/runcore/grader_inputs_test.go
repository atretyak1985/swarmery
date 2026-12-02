package runcore

import "testing"

func TestGraderInputsJSONZeroIsEmptyObject(t *testing.T) {
	if got := (GraderInputs{}).JSON(); got != "{}" {
		t.Errorf("zero value JSON = %q, want {}", got)
	}
	// Fields without a version are still "nothing recorded".
	if got := (GraderInputs{Grader: GraderReview, Model: "opus"}).JSON(); got != "{}" {
		t.Errorf("V=0 JSON = %q, want {}", got)
	}
}

func TestGraderInputsJSONArraysNeverNull(t *testing.T) {
	got := GraderInputs{V: 1, Grader: GraderVerify}.JSON()
	want := `{"v":1,"grader":"verify","docStripped":[],"hints":[]}`
	if got != want {
		t.Errorf("JSON = %s\nwant   %s", got, want)
	}
}

func TestGraderInputsJSONFilledIsStable(t *testing.T) {
	g := GraderInputs{
		V: 1, Grader: GraderReview, Round: 2, Manual: true,
		DocStripped: []string{"completion-report", "review"},
		DocSHA256:   "d0c",
		DiffBase:    "abc1234",
		Hints:       []string{HintGuardSummary, HintLookFirst},
		Model:       "opus", PromptSHA256: "p0",
	}
	want := `{"v":1,"grader":"review","round":2,"manual":true,"docStripped":["completion-report","review"],` +
		`"docSha256":"d0c","diffBase":"abc1234","hints":["guard-summary","look-first"],"model":"opus","promptSha256":"p0"}`
	for i := 0; i < 3; i++ {
		if got := g.JSON(); got != want {
			t.Fatalf("JSON = %s\nwant   %s", got, want)
		}
	}
}

func TestSHA256Hex(t *testing.T) {
	// sha256("") is a fixed, well-known value.
	if got := SHA256Hex(""); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Errorf("SHA256Hex(\"\") = %s", got)
	}
}
