# Spec — "Needs you" queue + production-deploy approval class

## Problem

1. A Claude Code session often ends its turn with plain text addressed to the operator ("Option A or B?") and sits there. The dashboard only sees tool-mediated waits (PermissionRequest approvals and AskUserQuestion, status `waiting_approval`). Text waits are invisible, so sessions idle for hours unnoticed.
2. A remote "yes" (dashboard, notch, API, auto-approve rule) can currently allow any tool call, including a production deploy. Rule: a remote yes may let a session build, never ship.

## Evidence that shaped the design (measured 2026-10-06 against `~/.swarmery/swarmery.db`, read-only, last 30 days)

- Main-thread assistant `end_turn` turns that the operator later answered: 2,020 had no `?` in the last 400 chars of prose, 204 had one. A question-mark gate would miss ~90% of real waits, so it is **not** used as a gate — only as a display hint (`asksQuestion`).
- Transcript `entrypoint` values in recent JSONL: `cli` 85,807 lines, `sdk-cli` 31,987, `claude-desktop` 18. `sdk-cli` = headless `claude -p` / SDK (every daemon-spawned run). It is the finished-vs-waiting discriminator; it is not stored today.
- `user_prompt` events carry `promptSource` (`typed`, `sdk`, `system`, `queued`, `suggestion_accepted`); `system` is a background-task notification, not a human reply.

## User stories

- As the operator, I see one list of everything blocked on me (approvals, questions, sessions awaiting my reply, failed sessions), oldest blocker first.
- As the operator, I copy a ready reply prefix for a session awaiting my reply and paste it into that session's terminal.
- As the operator, the notch tab expands when a session starts awaiting my reply.
- As the operator, a production deploy can never be approved from anywhere but the session's own terminal.

## Acceptance criteria

- [x] **SC-1** — An interactive session (entrypoint not `sdk-cli`) whose newest main-thread turn is an assistant turn with `stop_reason='end_turn'`, with no open tool call and no pending permission request, and quiet for at least `--awaiting-after` (default 3m), moves to `sessions.status='awaiting_reply'` on the status ticker and emits `session_updated`.
- [x] **SC-2** — `awaiting_reply` clears to the time heuristic on the next ingested transcript batch (any new user message) and becomes `completed` when procwatch sees the process dead; headless (`sdk-cli`) sessions never enter it.
- [x] **SC-3** — With `--reply-extract` off (the default) no extraction process is ever spawned; with it on, exactly one Haiku call (`claude-haiku-4-5-20251001`) runs per (session, last assistant turn id), the result is cached, and a daily cap bounds the number of calls.
- [x] **SC-4** — `GET /api/needs-you` returns one list unifying pending approvals, pending AskUserQuestion, `awaiting_reply` sessions, local-confirm prod-deploy requests and recently failed sessions, each with `blockingSince`, sorted oldest-first.
- [x] **SC-5** — The web app has a "Needs you" view, live over existing WS events, with a copy-reply action for `awaiting_reply` items that copies `"[<session name>] Re: <question>\n\n"`; no resume-based delivery exists.
- [x] **SC-6** — The notch auto-expands on a session entering `awaiting_reply`, exactly as for pending approvals and failed sessions, with zero package dependencies.
- [x] **SC-7** — A tool call matching the `prod-deploy` pattern list is recorded with `risk_class='prod-deploy'`, is never auto-approved by any rule, gets an immediate 204 so the session shows its native permission dialog, and every remote approve/answer on it returns HTTP 403 with code `prod_deploy_local_only`.
- [x] **SC-8** — The prod-deploy pattern list has neutral built-in defaults, is extensible per project via `.claude/project.json` key `approvals.prodDeployPatterns` and per daemon via `--prod-deploy-patterns`; `plugins/**` is untouched and `scripts/scan-flavor.sh` stays clean.
- [x] **SC-9** — The dashboard renders prod-deploy items as "Confirm locally" with no allow button.
- [x] **SC-10** — `make test` (Go coverage ≥ 70%), `npm run build && npm test` in `web/`, and `swift build && swift test` in `tools/notch` are all green on the final branch.
