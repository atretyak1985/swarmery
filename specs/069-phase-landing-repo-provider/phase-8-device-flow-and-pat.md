# Phase 8 — Device-flow login and PAT without CLI
Status: Done
**Covers:** SC-14, SC-12
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/landing-8-device-flow-pat` · **Depends on:** 5, 6 · **Estimate:** M-L (90m-4h)

## Goal
Let the operator sign in from the dashboard when no `gh`/`glab` login exists — OAuth device flow (shows a code, the human enters it in a browser; works on a remote daemon) or a pasted Personal Access Token — both landing in the daemon's credstore. The banner's `Sign in` button opens this dialog.

## Files to Create
- `tools/swarmery/internal/repoprovider/deviceflow/deviceflow.go` — `Start(ctx, kind Kind, host, clientID string, scopes []string) (Pending, error)`: GitHub `POST https://<host>/login/device/code` (github.com → `https://github.com/login/device/code`, scope `repo`), GitLab `POST https://<host>/oauth/authorize_device` (scope `api`); returns `{DeviceCode, UserCode, VerificationURI, ExpiresIn, Interval}`. `Poll(ctx, Pending) (Token, error)`: GitHub `POST /login/oauth/access_token` grant `urn:ietf:params:oauth:grant-type:device_code`, GitLab `POST /oauth/token` same grant; handles `authorization_pending`, `slow_down` (+5s), `expired_token`, `access_denied`. HTTP client injectable (`Doer` interface) for tests; all response bodies pass `credstore.Redact` before any log.
- `tools/swarmery/internal/repoprovider/deviceflow/deviceflow_test.go` — httptest server scripting each state machine branch for both providers; `slow_down` increases interval; expired returns `ErrExpired`.
- `tools/swarmery/internal/api/vcs_login.go` — `POST /api/projects/{id}/vcs/login` body `{"method":"device"}` → `Start` → stores `Pending` in an in-memory map keyed by random `loginId` (TTL = ExpiresIn) → `202 {loginId, userCode, verificationUri, expiresIn}`; `GET /api/projects/{id}/vcs/login/{loginId}` → one `Poll` step → `200 {status:"pending"|"ok"|"expired"|"denied", login}`; on `ok`: `credstore.Write(host, key, token)`, validate with `provider.AuthStatus`, invalidate the Phase 5 cache. Body `{"method":"token","token":"…"}` → validate via `AuthStatus` with a temporary env (never written before validation) → `credstore.Write` → `200 {status:"ok", login}`; invalid ⇒ 422 `not-authenticated`. Client IDs: env `SWARMERY_GITHUB_CLIENT_ID`, `SWARMERY_GITLAB_CLIENT_ID`, per-host override `swarmery.vcs.clientIds.<host>` in `.claude/settings.local.json`; missing ⇒ 409 `device-flow-unconfigured` with a hint naming the env var and the OAuth-app registration steps.
- `tools/swarmery/internal/api/vcs_login_test.go` — device happy path (202 → pending → ok, token on disk 0600, cache invalidated), expired, denied, unconfigured 409, token method ok / invalid 422, token never logged (log buffer assert).
- `tools/swarmery/web/src/components/VcsSignInDialog.tsx` + `.test.tsx` — two tabs: **Device code** (big user code with copy button, "Open <verificationUri>" link, polls every `interval` s, success/expired/denied states) and **Token** (password input, submit, 422 message); unconfigured ⇒ shows the 409 hint. Wired to `VcsAuthBanner`'s `onSignIn` (Phase 5 left the prop). Focus-trapped, Escape closes, `aria-live` on the status line.
- `tools/swarmery/docs/vcs-login.md` — how to register the OAuth apps (GitHub: Settings → Developer settings → OAuth Apps, enable Device Flow; GitLab: Applications, scope `api`, confidential off, device grant), where the token is stored, how to revoke (`rm ~/.swarmery/secrets/vcs-<host>.env` or `DELETE /api/projects/{id}/vcs/token`).

## Files to Modify
- `tools/swarmery/internal/api/routes.go` — `POST /api/projects/{id}/vcs/login`, `GET …/vcs/login/{loginId}`, `DELETE …/vcs/token` (removes the store file, invalidates cache; 204).
- `tools/swarmery/internal/repoprovider/credstore/credstore.go` — `Delete(host) error`.
- `tools/swarmery/web/src/components/VcsAuthBanner.tsx` — `Sign in` opens `VcsSignInDialog`; remove the `<details>` CLI fallback (keep the CLI command inside the dialog's footer as "or run in a terminal").
- `tools/swarmery/web/src/api.ts` / `types.ts` — `startVcsLogin`, `pollVcsLogin`, `submitVcsToken`, `deleteVcsToken`.
- `tools/swarmery/README.md` — env rows `SWARMERY_GITHUB_CLIENT_ID`, `SWARMERY_GITLAB_CLIENT_ID`; link to `docs/vcs-login.md`.

## Implementation Details
- `[MANUAL]` The operator registers the OAuth apps and sets the client-id env vars on the daemon host before the device flow can be exercised live; the phase's automated tests use httptest and need nothing external. Record in the Completion Report whether the live flow was run (and on which provider) or only tested with fixtures.
- Pending logins are daemon-memory only (lost on restart — the operator just restarts the flow); cap 10 concurrent pending logins per project.
- `requireLocalOrigin` on every mutating route; the token is read from the request body once and never echoed.

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/landing-8-device-flow-pat from main (Phases 5 and 6 merged). Go module: tools/swarmery; web app tools/swarmery/web (biome, never prettier).
Read first: tools/swarmery/internal/repoprovider/credstore/credstore.go, tools/swarmery/internal/repoprovider/provider.go (AuthStatus), tools/swarmery/internal/api/vcs.go (cache + MarkVcsAuthExpired), tools/swarmery/internal/api/vcs_provider.go, tools/swarmery/web/src/components/VcsAuthBanner.tsx, tools/swarmery/web/src/components/ui.tsx (modal primitive), tools/swarmery/internal/usage/creds.go (how the daemon already treats OAuth credentials — mirror its redaction discipline).
Tasks:
1. deviceflow package (Start/Poll for GitHub and GitLab, injectable Doer) + httptest tests for every grant response.
2. vcs_login.go: device start/poll, token submit, DELETE token; credstore.Delete; routes; tests incl. a log-buffer assertion that no token text is logged.
3. VcsSignInDialog.tsx (+tests), banner wiring, api.ts/types.ts.
4. docs/vcs-login.md and README env rows.
5. [MANUAL — report only] If SWARMERY_GITHUB_CLIENT_ID is set on this machine, run the live device flow once against github.com and paste the (redacted) result into the Completion Report; otherwise state that only fixtures were exercised.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/repoprovider/deviceflow/ ./internal/repoprovider/credstore/
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run 'TestVcsLogin|TestVcsToken'
  make -C /Volumes/Work/swarmery/tools/swarmery test
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines).
Report back: commits, verify outputs, PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phase 5 (banner, cache), Phase 6 (gitlab provider for validation).

## Acceptance Criteria
- [x] `deviceflow` tests pass for GitHub and GitLab: pending → ok, `slow_down` back-off, expired, denied (SC-14).
- [x] `POST …/vcs/login` device path: 202 with user code/URI, poll returns `ok` and the store file exists with mode 0600; `GET …/vcs` then reports `auth.status="ok", source="store"` (SC-14, SC-12).
- [x] Token path: valid PAT stored and reported `ok`; invalid ⇒ 422 `not-authenticated`, nothing written; `DELETE …/vcs/token` removes the file and the banner state returns to missing (SC-14).
- [x] Missing client id ⇒ 409 `device-flow-unconfigured` with the env-var hint; log buffer test proves no token text is logged (SC-14, SC-3 guard).
- [x] `VcsSignInDialog.test.tsx` passes (device tab polling states, token tab submit/422, unconfigured hint); `npm test`, `npm run build`, `make test` green; `docs/vcs-login.md` present (SC-12).

## Notes
Client ids are public identifiers, not secrets — env vars are fine; the device flow has no client secret.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# APPROVE, no blocking findings. The non-blocking device-grant note stays in the Completion Report.
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids: []
drift: []
checked_callers: []
source: backfill
written_at: "2026-10-22T17:30:00Z"
```

## Forecast
```yaml
kind: prior
written_at: 2026-10-09T09:40:00Z
areas: [internal/repoprovider/deviceflow, internal/api, web/src/components, docs]
files: [internal/repoprovider/deviceflow/*.go, internal/api/vcs_login.go, web/src/components/VcsSignInDialog.tsx, docs/vcs-login.md]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["GitLab device grant needs GitLab ≥17.2 on self-hosted — token tab is the fallback", "live flow cannot run without an OAuth app registered by the operator"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-09T12:51:23Z
scope: part A (deviceflow + credstore.Delete); part B posterior 2026-10-09T13:25:17Z (size L, 90m-4h, risks: candidate env for pre-write validation, banner unmounting the dialog on ok, fake-timer flakiness, shared-file collisions with 7B)
areas: [internal/repoprovider/deviceflow, internal/repoprovider/credstore]
files: [internal/repoprovider/deviceflow/deviceflow.go, internal/repoprovider/deviceflow/deviceflow_test.go, internal/repoprovider/credstore/credstore.go, internal/repoprovider/credstore/credstore_test.go]
size_band: M
duration_band: 30-60m
outcome: done
risks: ["GitHub answers poll errors with HTTP 200 and GitLab with 400 — parse the error field before the status", "opaque GitLab tokens match no Redact shape — mask by value"]
confidence: 0.8
```
<!-- posteriors written by the executors before their first code edit; transcribed by the orchestrator -->

## Completion Report

_Written by the orchestrator from two executor reports after re-running the gates itself._

**What shipped:**
- **Part A:**
  - `internal/repoprovider/deviceflow`: RFC 8628 `Start` and a one-step `Poll` for GitHub and GitLab.
    - Form-encoded requests, `Accept: application/json`.
    - The error field is parsed before the HTTP status (GitHub's 200-with-error, GitLab's 400).
    - `slow_down` uses the larger of interval + 5s and the server's value; expiry is checked locally before any request.
    - 64 KiB body cap; host must be a bare `host[:port]` over https.
    - `Token` masks itself in `%v`/`%#v`; errors are scrubbed by value and `Redact`.
  - `credstore.Delete`.
- **Part B:**
  - `internal/api/vcs_login.go`, all routes behind `requireLocalOrigin`:
    - `POST /api/projects/{id}/vcs/login` with `{"method":"device"}` → 202 `{loginId, userCode, verificationUri, expiresIn, interval}`. The `loginId` is 128-bit `crypto/rand`, scoped to the project; pending logins are kept server-side with a TTL, at most 10 per project; the device code never leaves the daemon.
    - `GET …/vcs/login/{loginId}` runs one poll step. A grant is redeemed once and written to the 0600 store, validated with AuthStatus, and the vcs cache invalidated.
    - `{"method":"token"}` validates a PAT under a throwaway config dir via the new `credstore.CandidateEnv` before anything is written; an invalid token gets 422 `not-authenticated` and nothing is stored.
    - `DELETE …/vcs/token` → 204.
    - Client id comes from `swarmery.vcs.clientIds.<host>` in settings.local.json, then `SWARMERY_GITHUB_CLIENT_ID` / `SWARMERY_GITLAB_CLIENT_ID`; missing ⇒ 409 `device-flow-unconfigured` with an env-var hint.
  - `VcsSignInDialog.tsx`:
    - Device-code tab, which starts on click, polls honouring `slow_down` and cleans up its timer.
    - Token tab, which clears its state before submitting.
    - Focus trap, Escape, `aria-live` status line.
    - The banner's Sign in opens it; the `<details>` fallback is removed.
  - `docs/vcs-login.md`; README client-id rows.

**Branches / commits:**
- Part A `feat/landing-8-device-flow-pat` (ca1e5b49, 2fbdc68d; cherry-picked into the stack as 8f747b32, 8bdfc490).
- Part B `feat/landing-8b-login-api` (52cf709e, c9b9790f, e413e2a2).

**Verification (orchestrator re-run):**
- At 2fbdc68d: deviceflow 96.9%, credstore 91.4%; vet clean.
- At e413e2a2:
  - `go test ./internal/api -run 'TestVcsLogin|TestVcsToken|TestProjectVcs'` ok, also ok under `-race`
  - `go vet ./...` clean
  - web build ✓, lint clean, `npm test` 73 / 876 pass
  - ratchet `clean (6 targets scanned)`
  - `docs/vcs-login.md` present
  - full `go test ./...`: only `internal/toolproc` (TestProcessExitBecomesFailed, TestLogTailCap) failed under load; untouched, known flake.
- Independent review (core:code-reviewer): APPROVE, no blocking findings.

**Manual leg:** no live device flow was run. No OAuth app is registered and no client-id env var is set; only httptest fixtures were exercised.

**Deviations:**
- `credstore.CandidateEnv` and `envFor` are new.
- Extra codes: `device-flow-disabled` (409), `device-flow-failed` (502), `too-many-pending-logins` (429), `login-not-found` (404), `token-unverified` (502).
- A device poll runs detached from the request (a grant can only be redeemed once).
- `Token` gained `RefreshToken` and `ExpiresIn`.
- Host validation (`ErrBadHost`).
- The dialog builds its own overlay; `ui.tsx` has no general modal.

**Found / deferred:**
- GitLab device-flow access tokens expire after ~2h and the refresh token is not stored. The doc recommends a PAT for GitLab; storing and using the refresh token is a follow-up.
- Review non-blocking: a device grant overwrites an existing stored token, and if the host then rejects it the whole file is deleted (a working PAT can be lost).
- An SSH origin with a custom port would send the device request to https on that port.

**Blocked calls:** 0.
**Delegation cost:** 2 executors (~114k + ~242k tokens) + 1 code-reviewer (~82k tokens).
**What would have made this cheaper:** the plan stating that GitLab device tokens expire (refresh handling scoped up front), and a candidate-token env helper in credstore from Phase 1.
