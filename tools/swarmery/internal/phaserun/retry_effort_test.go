package phaserun

import "testing"

func TestRetryEffort(t *testing.T) {
	cases := []struct{ floor, in, want string }{
		{"", "low", "high"}, {"", "medium", "high"}, {"", "high", "high"}, {"", "xhigh", "xhigh"},
		{"", "", ""}, {"off", "medium", "medium"}, {"xhigh", "high", "xhigh"},
	}
	for _, c := range cases {
		t.Setenv(retryEffortEnv, c.floor)
		if got := retryEffort(c.in); got != c.want {
			t.Errorf("floor %q: retryEffort(%q) = %q, want %q", c.floor, c.in, got, c.want)
		}
	}
}

func TestIsRetry(t *testing.T) {
	for state, want := range map[string]bool{"": false, "idle": false, "done": false, "failed": false, "blocked": false, "partial": true} {
		if got := isRetry(state, StartOptions{}); got != want {
			t.Errorf("isRetry(%q) = %v, want %v", state, got, want)
		}
	}
	for _, o := range []StartOptions{{ReviewFix: true}, {TDDFix: true}, {Returned: true}} {
		if !isRetry("done", o) {
			t.Errorf("isRetry(done, %+v) = false", o)
		}
	}
}

// The first attempt runs at the default; the run after a partial one thinks
// harder; the operator's own choice on the request is never raised.
func TestStartRaisesTheEffortOfARetry(t *testing.T) {
	s, r, _, _, p1, _ := stopService(t)
	r.runFn = func(spec RunSpec) (*Run, error) {
		seedTranscript(t, s.DB, spec.SessionUUID, "Part of the work is done.")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	for i, c := range []struct{ choice, want string }{{"", DefaultEffort}, {"", DefaultRetryEffort}, {"low", "low"}} {
		if _, err := s.StartWith(p1, StartOptions{Effort: c.choice}); err != nil {
			t.Fatalf("start %d: %v", i+1, err)
		}
		if got := r.lastSpec().Effort; got != c.want {
			t.Errorf("start %d: effort = %q, want %q", i+1, got, c.want)
		}
		if state, _, _, _ := phaseRow(t, s.DB, p1); state != "partial" {
			t.Fatalf("start %d ended %q, want partial (premise)", i+1, state)
		}
	}
}
