# Phase 11 — Origin-less requests need link auth
Status: Done
**Covers:** SC-20
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/originless-auth` · **Depends on:** 6, 10 · **Estimate:** 1 day
**Verify:** normal
**Review:** on

## In plain words

The dashboard's server trusts any request that does not come from a web browser. Any program on the machine, including one run by another user, can therefore create a scheduled job that runs commands, or approve an agent's pending request. If the server is ever exposed on the network, anyone on that network can do the same. After this phase such requests must carry the same signed proof the Claude Code add-on now uses. The server also refuses to listen on a network address unless that proof is set up. Every tool in this repository that talks to the server (the menu-bar companion, the command-line helper, the hook scripts) is updated in the same change, so nothing that works today stops working. The menu-bar companion will also open only safe kinds of links.

## Goal

Close M-2 (D2) and L-1.

## Files to Modify

- `tools/swarmery/internal/api/origin.go` `requireLocalOrigin` (`:226-235`): when `Origin` is absent, require valid link auth (`internal/linksig` from phase 6: signed, or the legacy bearer during the transition) and answer 401 otherwise. Update the package doc (`:24-28`). Browser requests are unchanged. `GET`s are unaffected; only routes wrapped in `requireLocalOrigin` (mutations + the two WS upgrades) change.
- `tools/swarmery/cmd/swarmery/main.go` (`--bind` `:1748`, `addr` `:2813`): when the bind host is not loopback and no link token exists (`link.EnsureToken` is NOT called implicitly), refuse to start with a clear message.
- Clients: find **every** Origin-less mutating client by grep (record the command output in the report):
  - `grep -rnE "127\.0\.0\.1|localhost" plugins scripts tools/notch/Sources tools/swarmery/internal tools/swarmery/cmd --include=*.sh --include=*.ts --include=*.swift --include=*.go --include=*.json`, filtered to non-GET methods (`-X POST|PUT|PATCH|DELETE`, `httpMethod`, `http.NewRequest(` with a non-GET method).
  - Known at plan time:
    - `tools/notch/Sources/SwarmeryNotch/Daemon/DaemonClient.swift:177` (POST): sign with CryptoKit HMAC (system framework, so `dependencies: []` holds), reading `~/.swarmery/link-token`.
    - `tools/swarmery/internal/hookshim/shim.go` (already signed by phase 6).
    - `cmd/swarmery` subcommands that call the daemon (`swarmery console`, `account`, …): a shared signed client in `internal/linksig`.
    - `plugins/core/templates/routines/ci-and-pr-watch.json`.
    - `plugins/core/hooks/session-context-bridge.sh`.
    - any routine/skill script that POSTs.
  - Shell clients sign through a new `swarmery api <METHOD> <path> [--data @file]` subcommand (so no hook reimplements HMAC in bash). The hook calls it when the binary is on PATH and skips quietly otherwise (it already treats an unreachable daemon as best-effort).
- `tools/notch/Sources/SwarmeryNotch/Core/TerminalFocus.swift` (`:35-36`, `:94-95`): open `focusUrl` only when its scheme is `warp` or `https`; otherwise ignore it and log.
- Docs: `tools/swarmery/README.md` / the docs that describe `--bind` and the trust model; `tools/notch/README.md`.
- Versions: core (if hooks or templates change), next at landing; notch has no plugin.json (its release tag is separate, not this PR).

## Copy-paste Agent Prompt

```
Require link auth for mutating requests that carry no Origin, and update every in-repo client in the same change. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/originless-auth, based on main after phases 6 and 10 merged. Public repo: PR text says "non-browser clients authenticate to the daemon", with no exploit recipe; never reference SECURITY-AUDIT-2026-10-22.md.

Read first: tools/swarmery/internal/api/origin.go (whole), internal/api/link.go, internal/linksig (from phase 6), cmd/swarmery/main.go (lines 1740-1760, 2800-2820, and the subcommand dispatch near line 140), tools/notch/Sources/SwarmeryNotch/Daemon/DaemonClient.swift, tools/notch/Sources/SwarmeryNotch/Core/TerminalFocus.swift, tools/notch/Package.swift, plugins/core/hooks/session-context-bridge.sh, plugins/core/templates/routines/ci-and-pr-watch.json.

Tasks:
1. Run the client grep from this doc, classify every hit (mutating or not), and paste the list into Notes. Each mutating client becomes one checkbox under "Client list" in Acceptance Criteria (edit this doc to add them before you change any code).
2. Tests FIRST: an Origin-less POST /api/routines with no auth gives 401; with a valid signature it is accepted; the legacy bearer is still accepted; a browser-Origin request is unchanged; a non-loopback --bind without a token refuses to start. Confirm they FAIL now.
3. Implement the origin.go and main.go changes. The tests pass.
4. Add `swarmery api` (signed client) with tests; migrate the shell and JSON clients to it; Go subcommands use internal/linksig directly.
5. notch: CryptoKit-signed requests plus the focusUrl scheme allowlist, with swift tests in tools/notch/Tests/SwarmeryNotchTests.
6. Live check: scripts/tests/live-originless-auth.sh. Isolated daemon (port 7796, scratch DB/HOME with a link token), then: a raw curl POST without auth gets 401; `swarmery api POST /api/routines …` against :7796 succeeds; one migrated hook script, run with SWARMERY_PORT=7796, succeeds; `swarmery serve --bind 0.0.0.0 --port 7797` with an empty HOME refuses to start. Never use :7777.
Do NOT: require auth on GETs; drop legacy bearer acceptance (a follow-up removes it after a release); add Swift package dependencies.

Verify (each is one command):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -timeout 30m
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/linksig/... ./cmd/swarmery/...
- swift test --package-path /Volumes/Work/swarmery/tools/notch
- bash /Volumes/Work/swarmery/scripts/tests/run-suites.sh
- make -C /Volumes/Work/swarmery/tools/swarmery test
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- bash /Volumes/Work/swarmery/scripts/tests/live-originless-auth.sh

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when every other criterion is ticked. After the live check, tick it and append the evidence under "### Live check <date>" immediately. Then fill ## Completion Report (what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the full client list, and the live-check evidence.
```

## Dependencies

Phase 6 (`internal/linksig`, signed hookshim). Phase 10 (both edit `origin.go`/`routes.go`/`main.go`; serialising avoids conflicts).

## Acceptance Criteria

- [x] the client grep output and its classification are pasted in Notes, and one "Client list" checkbox per mutating client was added below before any code change
- [x] Origin-less mutation tests (401 without auth, signed accepted, bearer accepted, browser unchanged) failed before the change and pass now: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -run Origin -timeout 30m` exits 0
- [x] `swarmery serve` refuses a non-loopback `--bind` without a link token (test)
- [x] `swarmery api` signs requests (tests); every shell/JSON client uses it
- [x] notch signs its POSTs and opens only `warp://`/`https://` focus URLs: `swift test --package-path /Volumes/Work/swarmery/tools/notch` exits 0
- [x] Client list (one checkbox per mutating client found in task 1, below this line; the swarmery-link mod uses only /api/link/* and needed no change)
  - [x] notch `DaemonClient.swift` POSTs signs (or calls `swarmery api`)
  - [x] notch `WSStream.swift` `/api/ws` upgrade signs (or calls `swarmery api`)
  - [x] `internal/console/httpclient.go` (console/status) signs (or calls `swarmery api`)
  - [x] `cmd/swarmery/triage_cli.go` signs (or calls `swarmery api`)
  - [x] `internal/hookshim` signs (or calls `swarmery api`)
  - [x] `plugins/core/templates/routines/ci-and-pr-watch.json` signs (or calls `swarmery api`)
  - [x] `plugins/jira-pack/skills/swarmery-board-card/SKILL.md` signs (or calls `swarmery api`)
  - [x] `scripts/tests/live-link-signed.sh` signs (or calls `swarmery api`)
  - [x] `scripts/tests/live-daemon-hardening.sh` signs (or calls `swarmery api`)
  - [x] `tools/swarmery/docs/vcs-login.md` signs (or calls `swarmery api`)
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test`, `bash /Volumes/Work/swarmery/scripts/tests/run-suites.sh` and scan-flavor pass
- [x] live check on an isolated daemon (ports 7796/7797): `bash /Volumes/Work/swarmery/scripts/tests/live-originless-auth.sh` exits 0 (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main — #655, merged 2026-10-23T07:39Z (edbdea9c)
- [x] [MANUAL] after deploy, the installed notch resolves an approval against the live daemon, and the dashboard's own writes still work

## Notes

### Client inventory (from the executor's report, 2026-10-22)

The plan's literal grep found 12 hits, but it misses clients that build the daemon URL from a variable. A wider search was run as well, covering `7777|SWARMERY_URL|SWARMERY_PORT|baseURL`, `http.NewRequest*` with non-GET methods, `curl -X/-d`, and `POST|PATCH … /api/` in plugin markdown. Raw grep output: `scratchpad/client-grep.txt`.

| # | Client | Mutating / upgrade call | Change |
|---|---|---|---|
| 1 | `tools/notch` `DaemonClient.swift` | POST `/api/approvals/{id}` (approve/deny), `/api/sessions/{id}/stop`, `/api/sessions/{id}/kill` | New `Daemon/LinkSigner.swift` (CryptoKit HMAC, no new dependencies). `post()` signs every request. |
| 2 | `tools/notch` `WSStream.swift` + `App.swift` | GET `/api/ws` upgrade | Each connect attempt gets a freshly signed handshake `URLRequest`. |
| 3 | `internal/console/httpclient.go` (`swarmery console`, `swarmery status`) | POST approvals, POST `/api/dispatch/pause`, `/api/ws` dial | Uses `linksig.NewClient`, and the WS dial carries a signed header. |
| 4 | `cmd/swarmery/triage_cli.go` (`swarmery triage run`, a routine step) | POST `/api/triage/runs` | Uses `linksig.NewClient`. |
| 5 | `internal/hookshim` (`swarmery hook`) | POST `/api/hooks/*` | Already signed in phase 6. It now shares `linksig.ReadKeyFile`/`NewNonce`. Fixed a double check: these routes sit behind both the new gate and hookAuth, and verifying the signature twice tripped the replay cache. The gate's result now travels in the request context. |
| 6 | `plugins/swarmery-link` mod | `/api/link/*` only | No change (not behind `requireLocalOrigin`). |
| 7 | `plugins/core/templates/routines/ci-and-pr-watch.json` | install instructions `curl -X POST /api/routines` | Now `swarmery api POST /api/routines --data @file`. core 3.16.1 → 3.17.1 (renumber at landing; main is 3.17.0). |
| 8 | `plugins/jira-pack/skills/swarmery-board-card/SKILL.md` | agent POST/PATCH `/api/board/tasks` | Now `swarmery api POST/PATCH …`. `swarmery` missing, exit 2, or a 401 all count as "daemon unavailable". The `DRY-RUN board` prefixes are unchanged. jira-pack 0.7.0 → 0.7.1. |
| 9 | `scripts/tests/live-link-signed.sh` | approve POST | Now `swarmery api`. |
| 10 | `scripts/tests/live-daemon-hardening.sh` | serena start/POST, two 413 bodies, idle `/api/ws` | Signed with a stdlib-python HMAC helper. |
| 11 | `tools/swarmery/docs/vcs-login.md` | `curl -X DELETE …/vcs/token` | Now `swarmery api DELETE …`. |

Read-only callers, unaffected:
- `plugins/core/hooks/session-context-bridge.sh` (GET handoffs)
- `plugins/core/hooks/pre-model-switch.sh` (GET validation)
- `area-lessons` SKILL (GET)
- `install-swarmery.sh` and the guides (GET health)
- `installer` and `version` (GET)

Out of scope:
- `verify` prompts/runner only *deny* curl to the daemon.
- `decide/local.go`, notify, usage and deviceflow call other servers, not the daemon.
- Browser SPA requests carry an Origin and still go through the origin fence. The plain GET exemption keeps the same-origin vcs login poll working.

### Live check 2026-10-23

Re-run by the orchestrator on the branch rebased onto main b0180f8a (commit 96aa09c8): `bash scripts/tests/live-originless-auth.sh` exit 0.

```
PASS the loopback daemon minted its link token
PASS raw Origin-less POST without auth (401)
PASS the refused POST created nothing
PASS swarmery api POST /api/routines (signed): {"id":"R-8yl4bp","projectId":null,"name":"live-originless","…
PASS the signed POST created one routine
PASS browser POST with the daemon's own Origin (201)
PASS foreign Origin (403)
PASS plain GET needs no credential (200)
PASS hook shim (SWARMERY_PORT=7796) accepted: 2026-10-23T06:40:53Z event=stop tool= outcome=http-202
PASS serve --bind 0.0.0.0 with an empty HOME refused (exit 1): error: --bind "0.0.0.0" makes the daemon reachable beyond this machine, and no link token exists at /var/folders/bj/lktlm7dd38lc_zh1160136k0
PASS the refused serve minted no token
live-originless-auth: all assertions held
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [tools/swarmery/internal/api, tools/swarmery/cmd/swarmery, tools/notch/Sources, plugins/core/hooks, plugins/core/templates]
files: [tools/swarmery/internal/api/origin.go, tools/swarmery/cmd/swarmery/main.go, tools/notch/Sources/SwarmeryNotch/Daemon/DaemonClient.swift, tools/notch/Sources/SwarmeryNotch/Core/TerminalFocus.swift]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["a client missed by grep breaks after deploy", "installed notch binary is older than the daemon until a notch release", "routine templates already seeded in consumer DBs still post unauthenticated"]
confidence: 0.55
```

## Completion Report

**What shipped.** Non-browser clients now authenticate to the daemon.
- **The gate.** In `requireLocalOrigin`, an Origin-less write or upgrade needs link auth: Swarmery-HMAC or, during the transition, the legacy bearer token. Otherwise it gets 401, or 503 when no link is attached. A browser Origin keeps the existing fence (403 when foreign), and plain GETs stay open.
- **One authenticator.** `linkAuth` and the gate share `authenticateLink`, so a signed request is verified once and link answers are still signed.
- **Bind check.** `serve --bind <non-loopback>` refuses to start unless `~/.swarmery/link-token` exists.
- **Signed client and `swarmery api`.** New `internal/linksig/client.go` (`KeyPath`, `ReadKeyFile`, `NewNonce`, `SignRequest`, `Transport`, `NewClient`, `Header`), and a new `swarmery api <METHOD> <path> [--data]` subcommand.
- **Clients.** console, triage run and notch (CryptoKit) now sign.
- **Smaller changes.**
  - The serena proxy strips `Authorization` before relaying upstream.
  - notch opens focus URLs only for `warp`/`https`.
  - Docs updated: README trust model, `vcs-login.md`, the help text.
- **Tests.** The api package `TestMain` switches the gate off for older tests, which send no credential. The new tests switch it back on.

**Files.**
- Go: `api/{origin,link,tools_embed}.go`, `link/{auth,token}.go`, `linksig/client.go`, `console/httpclient.go`, `hookshim/shim.go`, `cmd/swarmery/{main,triage_cli,api_cli}.go`.
- Swift: `Daemon/{LinkSigner,DaemonClient,WSStream}.swift`, `App.swift`, `Core/TerminalFocus.swift`.
- Plugins: core template + 3.17.1; jira-pack SKILL + 0.7.1.
- Scripts: `live-originless-auth.sh` (new), `live-daemon-hardening.sh`, `live-link-signed.sh`.
- Tests: `originless_auth_test.go`, `serve_bind_test.go`, `api_cli_test.go`, `linksig/client_test.go`, `console/httpclient_test.go`, `LinkSignerTests.swift`.
- No commits.

**Where reality diverged.**
- No hook shell script needed migrating; both shell hooks only read. The live check exercises the Go hook shim instead.
- The plan's literal grep misses clients that build the URL from a variable. A wider grep found jira-pack, vcs-login.md and the two live scripts.
- Additions beyond the plan, each needed for correctness:
  - the double-verify fix on the hooks routes;
  - the plain-GET exemption, because a same-origin browser GET carries no Origin;
  - the serena `Authorization` strip.

**Deferred / risks.**
- An installed notch older than this change stops resolving approvals until a notch release ships.
- Routine rows already seeded in consumer databases that `curl` a write will get 401.
- Responses on non-link routes are unsigned: a process squatting on the port can still lie to notch or console, but it cannot learn the token or forge writes.
- The full `make test`, `run-suites.sh` and the two migrated live scripts were not run.

**Blocked calls.** The worktree guard refused 4 composite shell or heredoc edits as "too complex to verify"; each was redone with the Edit tool. No other refusals.

**Delegation cost.** One leaf executor, no subagents, about 125 tool calls. Wall-clock: about 2 h, including one 5-minute `internal/api` test run.

**What would have made this cheaper.** The plan could have said up front that about 108 api test files make Origin-less writes, that the hooks routes are double-wrapped, and that same-origin GETs carry no Origin. All three were found only by reading the code.

**Landing (2026-10-23).** The branch existed only in the backup bundle. It was restored, and its one own commit (a4fcbebf) was cherry-picked onto main. Conflicts were resolved as follows:
- core/marketplace → 3.24.1;
- `cmd/swarmery/main.go` keeps both main's `ghinbox`/`rescrub`/`workaround-backfill` and this phase's `api`, plus both `SetDaemonPort` and `checkBindAuth`;
- the verify/phaserun deny-list files took main's version, because main already denies `swarmery api` through `claudeflags.DaemonDenyRules`.

The result was rebased onto b0180f8a → 96aa09c8 and pushed as `fix/originless-auth`, **PR #655**.

**Gates on the rebased branch:**
- `go test ./... -timeout 30m`: every package ok;
- web `npm test`: 125/125 files, 1242 tests;
- `make build`: ok;
- `swift test`: 112/0;
- `run-suites.sh`: 51/1 — the one failure is mods-ci on the local CLI 2.1.309, which passes on CI's pinned 2.1.302;
- scan-flavor clean; check-plugin-versions, apply-counts, check-coverage and validate-agent-refs ok; shellcheck clean;
- live check 11/11.

Review: the third review round PASSed on 2026-10-22. The rebase changed only conflict resolutions.

**Blocked calls:** the verification agent's run of the live script was refused by the auto-mode classifier; the orchestrator ran it (the operator approved live checks).

**Delegation cost:**

| agent | wall-clock |
|---|---|
| verification-agent | ~28 min |

**What would have made this cheaper:** the verification brief should have required saving each gate's full output to a file, because its first report could not name a single failing test.
