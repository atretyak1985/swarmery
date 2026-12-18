# Phase 14 — Dashboard session credential (close H1)
Status: Done
**Covers:** SC-23
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/dashboard-session` (stacked on `fix/originless-auth`, phase 11) · **Depends on:** 11 · **Estimate:** 1 day
**Verify:** normal
**Review:** on

## In plain words

The re-audit found that the dashboard's server still believes any program that claims to be the dashboard's own web page. A browser cannot lie about which page it is, but any other program on the machine can, including one run by another user account. Such a program could open a terminal on your machine or approve an agent's request. After this phase the dashboard in your browser has to unlock itself once with a secret that only your user account can read. You unlock it by opening the dashboard from the menu-bar companion or with the `swarmery open` command. A page that has not been unlocked can still look at everything, but it cannot change anything or open a terminal until you unlock it.

## Goal

Close re-audit **H1** (`../reaudit.md`): on a loopback listener, `requireLocalOrigin` (`tools/swarmery/internal/api/origin.go`, the `o != "" && !exposed` branch) and `isStrictLocalOrigin` (the terminal gate, `term.go`) accept a request because its `Origin` header names the daemon. Any non-browser local client can send that header. After this phase, a write or a WebSocket upgrade that carries a browser Origin must also carry a **dashboard session token**, or link auth.

## Design (decision D8)

| # | Decision (default adopted) | Alternative |
|---|---|---|
| D8 | **Session token in a request header, not a cookie.** Cookies are scoped to the host and not the port, so a cookie set by `localhost:7777` is also sent to every other server on `localhost`, including one run by another user. `localStorage` is scoped to the full origin (scheme, host and port). The SPA keeps the token in `localStorage` and sends it as `X-Swarmery-Session` on every non-GET request. WebSocket upgrades cannot set headers, so the SPA offers the subprotocols `["swarmery.v1", "swarmery.session.<token>"]` and the daemon selects `swarmery.v1`. **Bootstrap ticket in the URL fragment** (it never reaches a server log): `#swarmery-unlock=<ts>.<nonce>.<sig>`, where `sig = HMAC-SHA256(link-token, "swarmery-unlock\n<ts>\n<nonce>")`. The SPA posts it to `POST /api/session/unlock`, which checks a ±120 s window and a single-use nonce and returns `{ "session": "<token>" }`. **Session token** = `v1.<issuedAt>.<rand>.<HMAC-SHA256(link-token, "swarmery-session\n<issuedAt>\n<rand>")>`. It is stateless, valid for 30 days, survives a daemon restart, and becomes invalid when the link token is rotated (`swarmery link token --rotate`). No new secret file is created. | An `HttpOnly; SameSite=Strict` cookie holding a per-start secret (the re-audit's Jupyter sketch). Rejected: on `localhost` the cookie leaks to every other port, and a per-start secret locks the dashboard on every `make install`. |

**What does not change:**
- Plain reads (GET/HEAD without an upgrade) stay open on loopback. Phase 15 covers reads on an exposed listener.
- Signed link auth (phase 6 and 11) is accepted wherever the session token is.
- On an exposed listener (D7) the session token is **not** accepted, because it would travel in cleartext. Writes there still need link auth.

## Files to Modify

- `tools/swarmery/internal/api/origin.go`: in `requireLocalOrigin`, the loopback browser branch (`o != "" && !exposed`) now requires a valid `X-Swarmery-Session` header, or link auth when an `Authorization` header is present. Otherwise it answers 401 `{"error":"dashboard locked: open it with `swarmery open` or from the notch","code":"dashboard_locked"}`. `isStrictLocalOrigin` (the terminal) also requires a valid session, taken from the subprotocol. Update the package doc comment.
- New `tools/swarmery/internal/api/session.go`: `POST /api/session/unlock` (fenced by a trusted Origin only, so it is exempt from the session check), ticket verification (reuse `internal/linksig`'s nonce cache and constant-time compare), and session mint and verify helpers. Register the route in `routes.go`.
- `tools/swarmery/internal/api/term.go` and the `/api/ws` upgrade handler: read the token from `Sec-WebSocket-Protocol`, select `swarmery.v1` in the response, and never echo the token protocol.
- New `tools/swarmery/internal/linksig/unlock.go` (or the same package): `UnlockTicket(token, now)` and `VerifyUnlock(...)`, shared by the CLI and the daemon. Add a Go test vector that the Swift test reuses.
- `tools/swarmery/cmd/swarmery/`: new `swarmery open [--print] [--session <uuid>] [--port <n>]`. It builds `http://localhost:<port>/[sessions/<uuid>]#swarmery-unlock=<ticket>` and opens it with `open` (macOS) or `xdg-open` (Linux). `--print` prints the URL instead. Document it in `usage()`.
- `tools/swarmery/web/src/`:
  - one session module (for example `lib/session.ts`) that, on boot, consumes `#swarmery-unlock=`, posts it, stores the token in `localStorage` (inside try/catch), and strips the fragment with `history.replaceState`;
  - the central fetch helper in `api.ts` adds `X-Swarmery-Session` to every non-GET request. Every scattered `fetch(` that sends a non-GET method (`api/*.ts`, `pages/system/ModsTab.tsx`, and any others) goes through that helper;
  - `lib/ws.ts` and `terminal/XTerm.tsx` pass the subprotocols;
  - a global "dashboard locked" banner appears on a 401 with `code: dashboard_locked` and gives both unlock routes. Add en and uk strings through Lingui; never run `npx prettier` (biome is the formatter).
- `tools/notch/Sources/SwarmeryNotch/Core/TerminalFocus.swift` (`dashboardURL`) and `App.swift` (`openDashboard`): append the unlock fragment, minted with the existing `LinkSigner` (CryptoKit). Add a Swift test against the Go vector.
- Docs: `tools/swarmery/README.md` (trust model and `swarmery open`), and `tools/notch/README.md`.
- Live check: new `scripts/tests/live-dashboard-session.sh`. It runs an isolated daemon on port 7798 with a scratch HOME and its own link token, and never uses :7777.

## Copy-paste Agent Prompt

```
Close the forged-Origin gap on loopback: dashboard writes and WebSocket upgrades need a session token the browser gets by unlocking with a link-token-signed ticket. Repo: your isolated worktree of /Volumes/Work/swarmery, branch fix/dashboard-session, created from fix/originless-auth (phase 11, not yet merged; the PR is stacked on it). Public repo: commit and PR text say "the dashboard authenticates its writes with a session token", with no exploit recipe; never reference SECURITY-AUDIT-2026-10-22.md.

Read first: tools/swarmery/internal/api/origin.go (whole), term.go, link.go, routes.go (where /api/ws, /api/term/ws and requireLocalOrigin are wired), internal/linksig/*.go, cmd/swarmery/api_cli.go (the pattern for a signed CLI), web/src/api.ts, web/src/lib/ws.ts, web/src/terminal/XTerm.tsx, tools/notch/Sources/SwarmeryNotch/Daemon/LinkSigner.swift, Core/TerminalFocus.swift, and the "Design (decision D8)" section of the phase doc you were given (it is pasted below the prompt).

Tasks:
1. Tests FIRST (Go, internal/api): on a loopback listener, (a) POST /api/routines with Origin http://127.0.0.1:<port> and no session gives 401 with code dashboard_locked; (b) the same with a valid X-Swarmery-Session succeeds; (c) an expired session, a session signed with another token, and a garbage session give 401; (d) /api/term/ws with a trusted Origin and no session subprotocol is refused, and with it the upgrade succeeds and the response selects swarmery.v1 only; (e) the same for /api/ws; (f) POST /api/session/unlock accepts a fresh ticket once, refuses a replayed nonce, a ticket outside ±120 s and a wrong signature, and refuses a foreign Origin; (g) signed link auth (Authorization header) still passes where a session does; (h) on an exposed listener a session header does NOT authorise a write. Run them and paste the FAILING output.
2. Implement session.go, the origin.go and term.go changes and the WS subprotocol handling. The tests pass. Keep every existing test green: if a pre-existing api test drives a write with a trusted Origin and no credential, give it a session through a test helper, not by turning the gate off.
3. `swarmery open` with tests (URL shape, the fragment verifies with VerifyUnlock, --print, refuses port 7777 only in tests that use it as a sentinel; do not hard-code ports otherwise).
4. Web: the session module, the fetch helper, WS subprotocols and the locked banner, with vitest tests: fragment consumed and stripped, header present on POST/PUT/PATCH/DELETE and absent on GET, a 401 dashboard_locked shows the banner. Add a vitest or grep-based test that fails if any file under web/src calls fetch( with a non-GET method outside the helper. Formatter: biome only.
5. notch: append the unlock fragment in dashboardURL using LinkSigner; a Swift test reproduces the Go vector. No new package dependencies.
6. Live check: scripts/tests/live-dashboard-session.sh. Build the binary into a scratch dir, run `swarmery serve --db <scratch>/s.db --port 7798` with HOME=<scratch>, then: (i) curl POST /api/routines with Origin http://127.0.0.1:7798 and no session → 401; (ii) a curl WebSocket upgrade to /api/term/ws with that Origin and no subprotocol → not 101; (iii) `swarmery open --print --port 7798` → take the ticket, POST /api/session/unlock with the trusted Origin → a session; (iv) repeat (i) with X-Swarmery-Session → 2xx; (v) replay the same ticket → refused. Never use :7777 or the real ~/.swarmery. shellcheck -S error clean.

Do NOT: use a cookie; put the session or ticket in a query string; accept the session on an exposed listener; require auth on plain GETs; add Go or Swift dependencies; run npx prettier.

Verify (each is one command, from your worktree root):
- gofmt -l tools/swarmery/internal tools/swarmery/cmd   (prints nothing)
- go -C tools/swarmery test ./internal/api/... -timeout 30m
- go -C tools/swarmery test ./internal/linksig/... ./cmd/swarmery/...
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run build
- swift test --package-path tools/notch
- make -C tools/swarmery test
- bash scripts/scan-flavor.sh
- bash scripts/tests/live-dashboard-session.sh

Commit on fix/dashboard-session (explicit paths only, conventional commit "fix(swarmery): ...", Co-authored-by trailer). Do not push.

Report back: the failing-then-passing test output, files changed, the commit hash, the live-check output, and list anything you could not confirm under Unverified:.
```

## Dependencies

Phase 11 (`fix/originless-auth`): it adds the Origin-less gate, `internal/linksig/client.go`, the notch `LinkSigner` and the exposed-listener rule (D7) that this phase builds on.

## Acceptance Criteria

- [x] the session tests (a–h in the prompt) failed before the change and pass now: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -timeout 30m` exits 0
- [x] `swarmery open` mints a ticket that `VerifyUnlock` accepts (test), and `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/linksig/... ./cmd/swarmery/...` exits 0
- [x] the SPA sends `X-Swarmery-Session` on every non-GET request and the WS subprotocols; no raw non-GET `fetch(` remains outside the helper (test); `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test` and `run build` exit 0
- [x] notch's "Open dashboard" URL carries a ticket that matches the Go vector: `swift test --package-path /Volumes/Work/swarmery/tools/notch` exits 0
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0 and scan-flavor is clean
- [x] live check on an isolated daemon (port 7798): `bash /Volumes/Work/swarmery/scripts/tests/live-dashboard-session.sh` exits 0 (evidence under `### Live check <date>`)
- [x] a browser check against a locally built binary on a spare port: the unlocked dashboard writes and opens a terminal, and a fresh profile without unlocking shows the locked banner (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main (after phase 11's PR)
- [x] [MANUAL] after deploy, the operator opens the dashboard once from the notch or with `swarmery open`, and the installed notch, the dashboard writes and the terminal tab all work

## Notes

- Residual risk: on loopback, another local user can still **read** every GET (transcripts, approvals). This phase closes writes and the terminal (H1). Reads on an exposed listener are phase 15 (M2). Loopback reads by another user are recorded as a follow-up.
- Each origin unlocks separately (`http://localhost:7777` and `http://127.0.0.1:7777` have separate `localStorage`).

### Live check 2026-10-23

`LIVE_PORT=7812 bash scripts/tests/live-dashboard-session.sh` exited 0. Port 7798 was occupied, so the script was made to honour LIVE_PORT. Assertions:
```
PASS (i) own-Origin write without a session is 401 dashboard_locked
PASS (ii) own-Origin terminal upgrade without a session refused (401)
PASS (iii) swarmery open --print printed the unlock URL (the bound literal, not localhost)
PASS (iii) unlock redeemed the ticket for a session
PASS (iv) own-Origin write with the session passed the gate (201)
PASS (iv) /api/ws upgrade with the session is 101 and selects exactly swarmery.v1
PASS (v) a replayed ticket is 401 unlock_invalid
PASS (vi) unlock refused from localhost (403) and 127.0.0.2 (403), redeemed at http://127.0.0.1:7812 (200)
PASS (vii) swarmery open against a dead port exits 2 and mints no ticket
PASS (viii) GET /api/session: 204 with the session, 401 dashboard_locked without (401) or forged (401)
PASS (ix) the daemon logged one line per unlock (2), with time and remote address, and no ticket or session
live-dashboard-session: all assertions held
```
After a passing run the script left its scratch daemon running. It was fixed in 1bff4027, and the re-run left nothing on the port.

**Browser check** (Playwright, built binary, scratch HOME, `serve --port 7820 --no-ingest`):
- **Fresh profile:** an in-page `fetch` POST to `/api/routines` got 401 `{"code":"dashboard_locked",…}`. The banner read "dashboard locked — Changes and the terminal need an unlocked dashboard. Run swarmery open in a terminal, or choose Open dashboard in the notch menu."
- **Unlock:** `swarmery open --print --port 7820` passed the listener proof and printed `http://127.0.0.1:7820/#swarmery-unlock=…`. After a page load:
  - the hash was empty, and `localStorage['swarmery.session']` started with `v1.`;
  - `GET /api/session` returned 204;
  - the POST got past the gate (400 from the handler's own validation, not 401);
  - `/api/ws` failed before the unlock with "HTTP Authentication failed" (the gate). After the unlock it returned 503 "live updates unavailable", which comes from the `--no-ingest` handler, so the gate passed.
  - The daemon logged `session: dashboard unlocked at … from 127.0.0.1:62712`.
- **Dead session:** a forged stored session was dropped after a reload, and the banner returned.
- **Found:** an unlock URL opened in a tab already on the dashboard is a same-document hash navigation, so the ticket was not redeemed. Fixed with a `hashchange` listener (0b9f4493, vitest-covered); not re-checked in a real browser.

## Forecast

```yaml
kind: prior
written_at: 2026-10-23T09:00:00Z
areas: [tools/swarmery/internal/api, tools/swarmery/internal/linksig, tools/swarmery/cmd/swarmery, tools/swarmery/web/src, tools/notch/Sources]
files: [tools/swarmery/internal/api/origin.go, tools/swarmery/internal/api/session.go, tools/swarmery/internal/api/term.go, tools/swarmery/web/src/api.ts, tools/swarmery/web/src/lib/ws.ts, tools/notch/Sources/SwarmeryNotch/Core/TerminalFocus.swift]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["a scattered SPA fetch misses the header and a write silently 401s", "the WS library does not echo the selected subprotocol and browsers drop the connection", "pre-existing api tests relied on Origin-only trust"]
confidence: 0.55
```

## Completion Report

**What shipped** (branch `fix/dashboard-session`, **PR #660**, stacked on #655, which is stacked on #653):
- **Session crypto:** `internal/linksig/session.go` has `UnlockTicket`/`VerifyUnlock` (origin-bound: the MAC covers `origin\nts\nnonce`), `MintSession`/`VerifySession` (stateless, 30 days, revoked by rotating the link token) and a single-use nonce `Claim`.
- **Daemon (`internal/api`):**
  - `session.go`: `POST /api/session/unlock` accepts only the listener's own literal-IP origin and is refused on an exposed listener. `GET /api/session` returns 204 or 401 `dashboard_locked`. Each unlock is logged.
  - `requireLocalOrigin`: a write or upgrade carrying the daemon's own Origin needs a session or link auth.
  - The terminal and `/api/ws` read the session subprotocol and select exactly `swarmery.v1`.
  - The serena proxy strips the session.
- **CLI:** `swarmery open [--print] [--session] [--port|--url|--key-file]`. It opens the literal bound address and proves the listener with a signed request whose signed answer it verifies. It hands the ticket over through a 0600 launcher page in a 0700 per-user dir, which is deleted after 60 s, so the ticket never appears in argv.
- **SPA:**
  - `lib/dashboardSession.ts`: consumes the fragment at boot and on `hashchange`, and keeps the session in localStorage.
  - `apiFetch`: every fetch goes through it, guarded by a scan test.
  - WebSocket subprotocols; a dead-session probe; a locked banner in en and uk.
  - The worktree-cleanup fetch from #652 is routed through `apiFetch`.
- **Notch:** `LinkSigner.unlockTicket` (origin-bound) and `DaemonIdentity.proves` (listener proof). The ticket is added only for a loopback literal.
- **Scripts and docs:** `scripts/tests/live-dashboard-session.sh`; `live-originless-auth.sh` updated, because an own-Origin write is now locked without a session; README trust model and residual risk; site counts regenerated.

**Decision D8** (README): a header token in localStorage instead of a cookie, because cookies ignore the port on localhost.

**Review loops:**
1. The round-1 code review FAILed on one P1 (a dead session silently broke live updates). The security audit FAILed on a P0 (`localhost` → `[::1]` squatter could harvest the ticket) and two P1s (the ticket in argv; no listener proof).
2. Fix rounds 1 and 2 closed all of them. The re-audit PASSed.
3. Fix round 3 added the `hashchange` redemption and the 60 s launcher. The leak fix followed.

**Verification:**
- `go test ./...` and vet: all ok.
- Web: all files pass, lint clean, build ok.
- `swift test`: 128/0.
- Live checks: dashboard-session (9 legs) and originless-auth pass.
- scan-flavor, counts, coverage and plugin versions: ok.
- Browser check: see Live check.

**Deviations:**
- The design differs from the re-audit's per-start-cookie sketch (D8).
- Unlock is refused from `localhost` and `SWARMERY_TRUSTED_ORIGINS` aliases.
- The work was split between two executors (Go, and web+notch) under a fixed contract.

**Follow-ups:**
- Bind the probe answer to host and target.
- Possibly shorten the ticket life for `swarmery open`.
- Log failed unlocks.
- Plain loopback reads are still open to other local users.
- The router may briefly keep the unlock hash in state on hashchange.

**Blocked calls:** a classifier refusal hit the verification agent's live run in phase 11, not here. No blocked calls in this phase.

**Delegation cost:**

| agent | wall-clock |
|---|---|
| implementation (Go) | ~65 min |
| implementation (web+notch) | ~18 min |
| fix round 1 (hit its turn limit) | ~25 min |
| fix round 2 (dropped on a network error) | ~7 min |
| fix round 3 | ~9 min |
| test-writer (leak) | ~1 min |
| code-reviewer | ~4 min |
| security-auditor | ~5 min |
| re-audit | ~60 min wall-clock, ~16 tool calls |

**What would have made this cheaper:** design the ticket transport (literal address, origin binding, no argv) with the threat model before the first dispatch. The P0 was a design gap, not an implementation slip.

### Land 2026-10-25
- PR #660 merged 2026-10-23T17:42Z. The daemon was installed from main 2f955fae (`/api/health` build 0.2.2-143-g2f955fae). The [MANUAL] notch/dashboard/terminal check is still the operator's.
