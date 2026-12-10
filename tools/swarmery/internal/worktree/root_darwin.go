//go:build darwin

package worktree

// DefaultRoot on darwin is suffixed with ".noindex" — the one directory-name
// pattern the spike (see phase-6-spotlight-worktrees.md Completion Report)
// proved actually stops mdworker_shared from indexing a tree on this macOS: a
// `.metadata_never_index` marker file in the directory had no effect, while a
// ".noindex"-suffixed directory name was never indexed. Six concurrent
// mdworker_shared processes were observed scanning worktrees on 2026-12-09;
// every new worktree lives under a tree mdworker skips entirely.
const DefaultRoot = ".swarmery/worktrees.noindex"
