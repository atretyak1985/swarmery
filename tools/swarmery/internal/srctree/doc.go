// Package srctree is the read-only source browser behind
// GET /api/projects/{id}/source/{roots,tree,file}.
//
// It discovers a project's checkouts (Roots), confines every client-supplied
// relative path to one of them (Resolve), lists one directory level at a time
// (List), reads a single file with binary/size guards (ReadFile), and marks
// files whose content must never leave the daemon (SecretMatcher).
//
// Nothing here writes, and nothing here runs git beyond `worktree list` (via
// the caller's WorktreeLister) and one `check-ignore` batch per listed level.
// Change status (Entry.Status, Entry.HasChanges) is filled by a later layer.
package srctree
