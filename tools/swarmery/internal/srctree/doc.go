// Package srctree is the read-only source browser behind
// GET /api/projects/{id}/source/{roots,tree,file,diff}.
//
// It discovers a project's checkouts (Roots), confines every client-supplied
// relative path to one of them (Resolve), lists one directory level at a time
// (List), reads a single file with binary/size guards (ReadFile), and marks
// files whose content must never leave the daemon (SecretMatcher). It reads
// each root's git change state (ComputeStatus, cached by StatusCache) and one
// file's patch (Diff), both against local refs only.
//
// Nothing here writes to a checkout. Every git call runs with optional locks
// off; the only one that reaches the network is RefreshBase's fetch, made on
// an explicit operator refresh and never on a poll.
package srctree
