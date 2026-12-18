# Phase 11 — Permission Presets + Approval Card Context

**Repo:** `/Volumes/Work/swarmery` (daemon + web)
**Branch:** `feat/permission-presets` (from fresh `main`)
**Depends on:** — (extends approvals; `locked-down` interacts with Phase 3 dispatch if present)
**Estimate:** 1 d

## Objective

A human-readable policy layer over our low-level `approval_rules` (Fusion's category/preset model, DESIGN.md §2 item 11, adapted to our hook-based flow): per-project preset `unrestricted | approval-required | locked-down` with per-category overrides, compiled into managed auto-approve rules. Plus the approval card uplift: full gated-action context (tool, args, cwd) inline — in the dashboard and reused by the Phase 9 console.

## Design

### Semantics in OUR flow (hook → permission_request → approve/deny; `approval_rules` are auto-APPROVE patterns)

| Preset | Compiled meaning |
|---|---|
| `unrestricted` | Managed rule set auto-approving every category marked `allow` (default: all except `git_push`). |
| `approval-required` | No managed auto-approve rules — every request queues for a human. |
| `locked-down` | No auto-approve rules AND dispatcher refuses to dispatch this project's tasks (`dispatch_error='project locked down'`); pending requests left to the existing expiry sweeper (expire = deny). |

Categories → Claude Code tool patterns (Go map, single source of truth):

```go
var categoryPatterns = map[string][]string{
  "read_only":     {"Read", "Grep", "Glob", "Bash(git status*)", "Bash(git log*)", "Bash(git diff*)"},
  "file_write":    {"Edit", "Write", "NotebookEdit"},
  "git_write":     {"Bash(git add*)", "Bash(git commit*)", "Bash(git checkout*)", "Bash(git worktree*)"},
  "git_push":      {"Bash(git push*)", "Bash(gh *)"},          // never auto-approved by unrestricted default
  "command_exec":  {"Bash(*)"},                                 // broadest — ordered LAST at compile
  "network":       {"WebFetch", "WebSearch"},
}
```

Per-category override: `allow` (compile auto-approve rules) | `ask` (no rules) — two states only; "block" stays out of scope (our hook protocol has no auto-deny; honesty over parity).

### Migration `internal/store/migrations/0029_permission_presets.sql`

```sql
CREATE TABLE project_permission_presets (
  project_id TEXT PRIMARY KEY,
  preset TEXT NOT NULL DEFAULT 'approval-required',
  overrides TEXT NOT NULL DEFAULT '{}',   -- JSON {category: "allow"|"ask"}
  updated_at TEXT NOT NULL
);
ALTER TABLE approval_rules ADD COLUMN source TEXT NOT NULL DEFAULT 'manual'; -- manual|preset
```

### Daemon

| File | Responsibility |
|---|---|
| `internal/approvals/presets.go` | `Compile(projectID, preset, overrides)`: delete this project's `source='preset'` rules, insert the compiled set (transactional). `EffectivePolicy(projectID)` for display. Escalation guard (Fusion R13): switching to `unrestricted`, or overriding `command_exec`/`git_push` to `allow`, requires `{"confirm": true}` in the request body → else 428 with an explanation payload (UI renders a confirm dialog). |
| `internal/api/presets.go` | `GET/PUT /api/projects/{id}/permission-preset`. Dispatcher (if present) reads locked-down via a store check in its pick gate. |

### Web

- **Project Settings** (`/p/:slug/settings`, Phase 4 page): "Permissions" section — preset radio (three cards with plain-language descriptions), category table (name, plain description, effective allow/ask badge, override toggle), confirm dialog on escalation (renders the 428 payload).
- **Approval card uplift** (Approvals page + Overview rail component): render `request_json` details structurally — tool name chip, command/args in a code block, `cwd` line, session link — replacing the current raw summary. Same component consumed by Phase 9 console (keep it dependency-light).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/permission-presets off fresh main. Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-11-permission-presets.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (semantics table is normative — we compile presets into auto-approve rules; no auto-deny exists).
- tools/swarmery/internal/approvals/ (rules matching engine + approval_rules store), internal/api/ approval-rules handlers, the Approvals page + rail card components in web/src.

Tasks:
1. Migration 0029; store helpers (preset get/put, preset-rule replace transaction, source column respected by existing rule CRUD — manual rules must never be touched by Compile).
2. presets.go with the categoryPatterns map exactly as specced (command_exec compiled last), Compile/EffectivePolicy, escalation guard returning 428 {reason, escalations:[…]}. Tests: compile per preset, override matrix, escalation cases, manual-rule preservation, locked-down flag surfaced.
3. API endpoints (requireLocalOrigin); dispatcher pick-gate hook if internal/dispatch exists on main (else leave a documented store helper the dispatcher phase consumes).
4. Settings "Permissions" section + confirm dialog; approval-card context component (tool chip, args code block, cwd, session link) replacing the raw view in Approvals page and Overview rail.
5. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean. Manual e2e: set approval-required, dispatch/run a session that edits a file → request queues with full context visible; set unrestricted (confirm dialog) → same action auto-approves.

Report back: compile test matrix, e2e transcript, deviations.
```

## Acceptance criteria

- [ ] Switching presets replaces only `source='preset'` rules; manual rules untouched (test-proven).
- [ ] `approval-required` → tool call queues; card shows tool, command, cwd, session link inline.
- [ ] Escalation to `unrestricted` without confirm → 428 + dialog; with confirm → compiled; `git_push` never auto-approved under default `unrestricted`.
- [ ] `locked-down` project: dispatcher refuses its Todo tasks with the documented error (when Phase 3 present).
- [ ] `make test` + `npm run build` green; scan-flavor ✓ clean.
