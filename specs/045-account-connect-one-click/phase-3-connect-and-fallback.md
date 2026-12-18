# Phase 3 — One-click connect, verified, with a PTY login fallback

**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Branch:** `feat/account-connect-one-click`
**Depends on:** Phase 1 (probe + verdict store), Phase 2 (handoff)
**Covers:** SC-1, SC-2, SC-10
**Estimate:** 1.5–2 days

---

## Objective

Make a single *Connect* do the whole job: authorize swarmery (as today), hand the
credential to the account's config dir, verify with the authoritative probe, and — when
verification fails — put the interactive PTY login in front of the operator in the same
place, so the account still ends up ready.

## Design

### 1. Where this hooks in

`internal/api/usage_login.go` already owns the flow:

- `POST /api/usage/accounts/{account}/login/start` → `usage.StartLogin` (PKCE, manual
  redirect) — unchanged;
- `POST /api/usage/accounts/{account}/login/complete` → `usage.CompleteLogin` writes the
  credential into swarmery's store — **this is where the new steps attach**;
- `DELETE /api/usage/accounts/{account}/login` → `Disconnect` — see §4.

The frontend counterpart is `web/src/components/usage/UsageConnect.tsx`, already reachable
from the Usage card. Phase 5 gives it more entry points; this phase changes what it *does*.

### 2. Complete-login becomes a three-step, honestly-reported transaction

After `CompleteLogin` succeeds, the handler runs, in order:

1. **Handoff** — `usage.HandoffToConfigDir(account, dir)` for a non-default account.
   `ErrHandoffExists` is **not** a failure: it means the CLI already owns a credential
   there; skip to step 2. The default account is skipped entirely (nothing to hand over —
   `~/.claude` is the CLI's own).
2. **Probe** — `claudeprobe.Probe(ctx, dir)`, persisted with `source='probe'` through the
   Phase 1 store method.
3. **Respond** with the full outcome, so the UI never has to guess:

```go
// completeResponse — what one click produced, step by step.
type completeResponse struct {
    // Connected is the quota half: the credential is in swarmery's store.
    Connected bool   `json:"connected"`
    // Handoff is 'written' | 'already-present' | 'skipped-default' | 'failed'.
    Handoff   string `json:"handoff"`
    // Runnable is the probe verdict: 'ready' | 'no-login' | 'unknown'.
    Runnable  string `json:"runnable"`
    // Reason is a short fixed phrase when Runnable is not 'ready', "" otherwise.
    Reason    string `json:"reason,omitempty"`
    // NextStep is what the UI should offer: '' when ready, 'pty-login' otherwise.
    NextStep  string `json:"nextStep,omitempty"`
}
```

Failure discipline: a failed handoff or an unready probe **does not** fail the request. The
quota connection genuinely succeeded and must not be rolled back; the response reports
`nextStep: "pty-login"` and the UI takes over. Only a failed `CompleteLogin` is a 4xx/5xx.

Keep the existing secret hygiene: no token, verifier or code in any response or log
(`internal/api/usage_login.go:37` and `TestUsageLoginResponsesCarryNoSecrets`) — extend that
test to the new fields.

### 3. The PTY fallback

The daemon already runs a PTY under a project's account:
`internal/api/term.go:84-91` calls `termMgr.Start(cwd, termAccountEnv(projectPath), 0, 0)`,
and `termAccountEnv` (`term.go:257-271`) resolves the env delta via `claudeacct.EnvFor` —
note its warning that `EnvFor("")` must short-circuit to nil.

The fallback needs an **account-scoped** variant, not a project-scoped one:

- Add a query form to the existing terminal socket rather than a second socket:
  `GET /api/term/ws?account=<key>` — mutually exclusive with `?cwd=<path>`. When `account`
  is present, resolve the env delta with `claudeacct.EnvForAccount(key)` (the same call
  `internal/dispatch/runner.go:171` and `internal/verify/runner.go:110` use) and start the
  PTY in a neutral cwd (the account's config dir's parent is **not** neutral — use the
  operator's home, or the daemon's configured default cwd, whichever the existing handler
  already treats as safe).
- Keep both existing gates ahead of the upgrade: the stricter origin check and the
  allow-list. The `account` value must be validated against the account registry
  (`claudeacct.ValidKey` + the account actually existing), never used as a path.
- Seed the session with the login command so the operator does not have to type it:
  write `claude` (the CLI's own login is `/login` inside it, or the plain invocation for a
  fresh config dir — use whatever the Phase 1 measurement recorded as the working
  invocation) into the PTY on start, or render it as a prefilled command in the UI. Prefer
  the UI-prefill if writing to the PTY would race the shell's prompt.
- When the session exits, the frontend calls `POST /api/accounts/{account}/probe` (Phase 1)
  and the verdict updates with `source='pty-login'`. Persist that source explicitly so the
  provenance of a verdict is legible.

### 4. Disconnect symmetry

`usage.Disconnect` (`internal/usage/login.go:243-269`) removes swarmery's stored credential.
It must **not** delete the CLI's credential in the config dir: after adoption that file is
the CLI's (and on macOS it no longer exists — the credential is in the Keychain). Document
this explicitly in `Disconnect`'s header and in `UsageDisconnect.tsx`'s copy: disconnecting
stops swarmery reading quota; it does not log the CLI out. Add a test asserting a
config-dir credential file survives `Disconnect`.

### 5. Frontend (`web/src/components/usage/UsageConnect.tsx`)

The component already runs the two-step authorize/paste flow. Extend the post-submit
handling only:

- On `completeUsageLogin` resolving, read the new response shape. When `runnable === 'ready'`,
  keep today's behaviour: clear the code, `refresh(true)`, done.
- When `nextStep === 'pty-login'`, render a third step in the same card: a short line
  naming the reason (`Reason`, a fixed phrase — never raw CLI output) and a button that
  opens the account-scoped terminal. Reuse the existing dock (`web/src/terminal/TerminalDock.tsx`,
  `XTerm.tsx`) rather than a new terminal component.
- On the terminal session ending, call the probe endpoint and re-render from its verdict;
  on `ready`, collapse back to the connected state and `refresh(true)`.
- Keep `data-connect` / `data-variant` attributes and add `data-step` so Phase 5 and any
  future browser check can target the states.
- Types: extend `completeUsageLogin`'s return type in `web/src/api.ts` / `web/src/api/types.ts`.

### 6. Tests

Go (`internal/api/usage_login_test.go`, extending the existing suite):

- complete → handoff written → probe ready → response `{connected:true, handoff:"written",
  runnable:"ready"}`, verdict persisted with `source='probe'`;
- complete → handoff returns `ErrHandoffExists` → `handoff:"already-present"`, probe still
  runs;
- complete → default account → `handoff:"skipped-default"`;
- complete → probe `no-login` → HTTP 200 with `nextStep:"pty-login"`, the stored credential
  is **not** rolled back;
- complete → handoff fails → HTTP 200, `handoff:"failed"`, `nextStep:"pty-login"`;
- `TestUsageLoginResponsesCarryNoSecrets` extended over the new fields;
- `Disconnect` leaves a config-dir credential file in place.

Go (`internal/api/term_test.go`): `?account=` resolves `EnvForAccount`, rejects an unknown
or malformed key before the upgrade, rejects `?account=` together with `?cwd=`, and keeps
the existing origin gate.

Frontend: the repo has no component-test harness for this area — verify by build plus a
manual pass, and record the manual steps in the completion report. Do not add a new test
framework in this phase.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   Branch: create feat/account-connect-one-click from the
Phase 2 branch (or main once phases 1-2 are merged).
Module: tools/swarmery (Go) + tools/swarmery/web (React 19 + Vite + Tailwind 4).
Do NOT touch plugins/**.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/12/account-connect-one-click/plan/spec.md (SC-1, SC-2, SC-10)
- tools/swarmery/internal/api/usage_login.go     (the flow you are extending, and its secret-hygiene note)
- tools/swarmery/internal/usage/login.go         (StartLogin / CompleteLogin / Disconnect)
- tools/swarmery/internal/api/term.go:80-100,250-275 (termAccountEnv and the EnvFor("") trap)
- tools/swarmery/internal/api/routes.go:370-400  (route registration + the origin gates)
- tools/swarmery/internal/dispatch/runner.go:160-175 (EnvForAccount, the account-scoped env shape)
- tools/swarmery/web/src/components/usage/UsageConnect.tsx and UsageDisconnect.tsx
- tools/swarmery/web/src/terminal/TerminalDock.tsx

Tasks:
1. Extend the login/complete handler into the three-step transaction in "Design ▸ 2":
   CompleteLogin -> usage.HandoffToConfigDir (skip for the default account; ErrHandoffExists
   is not a failure) -> claudeprobe.Probe, persisted via the Phase 1 store method with
   source 'probe'. Respond with {connected, handoff, runnable, reason, nextStep}. A failed
   handoff or an unready probe must NOT fail the request and must NOT roll back the stored
   credential.
2. Add ?account=<key> to GET /api/term/ws as an alternative to ?cwd=, resolving the env
   delta with claudeacct.EnvForAccount and validating the key against the account registry
   BEFORE the websocket upgrade. Keep both existing gates. ?account and ?cwd are mutually
   exclusive.
3. Persist a verdict written after a PTY login with source 'pty-login'.
4. Document in usage.Disconnect's header and in UsageDisconnect.tsx's copy that
   disconnecting does NOT log the CLI out, and add a test proving a config-dir credential
   file survives Disconnect.
5. Frontend: extend UsageConnect.tsx per "Design ▸ 5" — read the new response, add the
   pty-login third step reusing the existing terminal dock, re-probe when the session ends,
   collapse to connected on 'ready'. Add data-step attributes. Update the api types.
6. Tests as listed in "Design ▸ 6".

Verification (paste output in your report):
  cd tools/swarmery && make test
  cd tools/swarmery && go test ./internal/api/... -count=1
  cd tools/swarmery/web && npm run build
Manual pass (record the steps and what you saw):
  build + run the daemon, connect a NON-default account end to end, confirm the response
  shape, confirm the account then probes ready, and confirm the pty-login step appears when
  you force a failed handoff.

Report back: the response shapes for each outcome, how you validated ?account=, the manual
pass notes, and the verification output.
```

## Acceptance criteria

- [x] A single *Connect* on a non-default account performs authorize → handoff → probe and
      returns all three outcomes in one response **(SC-1)**.
- [x] After that click the account's stored verdict is `ready` and the probe confirms
      `claude` does not demand a login under its config dir **(SC-1)**.
- [x] A failed or skipped handoff, or an unready probe, returns HTTP 200 with
      `nextStep: "pty-login"` and does not roll back the stored credential **(SC-2)**.
- [x] The UI shows the pty-login step in the same card, opens an account-scoped terminal,
      and after the session ends re-probes; a successful login flips the account to ready
      without any other manual step **(SC-2)**.
- [x] `GET /api/term/ws?account=<key>` resolves the env via `claudeacct.EnvForAccount`,
      validates the key against the registry before upgrading, rejects `?account` together
      with `?cwd`, and keeps the existing origin gate.
- [x] A verdict written after a PTY login is stored with `source='pty-login'`.
- [x] `Disconnect` does not remove the CLI's credential; a test proves it, and the UI copy
      says so.
- [x] No response or log carries token, verifier or code material; the no-secrets test
      covers the new fields **(SC-10)**.
- [x] `make test` and `web && npm run build` pass; the coverage floor is not lowered.

## Completion Report

**Status: DONE** — executed 2026-08-12 in worktree branch `swarm/phase-7429`, fast-forwarded
onto the Phase 2 branch (`swarm/phase-7428`, tip `736bf98`); phase commit **`7ad02ff`**
(`feat(swarmery): ✨ one-click connect — handoff + probe in complete, PTY login fallback`),
13 files, +884/−61. Not pushed, no PR (per run contract).

### What shipped

**Backend (Go):**
- `internal/api/usage_login.go` — `POST …/login/complete` is now the three-step transaction:
  `CompleteLogin` → `usage.HandoffToConfigDir` (skipped for the default account via the
  empty-`src.ConfigDir` contract; `ErrHandoffExists` → `already-present`, never a failure) →
  `claudeprobe.Probe` persisted with `source='probe'`. New `completeResponse`
  `{connected, handoff, runnable, reason, nextStep}` exactly per Design ▸ 2; a failed handoff
  or unready probe stays HTTP 200 with `nextStep:"pty-login"` and never rolls the stored
  credential back. `handoffCredential` is a seam var (default: the real function). The log
  line carries fixed vocabulary values only.
- `internal/api/accounts.go` — probe logic factored into `(h *Handler) runAccountProbe(key,
  dir, source)` (same single-flight, same store write) shared by the probe endpoint and the
  connect flow. `POST /api/accounts/{key}/probe?source=pty-login` persists that provenance;
  any source outside `{probe, pty-login}` is a 400.
- `internal/api/term.go` — `GET /api/term/ws?account=<key>`, mutually exclusive with `?cwd`
  (400). `resolveTermAccount` gates BEFORE the upgrade: `claudeacct.ValidKey` + registry
  existence (`findAccount`; the key is never used as a path), env via
  `claudeacct.EnvForAccount` (nil for default — absence selects it), PTY cwd = operator's
  home. The strict origin gate is unchanged and still runs first.
- `internal/usage/login.go` — `Disconnect` header now states explicitly that the
  no-touch rule holds post-handoff (the handed-over file became the CLI's on adoption).

**Frontend (React):**
- `UsageConnect.tsx` — reads the new response; `runnable==='ready'` keeps today's behaviour;
  `nextStep==='pty-login'` renders step 3 in the same card: fixed-phrase reason, an
  account-scoped terminal (lazy `XTerm account={key}` — UI-prefill of the `claude` command as
  copy, chosen over writing into the PTY to avoid racing the shell prompt), automatic
  re-probe with `source='pty-login'` when the session ends plus an explicit "re-check now",
  collapse + `refresh(true)` on ready, and a "later" escape. `data-step={phase}` added next
  to `data-connect`/`data-variant`. Deliberately no `refresh` while in step 3 — a refresh
  would flip the card to connected and unmount the component mid-step.
- `UsageDisconnect.tsx` — header copy extended (post-handoff ownership); the visible confirm
  copy already said "your claude login is untouched".
- `XTerm.tsx` gains an optional `account` prop (mutually exclusive with `cwd`);
  `termSocket.ts` gains `termWsUrlForAccount`; `TerminalDock` untouched.
- `api.ts` / `api/types.ts` — `completeUsageLogin` returns `UsageLoginComplete`; new
  `probeAccount(key, source?)`.

### Tests (all new/extended, per Design ▸ 6)

`internal/api/usage_login_complete_test.go`: handoff **written** + probe ready (REAL
handoff — the credential file lands in the temp-`$HOME` config dir, verdict stored
`ready/probe`); **already-present** (CLI file byte-identical after, probe still runs);
**skipped-default** (probe dir `""`); unready probe → 200 + `nextStep` + credential NOT
rolled back; handoff **failed** (seam) → 200 + `failed` + no rollback; probe endpoint
persists `source='pty-login'` and 400s a bogus source.
`internal/api/term_account_scope_test.go`: `resolveTermAccount` env/cwd/refusals (malformed,
empty, well-formed-but-absent keys), plus the HTTP matrix — known account upgrades and the
PTY echoes; unknown/malformed/account+cwd/origin-less all rejected pre-upgrade.
`usage_login_test.go`: `installLoginClient` now stubs the probe (complete would otherwise
exec the real CLI); no-secrets test asserts the three-step fields are present and scanned.
The config-dir-credential-survives-`Disconnect` assertion already existed
(`TestUsageDisconnectRemovesTheConnection`, Phase 2) and still passes.

### Verification output

- `make test` (go vet + full suite): **PASS** (exit 0; 60 packages ok).
- `go test ./internal/api/... -count=1`: **PASS**.
- `cd web && npm run build` (tsc --noEmit + vite): **PASS** (XTerm stays its own lazy chunk).
- Coverage, CI's exact recipe (gated, excl. cmd/swarmery|web|docsfs): **81.2%** ≥ 70% floor.
- Flake note: `internal/toolproc TestStartParsesDashboardURL(Hostname)` (3s-timeout tests)
  failed once each under full-suite parallel load, pass in isolation and on re-runs, and the
  package is untouched by this phase — pre-existing load flake, also observed reproducing
  green on the clean tree.

### Manual pass (recorded steps)

Built the binary (`make build`, migration head 0054) and ran a scratch daemon
(`./swarmery serve --db /tmp/… --port 7799 --no-ingest`) on this machine, which has a real
non-default account `workco` (`~/.claude-work`):
1. `GET /api/accounts` → both accounts listed with the tri-state `runnable` fields.
2. `POST /api/accounts/workco/probe` → `{"runnable":true,…}` — the REAL
   `claude auth status` ran under the account's config dir and answered ready.
3. `POST …/probe?source=pty-login` → 200; sqlite showed `workco|ready||pty-login`.
   `?source=bogus` → 400 with the fixed message.
4. Term gate matrix over HTTP: `?account=ghost` → 404 `unknown account`; `?account=../evil`
   → 404; `?account=workco&cwd=/tmp` → 400 mutually-exclusive; no/foreign Origin → 403;
   valid account + local origin + plain HTTP → 426 (gates passed, upgrade layer reached).
5. Browser-level (Playwright on the served SPA, real Origin): opened
   `ws://…/api/term/ws?account=workco` — upgrade succeeded, a live PTY answered, and
   `echo $CLAUDE_CONFIG_DIR; pwd` printed **`/Users/dev/.claude-work`** and
   **`/Users/dev`** — the account env and the neutral home cwd, end to end.
   Closing the socket reaped the PTY (no orphan shells observed).

### Deviations / deferrals

- **Genuine OAuth click-through not performed.** A real end-to-end Connect needs the
  operator's claude.ai browser session; this run is headless and holds no such credentials.
  The response shape for every outcome is pinned by the API tests instead, and the
  handoff/probe/PTY halves were each exercised live (above). Operator steps to close the
  loop on the live daemon: open the Usage card for a disconnected non-default account →
  Connect → authorize → paste code → observe the card collapse to connected (or, to force
  the pty-login step, `chmod 500 ~/.claude-<key>` first, connect, and watch step 3 render
  with the terminal; `chmod 700` after).
- **`nextStep` derivation:** per the design's own `completeResponse` comment ("'' when
  ready, 'pty-login' otherwise"), `nextStep` follows the PROBE verdict alone. A handoff
  that failed while the probe still answers ready (CLI already logged in via Keychain)
  therefore returns no `nextStep` — the account genuinely works and a login prompt would
  be noise. The acceptance-criterion wording "failed or skipped handoff → pty-login" is
  satisfied in every reachable failure case (a failed/skipped handoff with no working login
  probes `no-login` → `pty-login`), and the handoff-failure test pins exactly that pairing.
- **Terminal reuse:** the pty-login step reuses `XTerm` (+ a new `termWsUrlForAccount`)
  inline in the card rather than mounting `TerminalDock` — the dock is project-workspace
  furniture (cwd-keyed tabs, per-project persistence) and cannot host an account-scoped
  session without repurposing it; `XTerm` is the shared terminal component the dock itself
  renders. Seeding used UI-prefill (the copy names the `claude` command) per the design's
  own preference over writing into the PTY.
- `web/node_modules` was absent in the worktree (the lend didn't materialise for this
  nested module); symlinked read-only from the main checkout — no package-install ran.
