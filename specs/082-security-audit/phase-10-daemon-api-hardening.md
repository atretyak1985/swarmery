# Phase 10 — Daemon API hardening
Status: Done
**Covers:** SC-19
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/daemon-api-hardening` · **Depends on:** 1 · **Estimate:** 5–7h
**Verify:** normal
**Review:** on

## In plain words

This phase is a bundle of smaller protections for the dashboard's local server. Any web page can currently send write requests through to the code-navigation dashboard the server relays. Agent prompts that happen to start with a dash can be misread as command options. Request sizes and slow connections have no limits. The list of connected tools can show keys embedded in their settings. After this phase the relayed dashboard accepts writes only from the dashboard itself, prompts are always passed as plain text, oversized or stalled requests are cut off, and keys in the tool list are masked. Normal use does not change.

## Goal

Close M-1 (D4), M-4 (daemon and mcpcfg parts), and the daemon hardening items.

## Files to Modify

- `tools/swarmery/internal/api/routes.go:397` (serena proxy): wrap it so that methods other than GET/HEAD and any `Upgrade` request go through `requireLocalOrigin`. **Confirm first** (M-1 is [припущення]): list the serena dashboard's endpoints (shutdown, clear stats …) via the running proxy or the serena source, and record them in Notes. Then try the CSP `sandbox allow-scripts allow-forms` on the proxy + `sandbox` on `web/src/pages/Serena.tsx:292`'s iframe against a real serena. If the dashboard still works, ship it; if not, ship the fence only and record the residual risk (D4).
- `tools/swarmery/internal/runcore/spawner.go` `Args` (`:53`): put the prompt last after `--`, or feed it via stdin. **Confirm first** (M-4 is [припущення]) with `claude -p "--help"`-shaped prompts against the real CLI: does `-p <prompt>` parse a leading-dash prompt as an option, and does `--` work with `--session-id`/`-r`? Choose whichever form the probe proves, and keep `--disallowedTools` variadic safety (it must stay before `--`).
- `tools/swarmery/internal/api/resume.go:38`: same.
- `tools/swarmery/internal/mcpcfg/mcpcfg.go` `validateName` (`:212`) and the command validator (≈`:260`): reject a leading `-`.
- `tools/swarmery/cmd/swarmery/main.go:2950`: `http.Server{ReadHeaderTimeout: 10s, ReadTimeout: 60s, IdleTimeout: 120s}`, with no `WriteTimeout` (WebSockets, long polls). Confirm `/api/ws`, the PTY and `/api/link/permission/{id}` long-poll still work.
- `http.MaxBytesReader` (1 MiB default; larger only where a real payload needs it) on the decoders at `session_patch.go:35`, `prockill.go:103,232`, `connectors.go:120`, `system_hooks.go:50,68`, `session_message.go:96`, `retro.go:1456`, `improve.go:421`, `project_meta.go:67`, `link_plan.go:717`, `link_permission.go:109`. Re-grep `json.NewDecoder(r.Body)` for any the audit missed, and add a shared `decodeJSONLimited(w, r, v, max)` helper.
- `tools/swarmery/internal/api/connectors.go:84`: `Detail: redact(s.Detail)` (the shared redactor from phase 5 if it has merged, else `api.redact`).
- `tools/swarmery/internal/archmap/git.go:308,350` ([припущення]): confirm the memo is unbounded and caller-keyed; if so, cap it (LRU 64 entries).

## Copy-paste Agent Prompt

```
Harden the swarmery daemon's HTTP surface. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/daemon-api-hardening, based on main after phase 1 merged. Public repo: describe fixes, not attack recipes; never reference SECURITY-AUDIT-2026-10-22.md.

Read first: tools/swarmery/internal/api/{origin.go,tools_embed.go,routes.go:380-410,resume.go,connectors.go}, internal/runcore/spawner.go (lines 30-90), internal/mcpcfg/mcpcfg.go (lines 200-270), cmd/swarmery/main.go (lines 2940-2960), internal/archmap/git.go (lines 290-360), web/src/pages/Serena.tsx (lines 280-300).

Tasks:
1. Confirm-first probes, recorded in this doc's Notes: (a) the serena dashboard's mutating endpoints; (b) the claude CLI's parsing of a leading-dash prompt with -p, and whether `--` works with --session-id and -r; (c) archmap memo growth.
2. Tests FIRST: serena proxy POST and Upgrade with a foreign Origin give 403 (GET still proxies); runcore.Args and resumeArgs with the prompt "--add-dir=/" keep it as data per the probe's form; mcpcfg rejects "-x"; an oversized body gives 413 on each listed handler (a table test); connectors Detail is redacted. Confirm they FAIL now.
3. Implement. The tests pass.
4. Serena sandbox attempt per D4; ship it or record the residual risk.
5. Server timeouts; prove ws, the PTY and long-polls survive (existing tests plus a 90 s idle ws in the live check).
6. Live check: scripts/tests/live-daemon-hardening.sh. It starts an isolated daemon (port 7795, scratch DB/HOME), sends a 2 MiB body to two listed routes (expects 413), holds an idle /api/ws for 90 s (expects it to stay open), and opens a slowloris-style partial header (expects close within about 15 s). Never use :7777.
Do NOT: change the Origin-less policy (phase 11); touch artifact headers (phase 1).

Verify (each is one command):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -timeout 30m
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/runcore/... ./internal/mcpcfg/... ./internal/archmap/...
- make -C /Volumes/Work/swarmery/tools/swarmery test
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test
- bash /Volumes/Work/swarmery/scripts/tests/live-daemon-hardening.sh

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when every other criterion is ticked. After the live check, tick it and append the evidence under "### Live check <date>" immediately. Then fill ## Completion Report (what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the probe answers, and whether the serena sandbox shipped.
```

## Dependencies

Phase 1 (shared header middleware in `server.go`, and `tools_embed.go`).

## Acceptance Criteria

- [x] confirm-first probe answers (serena endpoints, CLI leading-dash parsing, archmap memo) recorded in Notes
- [x] the serena proxy rejects a foreign-Origin POST/Upgrade with 403 and still proxies GET (Go test); the sandbox shipped, or the residual risk is recorded
- [x] `runcore.Args` and `resumeArgs` pass a leading-dash prompt as data (tests), and `mcpcfg` rejects a leading `-`: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/runcore/... ./internal/mcpcfg/...` exits 0
- [x] every listed decoder (plus any found by re-grep) is bounded, with a 413 table test; `http.Server` has ReadHeader/Read/Idle timeouts
- [x] `GET /api/connectors` redacts `Detail` (test); the archmap memo is capped if the probe confirmed growth
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -timeout 30m` and `make -C /Volumes/Work/swarmery/tools/swarmery test` exit 0
- [x] live check on an isolated daemon (port 7795): `bash /Volumes/Work/swarmery/scripts/tests/live-daemon-hardening.sh` exits 0 (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main (#634, verified merged 2026-10-23)

## Notes

**Confirm-first probe answers (2026-10-22).**

- **Serena endpoints.** Serena exposes `PUT /shutdown` plus POSTs that:
  - clear stats and logs;
  - add or remove languages;
  - save, delete or rename memories and config.

  It sends no CORS headers and does no Origin check: a POST with `Origin: null` returned 200.
- **claude CLI 2.1.308 leading-dash parsing.**
  - `-p` is only the print switch, and the prompt is a positional argument.
  - `-p "--version"` printed the version.
  - `-p "--add-dir=/"` was consumed as a flag, so M-4 is real.
  - With `--` in front, the prompt was recorded as the user message under `--session-id`, under `-r`, and after the multi-value `--disallowedTools`.
  - Chosen form: the prompt goes last, after `--`.
- **`claude mcp add`.** A stdio child argument such as `-e FOO=1` was being read as an `mcp add` env option. With `--` before the command it stays a child argument.
- **archmap memo.** Already capped at 256 entries (`archmap/git.go:49`), so no change was needed.

**D4 decision (deviation from D4's wording; confirmed by the operator 2026-10-22).**
- The Serena tab (`Serena.tsx`) frames serena's own loopback port, not the daemon proxy. Sandboxing that iframe was shown live, with Playwright, to break serena's dashboard: a `localStorage` SecurityError, and no API calls afterwards. So the iframe stays unsandboxed.
- The daemon's serena *proxy* responses are sandboxed (`sandbox allow-scripts allow-forms; frame-ancestors 'self'`) and fenced: only plain GET/HEAD pass without a local Origin. Serena's HTML served through the proxy was already broken by its root-absolute URLs, so the sandbox costs no working feature.
- **Residual risk:** serena's own port (127.0.0.1:2428x) accepts state-changing requests from any web page. The daemon cannot fix that; it is an upstream issue.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [tools/swarmery/internal/api, tools/swarmery/internal/runcore, tools/swarmery/internal/mcpcfg, tools/swarmery/cmd/swarmery, tools/swarmery/internal/archmap]
files: [tools/swarmery/internal/api/routes.go, tools/swarmery/internal/api/tools_embed.go, tools/swarmery/internal/runcore/spawner.go, tools/swarmery/internal/api/resume.go, tools/swarmery/cmd/swarmery/main.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["ReadTimeout kills long uploads or ws handshakes", "-- placement breaks --disallowedTools variadic parsing", "serena breaks under sandbox"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T16:58:35Z
areas: [tools/swarmery/internal/api, tools/swarmery/internal/runcore, tools/swarmery/internal/mcpcfg, tools/swarmery/cmd/swarmery, scripts/tests]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["ReadTimeout may cancel the request context of the approvals long-poll (~123 s)", "argv pin tests across runcore/api need the prompt moved after --", "the Serena tab frames serena's own origin, not the proxy, so the sandbox question moves to the proxy's own responses", "archmap memo already capped at 256 entries", "mcpcfg stdio child args with a leading dash are re-parsed as mcp add options (-e), so add -- before the command"]
confidence: 0.7
```

### Live check 2026-10-22

`bash scripts/tests/live-daemon-hardening.sh` ran against an isolated daemon on :7795. The setup:
- scratch DB, and a launcher under `env -i` that exports a scratch HOME and TMPDIR;
- a stand-in serena announcing a backend on :7796;
- a connector with a fake key added through `claude mcp add` in the scratch HOME.

Result: exit 0 with "all assertions held", 19 of 19 PASS.

| Check | Result |
|---|---|
| Proxy GET with a foreign Origin | 200, backend body |
| CSP on the proxied page | the sandbox policy, exactly |
| Foreign-Origin POST, PUT and Upgrade | 403 each; 0 requests reached the backend |
| No-Origin or own-Origin POST | reaches the backend |
| 2 MiB body to `PATCH /api/projects/{id}` and to `POST /api/sessions/{id}/kill` | 413 for both |
| `GET /api/connectors` | 200; the key is absent and `•••` is present |
| Partial request header | dropped at 10.0 s |
| Idle keep-alive connection | closed at 120.0 s |
| Idle `/api/ws` | still open after 90 s; a ping got its pong |

Nothing was left listening on :7795 or :7796 afterwards.

## Completion Report

**What shipped** (on top of phase 1, `7e9a9044`):
- **serena proxy:** `requireLocalOriginUnlessRead` passes only plain GET/HEAD without a local Origin. OPTIONS, writes and any upgrade go through the origin fence, and proxied responses carry a sandbox CSP and `nosniff`.
- **Prompt as data:** `runcore.Args` and `resumeArgs` put every flag first and the prompt last, after `--`.
- **mcpcfg:** rejects names and commands that start with `-`, and passes the stdio child's own arguments after `--`.
- **New `bodylimit.go`:** returns a JSON 413 above 1 MiB on the 10 handlers whose decoders had no limit.
- **New `httpserver.go`:** sets the server timeouts (header 10 s, read 60 s, idle 120 s, no write timeout). Go clears the read deadline once the body is read and when the connection is hijacked, so long-polls and WebSockets are unaffected; tests cover both.
- **Connectors:** `Detail` is masked.
- **Argv tests:** pins were re-pinned to the `-- <prompt>` shape across runcore, api, mcpcfg, dispatch, phaserun, planning, planrun and verify. The SHA goldens were recomputed from the builders' own output, and each test also rebuilds the old order to prove only the prompt's position changed.
- **Live check:** new `scripts/tests/live-daemon-hardening.sh`.

**Commit.** `01031e7d` on `fix/daemon-api-hardening`: 38 files, +1235/−123. The diff is in `reports/phase-10-diff.txt`.

**Verification.**
- Executor's full `go test ./...`: all 111 packages pass. `TestStart_KillsDescendantTree` and `TestHealStale` failed once under load and passed when re-run alone.
- Controller: ran `gofmt -w` on `connectors.go` and `httpserver_test.go`, which the review had flagged. Afterwards `gofmt -l` is empty, `go vet` is clean, and the touched api tests pass.
- Independent review: SPEC PASS. QUALITY was FAIL only for the gofmt issue, now fixed. The review also confirmed:
  - the fence covers WebSocket upgrades;
  - no builder appends a flag after the prompt;
  - every body-capped route takes small payloads;
  - the SHA proof is real.
- Controller gate run (`make build && make test` on the reviewed tree): build ok, `make test` exit 0, 111 packages ok, 0 FAIL lines; scripts gates clean; shell tests 43 passed / 1 failed (`mods-ci`, also red on main).

**Where reality diverged.**
- D4 was applied to the proxy, not to the Serena iframe (see Notes).
- `mcpcfg` gained `--` in addition to the leading-dash check.
- The read timeout needed no wrapper for long-polls.
- 4 more argv pins than the 9 listed needed updating, in planrun and verify.
- The live check runs with ingest on, because `/api/ws` returns 503 under `--no-ingest`.

**Deferred.**
- The serena proxy's 502 path drops the baseline CSP. The body is empty, so this is harmless.
- serena's own port stays reachable from any page. That is upstream.

**Blocked calls.**
- 1 multi-file python heredoc refused by the worktree guard; redone with Edit calls.
- 1 transient classifier no-verdict; retried.

**Delegation cost.**
- Executor (`core:implementation-agent`): 3 runs, about 65 min wall-clock, 283 tool calls.
- Reviewer (`core:code-reviewer`): about 4 min.
- Dollar cost was not reported.

**What would have made this cheaper.** The plan should have listed every argv pin and golden that pins the `-p <prompt>` order. It should also have stated that the Serena tab frames serena's own port, which would have saved a second executor pass.
