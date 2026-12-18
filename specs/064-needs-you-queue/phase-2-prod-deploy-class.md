# Phase 2 — Production-deploy approval class
Status: Pending
**Covers:** SC-7, SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/needs-you-p2-prod-deploy` off `main` · **Depends on:** — · **Parallel with:** phase 1 · **Estimate:** 0.5–1 day

## Goal

A permission request whose tool call matches the prod-deploy pattern list is recorded, never auto-approved, handed straight to the session's native permission dialog, and refused (HTTP 403) by every remote approve/answer path.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/store/migrations/0096_permission_risk_class.sql` (+ `internal/store/migrate_permission_risk_class_test.go`)
- Create `tools/swarmery/internal/approvals/prodguard.go` and `prodguard_test.go`
- Modify `tools/swarmery/internal/approvals/approvals.go` (`Options`, `Open` ~L274-360, `resolveLocked`, new `ErrLocalOnly`)
- Modify `tools/swarmery/internal/approvals/approvals_test.go` / `rules_test.go` (new cases)
- Modify `tools/swarmery/internal/api/approvals.go` (`permissionRequestDTO` + selects; `resolveApproval` ~L187 403 path) and its test file `internal/api/approvals_prod_deploy_test.go` (create)
- Modify `tools/swarmery/cmd/swarmery/main.go` (~L1521 beside `--approval-timeout`; `approvals.New` at ~L1915)
- Modify `overlays/_schema/project.schema.json` (document `approvals.prodDeployPatterns`, neutral description)
- Modify `tools/swarmery/web/src/api/types.ts` (`PermissionRequest.riskClass: '' | 'prod-deploy'`) — type only; UI is phase 5

## Implementation Details

Migration: `ALTER TABLE permission_requests ADD COLUMN risk_class TEXT NOT NULL DEFAULT '';` (`''` = ordinary, `'prod-deploy'`).

`prodguard.go`:
```go
const RiskProdDeploy = "prod-deploy"
const ViaLocalOnly = "local-only"
const LocalOnlyReason = "production deploy — confirm it in the session's own terminal; remote approval is disabled"

// DefaultProdDeployPatterns are neutral, vendor-free rule globs (same syntax as approval_rules,
// see ParseRulePattern). Matched case-insensitively against the tool's argument string.
var DefaultProdDeployPatterns = []string{
	"Bash(*deploy*prod*)", "Bash(*release*prod*)",
	"Bash(terraform apply*)", "Bash(*terraform*apply*prod*)", "Bash(*kubectl*prod*)",
	"Bash(*helm*upgrade*prod*)", "Bash(*git push*prod*)",
}
type ProdGuard struct { extra []RulePattern; projectCache sync.Map /* path → {mtime, []RulePattern} */ }
func NewProdGuard(extra []string) (*ProdGuard, error)               // validates via ParseRulePattern
func (g *ProdGuard) Match(projectDir, toolName string, in json.RawMessage) bool
```
`Match` = defaults ∪ daemon extras ∪ `<projectDir>/.claude/project.json` → `{"approvals":{"prodDeployPatterns":[…]}}` (re-read when mtime changes; unreadable/malformed file → log once, use defaults+extras — never fail open to "no guard"). Lower-case both pattern inner glob and arg before `globMatch`. Project dir = `projects.path` of the session's project.

`Open` (approvals.go), right after the `permission_requests` INSERT and event insert, BEFORE `matchRuleLocked`:
```go
if s.opt.ProdGuard != nil && s.opt.ProdGuard.Match(projectDir, in.ToolName, in.ToolInput) {
	s.db.Exec(`UPDATE permission_requests SET risk_class = ? WHERE id = ?`, RiskProdDeploy, id)
	// immediate hand-off: resolved_elsewhere → long-poll answers 204 → shim prints nothing →
	// Claude Code shows its native dialog (internal/hookshim/shim.go:172).
	if err := s.resolveLocked(id, StatusResolvedElsewhere, ViaLocalOnly, LocalOnlyReason, nil); err != nil { … }
	s.notifyApproval(notify.EventApprovalRequested, id, sessionID, in.ToolName, in.ToolInput, LocalOnlyReason)
	return id, ch, true, nil   // rule evaluation never reached
}
```
`resolveLocked`: if the row's `risk_class='prod-deploy'` and `status == StatusApproved` → return `ErrLocalOnly` (defense in depth; covers `Decide`, `Answer`, any future caller). Also `matchRuleLocked` returns 0 for such rows (belt).

API `resolveApproval`: after parsing the id, read `risk_class`; when `prod-deploy` and action is `approve` or `answer`, respond
`403 {"error":"production deploys must be confirmed in the session's terminal","code":"prod_deploy_local_only"}`. Map `ErrLocalOnly` to the same 403 in the error switch. Add `RiskClass string \`json:"riskClass"\`` to `permissionRequestDTO`, `COALESCE(risk_class,'')` to `permissionRequestSelect` and to the local query in `listApprovals`.

Config: `--prod-deploy-patterns` (comma-separated rule globs; env `SWARMERY_PROD_DEPLOY_PATTERNS`), parsed at startup by `NewProdGuard` (invalid pattern → startup error), passed as `approvals.Options.ProdGuard`. There is NO flag to disable the defaults.

## Copy-paste Agent Prompt

```
You are implementing phase 2 of the needs-you-queue plan in /Volumes/Work/swarmery (Go daemon tools/swarmery).
Fresh worktree: git worktree add ../swarmery-p2 -b feat/needs-you-p2-prod-deploy main

READ FIRST: tools/swarmery/internal/approvals/approvals.go (Open L274-360, resolveLocked, Decide/Answer),
tools/swarmery/internal/approvals/rules.go (ParseRulePattern, globMatch, matchRuleLocked),
tools/swarmery/internal/approvals/toolarg.go (argOf), tools/swarmery/internal/approvals/rules_test.go,
tools/swarmery/internal/api/approvals.go (hookPermissionRequest 204 path, resolveApproval),
tools/swarmery/internal/api/approvals_restart_test.go (handler test harness), tools/swarmery/internal/hookshim/shim.go,
tools/swarmery/cmd/swarmery/main.go around --approval-timeout and approvals.New.
Design: this phase doc, Implementation Details.

TASKS
1. Migration (0096 reserved; re-check main and open branches, take next free) adding permission_requests.risk_class + migrate test.
2. prodguard.go with neutral defaults, daemon extras, per-project project.json key approvals.prodDeployPatterns (mtime cache), case-insensitive match. Tests: default match, extras match, project file match, malformed project file keeps defaults, non-Bash tool not matched by Bash patterns.
3. Open(): prod-deploy branch before matchRuleLocked as designed; resolveLocked ErrLocalOnly guard.
4. Service tests: (a) matching request → row risk_class='prod-deploy', status resolved_elsewhere, resolved_via local-only, waiter receives StatusResolvedElsewhere; (b) with an enabled approve rule `Bash(*)` and a global rule `Bash` the row is STILL not approved; (c) Decide(id, approved) on a prod-deploy row → ErrLocalOnly (seed a pending prod-deploy row directly to reach the guard).
5. API tests (httptest): hook POST for a matching command returns 204 immediately (well under 1s); POST /api/approvals/{id} {"action":"approve"} → 403 with code prod_deploy_local_only; {"action":"answer"} → 403; GET /api/approvals?status=all includes "riskClass":"prod-deploy".
6. main.go flag --prod-deploy-patterns (+ env). overlays/_schema/project.schema.json: add approvals.prodDeployPatterns (array of strings, neutral description).
7. web/src/api/types.ts: riskClass on PermissionRequest (type only). Biome only, NEVER npx prettier.

DO NOT: change anything under plugins/**; add vendor or company names to defaults; add a PreToolUse hook (deferred);
offer any switch that turns the guard off.

VERIFY:
  go -C /Volumes/Work/swarmery-p2/tools/swarmery test ./internal/approvals ./internal/api ./internal/store
  make -C /Volumes/Work/swarmery-p2/tools/swarmery test
  npm --prefix /Volumes/Work/swarmery-p2/tools/swarmery/web run build
  bash /Volumes/Work/swarmery-p2/scripts/scan-flavor.sh

TICK CONTRACT: flip `Status:` to `In progress` at start; add a `kind: posterior` block in `## Forecast` before
your first edit; tick each satisfied Acceptance Criteria box in THIS doc immediately after its verification passes
(one edit per task, never batched); when the last box is ticked fill `## Completion Report` (≤50 lines) incl.
"Where reality diverged" if needed and the mandatory **Blocked calls**, **Delegation cost**, **What would have
made this cheaper** fields (exact wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, migration number, test names added, the final default pattern list.
Conventional commits; no push/PR unless told.
```

## Dependencies

None. Parallel with phase 1.

## Acceptance Criteria

- [x] Migration adding `permission_requests.risk_class` exists; `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/store` passes.
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/approvals -run ProdGuard` passes (defaults, extras, project file, malformed file, non-Bash).
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/approvals -run ProdDeploy` passes, including the test proving an enabled `Bash(*)` approve rule does not approve a prod-deploy call.
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api -run ProdDeploy` passes: hook 204, approve → 403 `prod_deploy_local_only`, answer → 403, list exposes `riskClass`.
- [x] `grep -n "prod-deploy-patterns" /Volumes/Work/swarmery/tools/swarmery/cmd/swarmery/main.go` and `grep -n "prodDeployPatterns" /Volumes/Work/swarmery/overlays/_schema/project.schema.json` both match.
- [x] `git -C /Volumes/Work/swarmery diff --stat main -- plugins` prints nothing and `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh` reports clean.
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0.

## Notes

Known gap: allowlisted or bypass-mode commands never raise a PermissionRequest, so they never reach this guard. Closed by the separate plan `../../prod-deploy-pretooluse-ask/plan/` (operator decision 2026-10-06). The default list above was tightened the same day: bare `Bash(*--prod*)` / `Bash(*--production*)` are dropped because they match `npm ci --production`; `deploy … --prod` is still caught by `Bash(*deploy*prod*)`, and a project whose deploy CLI has no "deploy" word adds its own pattern via `approvals.prodDeployPatterns`.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T12:00:00Z
areas: [internal/approvals, internal/api, internal/store, cmd/swarmery]
files: [internal/approvals/prodguard.go, internal/approvals/approvals.go, internal/api/approvals.go, internal/store/migrations/0096_permission_risk_class.sql]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["resolveLocked inside Open emits WS frames twice", "project dir lookup for hook-minted stub sessions on '(unknown)'"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-06T00:00:00Z
areas: [internal/approvals, internal/api, internal/store, cmd/swarmery, overlays/_schema, web/src/api]
files: [internal/store/migrations/0096_permission_risk_class.sql, internal/store/migrate_permission_risk_class_test.go, internal/approvals/prodguard.go, internal/approvals/prodguard_test.go, internal/approvals/approvals.go, internal/approvals/rules_test.go, internal/api/approvals.go, internal/api/approvals_prod_deploy_test.go, internal/api/ws_test.go, cmd/swarmery/main.go, overlays/_schema/project.schema.json, web/src/api/types.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["ws_test permissionRequestKeys pins DTO keys — must add riskClass", "required TS field would break mock literals — make it optional", "make test may hang on planrun TestHealStale (known pre-existing)"]
confidence: 0.75
```

## Completion Report

**Shipped** — `prod-deploy` approval class. Commit `ed6c3f0b` on `feat/needs-you-p2-prod-deploy`, PR #471 (open). New: migration `0096_permission_risk_class.sql`, `approvals/prodguard.go` (228), `prodguard_test.go`, `api/approvals_prod_deploy_test.go`, `store/migrate_permission_risk_class_test.go`. Modified: `approvals/approvals.go`, `api/approvals.go`, `rules_test.go`, `ws_test.go`, `cmd/swarmery/main.go`, `overlays/_schema/project.schema.json`, `web/src/api/types.ts`. 854 insertions.

**Verification**
- `-run ProdGuard` (6 tests), approvals `-run ProdDeploy` (3), api `-run ProdDeploy` (hook 204 in 0.17 s; approve/answer 403 `prod_deploy_local_only`; `riskClass` in list; 403 wins over 410) — pass.
- `npm ci --production` does not match; `acme-cli deploy --prod` does (operator decision D1).
- `go test -count=1 ./internal/api ./internal/approvals ./internal/store` on the committed tree, quiet machine — all ok.
- `make test`: executor run 2 exit 0. Controller run on the committed tree under load: `internal/api` timed out in `TestListApprovals` — pre-existing test race (three async hooks, waits on the first; under load they insert out of order). `-count=20` of that test: ok. Quiet re-run of `make test` on the committed tree: exit 0, 94 packages ok.
- `scan-flavor.sh` ✓ clean; `git diff --stat main -- plugins` empty; `apply-counts --check` exit 0. Review: PASS, no path approves a prod-deploy row remotely or by rule.

**Deviations** (all accepted by the reviewer)
- `risk_class` written in the INSERT under the service mutex, not a later UPDATE.
- `matchRuleLocked` unchanged: `Open` returns before rule evaluation; `resolveLocked` refuses `approved` on prod rows.
- Failed hand-off → `Open` returns an error → shim gets 5xx → native dialog.
- `ErrLocalOnly` checked before the already-resolved check; API pre-checks approve and answer.
- TS field optional (`riskClass?:`); project.json cache keyed by mtime+size; exported `SplitPatternList`; `ws_test.go` DTO key pin updated.
- Controller added 5 s timeouts to `TestOpenProdDeployIgnoresApproveRules` so a broken hand-off fails instead of hanging for 10 min.

**Deferred / follow-ups**
- `riskClassLocked` reads `project.json` while holding the approvals mutex (a stalled filesystem blocks approvals).
- A failed hand-off leaves a pending prod row; a hook retry long-polls ~120 s before the native dialog.
- Globs are defeated by shell quoting — the guard is accident protection, not an adversary defence.
- Allowlisted / bypass-mode commands never reach the guard — separate plan `prod-deploy-pretooluse-ask`.

**Blocked calls**
- The worktree guard refused the executor's `git -C` on `/Volumes/Work/swarmery-wt-needs-you-p2`; harness isolation, reconciled by the controller onto the planned worktree (same base `aeb4ae64`).
- One heredoc append refused; redone with Edit.

**Delegation cost**
- implementation-agent: ~23.9 min wall-clock.
- code-reviewer: ~1.8 min.

**What would have made this cheaper** — a `make test` that does not share the machine with another full run would have avoided two flaky-test detours and a 10-minute timeout.
