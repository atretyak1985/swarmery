# Spec — a ready checkout for manual checks

## Problem

A `[MANUAL]` criterion often names a command. The dashboard shows it without saying which code it needs. The code may be only on the phase's run branch, or the operator's checkout may be behind. The command then fails for a reason that has nothing to do with the check.

## User stories

### US-1 (P1) — Run a manual check on the right code
**Independent test:** a phase with an unmerged run branch and one `[MANUAL]` command.
- Given the operator's checkout lacks the phase's code, when they press the button and paste the copied command in any directory, then it runs on the phase's commit.

### US-2 (P1) — Leave nothing behind, lose nothing
**Independent test:** close the last `[MANUAL]` criterion with a clean checkout, then with an edited one.
- Given a clean checkout, when the last manual criterion is ticked, then the directory disappears.
- Given an edited checkout, when the same happens, then the directory stays.

### US-3 (P3) — Update the local default branch
**Independent test:** a clean checkout behind its remote, then the same with an edited file.
- Given a clean checkout that is behind, when the operator confirms, then it moves to the remote's commit; otherwise they see what is in the way.

## Requirements

- **FR-1** — The system prepares a separate directory holding the code a phase's manual checks need.
- **FR-2** — It says which branch and commit the directory holds, and whether it could reach the remote.
- **FR-3** — Preparing changes nothing in the operator's checkout.
- **FR-4** — It never overwrites or deletes unsaved work or commits in that directory.
- **FR-5** — It removes the directory when no manual check of the phase is open.
- **FR-6** — Every command of a manual criterion can be copied in a form that runs from any directory.
- **FR-7** — Updating the local default branch is a separate, explicit action that never merges, rebases or discards.

## Non-goals

- Running the command or ticking the criterion for the operator.
- Installing the project's dependencies.
- Pulling the operator's checkout in the background.

## Acceptance criteria

- [ ] **SC-1** — Preparing a phase creates one directory at the tip of its run branch, or at the default branch's tip when the phase is merged or has no run branch, and answers with the path, branch and commit. (FR-1, FR-2)
- [ ] **SC-2** — Preparing leaves the operator's checkout unchanged: same HEAD, same branch, same `git status`. When the fetch fails, the last known commit is used and the answer says so. (FR-2, FR-3)
- [ ] **SC-3** — Preparing again moves a clean directory to the newest commit and refuses, changing nothing, when it holds unsaved work or a commit made there. (FR-4)
- [ ] **SC-4** — Within 10 minutes after the phase's last open `[MANUAL]` criterion is closed, a clean and unused directory is removed; one with unsaved work, own commits or a live process stays. (FR-4, FR-5)
- [ ] **SC-5** — Beside open `[MANUAL]` criteria the dashboard offers the button and, once prepared, shows the path, branch and commit, in Ukrainian and English. (FR-1, FR-2)
- [ ] **SC-6** — Every command in a `[MANUAL]` criterion has a copy button whose text runs in the prepared directory from any current directory. (FR-6)
- [ ] **SC-7** — The project page shows how many commits the local default branch is behind and which local files are in the way, and on a click fast-forwards a clean checkout; in every other state nothing changes. (FR-7)
