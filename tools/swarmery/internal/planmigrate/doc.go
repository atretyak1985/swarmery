// Package planmigrate moves a project's plans and service data out of the old
// private workspace (<root>/<slug>/workspace/…) into the project itself, the
// one-time step behind `swarmery migrate-plans --dry-run|--apply`.
//
// What goes where, per namespace whose project it can name:
//
//   - a task dir with plan/README.md (working/ or archive/) is a plan: the files
//     of plan/ (its .backups/ left behind) land flat in the project's
//     specs/NNN-slug/, numbered by start date from planhome.NextNumber; the rest
//     of the task dir goes to <project>/.swarmery/workspace/attic/<old id>/;
//   - a card-* task dir is a card: the whole dir, same relative path, under
//     <project>/.swarmery/workspace/ — its id does not change;
//   - everything else under the namespace's workspace/ (sessions, logs,
//     metrics, wiki, the frozen plans/ and specs/) is service data: same
//     relative path, under <project>/.swarmery/workspace/.
//
// Plan reads only — files and the database — so a dry run is always safe.
// Apply moves one entry at a time: copy into a temp dir beside the target,
// rename it into place, then one database transaction that renames the task
// in place (its phases, runs and decisions keep their task id), rewrites every
// column holding a path under the old dir, and records the old id in
// task_aliases; the old dir then gets a .migrated marker naming the new id. A
// failure at any step removes what that entry created and leaves it unmoved.
// The old workspace is never changed beyond those markers and never deleted.
package planmigrate
