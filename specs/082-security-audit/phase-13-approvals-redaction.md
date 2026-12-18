# Phase 13 — Redact secrets in stored approval requests
Status: Done
**Covers:** SC-22
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/approvals-redaction` · **Depends on:** 5 · **Estimate:** 3–5h
**Verify:** normal
**Review:** on

## In plain words

When an agent asks for permission, for example "may I run this command?", the dashboard stores the request so you can approve or deny it. Phase 5 taught the daemon to mask passwords and tokens before it stores session transcripts. These permission requests take a separate path and are still stored exactly as they arrived. A command that contains a token therefore keeps that token in the database. After this phase the stored copy is masked too. The dashboard still shows enough to decide, and duplicate detection and your saved approval rules keep working, because they look at the request before it is stored.

## Goal

Close the gap phase 5 left open: `internal/approvals` writes raw hook input into `permission_requests.tool_input` and into a `permission_request` event (`approvals.go:409-420`, `insertEventLocked(..., string(in.Raw))`). Mask both stored copies with phase 5's `internal/redact` package. Do not change anything that must see the raw input.

## Files to Modify

- `tools/swarmery/internal/approvals/approvals.go`:
  - In the insert path (~`:395-430`), store `redact.Payload(…)`-masked JSON in `permission_requests.tool_input` and in the event payload passed to `insertEventLocked`.
  - Leave `dedup_hash` (computed at ~`:271` from the canonical RAW `tool_input`) and the rule and preset matching (`rules.go`, `presets.go`, `toolarg.go`, `prodguard.go`) on the raw input. They run before storage, so do not move them after redaction.
- Any other writer of `permission_requests.tool_input` or `approval_rules` text, found by grep: `grep -rn "tool_input" tools/swarmery/internal --include=*.go | grep -v _test`.
- `tools/swarmery/internal/redact/rescrub.go`: add `permission_requests.tool_input`, plus `permission_request` events if the events pass does not already cover them, to the rescrub table list. Add a `RulesVersion` bump only if it is needed to re-arm the events pass.
- Tests: `tools/swarmery/internal/approvals/redact_test.go` (new), and extend `internal/redact/rescrub_test.go`.

## Implementation Details

- **Masking class.** Use the same class set as ingest. A `Bash` command is not a code field, so it gets all classes (D6). Write/Edit/MultiEdit content keeps the literal-only rule.
- **Approve/deny stays raw.** The decision returned to the hook comes from the in-memory request, never from the stored copy. Confirm this, and keep it that way.
- **Dashboard view.** The Inbox and Needs-you UI shows the stored `tool_input`. Masked token shapes appear as `•••`. That is acceptable for an approve/deny decision. Write this in the PR's risk notes.
- **Dedup.** Two requests that differ only in a secret must still dedup the same way they do today, because the hash is computed on the raw input.

## Copy-paste Agent Prompt

```
Mask secrets in stored approval requests. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/approvals-redaction, based on the branch that carries phase 5's internal/redact (fix/ingest-redaction-perms, or main once PR #631 is merged — check which and say so).

Read first: tools/swarmery/internal/approvals/approvals.go (all of it), rules.go, presets.go, toolarg.go; tools/swarmery/internal/redact/{redact.go,payload.go,rescrub.go}; the phase-5 Completion Report in this plan dir (phase-5-ingest-redaction-perms.md); docs/hooks-protocol.md (the approvals contract is FROZEN — the wire format to the hook must not change).

Tasks:
1. Write a failing test first: a permission request whose Bash command carries a runtime-built fake token is stored; assert the token is absent from permission_requests.tool_input and from the permission_request event payload. Show it failing on the unmodified code.
2. Mask the stored copies (tool_input column and event payload) with internal/redact. Keep dedup_hash and all rule/preset/prod-guard matching on the raw input; add tests proving (a) two requests differing only in the secret still dedup identically, (b) a saved approval rule that matches the raw command still matches, (c) approve/deny still answers the hook.
3. Add permission_requests.tool_input (and permission_request events if not already covered) to the background rescrub, with a test.
4. grep for any other writer of raw tool input into the store and handle it the same way.

Verify (each one command):
- cd tools/swarmery && gofmt -l ./internal ./cmd   (must print nothing)
- cd tools/swarmery && go vet ./... && go test ./internal/approvals/... ./internal/redact/... ./internal/api/ -timeout 30m
- cd tools/swarmery && make test

Do NOT: change the hook wire format; redact before hashing or matching; touch ~/.swarmery or :7777.

Report back: the failing-then-passing test output, files changed, and how dedup and rule matching were proven unchanged.
```

## Dependencies

- Phase 5 (`internal/redact`, the rescrub worker). It is on `fix/ingest-redaction-perms`, PR #631.

## Acceptance Criteria

- [x] a test that stores a permission request carrying a fake token failed before the change and passes now; the token is absent from `permission_requests.tool_input` and from the `permission_request` event payload
- [x] `dedup_hash` and approval-rule / preset / prod-guard matching still use the raw input. Tests prove that two requests differing only in a secret dedup the same, that a saved rule still matches, and that approve/deny still answers the hook
- [x] the background rescrub covers `permission_requests.tool_input` (test)
- [x] `gofmt -l` is empty, and `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0
- [x] [LAND] phase PR merged into main (#641, verified merged 2026-10-23)
- [x] [MANUAL] after deploy, the rescrub reaches `done` for `permission_requests` on the live daemon, and the Inbox still shows pending approvals with secrets masked

## Notes

Split out of phase 5 by operator decision (2026-10-22). Phase 5's review found that `internal/approvals` writes raw hook input outside the ingest path. SC-11 scoped phase 5 to the ingester only.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T19:00:00Z
areas: [tools/swarmery/internal/approvals, tools/swarmery/internal/redact]
files: [tools/swarmery/internal/approvals/approvals.go, tools/swarmery/internal/redact/rescrub.go, tools/swarmery/internal/approvals/redact_test.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the dashboard or a rule reads tool_input back from the store and breaks when it is masked", "a frozen hooks-protocol contract field is accidentally changed", "phase 5 not merged yet — must branch from fix/ingest-redaction-perms"]
confidence: 0.7
```

## Completion Report

**What shipped.** Approval requests are now stored with their secrets masked. Everything that has to act on the request still sees it unmasked.

**Approvals path** (`internal/approvals/approvals.go`):
- The new function `storedRequestJSON` runs `redact.PayloadJSON(tool_name, raw stdin)`, the same redactor ingest uses for tool calls.
- Under D6, the code fields of Write, Edit, MultiEdit and NotebookEdit get only the literal token rules. Everything else, including a Bash `command`, gets all classes. A request without a secret is stored byte for byte.
- Masking applies to the two stored copies only: the `permission_requests.request_json` INSERT and the `permission_request` event payload. `createLocked` is the single insert site for both the shim and the mod channel.
- The following still use the raw in-memory `HookInput`, unchanged: `DedupHash`, the prod-deploy guard, rules and presets, `notifyApproval`, and every `Decision`.

**AskUserQuestion answers.** This was the one place the hook's answer was built from the stored copy, so it needed its own fix.
- `Answer` used to echo the stored `tool_input.questions` to the hook, so masking alone would have changed the wire.
- The Service now keeps `rawRequests[id]`: the verbatim stdin of each row this process created and has not resolved yet. The entry is deleted in `resolveLocked`.
- The new method `hookQuestionsLocked` sends the hook the raw questions. It re-keys the dashboard's answers, which use the masked text, to the raw question texts by position.
- Validation and the stored summary in `reason` still use the masked text.
- The wire format is unchanged. A request without a secret is byte-identical to before.

**Rescrub** (`internal/redact/rescrub.go`, `count.go`):
- New target `permission_requests.request_json`, using `fixPayload` with `tool_name` as context.
- New pass over the `permission_request` events, under its own progress key `events:permission_request`. It re-arms only those rows on a store whose phase-5 `events` pass already finished, with no `RulesVersion` bump.
- That pass selects rows via `rowid IN (SELECT event_id FROM permission_requests …)`, which avoids scanning the whole events table on every batch.
- `target` gained a `name` (progress key) field. `CountStored` skips subset passes and counts `request_json` per tool.

**Files** (uncommitted):
- `approvals.go` +65/−9
- `rescrub.go` +47/−9
- `count.go` +6/−2
- `rescrub_test.go` +114
- new `approvals/redact_test.go`, 369 lines

**Verification.**
- `gofmt -l` is empty and `go vet ./...` is clean.
- The phase tests pass, including api in 467s.
- `make test` exits 0 (114 packages ok).
- Fail-before and pass-after output is shown above. A mutation check confirms the answer re-key is load-bearing.

**Where reality diverged.**
- The column is `request_json`, not `tool_input`.
- AskUserQuestion's `Answer` read the stored copy to build the hook's `updatedInput`. That needed an in-memory raw copy and a positional re-key; the plan assumed nothing reads the stored copy back.
- The events pass needed its own progress key instead of a `RulesVersion` bump.
- `count.go` changed; the plan did not list it.
- The plan's grep found no other writer of raw tool input into the store.

**Risk notes for the PR.**
- The Inbox and Needs-you show masked token shapes as `•••`.
- `suggestRulePattern` (web) takes the first word of the stored command, so a command that starts with `TOKEN=…` now suggests a masked pattern. The operator edits the draft anyway.
- If two questions in one AskUserQuestion mask to the same text, the dashboard can answer only one key, and both raw questions get that answer.

**Deferred / found.**
- `docs/hooks-protocol.md:329` (FROZEN) says `updatedInput` is built "from the stored `request_json`". The wire is unchanged, but that sentence is now loosely worded. An amendment note is the operator's call.
- `notifyApproval` still sends the first 160 characters of the raw argument to outbound webhooks. Nothing is stored, but it is egress, and it was out of scope.
- No preset-specific test was added; presets share the rule matcher, which is tested.

**Blocked calls.** One. The worktree guard refused a single multi-edit `python3` heredoc that rewrote `approvals.go` ("too complex to verify that it stays inside the worktree"). It was redone with Edit calls.

**Delegation cost.** None. This was a leaf executor run with no subagents: about 75 tool calls and about 45 min wall-clock, most of it the api package (467s) and `make test` (about 13 min).

**What would have made this cheaper.** A plan that named the real column (`request_json`) and the one read-back of the stored copy (`Answer` → `updatedInput`) would have saved the code-reading round that found them.

**Landed.** PR #641 (`fix/approvals-redaction`, commit 83c5452 + merge bbfe9ff), merged into main 2026-10-22T20:04Z. Re-verified on main 2026-10-23 by the orchestrator: `go test ./internal/approvals/... ./internal/redact/...` → `ok approvals 16.7s`, `ok redact 3.7s`; the eight `approvals/redact_test.go` tests and `TestRescrubCoversStoredApprovalRequests` are present.

**Open.** `[MANUAL]` live rescrub reaching `done` for `permission_requests` needs the merged daemon installed (post-merge step for the operator).

### Post-deploy check 2026-10-25
- `permission_requests` and `events:permission_request` rescrub passes are `done` (rules v2), and the count on a DB copy is 0. No approval was pending at check time, so the Inbox masking was confirmed through the stored rows, not on screen.
