package pluginreq_test

// Core's own shipped declaration, read through the DAEMON's reader rather than
// re-parsed by a test fixture.
//
// It exists because `core` is the first pack whose requirements.json is read by
// a path nobody had exercised: every earlier declaration belonged to an opt-in
// domain pack, and `core` is enabled in every consumer, so a malformed or
// unreadable file here would put a "needs-config" question on every project's
// plugins list at once. scripts/check-plugin-requirements.sh already pins the
// fragment against the overlay schema; this pins that the daemon can read it.

import (
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/pluginreq"
)

// repoPackDir is a pack directory in this repository, as packDir would build it.
func repoPackDir(pack string) string {
	return filepath.Join("..", "..", "..", "..", "plugins", pack)
}

func TestCoreShippedRequirementsAreReadable(t *testing.T) {
	reqs, reason := pluginreq.Read(repoPackDir("core"))
	if reason != "" {
		t.Fatalf("plugins/core/requirements.json is not readable by the daemon: %s", reason)
	}
	if len(reqs) == 0 {
		t.Fatal("plugins/core/requirements.json declares nothing")
	}
	var tdd *pluginreq.Requirement
	for i := range reqs {
		if reqs[i].Key == "tdd" {
			tdd = &reqs[i]
		}
	}
	if tdd == nil {
		t.Fatalf("core declares %d key(s), none of them tdd", len(reqs))
	}
	if tdd.Title == "" || tdd.Why == "" || len(tdd.Schema) == 0 {
		t.Fatalf("the tdd requirement is incomplete: %+v", *tdd)
	}
	// `suites` is the one field the check cannot work without, and it is the
	// declaration's reason for existing — a form that does not ask for it would
	// leave every project's check reporting "nothing to prove".
	if missing := pluginreq.MissingPaths(nil, *tdd); len(missing) != 0 {
		// `suites` is deliberately NOT required: a project that declares no suites
		// is a valid, checked-nothing state (SC-7), so an empty tdd block must not
		// read as "needs-config" on every consumer's plugins list.
		t.Fatalf("core's tdd requirement reports %v as missing for an empty overlay — it must be satisfiable by declaring nothing", missing)
	}
}
