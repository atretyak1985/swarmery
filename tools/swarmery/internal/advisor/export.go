package advisor

// NormAgent is the exported agent-name fold (normAgent): "core:tech-lead"
// and "tech-lead" collapse to the same lowercase registry key.
func NormAgent(t string) string { return normAgent(t) }
