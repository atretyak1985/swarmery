package poolcfg_test

// Guards the operator guide (docs/guides/guide-resource-pool.md) against drift
// from the key set: every key poolcfg accepts and every daemon env variable a
// key falls back to must appear in the guide in backticks, so a key added to
// keys.go without a line in the guide fails here and names what is missing.
// It reads the committed markdown by relative path — no `make copy-docs`
// snapshot needed — and checks text only: formulas and bounds are reviewed by
// reading keys.go, resolver.go and validate.go beside the guide.

import (
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
)

const resourcePoolGuide = "../../docs/guides/guide-resource-pool.md"

// unpooledSection is the heading of the guide section that must say how
// interactive sessions stand.
const unpooledSection = "## Sessions the pool does not govern"

func readGuide(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(resourcePoolGuide)
	if err != nil {
		t.Fatalf("read %s: %v", resourcePoolGuide, err)
	}
	return string(b)
}

func TestGuideNamesEveryKeyAndEnvVar(t *testing.T) {
	guide := readGuide(t)
	keys := poolcfg.Keys()
	if len(keys) == 0 {
		t.Fatal("poolcfg.Keys() is empty: nothing to check the guide against")
	}
	for _, k := range keys {
		if !strings.Contains(guide, "`"+k+"`") {
			t.Errorf("%s does not name the setting `%s` — add it to the ## Settings table", resourcePoolGuide, k)
		}
		env, err := poolcfg.EnvVar(k)
		if err != nil {
			t.Fatalf("EnvVar(%q): %v", k, err)
		}
		if env != "" && !strings.Contains(guide, "`"+env+"`") {
			t.Errorf("%s does not name the env variable `%s` (of %s) — add it to the ## Settings table", resourcePoolGuide, env, k)
		}
	}
}

func TestGuideSaysInteractiveSessionsAreNotGoverned(t *testing.T) {
	guide := readGuide(t)
	start := strings.Index(guide, "\n"+unpooledSection+"\n")
	if start < 0 {
		t.Fatalf("%s has no %q section", resourcePoolGuide, unpooledSection)
	}
	body := guide[start+len(unpooledSection)+1:]
	if end := strings.Index(body, "\n## "); end >= 0 {
		body = body[:end]
	}
	if !strings.Contains(strings.ToLower(body), "interactive") {
		t.Errorf("%s: the %q section must say how interactive sessions stand (never admitted, never limited)",
			resourcePoolGuide, unpooledSection)
	}
}
