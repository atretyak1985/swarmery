package phaserun

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
)

// ErrSandboxInvalid: the project asks for sandboxed phase runs in a way that
// cannot be read (409). The run does not start: running without the sandbox
// would be the one outcome the project ruled out.
var ErrSandboxInvalid = errors.New("the project's sandbox block is invalid")

// sandboxFor reads the `sandbox` block of the first project.json that has one;
// nil when none does or it is off. The files are the primary checkout's, not the
// run worktree's, so a phase cannot loosen its own sandbox.
func sandboxFor(paths []string) (*runsettings.Sandbox, error) {
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		sb, found, err := runsettings.SandboxFrom(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrSandboxInvalid, p, err)
		}
		if !found {
			continue
		}
		if !sb.Enabled {
			return nil, nil
		}
		return &sb, nil
	}
	return nil, nil
}

// sandboxNote tells the executor where the walls are, so that a refused write or
// connection is read as a limit and not as a bug to work around.
func sandboxNote(sb *runsettings.Sandbox) string {
	if sb == nil {
		return ""
	}
	hosts := "no host"
	if len(sb.AllowedDomains) > 0 {
		hosts = "only " + strings.Join(sb.AllowedDomains, ", ")
	}
	return "\n\n## Sandbox\n\n" +
		"This run is sandboxed by the operating system. Shell commands and file edits can write only inside this worktree, " +
		"the temp folder and the project's caches, and commands can reach " + hosts + " on the network. " +
		"\"Operation not permitted\", \"Read-only file system\" or a refused connection outside that is the sandbox: " +
		"do not look for a way around it. If a step cannot be done inside it, stop as blocked and name the path or host it needs.\n"
}
