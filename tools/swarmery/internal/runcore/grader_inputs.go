package runcore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// GraderInputsVersion is the current GraderInputs.V. 0 means nothing was recorded.
const GraderInputsVersion = 1

// The graders a GraderInputs names.
const (
	GraderReview = "review"
	GraderVerify = "verify"
)

// The hints a grader's prompt may carry besides the phase document and the diff.
const (
	HintGuardSummary = "guard-summary" // the run's guard check summary opened the prompt
	HintLookFirst    = "look-first"    // the run's workaround hits ("Look first")
	HintCheckFirst   = "check-first"   // the accepted lessons for the phase's areas
	HintBlastRadius  = "blast-radius"  // the doc's declared Blast radius line
	HintFocusHint    = "focus-hint"    // the learning loop's surprise summary (verifier)
	HintRound2Brief  = "round2-brief"  // a round-2 review: the brief instead of the doc
)

// GraderInputs is what a grader was shown, recorded beside its verdict
// (phase_reviews.inputs_json, verification_runs.inputs_json; migration 0139).
type GraderInputs struct {
	V            int      `json:"v"`      // 1; 0 = nothing recorded
	Grader       string   `json:"grader"` // review | verify
	Round        int      `json:"round,omitempty"`
	Manual       bool     `json:"manual,omitempty"` // operator-requested repeat
	DocStripped  []string `json:"docStripped"`      // graderDoc's tags; [] for a round-2 brief
	DocSHA256    string   `json:"docSha256,omitempty"`
	DiffBase     string   `json:"diffBase,omitempty"`
	Hints        []string `json:"hints"` // guard-summary | look-first | check-first | blast-radius | focus-hint | round2-brief
	Model        string   `json:"model,omitempty"`
	PromptSHA256 string   `json:"promptSha256,omitempty"`
	// RequeuedFrom: the verification_runs id of the run a daemon restart
	// interrupted and this run replaces (startup re-queue); 0 = not a re-queue.
	// A healed run that carries it is never re-queued again.
	RequeuedFrom int64 `json:"requeuedFrom,omitempty"`
	// BudgetSec is the hard timeout, in seconds, a phase verifier ran under
	// (verify.Budget). A timed-out run's budget is what the next one doubles.
	// Omitted for a review and for every row written before budgets existed.
	BudgetSec int `json:"budgetSec,omitempty"`
}

// JSON is the column value: "{}" for the zero value (V==0); otherwise stable JSON
// (struct field order) with docStripped and hints always arrays, never null.
func (g GraderInputs) JSON() string {
	if g.V == 0 {
		return "{}"
	}
	if g.DocStripped == nil {
		g.DocStripped = []string{}
	}
	if g.Hints == nil {
		g.Hints = []string{}
	}
	b, err := json.Marshal(g)
	if err != nil {
		// Strings, ints and bools only: Marshal cannot fail on this shape.
		return "{}"
	}
	return string(b)
}

// SHA256Hex is the lowercase hex sha256 of s — the DocSHA256 and PromptSHA256 form.
func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
