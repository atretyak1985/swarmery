// Package planhome answers where a project keeps its plans: the specs/ dir of
// the git repository that holds them, and how a plan dir inside it is named
// and headed.
//
// A plan lives at <RepoRoot>/specs/NNN-slug/ and its id IS the dir name. The
// plan's first file, README.md, carries the start date and the archive flag on
// a header row right under the H1:
//
//	**Started:** 2026-12-16 · **Status:** active
//
// so archiving a plan rewrites one line and never moves its folder.
//
// For a single-repo project the project root is that repository. A multi-repo
// project — an umbrella dir holding several checkouts and no .git of its own —
// names the one that holds specs/ with the plansRepo setting of its
// .claude/project.json, a path relative to the project root.
//
// The package reads the filesystem and nothing else: no DB, no git subprocess.
package planhome
