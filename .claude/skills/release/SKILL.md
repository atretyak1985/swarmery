---
name: release
description: Release the swarmery desktop app or daemon end to end — raise the version in a PR, merge it, build, publish on GitHub. Only the operator starts it, by typing /release [app|daemon] [X.Y.Z] [--github].
argument-hint: "[app|daemon] [X.Y.Z] [--github]"
disable-model-invocation: true
---

# Release

Arguments: `$ARGUMENTS`. `scripts/release.sh` does the whole release; this skill
picks its flags, watches it and reports. Never do its steps by hand.

The operator typing `/release` is the approval for one release: its version PR,
the merge with admin rights and the public GitHub release. It covers nothing else.

1. Pick the command. No target means `app`. Refuse any other argument.
   - `app` → `scripts/release.sh app [X.Y.Z] --local --yes` (built on this Mac)
   - `app --github` → `scripts/release.sh app [X.Y.Z] --yes` (built by GitHub)
   - `daemon` → `scripts/release.sh daemon [X.Y.Z] --yes` (always GitHub)
2. Say in one line what will be released. It ships `origin/main`: if this checkout
   has uncommitted or unmerged work, say that it is not included, and go on.
3. Run the command from the repository root in the background; it takes many
   minutes. Wait for it to end; do not start a second one.
4. Success: show the release link and check that its files are there
   (`gh release view <tag> --json assets`). The app needs `.dmg`, `-setup.exe`
   and `latest.json`.
5. Failure: show the script's own last message and what state it left (PR open,
   merged but not released, or released without Windows). Then:
   - "not set up" or a Keychain password: the operator runs `local-setup` in their
     own terminal. Never ask for a password, read one, or type one. Offer
     `--github` meanwhile.
   - failed after the merge: running the same command again, without a version,
     continues with the version in `main`.
   - a refused permission: give the operator the exact command to run themselves.
   - anything else: find the cause and report it. Do not force, delete tags or
     releases, or cancel a run without asking.
