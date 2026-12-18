# Spec — Account connect that actually connects

**Project:** swarmery (`tools/swarmery` control plane)
**Date:** 2026-08-12
**Status:** approved for planning (interview complete)

---

## Problem

An operator created a second Claude account, selected it in project settings, and the
dashboard showed it as **not connected** with no explanation and no remedy anywhere on
that screen. The reason — `Claude login required` — was only discoverable by opening the
Usage modal, a surface the operator had no reason to open.

After connecting the account through the dashboard's Connect flow, a `claude` session
started by hand in that project still reported the **old** account under `/usage`.

Both symptoms are one root cause: the word *connected* in swarmery means two different
things, and the UI shows only the weaker one.

- `GET /api/accounts` resolves `connected` through `usage.LoadCredsFor`
  (`tools/swarmery/internal/api/accounts.go:74`), whose **first** rung is swarmery's own
  credential store (`tools/swarmery/internal/usage/creds.go:134-137`,
  `internal/usage/store.go`). The dashboard's Connect flow writes exactly there.
- That credential authorizes **swarmery to read quota**. It is not a CLI login. By
  explicit design (`internal/claudeacct/provision.go:5-26`, restated in
  `internal/api/accounts.go:14-27`), swarmery writes no CLI credential material at all:
  the operator is handed a `CLAUDE_CONFIG_DIR=<dir> claude` command to run themselves.
- So after Connect the account reads **green** while its config dir has no CLI login, and
  every `claude` the operator starts by hand falls back to `~/.claude` — the old account.

The state is also invisible where it matters. `AccountSelector.tsx:35-46` renders a flat
`not connected` string with no cause and no action; `AccountsSection.tsx:59-68` renders a
dot plus the same string; `UsageChip.tsx:114-118` knows the fact and puts it in a hover
tooltip only, while the chip itself keeps showing a healthy other account's percentage.

## Decisions taken in the interview

| # | Decision | Chosen |
|---|----------|--------|
| D1 | Where the signal lives | **Global, persistent signal** — visible from any screen, not only where accounts are listed |
| D2 | `connected` semantics | **One click does both** — Connect must make the account quota-readable *and* usable by the CLI |
| D3 | CLI-login mechanism | **Credential handoff into the account's config dir, with an interactive PTY login as fallback** |
| D4 | Readiness check | **Authoritative probe** — a controlled `claude` run, not a filesystem heuristic |
| D5 (assumed) | Probe cadence | **Events + run-truth**: probe on connect / PTY login / explicit re-check; real dispatch and verify runs that fail with `Not logged in` flip the verdict for free. *Not answered by the operator — proceeding under this assumption because it is the only cadence that pairs with an expensive authoritative probe without adding background spend.* Revisit before Phase 4 if the operator prefers a TTL refresher. |

D2 + D3 deliberately **reverse** the 2026-08-06 spike verdict recorded in
`internal/api/accounts.go:14-27` and `internal/claudeacct/provision.go:5-26`. That verdict
is not discarded blindly: its two measured facts (a config dir with no credential fails
outright and does not fall back; the CLI's store deletes `<dir>/.credentials.json` after a
successful Keychain write) are exactly what makes a **write-once handoff** viable and a
refreshing writer unsafe. Phase 1 re-measures both on the currently installed CLI before
anything is built on them.

## User stories

- **As an operator adding a second Claude account**, I press *Connect* once and the
  account is ready — quota reads, and a `claude` started under it does not ask me to log
  in — so I never have to discover a second manual step.
- **As an operator whose handoff did not take**, I am told so immediately and offered the
  interactive login in the same place, instead of a green badge that lies.
- **As an operator working in any screen of the dashboard**, I see that the current
  project's effective account is not ready without hovering anything and without opening
  the Usage modal, together with the reason and the action that fixes it.
- **As an operator running `claude` by hand in a bound project**, `/usage` shows the
  account the project is bound to — or the UI tells me plainly which step is still
  missing and how to run it.
- **As an operator with `SWARMERY_USAGE_OAUTH=0`**, unknown connection state is never
  reported to me as a failure.

## Non-goals

- Hot re-attachment of ingest roots for a newly provisioned account (still a restart; see
  `internal/api/accounts.go:36-42`).
- Changing how quota windows are fetched, parsed or displayed.
- Any change to the marketplace plugins (`plugins/**`) beyond documentation of the
  terminal path already shipped in `plugins/accounts-pack`.
- Automating the browser half of OAuth. The operator still authorizes in a browser once.

## Acceptance criteria

- [ ] **SC-1** — After a single *Connect* action on an account, the daemon's authoritative
      probe confirms the account is CLI-runnable: `CLAUDE_CONFIG_DIR=<dir> claude` starts
      without demanding `/login`, and the account's quota is readable at the same time.
- [ ] **SC-2** — When the credential handoff does not take, the probe returns a negative
      verdict and the same UI surface offers the interactive PTY login; completing it makes
      the account ready without any other manual step.
- [ ] **SC-3** — The probe verdict is persisted with the time it was taken, survives a
      daemon restart, and is exposed per account as a state distinct from "quota readable".
- [ ] **SC-4** — When the scoped project's effective account is not ready, that fact is
      visible from any dashboard screen without hovering and without opening the Usage
      modal, naming the cause and offering the action that fixes it.
- [ ] **SC-5** — After a successful connect the signal clears without a page reload.
- [ ] **SC-6** — With `SWARMERY_USAGE_OAUTH=0` (`connected: null`, `usage.ErrDisabled`) no
      surface renders the account as failed or not connected.
- [ ] **SC-7** — swarmery writes the CLI credential file at most once per connect and never
      refreshes it, so swarmery and the CLI are never two writers over one rotating refresh
      token; refresh continues to happen only in swarmery's own store.
- [ ] **SC-8** — A dispatched or verification run that fails because its account is not
      logged in flips that account's stored verdict to not-ready and raises the signal,
      without any extra `claude` invocation.
- [ ] **SC-9** — The connect flow surfaces the terminal path (`swarmery account use|env|exec`,
      `cmd/swarmery/account.go:51-56`) so a manually started `claude` in a bound project runs
      under that project's account.
- [ ] **SC-10** — No new API response, log line or persisted row carries credential
      material; the existing `TestAccountResponsesCarryNoSecrets` /
      `TestUsageLoginResponsesCarryNoSecrets` invariants still hold and are extended to the
      new endpoints.
