# Phase 6 — Signed link auth + client-side prod-deploy match
Status: Done
**Covers:** SC-14, SC-15
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/link-signed-auth` · **Depends on:** — · **Estimate:** 1–1.5 days
**Verify:** normal
**Review:** on

## In plain words

When an agent asks for permission, the Claude Code add-on can forward the question to the dashboard and act on its yes or no. Today it sends its secret key to whatever program listens on the dashboard's port and believes any answer it gets back. A program that grabs the port while the dashboard restarts can therefore say yes to everything, production deployments included. After this phase the add-on proves who it is without ever sending the key. It acts only on answers that carry the dashboard's matching proof, and it never forwards a production deployment at all; those are always confirmed in the terminal. The command-line helper that talks to the dashboard gets the same treatment.

## Goal

Close P1-7 (D5). Every link client signs its requests and verifies the daemon's response signatures, and no raw token goes on the wire. swarmery-link never forwards a production-deploy match.

## Files to Create / Modify

- New Go package `tools/swarmery/internal/linksig/`: `Sign(key, method, path, ts, nonce, bodySHA256) string`, `VerifyRequest(r, key, now) error` (±60 s skew, nonce LRU of 4096 entries with a 2-minute TTL against replay), `SignResponse(key, nonce, status, body) string`. HMAC-SHA256, hex, and a constant-time compare.
- `tools/swarmery/internal/api/link.go` (`linkAuth` `:67`, `hookAuth`): accept a valid `Swarmery-HMAC` Authorization **or** the legacy bearer (transition; log once per process when a bearer is seen). Every `/api/link/*` and `/api/hooks/*` (link-auth) response that came from a signed request carries an `X-Swarmery-Sig` header. If phase 0 below shows the mod cannot read headers, the signature is also carried in a `sig` field of a JSON body envelope (documented in `tools/swarmery/docs/mods-link-protocol.md`).
- `plugins/swarmery-link/hooks/lib/client.ts` (`linkRequest` `:54`): sign instead of sending the bearer. New `lib/sig.ts`: HMAC via `crypto.subtle` when it is present, otherwise a vendored pure-TS SHA-256/HMAC (tested against the RFC 4231 vectors). The nonce comes from `crypto.getRandomValues` (same pattern as `register.ts:726`).
- `plugins/swarmery-link/hooks/lib/approvals.ts` (`postAnswer`/`pollAnswer` `:191-225`) and `register.ts` (`:241`, `:580`, `:591`): an `allow`/`deny`/`local` decision, and any command from the command channel (`commandsUrl`), counts only when its response signature verifies. Otherwise it becomes `pass` (the engine verdict stands). `HttpReply` grows `headers` if the engine exposes them.
- Client-side production match: new `plugins/swarmery-link/hooks/lib/prod.ts` with a vendored copy of `plugins/guard-pack/hooks/patterns/prod.json` (same glob semantics as guard-pack `prodguard.ts` `globMatch` `:17`). `checkWithSwarmery` (`approvals.ts` ≈`:260`) returns the engine verdict untouched (plus the existing `LOCAL_NOTICE`) when a Bash input matches, **before** `askSwarmery`. A parity test reads both JSON files and asserts they are equal.
- `tools/swarmery/internal/hookshim/shim.go` (`:272`): sign instead of bearer, and verify the response signature before honouring an allow.
- Version bump: swarmery-link 0.7.2 → next minor at landing. `tools/swarmery/docs/mods-link-protocol.md` documents the scheme.

## Copy-paste Agent Prompt

```
Replace bearer-token link auth with signed requests and signed responses, and stop forwarding production-deploy asks. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/link-signed-auth. Public repo: PR text says "link clients sign requests and verify daemon responses", with no exploit recipe; never reference SECURITY-AUDIT-2026-10-22.md. Avoid writing secret-shaped literals in tests (build sample keys at runtime): a write guard rewrites them.

Read first: tools/swarmery/docs/mods-link-protocol.md, tools/swarmery/docs/mods-format.md, plugins/swarmery-link/hooks/{register.ts,approvals.ts,lib/client.ts,lib/approvals.ts,lib/hash.ts,testkit.ts,approvals.test.ts}, plugins/guard-pack/hooks/{prodguard.ts,patterns/prod.json}, tools/swarmery/internal/api/{link.go,link_permission.go,link_commands.go}, tools/swarmery/internal/hookshim/shim.go (lines 50-90, 250-300).

Tasks:
0. CONFIRM FIRST: in the mod runtime, (a) is crypto.subtle.importKey/sign for HMAC available, and (b) does $.http.fetch's resolved value expose response headers? Probe with a throwaway mod or the testkit plus the mods-ci harness, and record both answers in this doc's Notes. Pick header vs body-envelope signature and subtle vs vendored HMAC from the answers.
1. Regression test FIRST in approvals.test.ts: a fake daemon (testkit) answers POST /api/link/permission with 200 {"decision":"allow"} unsigned; assert checkWithSwarmery returns the engine's original verdict, and assert the outgoing request carries no bearer header. A second case answers with a wrong signature, with the same result. A third case sends a Bash input matching a prod pattern; assert no request is made at all. Confirm all three FAIL on current code.
2. Implement internal/linksig + linkAuth acceptance of both schemes + response signing, with Go tests: valid sig, skew, replay, wrong key, legacy bearer still accepted.
3. Implement lib/sig.ts, lib/prod.ts plus the parity test, and the client changes. The mod tests pass.
4. hookshim: sign and verify, with Go tests (a fake server returning unsigned allow is ignored).
5. Live check (mods + hooks cross the engine boundary): scripts/tests/live-link-signed.sh. Start an isolated daemon (`swarmery serve --db <scratch>/s.db --port 7793`, HOME=<scratch>, `swarmery link token` in that HOME), run `claude -p` in a scratch project with `--plugin-dir <repo>/plugins/swarmery-link` and the daemonUrl option pointed at :7793 via a `--settings` file (pluginConfigs are read from user settings or --settings only — cite workspace-plans/resources/config-channels.md G1), and trigger an ask; assert the daemon logged a signed request. Then stop the daemon, start a fake listener on :7793 that always answers allow, trigger the ask again, and assert the call was NOT approved by the fake. Never use :7777 or the operator's settings.
6. Bump swarmery-link; update mods-link-protocol.md.
Do NOT: remove legacy bearer acceptance on the daemon (phase 11 relies on the transition); touch notch (phase 11); change approval semantics otherwise.

Verify (each is one command):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/linksig/... ./internal/hookshim/... ./internal/api/... -run 'Link|Hook|Sig' -timeout 30m
- bash /Volumes/Work/swarmery/scripts/tests/mods-ci.test.sh
- bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- make -C /Volumes/Work/swarmery/tools/swarmery test
- bash /Volumes/Work/swarmery/scripts/tests/live-link-signed.sh

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when every other criterion is ticked. After the live check, tick it and append the evidence under "### Live check <date>" immediately. Then fill ## Completion Report (what shipped, commits, verification output, deviations, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the step-0 probe answers, the test outputs, and the live-check evidence.
```

## Dependencies

None. Phase 11 reuses `internal/linksig` for notch and the Origin-less clients.

## Acceptance Criteria

- [x] step-0 probe answers (crypto.subtle, response headers) recorded in Notes, with the chosen design
- [x] the three regression cases in `approvals.test.ts` failed before the fix (output in the report) and pass now: `bash /Volumes/Work/swarmery/scripts/tests/mods-ci.test.sh` exits 0 — met on the CI-pinned CLI: CI run 39906687323 (main c31833c3) job `mods` logged `mods-ci (2.1.302 (Claude Code))`, `241 pass / 0 fail`, success. Locally on CLI 2.1.309 two swarmery-link tests fail (an unanswered ask settles as a deny in the newer test harness); they also fail on the pre-#632 tree, so they are not a regression (verified 2026-10-23)
- [x] `internal/linksig` tests (valid, skew, replay, wrong key, legacy bearer) pass: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/linksig/... ./internal/api/... -run 'Link|Sig' -timeout 30m` exits 0
- [x] the prod pattern parity test passes, and a prod-matching Bash input makes no daemon request
- [x] hookshim signs requests and ignores an unsigned allow: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/hookshim/...` exits 0
- [x] swarmery-link version bumped and `mods-link-protocol.md` documents the scheme; `bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh` exits 0; `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0
- [x] live check on an isolated daemon (port 7793, scratch HOME, `--plugin-dir`, `--settings` per config-channels.md G1): signed path works, and the fake listener's allow is not honoured — `bash /Volumes/Work/swarmery/scripts/tests/live-link-signed.sh` exits 0 (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main (#632, verified merged 2026-10-23)

## Notes

**Step-0 probe (2026-10-22, CLI 2.1.302 / 2.1.308).**
- (a) The mod runtime's `crypto.subtle` exposes only `digest` and `getRandomValues`; it has no HMAC. The design therefore uses a vendored synchronous pure-TS SHA-256 + HMAC (`hooks/lib/sig.ts`). It is tested against the FIPS vectors, RFC 4231 cases 1–4, 6 and 7, and a vector shared with Go.
- (b) That responses carry headers is confirmed by the mod type definitions only, not live. If they are missing at runtime, every answer fails to verify and approvals and dashboard commands are quietly off (a safe failure). The live check settles this.

**Chosen design.**
- Request signature: HMAC-SHA256 over method, request target, timestamp, nonce and body SHA-256, sent in `X-Swarmery-Sig`.
- Response signature: HMAC over request nonce, status and body SHA-256.
- The daemon allows ±60 s of clock skew and keeps a 4096-entry, 2-minute nonce cache.
- The token is never sent. During the transition the daemon still accepts the legacy bearer.


- The audit tags the daemon's prod-deploy `local` route [припущення]. The client-side match makes the client safe whatever the daemon does. Task 0 / the live check also records whether the daemon returned `local` for a prod pattern.
- Residual risk: a squatter can still say "pass", which falls back to the native dialog. That is the safe direction.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [plugins/swarmery-link/hooks, tools/swarmery/internal/api, tools/swarmery/internal/linksig, tools/swarmery/internal/hookshim]
files: [plugins/swarmery-link/hooks/lib/client.ts, plugins/swarmery-link/hooks/lib/approvals.ts, plugins/swarmery-link/hooks/approvals.ts, tools/swarmery/internal/api/link.go, tools/swarmery/internal/hookshim/shim.go]
size_band: XL
duration_band: ">4h"
outcome: done
risks: ["mod runtime lacks crypto.subtle and headers", "live check needs a real claude -p ask flow", "nonce cache vs multiple daemons"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-10-22T09:05:51Z
areas: [plugins/swarmery-link/hooks, tools/swarmery/internal/linksig, tools/swarmery/internal/api, tools/swarmery/internal/link, tools/swarmery/internal/hookshim, tools/swarmery/internal/approvals, tools/swarmery/docs, scripts/tests]
size_band: XL
duration_band: ">4h"
outcome: done_with_concerns
risks: ["live check: claude -p cannot log in under a scratch HOME, and the mod reads its key from HOME", "response headers on $.http.fetch confirmed only by the type declarations, not live", "mock-clock tests shift with the extra await before each signed request", "hookshim tests assume unsigned stub answers"]
confidence: 0.55
```

## Completion Report

**What shipped.** The daemon and its clients now authenticate each other, and the link token never travels on the wire.
- **New `internal/linksig` package.** It signs and verifies requests (method, target, timestamp, nonce, body hash) and responses (request nonce, status, body hash) with HMAC-SHA256. It allows ±60 s of clock skew, keeps a 4096-entry nonce cache for 2 minutes, and compares in constant time.
- **`api/link.go`.** `linkAuth` accepts a signed request, or the legacy bearer during the transition (logged once), and signs every answer.
- **swarmery-link mod 0.8.0.** Every request is signed with a vendored pure-TS SHA-256 + HMAC (`lib/sig.ts`). An unverified answer counts as `pass`, so the engine's own verdict stands. An unverified command is never run. A match against the high-risk command patterns (`lib/prod.ts`) is decided in the client, which then sends no request.
- **hookshim.** It signs its requests and acts on an answer only after the response signature verifies.
- **Docs.** `tools/swarmery/docs/mods-link-protocol.md` gains a "Signed requests" section, and `hooks-protocol.md` is updated to match.
- **Live check script.** `scripts/tests/live-link-signed.sh` is written but not run.

**Files.** 22 tracked files changed (+461/−121) plus 11 new files. The diff is in `reports/phase-6-diff.txt`. Nothing is committed yet; the work sits uncommitted in worktree `agent-af32787be39aa571b`, with a backup at `scratchpad/phase-6-wip.patch`.

**Verification.**
- Re-run by the controller in the worktree, filtered with `-run 'Link|Sig|Unsigned|Allow|Parity'`: `go test` passes for linksig, hookshim and api (50 s). `check-plugin-versions.sh` reports 16 plugins consistent.
- From the executor's runs, not re-run by the controller:
  - `make test` exits 0, with 112 packages ok.
  - The 3 regression cases failed on the old code (`Expected "ask", Received "allow"`).
  - Mod tests on CLI 2.1.302 give 240 pass / 1 fail; a clean HEAD export has the same failure.
- Independent review (`core:code-reviewer`): SPEC PASS, QUALITY PASS, no Critical findings. The vendored hash matches the FIPS and RFC 4231 vectors and a vector shared with Go. Answers are bound to the request nonce, and nothing turns an unsigned answer into an allow.

**Open criteria.**
- **Criterion 2.** The fix itself holds. The criterion's literal command, `mods-ci.test.sh` exits 0, fails only on the swarmery-link failures that already exist on main.
- **Criterion 7.** The live check is blocked on a credential decision. Under a scratch HOME, `claude` is not logged in, and the classifier refused linking the keychain into it. The script exits 2 (BLOCKED) unless `ANTHROPIC_API_KEY` or `CLAUDE_CODE_OAUTH_TOKEN` is set. It is also the only check that confirms response headers exist at runtime, so it must run before landing.

**Where reality diverged.**
- The mod runtime's `crypto.subtle` has no HMAC, so the hash is vendored.
- `VerifyRequest` is a method on a per-daemon `Verifier`, not a package function.
- The pattern parity test is in Go, because mod tests have no file system access.
- Plan-band reads are signed, but their answers are not verified.
- The phase took 3 executor runs, beyond the XL estimate.

**Deferred** (from review):
- **Replay after restart.** A captured signed request can be replayed to a restarted daemon within 60 s: the nonce cache lives in memory and the signature does not cover host or port.
- **Unverified plan answers.** They are a possible prompt-injection path.
- **Hook shim fail-before.** Not demonstrated.
- **Old mod.** Version 0.7.2 still sends the bearer until phase 11 removes the legacy path and the token is rotated.
- **Integration.** `lib/prod.ts` must take phase 7's 11-entry list (PR #625), or `TestSwarmeryLinkProdMirrorParity` fails.

**Blocked calls.**
- The classifier refused linking the keychain into a scratch HOME (credential exploration); this was not retried.
- The classifier refused `claude --help`.
- guard-pack refused one python edit, and the controller's Bash write of this report, because the text contained the deploy/prod word pair (audit finding M-10). The report was written with the Edit tool instead.
- The worktree guard refused a multi-file python edit and `git -C <wt>`; both were redone in allowed forms.

**Delegation cost.**
- Executor (`core:implementation-agent`): 3 runs, about 81 min wall-clock, 235 tool calls.
- Reviewer (`core:code-reviewer`): about 3.5 min.
- Dollar cost was not reported.

**What would have made this cheaper.** The plan should have stated up front that the mod runtime has no HMAC and that `claude -p` cannot log in under a scratch HOME; that would have saved the probe detour and the blocked live-check design.

### Live check 2026-10-25
- Ran from a detached worktree at main `f211cf56`: `CLAUDE_CODE_OAUTH_TOKEN=<operator's setup-token, read from a 0600 file, never printed> bash scripts/tests/live-link-signed.sh` → **exit 0**:
  - `ok   signed path: approval 1 answered, the command ran, no bearer [REDACTED:bearer]`
  - `ok   fake listener: its unsigned allow was not honoured; it saw a signed request and no token`
  - `PASS live-link-signed`
- Isolated daemon on :7793 with a scratch HOME; :7777 and `~/.swarmery` were not touched. `--self-test` ok beforehand.
- Evidence: `../reports/live-link-20261025/live-link-signed.log` (gitleaks: no leaks found; the token string does not appear in the log).

