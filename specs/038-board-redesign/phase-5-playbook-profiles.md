# Phase 5 — Playbook profiles

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/playbook-profiles`
**Depends on:** — (can run any time; merge after Phase 2 to inherit its Run-action defaults naturally)
**Estimate:** 1 day

## Objective

Playbooks stop pretending to be a user choice (picked 1× across 253 cards) and become dispatch policy: `quick-fix` is aliased away (it is byte-identical to `standard`), the dead `model:` frontmatter knob is wired into dispatch, a `permission_mode:` knob is added, and cards without an explicit playbook get one auto-selected and **stamped back onto the card** so the UI always shows what actually ran.

## Design

### 5.1 Alias `quick-fix` → `standard` — `internal/playbooks`

- Delete `internal/playbooks/builtin/quick-fix.md`.
- In `Registry.resolve`, map the name `"quick-fix"` to the `standard` builtin before lookup (existing cards and API callers keep working; a project-local `.claude/playbooks/quick-fix.md` still overrides, because project resolution runs first — preserve that ordering).
- The list endpoint (`GET /api/playbooks`) no longer returns `quick-fix`; `resolvePlaybookName` in `internal/api/playbooks.go` accepts it and canonicalizes to `standard` on write, so a PATCH with `playbook:"quick-fix"` stores `"standard"`.

### 5.2 Wire `model:` and add `permission_mode:` — `internal/playbooks` + `internal/dispatch`

- Frontmatter gains `permission_mode` with the closed set `bypassPermissions | acceptEdits | default` (empty = inherit the global `SWARMERY_DISPATCH_PERMISSION_MODE` knob, see `internal/claudeflags/permission.go:58`). Unknown value = parse error, same severity as an unknown template var.
- `runPlaybook` model resolution (`internal/dispatch/service.go:751`) becomes a three-step fallback:

```go
model := c.Model.String          // explicit per-card override wins
if model == "" {
    model = pb.Model             // then the playbook's declared model
}
if model == "" {
    model = defaultModel         // then the global default
}
```

- The spawn spec's permission mode resolves the same way: playbook value if set, else the global knob. `review-heavy`'s `self-review` stage is a natural `acceptEdits` candidate but **do not change the builtins' behavior in this phase** — the knob ships neutral (unset) in all builtins; changing defaults is an operator decision after observing runs.
- `PlaybookDetail` in `web/src/pages/Playbooks.tsx` already renders the model chip — it stops lying the moment dispatch honors the value. Add a `permission_mode` chip beside it when set.

### 5.3 Auto-profile at dispatch — `internal/dispatch/service.go`

Where the playbook is resolved during `admit()`/`runPlaybook` setup, when the card carries no explicit playbook:

```go
// autoProfile picks a recipe for a card that never chose one. Deterministic
// and cheap on purpose: prompt size and declared dependencies are the two
// signals we have before any model runs. The choice is stamped back onto the
// row so the card shows what actually ran — an unstamped implicit default is
// how the playbook column stayed 99% NULL for its whole life.
func autoProfile(prompt string, deps []string) string {
    if len(prompt) > 1500 || len(deps) > 0 {
        return "plan-first"
    }
    return "standard"
}
```

Stamp with `UPDATE tasks SET playbook=? WHERE id=? AND (playbook IS NULL OR playbook='')` right after resolution, and emit the `task_updated` frame the other dispatch UPDATEs emit so the chip appears live. `review-heavy` remains opt-in only (human choice in the modal) — auto-escalating to strict verification would spend verify budget on noise.

### 5.4 UI honesty — pickers

- `web/src/workspace/PlaybookPicker.tsx`: empty state label changes from implying "standard" to **"Auto (chosen at dispatch)"**; `quick-fix` disappears from options (it is no longer listed by the API).
- `web/src/workspace/NewTaskModal.tsx` / `TaskModal.tsx`: no structural change — the picker keeps working as the explicit override path.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/playbook-profiles cut from origin/main. Stage explicit paths only.

Read first:
- tools/swarmery/internal/playbooks/ (registry resolve order: project dir first, then builtin; frontmatter parsing; builtin/*.md)
- tools/swarmery/internal/api/playbooks.go (resolvePlaybookName, list endpoint, duplicate endpoint)
- tools/swarmery/internal/dispatch/service.go (playbook resolution in admit/runPlaybook, model fallback at ~751, spawn spec permission mode)
- tools/swarmery/internal/claudeflags/permission.go (:58, the global knob)
- tools/swarmery/web/src/workspace/PlaybookPicker.tsx, web/src/pages/Playbooks.tsx
- The design in this doc (sections 5.1–5.4) — follow it exactly.

Tasks, in order:
1. TDD the alias (section 5.1): failing tests — resolve("quick-fix") returns the standard recipe; a project-local quick-fix.md still overrides; the list output omits quick-fix; resolvePlaybookName canonicalizes on write. go test ./internal/playbooks ./internal/api -v. Then delete builtin/quick-fix.md and implement.
2. TDD frontmatter permission_mode (section 5.2): valid values parse, unknown value is a parse error, empty inherits. Then wire the model three-step fallback and permission-mode resolution in dispatch, with a test asserting the spawn spec's model/permission for: card override, playbook value, global default.
3. TDD autoProfile (section 5.3): >1500 chars → plan-first; deps present → plan-first; else standard. Then wire the stamp-back UPDATE + task_updated frame; test that an explicit playbook is never overwritten.
4. UI (section 5.4): picker label "Auto (chosen at dispatch)"; permission_mode chip in PlaybookDetail.
5. Verify: cd tools/swarmery && go vet ./... && go test ./internal/playbooks ./internal/dispatch ./internal/api. Do NOT run make test (pre-existing planrun TestHealStale hang). cd web && npm run build.
6. Commit conventionally (feat(swarmery): …, the builtin deletion as its own commit), push, open PR to main titled "feat(swarmery): playbooks become dispatch policy — alias quick-fix, wire model/permission, auto-profile".

Report back: test names, the exact resolve-order behavior you found for project-local overrides, any deviation with reason.
```

## Acceptance criteria

- [x] `builtin/quick-fix.md` is gone; `resolve("quick-fix")` returns `standard`; a project-local `quick-fix.md` still overrides; writes canonicalize the name; all covered by tests.
- [x] `permission_mode:` frontmatter parses with a closed set, errors on unknown values, inherits the global knob when empty; covered by tests.
- [x] Dispatch model resolution is card → playbook → default, and the spawn permission mode is playbook → global; covered by a spec-level test.
- [x] Cards dispatched without an explicit playbook get `standard`/`plan-first` auto-selected by the documented rule and **stamped on the row** (visible as the card's chip); explicit choices are never overwritten; covered by tests.
- [x] `review-heavy` is never auto-selected.
- [x] Picker shows "Auto (chosen at dispatch)" as the empty state; `quick-fix` absent from options; PlaybookDetail shows the permission chip.
- [x] `go vet` + targeted tests green; `npm run build` green; PR to `main` opened.

## Completion Report

**Status: DONE** — implemented 2026-08-11, independent review SPEC APPROVED / QUALITY APPROVED, PR [#217](https://github.com/atretyak1985/swarmery/pull/217) (`feat/playbook-profiles`, commits `0d8cb13` alias, `86c9b87` dispatch policy, `5035a8c` UI) open against `main`.

**What shipped**
- `quick-fix` builtin deleted; alias to `standard` lives in `Registry.Get` **after** the project-first merged lookup — a project-local `quick-fix.md` still overrides and stays listed, the retired name never re-appears in `List`. `resolvePlaybookName` returns the resolved playbook's own name → writes canonicalize lazily.
- `permission_mode:` frontmatter (closed set, parse-error on unknown, empty inherits the global knob), plumbed to argv via new `RunSpec.PermissionMode` + `permissionArgs` in `dispatch/runner.go`. Builtins ship with it unset.
- Model resolution card → playbook → default (`service.go` resolution sites only — 4 hunks, no drift into admission/heal SQL; collision risk with #215 confirmed low by review).
- `autoProfile` (>1500 chars or deps → `plan-first`, else `standard`; `review-heavy` never auto) + `stampPlaybook` guarded UPDATE + `task_updated` frame — the chip shows what actually ran.
- UI: picker empty state "Auto (chosen at dispatch)"; **review's Important finding fixed in-phase by the controller** — the filter hiding `standard` from options is gone (auto-stamped `standard` cards rendered as blank/Auto); PlaybookDetail permission chip.

**Verification:** 21 new top-level tests + 12 subtests (red-first, verified); `go vet` clean; playbooks/dispatch/api green (reviewer re-ran independently); `npm run build` green post-fix.

**Deviations (accepted by review):** alias in `Get` not `resolve` (resolve feeds `List`; the doc's own no-relist requirement forces this); `runner.go` touched for argv plumbing; three string consequence-edits (glossary/docs/mock).

**Deferred / follow-ups:**
1. `PlaybookHint` under Auto shows standard's description even when auto-profile would pick `plan-first` — cosmetic, needs a client-side mirror of the rule.
2. Stored `quick-fix` rows not migrated (alias covers reads; optional one-line UPDATE).
