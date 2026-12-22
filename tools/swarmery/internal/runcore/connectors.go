package runcore

import "os"

const connectorsEnv = "ENABLE_CLAUDEAI_MCP_SERVERS"

// NoConnectorsEnv is the ExtraEnv entry that keeps the account's claude.ai
// connectors (mail, chat, documents) out of a run that has no use for them. They
// belong to the account, so narrowing the setting sources does not switch them off; their
// tool lists cost each run about 10k tokens and let it reach services outside
// the repository (measured 2026-12-22, issue #794). An operator who sets the
// variable for the daemon keeps their own choice.
func NoConnectorsEnv() []string {
	if _, set := os.LookupEnv(connectorsEnv); set {
		return nil
	}
	return []string{connectorsEnv + "=false"}
}
