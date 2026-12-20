// Package planstate answers where a plan kept in a project's specs/ stands
// with the code host, and moves it between the three places it can be read
// from.
//
// A plan is in one of three states (SC-17):
//
//   - local   — only on this computer: the planning wizard's draft in the
//     operator's checkout, or a dir git ignores (an ignored plan is always
//     local and never sent anywhere);
//   - pr-open — sent for review: its plan/<id> branch is on the host (one
//     commit on top of the default branch holding specs/<id>/) and the
//     default branch does not have it yet;
//   - merged  — its specs/<id>/README.md is in the host's default branch.
//
// The state is read from the host's refs as the daemon last fetched them and
// from the plan_prs rows the daemon wrote (migration 0155) — never from the
// branch the operator's checkout happens to have checked out. A repository
// without an origin has no host to ask, so every plan in it is local.
//
// Where a plan is read from follows its state (Info.Dir): the checkout's
// specs/<id> while local, the working copy of its plan branch while its PR is
// open (<data>/mirrors/<hash>-plan-<id>), and the mirror once merged — a
// detached worktree of origin/<default> in the daemon's data dir
// (<data>/mirrors/<hash>), which switching branches or dirtying files in the
// operator's checkout does not touch.
//
// OpenPlanPR sends a local plan for review; Renumber moves a plan whose number
// the default branch took meanwhile to the next free one (SC-18), keeping the
// old id as a task alias (internal/taskmove); Poller follows open plan PRs to
// merged or closed. WriteTarget picks where the daemon writes a plan's file,
// and the record (record.go) carries a merged plan's edits to the default
// branch through one PR. Everything here sits behind SWARMERY_PLAN_BRANCH_MODE
// (BranchMode) at its callers, on by default.
package planstate
