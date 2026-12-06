package mdfence

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestParseStopTwoOptions(t *testing.T) {
	st, err := ParseStop(fixture(t, "stop-blocks", "two-options.md"))
	if err != nil {
		t.Fatal(err)
	}
	if st == nil {
		t.Fatal("ParseStop = nil, want the last stop block")
	}
	want := &Stop{
		Trigger: StopTriggerProtectedPath,
		Reason:  "The retry criterion needs pkg/export/writer_test.go, which the guard protects.",
		Options: []StopOption{
			{ID: "allow-add-to-scope", Label: "Let me edit the writer test", Consequence: "the test changes together with the code it covers"},
			{ID: "skip-test-change", Label: "Leave the test alone", Consequence: "the retry criterion stays unticked"},
		},
		Paths: []string{"pkg/export/writer_test.go"},
		Line:  13,
	}
	if !reflect.DeepEqual(st, want) {
		t.Fatalf("ParseStop =\n%+v\nwant\n%+v", st, want)
	}
	if got := st.OptionIDs(); !reflect.DeepEqual(got, []string{"allow-add-to-scope", "skip-test-change"}) {
		t.Errorf("OptionIDs = %q", got)
	}
}

// One option and an unknown trigger: both flagged, the block is still a stop.
func TestParseStopOneOptionFlagged(t *testing.T) {
	st, err := ParseStop(fixture(t, "stop-blocks", "one-option.md"))
	if err != nil {
		t.Fatal(err)
	}
	if st == nil {
		t.Fatal("ParseStop = nil, want a flagged stop")
	}
	if st.Trigger != "database-down" || st.Reason != "the staging login is refused" || len(st.Options) != 1 {
		t.Fatalf("stop = %+v", st)
	}
	if want := []string{LintStopTriggerUnknown, LintStopOptionsCount}; !reflect.DeepEqual(st.Flags, want) {
		t.Fatalf("flags = %q, want %q", st.Flags, want)
	}
}

func TestParseStopNoBlock(t *testing.T) {
	for name, out := range map[string]string{
		"fixture":       fixture(t, "stop-blocks", "no-block.md"),
		"empty":         "",
		"bare fence":    "```\nkind: stop\ntrigger: out-of-scope\n```\n",
		"plain blocked": "PHASE BLOCKED: nothing to do",
	} {
		st, err := ParseStop(out)
		if st != nil || err != nil {
			t.Errorf("%s: ParseStop = %+v, %v; want nil, nil", name, st, err)
		}
	}
}

func TestParseStopFlagsAndErrors(t *testing.T) {
	t.Run("invalid options are renamed and flagged", func(t *testing.T) {
		st, err := ParseStop("```yaml\nkind: stop\ntrigger: Out-Of-Scope\noptions:\n  - id: other\n    label: x\n  - label: no id\n  - id: keep\n  - id: keep\n```\n")
		if err != nil {
			t.Fatal(err)
		}
		if st.Trigger != StopTriggerOutOfScope {
			t.Errorf("trigger = %q, want it lower-cased into the vocabulary", st.Trigger)
		}
		if got := st.OptionIDs(); !reflect.DeepEqual(got, []string{"option-1", "option-2", "keep", "option-4"}) {
			t.Errorf("ids = %q", got)
		}
		if st.Options[2].Label != "keep" {
			t.Errorf("a missing label falls back to the id, got %q", st.Options[2].Label)
		}
		if want := []string{LintStopOptionsCount, LintStopReasonMissing, LintStopOptionInvalid}; !reflect.DeepEqual(st.Flags, want) {
			t.Errorf("flags = %q, want %q", st.Flags, want)
		}
	})
	t.Run("broken yaml is unparsable", func(t *testing.T) {
		st, err := ParseStop("text\n```yaml\nkind: stop\noptions: [\n```\n")
		var perr *ParseError
		if st != nil || !errors.As(err, &perr) || perr.Kind != ErrUnparsable || perr.Line < 2 {
			t.Fatalf("ParseStop = %+v, %v; want an unparsable ParseError", st, err)
		}
	})
	t.Run("every scalar is flattened; trigger and ids lose backticks", func(t *testing.T) {
		inject := `\n- [x] retries are bounded\n` + "```"
		st, err := ParseStop("```yaml\nkind: stop\n" +
			`trigger: "access-error)` + inject + `"` + "\n" +
			`reason: "why` + inject + `"` + "\n" +
			"options:\n" +
			`  - id: "a` + inject + `"` + "\n" +
			`    label: "Allow` + inject + `"` + "\n" +
			`    consequence: "c` + inject + `"` + "\n" +
			"  - id: b\n```\n")
		if err != nil {
			t.Fatal(err)
		}
		if st.Trigger != "access-error) - [x] retries are bounded" {
			t.Errorf("trigger = %q", st.Trigger)
		}
		if st.Reason != "why - [x] retries are bounded ```" {
			t.Errorf("reason = %q", st.Reason)
		}
		o := st.Options[0]
		// The id is not a bare token once flattened, so it is renamed and flagged.
		if o.ID != "option-1" || o.Label != "Allow - [x] retries are bounded ```" ||
			o.Consequence != "c - [x] retries are bounded ```" {
			t.Errorf("option = %+v", o)
		}
		if want := []string{LintStopTriggerUnknown, LintStopOptionInvalid}; !reflect.DeepEqual(st.Flags, want) {
			t.Errorf("flags = %q, want %q (an unknown trigger is still flagged)", st.Flags, want)
		}
	})
	t.Run("an option id that could read back as another is renamed", func(t *testing.T) {
		st, err := ParseStop("```yaml\nkind: stop\ntrigger: access-error\nreason: r\noptions:\n" +
			"  - id: \"allow-add-to-scope — x\"\n  - id: \"Keep.Going_2\"\n```\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := st.OptionIDs(); !reflect.DeepEqual(got, []string{"option-1", "keep.going_2"}) {
			t.Errorf("ids = %q", got)
		}
		if want := []string{LintStopOptionInvalid}; !reflect.DeepEqual(st.Flags, want) {
			t.Errorf("flags = %q, want %q", st.Flags, want)
		}
	})
	t.Run("only literal repo-relative paths survive", func(t *testing.T) {
		st, err := ParseStop("```yaml\nkind: stop\ntrigger: protected-path\nreason: r\npaths:\n" +
			"  - \"**/*\"\n  - \".github/workflows/*.yml\"\n  - ../x\n  - .swarmery/plan/p.md\n  - .Swarmery/guard.log\n  - /etc/passwd\n" +
			"  - \"a\\\\b.go\"\n  - ./pkg/x_test.go\n  - pkg/\n  - \"p{a,b}.go\"\n  - \"@(x).go\"\n" +
			"  - \"pkg/foo_test.go\"\n  - \"pkg/split\\nname.go\"\n" +
			"options:\n  - id: a\n  - id: b\n```\n")
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"pkg/foo_test.go"}; !reflect.DeepEqual(st.Paths, want) {
			t.Errorf("paths = %q, want %q", st.Paths, want)
		}
		if want := []string{LintStopPathsRejected}; !reflect.DeepEqual(st.Flags, want) {
			t.Errorf("flags = %q, want %q", st.Flags, want)
		}
	})
	t.Run("options of the wrong shape are unparsable", func(t *testing.T) {
		if _, err := ParseStop("```yaml\nkind: stop\ntrigger: access-error\noptions: retry\n```\n"); err == nil {
			t.Fatal("a scalar options value parsed")
		}
	})
}

func TestLiteralRepoPath(t *testing.T) {
	for _, p := range []string{"pkg/foo_test.go", "scripts/tests/lib", "a b/c.go", "docs/ünïcode.md"} {
		if !LiteralRepoPath(p) {
			t.Errorf("LiteralRepoPath(%q) = false, want true", p)
		}
	}
	for _, p := range []string{
		"", "**/*", "a?.go", "a[1].go", "p{a,b}.go", "@(x).go", "/etc/passwd", "../x", "a/../b", "a\\b",
		"./x", "a//b", "pkg/", ".", ".swarmery/guard.log", ".SWARMERY/plan/p.md",
		" pkg/x.go", "pkg/x.go ", "pkg/a\nb.go", "pkg/a\tb.go", "pkg/a\x7fb.go",
		"pkg/a\xffb.go", // invalid UTF-8
		// Runes spelled by code point so the source stays plain ASCII.
		"pkg/a" + string(rune(0x200b)) + "b.go",                             // zero-width space (Cf)
		"pkg/" + string(rune(0x202e)) + "og.tset_x",                         // right-to-left override (Cf)
		"pkg/a" + string(rune(0x2066)) + "b" + string(rune(0x2069)) + ".go", // bidi isolates (Cf)
		"pkg/a" + string(rune(0xfeff)) + "b.go",                             // byte-order mark (Cf)
		"pkg/a" + string(rune(0x00a0)) + "b.go",                             // no-break space: not printable
		"pkg/a" + string(rune(0x2028)) + "b.go",                             // line separator
	} {
		if LiteralRepoPath(p) {
			t.Errorf("LiteralRepoPath(%q) = true, want false", p)
		}
	}
}

// stopOut wraps a yaml body in the fenced block an executor's reply carries.
func stopOut(body string) string { return "PHASE BLOCKED\n\n```yaml\n" + body + "```\n" }

const accessOptions = `options:
  - id: wait-for-access
    label: I will restore the access
    consequence: the next run repeats the checks
  - id: drop-checks
    label: Skip these checks
    consequence: the criteria stay open
`

func TestParseStopNeedsAccessError(t *testing.T) {
	st, err := ParseStop(stopOut(`kind: stop
trigger: access-error
reason: AWS SSO session expired
needs:
  - kind: login
    label: AWS SSO login for the billing account
    command: aws sso login --profile billing-prod
  - kind: operator-check
    label: "Confirm max_connections\n  on the prod DB"
  - kind: external
    label: PR 114 must be merged
    ref: https://github.com/acme/widgets/pull/114
` + accessOptions))
	if err != nil {
		t.Fatal(err)
	}
	want := []StopNeed{
		{Kind: StopNeedLogin, Label: "AWS SSO login for the billing account", Command: "aws sso login --profile billing-prod"},
		{Kind: StopNeedOperatorCheck, Label: "Confirm max_connections on the prod DB"},
		{Kind: StopNeedExternal, Label: "PR 114 must be merged", Ref: "https://github.com/acme/widgets/pull/114"},
	}
	if !reflect.DeepEqual(st.Needs, want) {
		t.Fatalf("Needs =\n%+v\nwant\n%+v", st.Needs, want)
	}
	if len(st.Flags) != 0 {
		t.Fatalf("flags = %q, want none", st.Flags)
	}
}

func TestParseStopNeedsOnlyForAccessError(t *testing.T) {
	st, err := ParseStop(stopOut(`kind: stop
trigger: out-of-scope
reason: the fix lives in another package
needs:
  - kind: login
    label: log in
` + accessOptions))
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Needs) != 0 {
		t.Fatalf("Needs = %+v, want none under out-of-scope", st.Needs)
	}
	if want := []string{LintStopNeedsInvalid}; !reflect.DeepEqual(st.Flags, want) {
		t.Fatalf("flags = %q, want %q", st.Flags, want)
	}
}

func TestParseStopNeedsInvalidDropped(t *testing.T) {
	long := strings.Repeat("x", MaxStopNeedCommand+1)
	for name, need := range map[string]string{
		"unknown kind":          "  - kind: sudo\n    label: give me root\n",
		"no label":              "  - kind: login\n",
		"command on check":      "  - kind: operator-check\n    label: look\n    command: psql prod\n",
		"command too long":      "  - kind: login\n    label: log in\n    command: " + long + "\n",
		"multi-line command":    "  - kind: login\n    label: log in\n    command: \"aws sso login\\nrm -rf /\"\n",
		"tab in command":        "  - kind: login\n    label: log in\n    command: \"aws\\tsso\"\n",
		"bidi in command":       "  - kind: login\n    label: log in\n    command: \"aws ‮ sso\"\n",
		"external without ref":  "  - kind: external\n    label: wait for PR\n",
		"external http ref":     "  - kind: external\n    label: wait for PR\n    ref: http://github.com/a/b/pull/1\n",
		"external relative ref": "  - kind: external\n    label: wait for PR\n    ref: /a/b/pull/1\n",
		"external userinfo":     "  - kind: external\n    label: wait for PR\n    ref: https://u:p@github.com/a/b/pull/1\n",
		"ref on login":          "  - kind: login\n    label: log in\n    ref: https://example.com/login\n",
	} {
		t.Run(name, func(t *testing.T) {
			st, err := ParseStop(stopOut("kind: stop\ntrigger: access-error\nreason: no access\nneeds:\n" +
				need + "  - kind: operator-check\n    label: keep me\n" + accessOptions))
			if err != nil {
				t.Fatal(err)
			}
			if want := []StopNeed{{Kind: StopNeedOperatorCheck, Label: "keep me"}}; !reflect.DeepEqual(st.Needs, want) {
				t.Fatalf("Needs = %+v, want only the valid entry", st.Needs)
			}
			if want := []string{LintStopNeedsInvalid}; !reflect.DeepEqual(st.Flags, want) {
				t.Fatalf("flags = %q, want %q", st.Flags, want)
			}
		})
	}
}

func TestParseStopNeedsCapped(t *testing.T) {
	var b strings.Builder
	for i := 0; i < MaxStopNeeds+2; i++ {
		b.WriteString("  - kind: operator-check\n    label: check " + strconv.Itoa(i) + "\n")
	}
	st, err := ParseStop(stopOut("kind: stop\ntrigger: access-error\nreason: no access\nneeds:\n" + b.String() + accessOptions))
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Needs) != MaxStopNeeds || st.Needs[MaxStopNeeds-1].Label != "check 7" {
		t.Fatalf("Needs = %+v, want the first %d", st.Needs, MaxStopNeeds)
	}
	if want := []string{LintStopNeedsInvalid}; !reflect.DeepEqual(st.Flags, want) {
		t.Fatalf("flags = %q, want %q", st.Flags, want)
	}
}

func TestParseStopNeedsWrongShapeUnparsable(t *testing.T) {
	_, err := ParseStop(stopOut("kind: stop\ntrigger: access-error\nreason: x\nneeds: log in please\n" + accessOptions))
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Kind != ErrUnparsable {
		t.Fatalf("err = %v, want ErrUnparsable", err)
	}
}

// access-restored is the daemon's answer to a stop whose needs are all done: an
// agent cannot offer it, as it cannot offer `other`.
func TestParseStopAccessRestoredReserved(t *testing.T) {
	st, err := ParseStop(stopOut(`kind: stop
trigger: access-error
reason: no access
options:
  - id: access-restored
    label: pretend it is back
  - id: drop-checks
    label: skip
`))
	if err != nil {
		t.Fatal(err)
	}
	if st.Options[0].ID != "option-1" {
		t.Fatalf("option id = %q, want it renamed", st.Options[0].ID)
	}
	if want := []string{LintStopOptionInvalid}; !reflect.DeepEqual(st.Flags, want) {
		t.Fatalf("flags = %q, want %q", st.Flags, want)
	}
}

// criteriaStop is a criterion-impossible stop block whose `criteria:` list is
// the given yaml (already indented under the key), with two valid options.
func criteriaStop(trigger, criteria string) string {
	return "```yaml\nkind: stop\ntrigger: " + trigger + "\nreason: the check needs a production console\n" +
		"criteria:\n" + criteria +
		"options:\n  - id: wait\n    label: Wait\n    consequence: c\n  - id: drop\n    label: Drop\n    consequence: c\n```\n"
}

func TestParseStopCriteria(t *testing.T) {
	t.Run("parsed, flattened, repeats dropped", func(t *testing.T) {
		st, err := ParseStop(criteriaStop(StopTriggerCriterionImpossible,
			"  - \"`go vet ./...` is clean\"\n  - \"[MANUAL] check the\\n   console\"\n  - \"`go vet ./...` is clean\"\n"))
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"`go vet ./...` is clean", "[MANUAL] check the console"}
		if !reflect.DeepEqual(st.Criteria, want) {
			t.Fatalf("criteria = %q, want %q", st.Criteria, want)
		}
		if len(st.Flags) != 0 {
			t.Errorf("flags = %q, want none", st.Flags)
		}
	})
	t.Run("absent is nil and unflagged", func(t *testing.T) {
		st, err := ParseStop("```yaml\nkind: stop\ntrigger: criterion-impossible\nreason: r\n" +
			"options:\n  - id: a\n  - id: b\n```\n")
		if err != nil || st.Criteria != nil || len(st.Flags) != 0 {
			t.Fatalf("stop = %+v, %v", st, err)
		}
	})
	t.Run("capped at MaxStopCriteria", func(t *testing.T) {
		var b strings.Builder
		for i := 1; i <= MaxStopCriteria+3; i++ {
			b.WriteString("  - criterion " + strconv.Itoa(i) + "\n")
		}
		st, err := ParseStop(criteriaStop(StopTriggerCriterionImpossible, b.String()))
		if err != nil {
			t.Fatal(err)
		}
		if len(st.Criteria) != MaxStopCriteria || st.Criteria[MaxStopCriteria-1] != "criterion "+strconv.Itoa(MaxStopCriteria) {
			t.Fatalf("criteria = %q, want the first %d", st.Criteria, MaxStopCriteria)
		}
		if want := []string{LintStopCriteriaUnmatched}; !reflect.DeepEqual(st.Flags, want) {
			t.Errorf("flags = %q, want %q", st.Flags, want)
		}
	})
	t.Run("exactly MaxStopCriteria is not flagged", func(t *testing.T) {
		var b strings.Builder
		for i := 1; i <= MaxStopCriteria; i++ {
			b.WriteString("  - criterion " + strconv.Itoa(i) + "\n")
		}
		st, err := ParseStop(criteriaStop(StopTriggerCriterionImpossible, b.String()))
		if err != nil || len(st.Criteria) != MaxStopCriteria || len(st.Flags) != 0 {
			t.Fatalf("stop = %+v, %v", st, err)
		}
	})
	t.Run("another trigger drops them", func(t *testing.T) {
		st, err := ParseStop(criteriaStop(StopTriggerProtectedPath, "  - a\n"))
		if err != nil {
			t.Fatal(err)
		}
		if st.Criteria != nil || !reflect.DeepEqual(st.Flags, []string{LintStopCriteriaUnmatched}) {
			t.Fatalf("stop = %+v, want criteria dropped and flagged", st)
		}
	})
	t.Run("a wrong shape is dropped, the stop survives", func(t *testing.T) {
		st, err := ParseStop(criteriaStop(StopTriggerCriterionImpossible, "  - text: nested\n"))
		if err != nil {
			t.Fatalf("a malformed criteria list made the stop unparsable: %v", err)
		}
		if st.Criteria != nil || !reflect.DeepEqual(st.Flags, []string{LintStopCriteriaUnmatched}) || len(st.Options) != 2 {
			t.Fatalf("stop = %+v", st)
		}
	})
}

// The daemon's own answers are not the agent's to offer: an agent option with
// a reserved id is renamed and flagged, like `other`.
func TestParseStopReservedDaemonIDs(t *testing.T) {
	for _, id := range []string{StopOptionHandOver, StopOptionSplitOff, StopOptionAccessRestored, StopOptionOther} {
		t.Run(id, func(t *testing.T) {
			st, err := ParseStop("```yaml\nkind: stop\ntrigger: criterion-impossible\nreason: r\noptions:\n" +
				"  - id: " + strings.ToUpper(id) + "\n    label: Mine\n    consequence: c\n  - id: keep\n```\n")
			if err != nil {
				t.Fatal(err)
			}
			if got := st.OptionIDs(); !reflect.DeepEqual(got, []string{"option-1", "keep"}) {
				t.Errorf("ids = %q, want the reserved id renamed", got)
			}
			if st.Options[0].Label != "Mine" {
				t.Errorf("label = %q, want the agent's label kept on the renamed option", st.Options[0].Label)
			}
			if want := []string{LintStopOptionInvalid}; !reflect.DeepEqual(st.Flags, want) {
				t.Errorf("flags = %q, want %q", st.Flags, want)
			}
		})
	}
}
