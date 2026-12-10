package docsfs

// Guards the in-app links the dashboard points at /docs/<slug>: each target
// must be a file the Makefile's `copy-docs` recipe snapshots into content/,
// or /api/docs/<slug> answers 404 "doc not found" (internal/api/docs.go
// getDoc) and the link lands on an empty page.
//
// It reads the COMMITTED Makefile, not the gitignored content/ snapshot, so it
// runs in a fresh clone and in CI without `make copy-docs`.

import (
	"os"
	"strings"
	"testing"
)

// linkedDocs maps a /docs/<slug> link the web app renders to the repo file
// that must be served under that slug, and to the component that links it.
var linkedDocs = []struct {
	file string
	from string
}{
	// Settings → This machine → "Project and phase settings" catalogue: the
	// phase rows link to the plan-format header rows documented here.
	{file: "docs/settings.md", from: "web/src/components/settings/DaemonSettings.tsx (PLAN_FORMAT_HREF)"},
}

// copyDocsRecipe returns the recipe lines of the Makefile's copy-docs target.
func copyDocsRecipe(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	var b strings.Builder
	in := false
	for line := range strings.SplitSeq(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "copy-docs:"):
			in = true
		case in && strings.HasPrefix(line, "\t"):
			b.WriteString(line)
			b.WriteByte('\n')
		case in:
			return b.String()
		}
	}
	if !in {
		t.Fatal("Makefile has no copy-docs target")
	}
	return b.String()
}

func TestCopyDocsServesLinkedDocs(t *testing.T) {
	recipe := copyDocsRecipe(t)
	for _, d := range linkedDocs {
		if _, err := os.Stat("../../" + d.file); err != nil {
			t.Errorf("%s is linked from %s but does not exist: %v", d.file, d.from, err)
			continue
		}
		if !strings.Contains(recipe, " "+d.file+" ") {
			t.Errorf("%s is linked from %s but the Makefile copy-docs recipe does not snapshot it, so /api/docs answers 404", d.file, d.from)
		}
	}
}
