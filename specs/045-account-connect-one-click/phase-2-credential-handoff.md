# Phase 2 — Write-once credential handoff into the account's config dir

**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Branch:** `feat/account-credential-handoff`
**Depends on:** Phase 1 (the measurement gates this phase; the probe verifies its result)
**Covers:** SC-7, SC-10
**Estimate:** 1 day

---

## Objective

Turn the credential swarmery already holds for an account into a credential the `claude`
CLI can use, by writing it **once** into that account's config dir — and guarantee that
swarmery never becomes a second writer of a rotating refresh token.

This phase deliberately reverses an invariant the codebase asserts in two places. Reversing
it is the point; leaving those comments stale would be the defect.

## Design

### 1. What is being reversed, and why it is now safe

Both `internal/api/accounts.go:14-27` and `internal/claudeacct/provision.go:5-26` say
swarmery writes no CLI credential material, citing the 2026-08-06 spike. The two facts that
spike measured are what make a **write-once** handoff safe:

- a config dir with no credential fails outright and does not fall back — so putting a
  credential there is both necessary and sufficient to make that account usable;
- the CLI's store deletes `<dir>/.credentials.json` after a successful Keychain write — so
  the handed-over file is consumed, not co-owned.

The unsafe thing the spike ruled out was swarmery **maintaining** that file across
rotations. This phase does not do that. Refresh continues to live only in swarmery's own
store (`internal/usage/store.go`, ownership rule in its header).

Phase 1's re-measurement is the gate: if it found the CLI no longer consumes the file, do
not build this phase — report and let Phase 3 ship with the PTY path as primary.

### 2. Handoff function

Put it next to the credential it reads, in `internal/usage`, because that package already
owns the store, the on-disk shape (`storedCred`, `rawCreds`) and the atomic-write helper
(`storeCreateTemp` + rename, `store.go:47-60`). Do not duplicate the writer.

```go
// tools/swarmery/internal/usage/handoff.go

// HandoffToConfigDir writes the account's swarmery-owned credential into
// <configDir>/.credentials.json so the `claude` CLI can adopt it.
//
// WRITE-ONCE, BY CONTRACT. swarmery writes this file at most once per connect and
// NEVER refreshes it. The CLI adopts it — on macOS it migrates the credential into
// the suffixed login-Keychain item and deletes the file — and from that moment the
// CLI is its only owner. Rotation continues to happen exclusively in swarmery's own
// store (store.go), so the two never write one rotating refresh token.
//
// It refuses to overwrite an existing file: an existing credential there is the
// CLI's, not ours, and clobbering it would strand a working login. ErrHandoffExists
// is the caller's signal to skip straight to verification.
func HandoffToConfigDir(account, configDir string) error
```

Implementation rules:

- Read the credential through the store's own reader (`storedCreds`) — never re-read the
  file by hand, never accept a credential passed in from an HTTP layer.
- Serialize the **same** `{"claudeAiOauth": {...}}` shape the store writes and the CLI
  reads (`storedCred` in `store.go:112-118`); `parseCreds` already proves both sides agree.
  Do not carry swarmery's own `disabled` flag into the CLI's file.
- Write atomically via a same-directory temp file, fsync, rename — reuse the existing
  helper rather than a second implementation. Mode `0600`; create the config dir with
  `0700` if absent, matching `claudeacct.configDirMode`.
- `O_EXCL` semantics: if `<configDir>/.credentials.json` already exists, return
  `ErrHandoffExists` and write nothing.
- Refuse the default account outright (`ErrDefaultAccount`-shaped): `~/.claude` is the
  operator's primary login and swarmery must never write into it. Mirror
  `claudeacct.ErrDefaultAccount`'s reasoning in the error text.
- Never log the file's contents, its size, or any field of the credential. A failure logs
  the account key and a fixed phrase, nothing else.
- Validate `configDir` is the config dir the account registry actually reports for that
  account (`claudeacct` is the source of truth) — never a path taken from a request body.

### 3. Update the invariant where it is asserted

Rewrite both headers so no reader is left with the old rule:

- `internal/claudeacct/provision.go:5-26` — keep the "provisioning is not a login" framing
  (still true: this package still creates directories only), but replace the absolute
  "nothing here writes, reads or removes credential material of any kind" claim with a
  pointer to the new rule: swarmery performs a **one-time** handoff from
  `internal/usage/handoff.go` during connect, write-once, never refreshed, and this package
  still touches no credential itself.
- `internal/api/accounts.go:14-27` — replace "swarmery writes NO CLI credential material —
  not here, not anywhere" with the accurate statement: the connect flow performs a
  write-once handoff (`usage.HandoffToConfigDir`), verified by `claudeprobe`, with the PTY
  login as the fallback; the loginCommand hand-back remains as the manual path. Cite the
  Phase 1 evidence note (`docs/claude-cli-credential-behaviour.md`) by name and date.

Also update `tools/swarmery/internal/docsfs/content/usage.md` where it describes credential
sources, so the shipped docs tab does not contradict the code.

### 4. Tests

`internal/usage/handoff_test.go`, every case inside a `t.TempDir` with
`SWARMERY_CREDENTIALS_DIR` pointed at it (the established seam, `store.go:47-53`) — no test
may touch the real `~/.swarmery` or `~/.claude`:

- writes the file with mode 0600 into a dir created 0700, containing exactly the
  `claudeAiOauth` shape, and `parseCreds` round-trips it;
- `disabled` is not carried over;
- an existing `.credentials.json` is never overwritten → `ErrHandoffExists`, file bytes
  unchanged;
- the default account is refused;
- no credential for the account in the store → a clean error, no file created;
- a failure mid-write leaves no partial file (drive it through the existing
  `storeCreateTemp` seam, the way `store_test.go` proves atomicity today);
- a config dir that is not the one the registry reports for that account is refused;
- **write-once**: assert there is no code path that rewrites the file after a token refresh
  — a test that refreshes the stored credential and then asserts the config-dir file is
  untouched.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   Branch: create feat/account-credential-handoff from the
Phase 1 branch (feat/account-runnable-probe) or from main once Phase 1 is merged.
Module: tools/swarmery. Do NOT touch plugins/**.

STOP CONDITION: read tools/swarmery/docs/claude-cli-credential-behaviour.md (written in
Phase 1) first. If it records that the installed `claude` CLI does NOT adopt a
handed-over <configDir>/.credentials.json, do not implement this phase — report that and
stop.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/12/account-connect-one-click/plan/spec.md (SC-7, SC-10)
- tools/swarmery/internal/usage/store.go        (ownership rule, storedCred shape, atomic write + storeCreateTemp seam)
- tools/swarmery/internal/usage/creds.go        (parseCreds, the resolution order)
- tools/swarmery/internal/claudeacct/provision.go (configDirMode, ErrDefaultAccount, the invariant you are rewriting)
- tools/swarmery/internal/api/accounts.go       (the header you are rewriting)
- tools/swarmery/internal/usage/store_test.go   (how atomicity is proven today)

Tasks:
1. Add tools/swarmery/internal/usage/handoff.go with HandoffToConfigDir(account, configDir)
   exactly as specified in "Design ▸ 2" of phase-2-credential-handoff.md: reads through
   storedCreds, writes the {"claudeAiOauth": {...}} shape only, atomic same-dir temp +
   fsync + rename, 0600 file in a 0700 dir, O_EXCL semantics with ErrHandoffExists, refuses
   the default account, refuses a configDir that is not the registry's dir for that account,
   never logs credential material, and NEVER rewrites the file afterwards.
2. Rewrite the now-false invariant comments in internal/claudeacct/provision.go and
   internal/api/accounts.go per "Design ▸ 3", citing the Phase 1 evidence note by name and
   date. Update internal/docsfs/content/usage.md where it describes credential sources.
3. Add internal/usage/handoff_test.go covering every case in "Design ▸ 4", all inside
   t.TempDir with SWARMERY_CREDENTIALS_DIR redirected. No test touches the real ~/.swarmery
   or ~/.claude.

Verification (paste output in your report):
  cd tools/swarmery && make test
  cd tools/swarmery && go test ./internal/usage/... -count=1
  grep -rn "writes NO CLI credential material\|never writes credential" tools/swarmery/internal || echo "no stale invariant text left"

Report back: the handoff's exact file shape, which comments you rewrote, and the
verification output.
```

## Acceptance criteria

- [x] `usage.HandoffToConfigDir` writes `<configDir>/.credentials.json` at mode 0600 in a
      0700 dir, containing exactly the `claudeAiOauth` shape the CLI reads, round-trippable
      by `parseCreds`.
- [x] An existing `.credentials.json` is never overwritten — `ErrHandoffExists`, bytes
      unchanged.
- [x] The default account is refused; a `configDir` not matching the registry's dir for
      that account is refused.
- [x] A failure mid-write leaves no partial file (proven through the `storeCreateTemp` seam).
- [x] No code path rewrites the config-dir file after a token refresh — proven by a test
      that refreshes the stored credential and asserts the file is untouched **(SC-7)**.
- [x] Nothing logs credential material; a failure logs the account key and a fixed phrase
      only **(SC-10)**.
- [x] The invariant comments in `internal/claudeacct/provision.go` and
      `internal/api/accounts.go` state the new rule with its evidence; no stale text claims
      swarmery never writes credential material.
- [x] `internal/docsfs/content/usage.md` matches the new behaviour.
- [x] `make test` passes; the coverage floor is not lowered.

## Completion Report

**Status: DONE.** Stop condition checked first: `tools/swarmery/docs/claude-cli-credential-behaviour.md`
(Phase 1, 2026-08-12) records that the installed CLI **does** adopt a handed-over
`.credentials.json` — so this phase was built.

**Branch/commits.** The executor worktree branch `swarm/phase-7428` was fast-forwarded onto
the Phase 1 branch (`swarm/phase-7427`, commit `9d6c130` — the probe + evidence note), per
this doc's "branch from the Phase 1 branch" instruction. The phase's work is one commit:
`736bf98` — `feat(swarmery): ✨ write-once credential handoff into the account's config dir`
(7 files, +635/−65). Not pushed, no PR, per executor contract.

**What shipped.**

- `internal/usage/handoff.go` (new) — `HandoffToConfigDir(account, configDir)`:
  - reads only through `storedCreds` (a disabled/parked credential hands nothing over →
    `ErrNoCreds`, nothing created on disk);
  - target fenced to the registry's dir: `claudeacct.Discover()` first (non-canonical dirs),
    `claudeacct.ConfigDirFor` fallback; any other path → `errHandoffDirMismatch`. The default
    account is refused on every path (`ErrHandoffDefaultAccount`, mirrors
    `claudeacct.ErrDefaultAccount`'s reasoning);
  - file shape is **exactly** `{"claudeAiOauth": {...}}` via `storedBody` — the same
    serializer the store's own writer now uses, so the two shapes cannot drift; the
    swarmery-local `disabled` flag is never serialized;
  - write path: the store's fsync'd 0600 same-dir temp write (`storeWriteTemp`, driven by the
    existing `storeCreateTemp` seam) published with **`os.Link`** instead of rename — link
    refuses to clobber (EEXIST → `ErrHandoffExists`), so O_EXCL semantics hold even against a
    race with the CLI, while content stays atomic. Config dir created 0700 when absent
    (umask-defeating chmod, existing dirs keep their mode);
  - failures log `usage: credential handoff failed: account=<key>` — the account key and a
    fixed phrase, never the error, never content/size/fields (SC-10).
- `internal/usage/store.go` — refactor only: extracted `storedBody` + `storeWriteTemp` out of
  `writeStoredCreds` so the handoff reuses the atomic writer instead of duplicating it.
  Behaviour unchanged; all pre-existing store tests pass unmodified.
- Invariant rewrites: `internal/claudeacct/provision.go` header (keeps "provisioning is not a
  login", states the two ways a credential arrives, cites the evidence note by name/date),
  `internal/api/accounts.go` header (write-once handoff + probe + PTY fallback, loginCommand
  stays as the manual path, cites the note), and `internal/claudeacct/claudeacct.go` package
  doc (its "swarmery therefore never writes CLI credential files" sentence was a third stale
  assertion the phase doc didn't list — updated too).
- `tools/swarmery/docs/usage.md` — credential-resolution section gains the one-time handoff
  paragraph; "refreshed tokens are memory-only" bullet corrected (store-owned rotation +
  the single handoff exception); disconnect bullet updated.
- `internal/usage/handoff_test.go` (new) — every Design ▸ 4 case, all inside `t.TempDir`
  with `SWARMERY_CREDENTIALS_DIR` + `HOME` redirected: shape/modes/parseCreds round-trip,
  no `disabled` carry-over, never-overwrite (bytes compared), default refused, foreign dir
  refused (both with and without the dir discoverable on disk), no stored credential → clean
  error + nothing created, mid-write crash via the `storeCreateTemp` seam leaves an empty
  dir, **write-once**: a store refresh via `writeStoredCreds` (the exact function
  `claude.go:501`'s refresh path calls) leaves the handed-over file byte-identical and a
  second handoff answers `ErrHandoffExists` (SC-7), and a log-capture test proving failure
  lines carry only the fixed phrase + account key and no token material in logs or error
  strings (SC-10).

**Verification output.**

```
$ cd tools/swarmery && make test
… exit 0 (go vet ./... && go test ./...)

$ go test ./internal/usage/... -count=1 -cover
ok  github.com/atretyak1985/swarmery/tools/swarmery/internal/usage  1.144s  coverage: 93.6% of statements

$ grep -rn "writes NO CLI credential material\|never writes credential" tools/swarmery/internal \
    || echo "no stale invariant text left"
no stale invariant text left
```

Coverage floor: usage lands at 93.6%, far above the gated 70%; the floor is not lowered.

**Deviations / notes.**

- `internal/docsfs/content/usage.md` does not exist as a source file — `content/` is a
  gitignored **build-time snapshot** of `tools/swarmery/docs/` (`make build` → `copy-docs` →
  go:embed). The source of truth, `tools/swarmery/docs/usage.md`, was updated; the docsfs
  copy picks it up on the next build. Criterion ticked on that basis.
- One extra file beyond the doc's list: `internal/claudeacct/claudeacct.go` package doc also
  asserted the old invariant; leaving it stale would have violated the acceptance criterion's
  "no stale text" clause.
- Local flakiness, unrelated to this phase: under full-suite parallel load, process-spawning
  tests (`internal/toolproc`, `usage/TestReadKeychainCreds`) intermittently hit their 3–5s
  timeouts on this machine (known wedged-syspolicyd slow-spawn condition). Both pass in
  isolation and the recorded `make test` run passed end-to-end with exit 0.
