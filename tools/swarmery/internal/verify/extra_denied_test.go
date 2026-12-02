package verify

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// A phase request's ExtraDenied (phaserun's Read rules for the phase doc's lent
// and workspace copies) reaches the run's deny list through VerifyPhase, after
// the daemon-API rules, on both the least-privilege and the fallback path.
func TestVerifyPhase_ExtraDeniedJoinsTheDenyList(t *testing.T) {
	extra := []string{"Read(./.swarmery/plan/phase-7.md)", "Read(//ws/plan/phase-7.md)"}
	for name, prompt := range map[string]string{"declared": phaseDocWithVerify, "fallback": "# phase\n\n- [x] a\n"} {
		t.Run(name, func(t *testing.T) {
			db := testDB(t)
			var spec RunSpec
			r := &stubRunner{outFn: func(s RunSpec) *Run { spec = s; return &Run{Output: "VERDICT: PASS"} }}
			s := newTestService(t, db, r, stubTrees{hash: "tree-xd-" + name})
			// The stamp targets an epic_phases row this DB does not carry; the
			// spawn happens before it, and the spawn is what is asserted.
			_ = s.VerifyPhase(context.Background(), runcore.PhaseVerifyRequest{
				PhaseID: 7, Mode: "normal", WorktreePath: "/wt/p/phase-7", ProjectPath: "/repo/p",
				Title: "phase", Prompt: prompt, ExtraDenied: extra,
			})
			if spec.SessionUUID == "" {
				t.Fatal("the verifier was never spawned")
			}
			want := append(DaemonDenyPatterns(0), extra...)
			if !reflect.DeepEqual(spec.DisallowedTools, want) {
				t.Errorf("DisallowedTools = %q, want the daemon-API rules then %q", spec.DisallowedTools, extra)
			}
			argv := strings.Join(ToolDenyArgs(spec.DisallowedTools), " ")
			for _, rule := range extra {
				if !strings.Contains(argv, rule) {
					t.Errorf("--disallowedTools argv %q lacks %q", argv, rule)
				}
			}
		})
	}
}

// A target without ExtraDenied (every board card) keeps exactly the daemon-API list.
func TestVerifyTarget_NoExtraDeniedKeepsTheList(t *testing.T) {
	db := testDB(t)
	var spec RunSpec
	r := &stubRunner{outFn: func(s RunSpec) *Run { spec = s; return &Run{Output: "VERDICT: PASS"} }}
	s := newTestService(t, db, r, stubTrees{hash: "tree-xd-none"})
	if err := s.VerifyTarget(context.Background(), Target{
		Key: PhaseKey(8), WorktreePath: "/wt/p/phase-8", ProjectPath: "/repo/p",
		Title: "phase", Prompt: "# p\n", Strictness: StrictnessNormal,
		Stamp: func(Verdict, string) error { return nil },
	}); err != nil {
		t.Fatalf("VerifyTarget: %v", err)
	}
	if !reflect.DeepEqual(spec.DisallowedTools, DaemonDenyPatterns(0)) {
		t.Errorf("DisallowedTools = %q, want exactly the daemon-API rules", spec.DisallowedTools)
	}
}
