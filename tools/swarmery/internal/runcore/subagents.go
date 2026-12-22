package runcore

import "os"

const subagentModelEnv = "CLAUDE_CODE_SUBAGENT_MODEL"

// SubagentModel is what a run's subagents run on when nothing names a model for
// them. An agent definition with a `model:` of its own and a model the caller
// names both win over it, so in practice it is the built-in general-purpose
// agent, which otherwise inherits the run's Opus.
const SubagentModel = "claude-sonnet-5-6"

// AgentRunEnv is the ExtraEnv of a run that does real work (a phase, a plan): no
// claude.ai connectors, and SubagentModel for the subagents it starts. An
// operator who sets the variable for the daemon keeps their own choice.
func AgentRunEnv() []string {
	env := NoConnectorsEnv()
	if _, set := os.LookupEnv(subagentModelEnv); !set {
		env = append(env, subagentModelEnv+"="+SubagentModel)
	}
	return env
}
