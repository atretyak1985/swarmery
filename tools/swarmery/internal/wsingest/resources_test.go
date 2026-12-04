package wsingest

import (
	"strings"
	"testing"
)

// ParseResources is ParseEffort's twin, tested against the same traps: both
// spellings, the header-block bound (a row quoted inside the embedded agent
// prompt describes someone else's phase), and first-declaration-wins.
func TestParseResources(t *testing.T) {
	for _, tc := range []struct {
		name string
		md   string
		want string
	}{
		{"prose header", "# Phase 1\n\n**Resources:** workers=6 mem=16g\n", "workers=6 mem=16g"},
		{"table row", "# Phase 1\n\n| **Resources** | workers=6 mem=16g |\n", "workers=6 mem=16g"},
		{"table row with colon", "# Phase 1\n\n| **Resources:** | mem=2048m |\n", "mem=2048m"},
		{"case insensitive key", "# Phase 1\n\n**resources:** workers=2\n", "workers=2"},
		{"backtick decoration", "# Phase 1\n\n**Resources:** `workers=6`\n", "workers=6"},
		{"value kept verbatim, even when invalid", "# Phase 1\n\n**Resources:** cpus=4\n", "cpus=4"},
		{"no declaration", "# Phase 1\n\nJust prose.\n", ""},
		{
			name: "a row quoted in the agent prompt is ignored",
			md:   "# Phase 1\n**Effort:** high\n\n## Copy-paste Agent Prompt\n\n```\n**Resources:** workers=40\n```\n",
			want: "",
		},
		{
			name: "first declaration wins",
			md:   "# Phase 1\n\n**Resources:** workers=2\n| **Resources** | workers=9 |\n",
			want: "workers=2",
		},
		{
			name: "blank value is no opinion",
			md:   "# Phase 1\n\n**Resources:** ``\n",
			want: "",
		},
		{
			// Past docStatusHeaderLines (15) the header is over, even with no
			// `## ` heading in between.
			name: "the header bound",
			md:   "# Phase 1\n" + strings.Repeat("line\n", 15) + "**Resources:** workers=6\n",
			want: "",
		},
		{
			name: "inside the bound",
			md:   "# Phase 1\n" + strings.Repeat("line\n", 13) + "**Resources:** workers=6\n",
			want: "workers=6",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseResources(tc.md); got != tc.want {
				t.Errorf("ParseResources = %q, want %q", got, tc.want)
			}
		})
	}
}

func intp(n int) *int { return &n }

func TestParseResourcesValue(t *testing.T) {
	eq := func(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
	for _, tc := range []struct {
		raw     string
		workers *int
		memMB   *int
	}{
		{"workers=6", intp(6), nil},
		{"mem=16g", nil, intp(16384)},
		{"mem=2048m", nil, intp(2048)},
		{"mem=2048", nil, intp(2048)},
		{"mem=2G", nil, intp(2048)},
		{"workers=6 mem=16g", intp(6), intp(16384)},
		{"  mem=512m   workers=1 ", intp(1), intp(512)},
		{"WORKERS=3", intp(3), nil},
		{"workers=0", intp(0), nil}, // grammar only: the bound is phaserun's
		{"", nil, nil},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := ParseResourcesValue(tc.raw)
			if err != nil {
				t.Fatalf("ParseResourcesValue(%q): %v", tc.raw, err)
			}
			if !eq(got.Workers, tc.workers) || !eq(got.MemMB, tc.memMB) {
				t.Errorf("ParseResourcesValue(%q) = %+v, want workers %v mem %v", tc.raw, got, tc.workers, tc.memMB)
			}
		})
	}
	if r, _ := ParseResourcesValue(""); !r.Empty() {
		t.Error(`"" should parse as Empty (no opinion)`)
	}
}

func TestParseResourcesValue_Rejects(t *testing.T) {
	for _, tc := range []struct {
		name, raw, wantIn string
	}{
		{"unknown key", "cpus=4", "unknown key"},
		{"repeated workers", "workers=2 workers=3", "workers is given twice"},
		{"repeated mem", "mem=1g mem=2g", "mem is given twice"},
		{"missing =", "workers", "not key=value"},
		{"missing = among pairs", "workers=2 16g", "not key=value"},
		{"workers not a number", "workers=many", "not a whole number"},
		{"workers fractional", "workers=1.5", "not a whole number"},
		{"workers empty", "workers=", "not a whole number"},
		{"mem not a number", "mem=lots", "unknown unit"},
		{"mem unit t", "mem=1t", "unknown unit"},
		{"mem unit kb", "mem=1024kb", "unknown unit"},
		{"mem unit only", "mem=g", "not a number"},
		{"mem empty", "mem=", "not a number"},
		{"negative workers", "workers=-1", "negative"},
		{"negative mem", "mem=-2g", "negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseResourcesValue(tc.raw)
			if err == nil {
				t.Fatalf("ParseResourcesValue(%q) = %+v, want an error", tc.raw, got)
			}
			if !strings.Contains(err.Error(), tc.wantIn) {
				t.Errorf("ParseResourcesValue(%q) error %q, want it to mention %q", tc.raw, err, tc.wantIn)
			}
		})
	}
}
