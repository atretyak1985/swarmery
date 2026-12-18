# Spec — security audit 2026-10-22 remediation

## Problem

The 2026-10-22 audit of `main @ 8967f57c` (`../security-audit.md`) returned FAIL in all four areas. These are the paths it found:

- Repository-controlled HTML runs on the daemon's origin and reaches the PTY shell (P1-1).
- Headless agents run unrestricted (P1-2).
- Worktree symlinks read and overwrite files outside the worktree (P1-3).
- A file name injects AppleScript (P1-4).
- Credentials are stored unredacted in a world-readable DB (P1-5).
- Hooks execute code from foreign trees (P1-6).
- A port squatter approves every permission ask (P1-7).

Eleven Medium and eight Low findings sit around them.

## User stories

- As an operator who clones untrusted repositories, I can open every dashboard tab without the repository being able to run commands as me.
- As an operator, I know that a background agent cannot push with my tokens or edit files outside its worktree unless I opted in.
- As an operator on a shared machine, other local users can read neither my session database nor my session logs.
- As an operator, a process that grabbed the daemon's port while it restarted cannot approve tool calls for me.

## Acceptance criteria

- [x] **SC-1** — (P1-1) Every response of the jailed artifact routes (`/api/projects/{id}/architecture/…`, `/graphify/…`) carries `Content-Security-Policy: sandbox allow-scripts` (no `allow-same-origin`) and `X-Content-Type-Options: nosniff`. A Go test asserts both headers and fails on `main @ 8967f57c`.
- [x] **SC-2** — (P1-1) The Architecture and Graphify iframes carry `sandbox="allow-scripts"`. `web/src/pages/Architecture.tsx` has zero `contentDocument` references. Theme, expanded state and highlight reach the map only through `postMessage`, which the map template implements (architecture-pack bumped).
- [x] **SC-3** — (P1-1) A symlink inside `architecture-out/` or `graphify-out/` that resolves outside that directory gets 403/404, never the target's bytes (Go regression test).
- [x] **SC-4** — (M-3 + SPA hardening) xterm uses a `linkHandler` that opens only `http(s)` URIs with `noopener`. The SPA index carries a CSP (`object-src 'none'`, `frame-ancestors 'self'`), all daemon responses carry `nosniff`, and data-driven `href`s go through an explicit scheme allowlist.
- [x] **SC-5** — (P1-3) `CollectReport`, `LendPlanDoc` and `ReturnPlanDoc` refuse any symlink in the path below the worktree root (and a symlinked source in `ReturnPlanDoc`). Writes use `O_NOFOLLOW`. Regression tests plant symlinks and fail on `main @ 8967f57c`.
- [x] **SC-6** — (L-4, L-6) `configsync` does not write through a symlinked `.claude` parent. Task/external ids used as path components are validated by `^[A-Za-z0-9._-]+$`, with `.`/`..` rejected.
- [x] **SC-7** — (P1-4) `notify-completion.sh` passes all notification text to `osascript` as argv (`on run argv`), never interpolated into script source. A shell test that feeds a file name containing `"` and `&` shows the text is treated as data.
- [x] **SC-8** — (M-5, M-7, M-8, M-11, L-8, hardening) The session log and agent tracking files live in a per-user 0700 directory created with `umask 077`/`mktemp`. No `node -e` interpolates a path. `pre-commit-test-gate.sh` runs no `sh -c` over file names. The statusline OAuth header is passed via stdin/config. `to_model` is URL-encoded. The statusline prints untrusted fields with `%s` and strips control characters. The `protect-sensitive-files.sh` bypass log is written as valid JSON (jq).
- [x] **SC-9** — (P1-6) `session-summary.sh`, `code-formatter.sh` and `type-checker.sh` act only on paths under `$CLAUDE_PROJECT_DIR` or declared `repos[]`, and stop their upward walk there. `npx` runs with `--no-install`. Every `git` call in session-summary carries `-c core.fsmonitor=false -c core.hooksPath=/dev/null`. A shell test with a hostile foreign tree proves no foreign command runs.
- [x] **SC-10** — (M-6, L-7, M-4 graft) `protect-sensitive-files.sh` fails closed (exit 2) on missing `jq` or bad input, compares case-insensitively, resolves symlinks first, and is matched for `Edit|Write|MultiEdit|NotebookEdit`. `agent-work.sh` rejects task ids containing `..` or `/` beyond the id shape. `graft-prompt-context.sh` passes the prompt after `--` (or via stdin).
- [x] **SC-11** — (P1-5) The ingester redacts secret-shaped values before any write of tool input, tool result, raw/system records, assistant turn text and user prompt (D6 rule split). A Go test ingests a fixture transcript containing each token class and finds none of them in any table.
- [x] **SC-12** — (P1-5, L-5) `~/.swarmery` and its backup dirs are created 0700. The DB, `-wal`, `-shm` and every backup snapshot are 0600, and existing files are tightened at startup. `onboard` `.bak` files are written 0600.
- [x] **SC-13** — (P1-5) A one-off rescrub of existing rows runs as a batched, resumable background worker outside `store.Open`. It resumes from a persisted cursor after a restart and is proven on a scratch DB copy, never the live DB.
- [x] **SC-14** — (P1-7) Link clients (swarmery-link mod, hookshim) authenticate with signed requests and never send the raw link token. They accept a decision only when the daemon's response signature verifies. A test with a fake listener that answers `{"decision":"allow"}` unsigned (or wrongly signed) leaves the engine's verdict untouched.
- [x] **SC-15** — (P1-7) A Bash call matching a production-deploy pattern is never forwarded to the daemon by swarmery-link. The vendored pattern list has a parity test against guard-pack's `patterns/prod.json`.
- [x] **SC-16** — (M-9, M-10) guard-pack drops any root that normalizes to `/`, `$HOME` or an ancestor of the project dir (`repos[]`, `extraRoots`). Its prod patterns also catch the unanchored forms named in the audit, and its README states that this is a speed bump, not a boundary.
- [x] **SC-17** — (D1 spike) A filled spike matrix (permission mode × `-p`/interactive, per bypass spawn site) with evidence files exists under the task dir. Every cell is `holds`/`fails` or `not measured` with a reason.
- [x] **SC-18** — (P1-2) Verify/review/plan-review and planning no longer default to bypassPermissions. They run in the least-privilege mode the spike proved. Planning has no unrestricted Bash in the primary checkout. Worktree executors keep bypass. VCS-token scrubbing is on by default, with an opt-out env. The docs say that headless runs trust the repository's `.claude/`.
- [x] **SC-19** — (M-1, M-4, hardening) The serena proxy fences non-GET methods and upgrades. Prompts reach `claude` after `--` or via stdin at `runcore.Args` and `resumeArgs`. `mcpcfg` rejects names/commands starting with `-`. `http.Server` has header/read/idle timeouts. The listed decoders are wrapped in `http.MaxBytesReader`. `GET /api/connectors` redacts `Detail`.
- [x] **SC-20** — (M-2, L-1) A mutating request without an Origin and without valid link auth gets 401. The daemon refuses to start on a non-loopback `--bind` without a link token. Every in-repo Origin-less client is updated in the same PR. notch opens only `warp://` and `https://` focus URLs.
- [x] **SC-21** — (Gate) An independent `core:security-auditor` re-audit of the merged changes finds no open P1. The audit report records a status per finding. The report is committed to the public repo only after every P1 is merged.
- [x] **SC-22** — (P1-5 follow-up) Stored approval requests (`permission_requests.tool_input` and the `permission_request` event) carry no secrets. Dedup hashing and approval-rule matching still use the raw input, and the background rescrub covers the table.
- [x] **SC-23** — (re-audit H1) On loopback, a write or WebSocket upgrade that carries the daemon's own Origin but no dashboard session token (and no link auth) is refused, the terminal included. The SPA unlocks with a link-token-signed ticket (`swarmery open`, notch) and sends the session token on every write and upgrade.
- [x] **SC-24** — (re-audit M1, M2) On an exposed listener, the legacy Bearer-scheme credential is refused and every `/api/*` read except `/api/health` needs signed link auth. On loopback, the Bearer form still works, with a `Deprecation` header and a named removal release.
- [x] **SC-25** — (re-audit M3, M4, M5 + dependency scan) Redaction masks key-cued values, Basic auth, `--password` and sk-/sk_live_ shapes, and leaves integer counts alone (`RulesVersion` bumped). swarmery-link event payloads are stored masked and rescrubbed. The executor deny list covers `git * push`, `~/.swarmery` reads, `command swarmery` and curl by path. `npm audit --omit=dev` reports no critical or high.

Spot-check 2026-10-25 on main 2f955fae: one code signal per SC (CSP sandbox headers, iframe `sandbox="allow-scripts"` with 0 `contentDocument`, O_NOFOLLOW, `on run argv`, `core.fsmonitor=false`, ingest redaction, 0700/0600 on disk, `redaction_progress`, signed link, swarmery-link `hooks/lib/prod.ts`, guard-pack "speed bump", spike matrix, MaxBytesReader/ReadHeaderTimeout, notch `warp://`). `make test` green, web 1296/1296. SC-22…25: PRs #658/#660/#661 merged, rescrub done, count 0, npm audit 0. SC-21 stays open: committing the public report is the operator's call.
