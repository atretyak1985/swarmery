# Phase 1 — Spike + authoritative readiness probe + verdict store

**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Branch:** `feat/account-runnable-probe`
**Depends on:** —
**Covers:** SC-3, SC-10
**Estimate:** 1–1.5 days

---

## Objective

Give the daemon a truthful, authoritative answer to "can the `claude` CLI actually run
under this account?", separate from today's `connected` (which only means "swarmery can
read this account's quota"). Persist that answer with the time it was taken so every other
phase — the connect flow, run-truth, the banner — reads one stored verdict instead of
re-deriving readiness three different ways.

This phase also re-measures the two CLI behaviours the rest of the plan is built on, and
commits the measurement.

## Design

### 1. The measurement (do this first — it gates Phase 2)

`internal/api/accounts.go:14-27` and `internal/claudeacct/provision.go:5-26` record a
2026-08-06 spike on CLI 2.1.220. Re-run it on the **installed** CLI version and write down
what you observe. Use a throwaway config dir under `$(mktemp -d)`, never a real account dir.

Measure exactly three things:

1. **No-credential behaviour** — `CLAUDE_CONFIG_DIR=$TMP/cfg claude -p 'hi'` with no
   credential in `$TMP/cfg`. Record: exit code, the exact stderr/stdout line, and whether
   it silently used the default account instead (it must not).
2. **Handoff acceptance** — copy the current default account's `.credentials.json` shape
   (do **not** copy real token material into the repo; use the operator's own machine and
   record only behaviour) into `$TMP/cfg/.credentials.json` with mode 0600 and run the
   same command. Record: does the CLI authenticate, and afterwards, does
   `$TMP/cfg/.credentials.json` still exist? On macOS also record whether the suffixed
   Keychain item `Claude Code-credentials-<sha256(dir)[0:8]>` appeared
   (`security find-generic-password -s "<service>" -w`, derivation in
   `internal/usage/creds.go:181-186`).
3. **Cheapest authenticating invocation** — find the cheapest `claude` invocation that
   still forces authentication, and record its wall time and, if any, its token cost. Try
   in order and record which ones authenticate at all: `claude -p ''`,
   `claude -p 'ok' --max-turns 1` (or the equivalent flag the installed CLI exposes),
   and any non-inference subcommand the installed CLI has (check `claude --help` for an
   auth/status/whoami-shaped command — if one exists and authenticates, prefer it).

Write the result to `tools/swarmery/docs/claude-cli-credential-behaviour.md`: CLI version,
date, the three measurements verbatim, and a one-line verdict per item. No token material,
no account names, no paths from the operator's home dir beyond `~/.claude`.

If measurement (2) shows the CLI does **not** accept a handed-over credential file, stop
and report — Phase 2 must be re-scoped and Phase 3's PTY path becomes primary. Phases 1,
3, 4, 5 remain valid as written.

### 2. New package `internal/claudeprobe`

One job: run the probe, classify the outcome. No storage, no HTTP, no knowledge of the
account registry beyond the config dir it is handed.

```go
// tools/swarmery/internal/claudeprobe/probe.go
package claudeprobe

// Status is the authoritative answer to "can the CLI run under this config dir?".
type Status string

const (
    StatusReady     Status = "ready"      // the CLI authenticated
    StatusNoLogin   Status = "no-login"   // the CLI demanded a login for this config dir
    StatusUnknown   Status = "unknown"    // could not be determined (timeout, no binary, unrecognised failure)
)

// Result is what a probe run produced. Reason is a SHORT operator-facing phrase,
// never raw CLI output and never anything that could carry credential material.
type Result struct {
    Status Status
    Reason string
}

// Probe runs the cheapest authenticating `claude` invocation under configDir and
// classifies the outcome. An empty configDir probes the DEFAULT account (no
// CLAUDE_CONFIG_DIR in the child env at all) — mirroring claudeacct.EnvForAccount's
// contract, where absence, not an empty value, is what selects the default.
func Probe(ctx context.Context, configDir string) Result
```

Rules the implementation must honour:

- Build the child env with `claudeacct.EnvForAccount`-style semantics: for the default
  account the variable must be **absent**, not empty (`internal/dispatch/runner_account_test.go`
  and `internal/verify/runner_account_test.go` assert exactly this shape for the runners —
  match it).
- Hard timeout (default 45s, caller-overridable via the ctx) and process-group kill on
  timeout — reuse `internal/procgroup` the way the existing runners do rather than a bare
  `exec.CommandContext`, so a hung CLI cannot leak a process tree.
- Classify **exit status first**, wording second. A non-zero exit whose output matches the
  recorded no-login line → `StatusNoLogin`. A zero exit → `StatusReady`. Anything else
  (binary missing, timeout, unrecognised non-zero) → `StatusUnknown` with a short reason.
  An unrecognised failure must never produce `StatusReady`.
- `Reason` is drawn from a fixed set of constants in this package. Never interpolate CLI
  output into it — same discipline as `internal/usage/login.go`'s fixed sentinels.
- The binary path resolves through the existing `internal/claudebin` package (that is what
  it is for); do not hard-code `claude`.
- Seams for tests: a package var for the command runner, mirroring `usage.securityBin` /
  `usage.keychainCreds`. Tests use a fake `claude` script (see
  `internal/verify/runner_account_test.go`'s `fakeClaudeRunner` for the established
  pattern) — no test may invoke the real CLI.

### 3. Verdict persistence

New migration, numbered per README A9 — **list `internal/store/migrations/` and check the
unmerged `0052`/`0053` claimants before choosing**; take the next genuinely free slot and
re-check right before merge.

```sql
-- NNNN_account_runnable.sql
-- The authoritative "can the CLI run under this account" verdict.
--
-- Keyed by account KEY (ingest.AccountFor's spelling, 'default' for ~/.claude),
-- not by config dir: the dir can move, the key is what every other table and the
-- project binding already speak.
--
-- Absence of a row means NEVER PROBED, which readers render as unknown — not as
-- "not ready". reason is a short fixed phrase from internal/claudeprobe; NO row
-- here ever carries credential material.
CREATE TABLE account_runnable (
  account    TEXT PRIMARY KEY,
  status     TEXT NOT NULL,           -- 'ready' | 'no-login' | 'unknown'
  reason     TEXT NOT NULL DEFAULT '',
  checked_at INTEGER NOT NULL,        -- unix seconds
  source     TEXT NOT NULL            -- 'probe' | 'run' (phase 4) | 'pty-login'
);
```

Store methods in `internal/store` following the file's existing style:

```go
func (s *Store) PutAccountRunnable(account, status, reason, source string, checkedAt time.Time) error
func (s *Store) AccountRunnable(account string) (status, reason string, checkedAt time.Time, ok bool, err error)
func (s *Store) AllAccountRunnable() (map[string]AccountRunnable, error)
```

Add `internal/store/migrate_NNNN_test.go` in the shape of the existing
`migrate_0047_test.go` / `migrate_0051_test.go`: fresh DB migrates, an older DB migrates
forward, and the columns/defaults are what the SQL says.

### 4. Expose it on the accounts API

In `internal/api/accounts.go`, add to `accountDTO` — **without touching `Connected`**:

```go
// Runnable is the authoritative "the CLI can run under this account" verdict,
// tri-state for the same reason Connected is: null = never probed. It is a
// DIFFERENT question from Connected (which means "swarmery can read this
// account's quota") and the two legitimately disagree — that disagreement is
// exactly the bug this field exists to expose.
Runnable *bool `json:"runnable"`
// RunnableReason is a short fixed phrase explaining a false verdict, "" otherwise.
RunnableReason string `json:"runnableReason,omitempty"`
// RunnableCheckedAt is when the verdict was taken (RFC3339), "" when never probed.
RunnableCheckedAt string `json:"runnableCheckedAt,omitempty"`
```

Populate from the store only — **`GET /api/accounts` must never run a probe**. Add the
explicit operator re-check:

```
POST /api/accounts/{account}/probe   → {runnable, runnableReason, runnableCheckedAt}
```

registered in `internal/api/routes.go` next to the other account routes (line ~384) and
wrapped in `requireLocalOrigin` like every other account write. It runs `claudeprobe.Probe`
for that account's config dir, writes the verdict with `source='probe'`, and returns it.
Single-flight per account: a second concurrent probe for the same account waits for and
returns the in-flight result rather than spawning a second CLI.

Mirror the DTO in `web/src/api/types.ts` (`Account`) so Phase 5 has types to consume; no
UI change in this phase.

### 5. Tests

- `internal/claudeprobe/probe_test.go` — table over the fake-`claude` behaviours: zero
  exit → ready; the recorded no-login line + exit 1 → no-login; unknown non-zero → unknown;
  timeout → unknown (and the process group is killed); missing binary → unknown. Plus: the
  default account probes with **no** `CLAUDE_CONFIG_DIR` in the child env, a named account
  probes with exactly its dir.
- `internal/store/migrate_NNNN_test.go` — as above.
- `internal/api/accounts_test.go` — extend: `runnable` is `null` with no row, `true`/`false`
  from a stored row, `GET /api/accounts` spawns no process (assert via the injected probe
  seam being untouched), `POST .../probe` writes and returns the verdict, and the existing
  `TestAccountResponsesCarryNoSecrets` covers the new fields.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   Branch: create feat/account-runnable-probe from main
Module: tools/swarmery (Go 1.x + SQLite). Do NOT touch plugins/**.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/12/account-connect-one-click/plan/spec.md
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/12/account-connect-one-click/plan/README.md
- tools/swarmery/internal/api/accounts.go        (the DTO, the honesty properties, the spike verdict in the header)
- tools/swarmery/internal/claudeacct/provision.go and binding.go (EnvFor / EnvForAccount semantics)
- tools/swarmery/internal/verify/runner_account_test.go (the fakeClaudeRunner pattern and the "absent, not empty" env assertion)
- tools/swarmery/internal/store/migrate.go + internal/store/migrations/0047_session_account.sql + internal/store/migrate_0047_test.go
- tools/swarmery/internal/usage/creds.go:100-190 (why `connected` means what it means)

Tasks:
1. MEASUREMENT FIRST. Re-run the CLI credential spike described in "Design ▸ 1" of
   phase-1-probe-and-verdict.md against the installed `claude`, using only a mktemp config
   dir. Write tools/swarmery/docs/claude-cli-credential-behaviour.md with the CLI version,
   today's date, the three measurements and a one-line verdict each. No token material, no
   account names. If the CLI does NOT accept a handed-over .credentials.json, STOP after
   this step and report that finding — later phases depend on it.
2. Create package tools/swarmery/internal/claudeprobe with Probe(ctx, configDir) Result as
   specified in the phase doc: exit-status-first classification, fixed Reason constants,
   process-group kill on timeout (reuse internal/procgroup), binary path via
   internal/claudebin, a package-var seam for the command runner. Default account => the
   child env must NOT contain CLAUDE_CONFIG_DIR at all.
3. Add the account_runnable migration. Pick the number by listing
   internal/store/migrations/ AND checking for unmerged branches claiming 0052/0053; take
   the next free slot. Add store methods PutAccountRunnable / AccountRunnable /
   AllAccountRunnable and a migrate_NNNN_test.go in the shape of migrate_0047_test.go.
4. Extend accountDTO in internal/api/accounts.go with runnable / runnableReason /
   runnableCheckedAt (tri-state pointer for runnable). Populate from the store ONLY —
   GET /api/accounts must never spawn a process. Do NOT change the meaning or resolution of
   `connected`.
5. Add POST /api/accounts/{account}/probe (requireLocalOrigin, registered next to the other
   account routes in routes.go) that runs the probe, persists the verdict with source
   'probe', and returns it. Single-flight per account.
6. Mirror the new fields on the Account type in tools/swarmery/web/src/api/types.ts. No UI
   changes in this phase.
7. Tests as listed in "Design ▸ 5". No test may invoke the real `claude` binary or touch
   the operator's real ~/.claude or ~/.swarmery.

Verification (all must pass, paste the output in your report):
  cd tools/swarmery && make test
  cd tools/swarmery && go test ./internal/claudeprobe/... ./internal/store/... ./internal/api/... -count=1
  cd tools/swarmery/web && npm run build

Report back: the measurement verdicts, the migration number you took and why, the probe's
classification table, and the verification output.
```

## Acceptance criteria

- [x] `tools/swarmery/docs/claude-cli-credential-behaviour.md` exists, dated, naming the CLI
      version, with a verdict for each of the three measurements and no credential material.
- [x] `internal/claudeprobe.Probe` classifies ready / no-login / unknown by exit status
      first, returns only fixed reason phrases, and never returns `ready` for an
      unrecognised failure.
- [x] Probing the default account produces a child environment with **no**
      `CLAUDE_CONFIG_DIR`; probing a named account produces exactly that account's dir.
- [x] A probe that times out kills the whole process group and returns `unknown`.
- [x] The `account_runnable` migration applies to both a fresh and an existing DB, its
      number does not collide with any unmerged branch, and `migrate_NNNN_test.go` proves it.
- [x] A stored verdict survives a daemon restart and is returned by `GET /api/accounts` as
      `runnable` / `runnableReason` / `runnableCheckedAt` **(SC-3)**.
- [x] `GET /api/accounts` spawns no process — asserted by a test.
- [x] `POST /api/accounts/{account}/probe` runs the probe, persists `source='probe'`, is
      origin-gated, and is single-flight per account.
- [x] `connected`'s meaning and resolution path are unchanged, and its tri-state behaviour
      still holds.
- [x] No new response field, log line or DB column carries credential material; the
      no-secrets test covers the new fields **(SC-10)**.
- [x] `make test` and `web && npm run build` pass; the coverage floor is not lowered.

## Completion Report

**Status: DONE** — executed 2026-08-12 in worktree branch `swarm/phase-7427`, commit `9d6c130`
(`feat(swarmery): ✨ authoritative account-runnable probe + verdict store`). Committed in the
worktree only — not pushed, no PR, per run contract. All acceptance criteria ticked.

### Measurement verdicts (CLI 2.1.220 — same version as the 2026-08-06 spike)

Committed as `tools/swarmery/docs/claude-cli-credential-behaviour.md`:

1. **No-credential:** exit 1, `Not logged in · Please run /login` on **stdout**, and the CLI did
   NOT fall back to the logged-in default account. Invariant holds.
2. **Handoff:** a copied `.credentials.json` (0600) **authenticates** (exit 0, ~3.8s). Nuance: the
   file **survived** the run and no suffixed Keychain item appeared — the recorded deletion is tied
   to the CLI's store *writing* (login/refresh), and the handed-over token was unexpired, so no
   write occurred. Write-once handoff remains viable; Phase 2 proceeds as scoped.
3. **Cheapest authenticating invocation:** `claude auth status` — ~0.35s, zero tokens, exit 0 +
   `"loggedIn": true` vs exit 1 + `"loggedIn": false`. (`claude -p ''` fails argument validation
   before any auth check on BOTH dirs — useless; `claude -p 'ok' --max-turns 1` works but costs a
   turn, kept as documented fallback.) The probe uses `auth status`.

### What shipped

- **`internal/claudeprobe`** (new): `Probe(ctx, configDir) Result` — runs `claude auth status`
  (binary via `claudebin.Resolve`, seam `resolveBin`), 45s default timeout (ctx deadline
  overrides), `procgroup.Isolate` + `Drain` so a hung CLI dies as a tree. Classification table:
  exit 0 → `ready`; non-zero + recorded no-login shape (`"loggedIn": false` or `Not logged in`) →
  `no-login`; anything else (timeout/cancel, missing binary, start failure, unrecognised non-zero
  — including non-zero with happy-looking output) → `unknown`, never `ready`. Reasons are five
  fixed constants; CLI output is never interpolated. Default account = child env with NO
  `CLAUDE_CONFIG_DIR` at all (an inherited one is stripped); named account = exactly its dir.
- **Migration `0054_account_runnable.sql`** + `store.PutAccountRunnable` / `GetAccountRunnable` /
  `AllAccountRunnable` (package-level funcs over `*sql.DB` — the store package has no `Store`
  struct; adapted from the doc's method sketch). **Slot choice:** branch migrations end at 0051;
  `0052_plan_revisions.sql` is claimed by unmerged `swarm/phase-6898/6902`; `0053_plan_spec.sql`
  is already **merged on origin/main** → took **0054**. Re-check the slot immediately before merge
  (this worktree's base predates the 0053 merge, so rebasing will pick 0053 up).
- **API:** `accountDTO` gains `runnable *bool` / `runnableReason` / `runnableCheckedAt` (RFC3339).
  Stored `ready`→true, `no-login`→false + reason; stored `unknown` renders as **null with reason +
  timestamp** (undetermined must never read as "not ready"). Populated from
  `store.AllAccountRunnable` only. New `POST /api/accounts/{account}/probe` — registered next to
  the account routes in `routes.go`, `requireLocalOrigin`, single-flight per account
  (`probeFlights` on `Handler`), persists `source='probe'`, probe ctx detached from the request so
  a disconnecting client can't abort a shared flight. `connected`'s meaning/resolution untouched.
  Seam `probeAccount` (package var) lets tests prove the read path never probes.
- **Web:** `Account` + new `AccountProbeResponse` in `web/src/api/types.ts`; mock fixtures in
  `web/src/mock/data.ts` gained the field (required prop — tsc forced it). No UI changes.

### Files

`tools/swarmery/docs/claude-cli-credential-behaviour.md`,
`internal/claudeprobe/{probe.go,probe_test.go}`,
`internal/store/{migrations/0054_account_runnable.sql,account_runnable.go,migrate_0054_test.go}`,
`internal/api/{accounts.go,accounts_test.go,handlers.go,routes.go}`,
`web/src/api/{types.ts}`, `web/src/mock/data.ts` — 12 files, +1047/−4, commit `9d6c130`.

### Verification output

```
$ cd tools/swarmery && make test              # go vet ./... && go test ./...
ok  ...internal/api          49.7s   (all packages ok; exit 0)
ok  ...internal/claudeprobe  3.8s
ok  ...internal/store        3.4s
$ go test ./internal/claudeprobe/... ./internal/store/... ./internal/api/... -count=1
ok  all three packages
$ cd web && npm run build                     # tsc --noEmit && vite build
✓ built in 383ms
```

Coverage floor untouched (70%); new code: `Probe` 96.6%, `accountRow`/`runnableDTOFields` 100%,
`probeAccountHandler` 85.7%, store funcs 85–100%; gated total over the three packages 79.4%.

### Deviations / notes

- Store API is package-level functions (`GetAccountRunnable(db, …)`) instead of the doc's
  `(s *Store)` methods — `internal/store` has no `Store` type; this follows the module's actual
  style (callers pass `*sql.DB`).
- `probeResponse` was renamed `accountProbeResponse` (name already taken by
  `project_config_probe.go`).
- One transient full-suite failure on the first `make test` run: `internal/toolproc` timing tests
  (3s waits) failed under parallel load, pass in isolation and on the clean re-run — pre-existing
  flake, unrelated to this phase.
- The probe timeout test drives cancellation via ctx (macOS first-exec latency makes a fixed
  300ms deadline racy); Probe classifies ctx cancellation the same as deadline — `unknown` /
  timeout reason.
- Temp config dirs (and the copied credential) were deleted immediately after measurement; no
  token material was written anywhere durable.
- Deferral to later phases (as planned): nothing calls the probe on connect yet (Phase 3),
  run-truth doesn't write verdicts yet (Phase 4), no UI renders `runnable` yet (Phase 5).
