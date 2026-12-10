package mdfence

import (
	"reflect"
	"testing"
)

// implicit_decisions (proportional quality gates, phase 12): the behaviours the
// reviewer found the change fixing that the phase doc does not state. Not
// findings — they never touch the verdict.

func implicitDoc(body string) string {
	return "## Review\n\n```yaml\nkind: review\nround: 1\nverdict: PASS\nfindings: []\n" + body + "```\n"
}

func TestImplicitDecisionsParsed(t *testing.T) {
	doc := implicitDoc("implicit_decisions:\n" +
		"  - {what: \"an empty export returns 204\", file: src/export/handler.ts, line: 41}\n" +
		"  - what: retried uploads overwrite the earlier object\n    file: src/export/writer.ts\n    line: 97\n")
	rs, errs := ParseReviews(doc)
	if len(errs) != 0 || len(rs) != 1 {
		t.Fatalf("reviews = %+v, errors %+v; want one block", rs, errs)
	}
	want := []ImplicitDecision{
		{What: "an empty export returns 204", File: "src/export/handler.ts", Line: 41},
		{What: "retried uploads overwrite the earlier object", File: "src/export/writer.ts", Line: 97},
	}
	if !reflect.DeepEqual(rs[0].ImplicitDecisions, want) {
		t.Fatalf("ImplicitDecisions = %+v, want %+v", rs[0].ImplicitDecisions, want)
	}
	if rs[0].Verdict != ReviewPass {
		t.Errorf("verdict = %q, implicit decisions must not change it", rs[0].Verdict)
	}
}

// A malformed item is dropped, not an ErrUnparsable: a scalar, an item with no
// `what`, a line that is not a number. The well-formed one survives.
func TestImplicitDecisionsMalformedItemDropped(t *testing.T) {
	doc := implicitDoc("implicit_decisions:\n" +
		"  - just a sentence\n" +
		"  - {file: a.go, line: 3}\n" +
		"  - {what: \"bad line\", file: b.go, line: soon}\n" +
		"  - {what: \"defaults to 50 rows\", file: c.go, line: 12}\n")
	rs, errs := ParseReviews(doc)
	if len(errs) != 0 || len(rs) != 1 {
		t.Fatalf("reviews = %+v, errors %+v; want one block and no error", rs, errs)
	}
	want := []ImplicitDecision{{What: "defaults to 50 rows", File: "c.go", Line: 12}}
	if !reflect.DeepEqual(rs[0].ImplicitDecisions, want) {
		t.Fatalf("ImplicitDecisions = %+v, want %+v", rs[0].ImplicitDecisions, want)
	}

	// The key itself of the wrong shape: dropped as a whole, still no error.
	rs, errs = ParseReviews(implicitDoc("implicit_decisions: many\n"))
	if len(errs) != 0 || len(rs) != 1 || rs[0].ImplicitDecisions != nil {
		t.Fatalf("scalar key: reviews = %+v, errors %+v; want one block with nil decisions", rs, errs)
	}
}

func TestImplicitDecisionsAbsentIsNil(t *testing.T) {
	rs, errs := ParseReviews(implicitDoc(""))
	if len(errs) != 0 || len(rs) != 1 {
		t.Fatalf("reviews = %+v, errors %+v; want one block", rs, errs)
	}
	if rs[0].ImplicitDecisions != nil {
		t.Fatalf("ImplicitDecisions = %+v, want nil", rs[0].ImplicitDecisions)
	}
}
