//go:build !darwin

package worktree

// DefaultRoot off-darwin is unchanged: Spotlight's mdworker_shared is a macOS
// indexing service, so there is nothing to exclude anywhere else (see
// phase-6-spotlight-worktrees.md).
const DefaultRoot = LegacyDefaultRoot
