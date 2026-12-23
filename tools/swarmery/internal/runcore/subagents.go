package runcore

import "os"

const subagentModelEnv = "CLAUDE_CODE_SUBAGENT_MODEL"

// SubagentModel is what a run's subagents run on when nothing names a model for
// them. An agent definition with a `model:` of its own and a model the caller
// names both win over it, so in practice it is the built-in general-purpose
// agent, which otherwise inherits the run's Opus.
const SubagentModel = "claude-sonnet-5-6"

// unattendedOff are the parts of Claude Code that an unattended run has no use for
// and pays for on every turn: the skills that ship with it (a project's and a
// plugin's own skills stay), pages published to claude.ai, and session-scoped
// schedules, which die with the process, and scripted multi-agent workflows.
var unattendedOff = [...]string{
	"CLAUDE_CODE_DISABLE_BUNDLED_SKILLS",
	"CLAUDE_CODE_DISABLE_ARTIFACT",
	"CLAUDE_CODE_DISABLE_CRON",
	"CLAUDE_CODE_DISABLE_WORKFLOWS",
}

// AgentRunEnv is the ExtraEnv of a run that does real work (a phase, a plan): no
// claude.ai connectors, nothing from unattendedOff, and SubagentModel for the
// subagents it starts. An operator who sets a variable for the daemon keeps their
// own choice.
func AgentRunEnv() []string {
	env := NoConnectorsEnv()
	add := func(name, value string) {
		if _, set := os.LookupEnv(name); !set {
			env = append(env, name+"="+value)
		}
	}
	for _, name := range unattendedOff {
		add(name, "1")
	}
	add(subagentModelEnv, SubagentModel)
	return env
}
