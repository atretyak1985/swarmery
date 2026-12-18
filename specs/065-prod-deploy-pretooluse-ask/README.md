# Prod-deploy PreToolUse "ask" guard

**Started:** 2026-10-06 · **Status:** active

**Task-id:** `2026-10-06-prod-deploy-pretooluse-ask` · **Repo:** `/Volumes/Work/swarmery` (`plugins/core`, `scripts/tests`, `tools/swarmery/internal/approvals`) · **Sibling plan:** `../../needs-you-queue/plan/` (phase 2 = daemon `prod-deploy` class)

## Objective

Close the gap the sibling plan leaves open: the daemon's `prod-deploy` class only sees commands that raise a `PermissionRequest`. A deploy that is allowlisted in `settings.json`, or runs in auto/bypass mode, never prompts and ships with no human confirmation. Ship a core-plugin `PreToolUse` hook on `Bash` that returns `permissionDecision: "ask"` for commands matching the same prod-deploy patterns the daemon uses, so Claude Code shows its native local dialog regardless of allow rules — and, in modes where `ask` is not honoured, falls back to `deny` (burn-in first).

## Architecture decisions (grounded in code)

1. **It lives in the core plugin, not the daemon hookshim.** `plugins/core/hooks/hooks.json` already registers PreToolUse hooks on `Bash` (`bash-shape-guard.sh`) and `Edit|Write` (`protect-sensitive-files.sh`); the daemon's `internal/hookshim/shim.go` is a `PermissionRequest` shim installed via `internal/hookcfg` into operators' settings and only exists where the daemon is installed. A plugin hook reaches every consumer through `/plugin update` and works with no daemon running. New script: `plugins/core/hooks/prod-deploy-guard.sh`, added as a second entry under the existing `"matcher": "Bash"` block.
2. **One canonical pattern list, test-locked across both consumers.** Canonical defaults: `plugins/core/hooks/lib/prod-deploy-patterns.txt` (one rule glob per line, `#` comments; seeded verbatim with the sibling plan's `DefaultProdDeployPatterns`). The daemon cannot read it at runtime (separately installed binary; `go:embed` cannot reach outside the `tools/swarmery` module), so phase 3 adds a Go parity test reading the file by relative path and asserting equality with `approvals.DefaultProdDeployPatterns` — the same drift-test pattern the web glossary uses. Matching semantics are shared through one fixture, `scripts/tests/fixtures/prod-deploy-patterns/cases.tsv` (`command<TAB>expect`), consumed by both the bash test and the Go test.
3. **Same pattern grammar as the daemon.** `Tool(argGlob)` from `tools/swarmery/internal/approvals/rules.go` (`ParseRulePattern`, `globMatch`): literal tool name, `*` = any run of characters including `/`, spaces, newlines; anchored at both ends; everything else literal. Case-insensitive (sibling phase 2 lower-cases both sides). Bash arg = `tool_input.command` (`toolarg.go:14`). The bash matcher escapes `? [ ] \` before `[[ == ]]` so only `*` is a wildcard.
4. **Per-project extras from the same key the daemon reads**: `${CLAUDE_PROJECT_DIR:-<payload cwd>}/.claude/project.json` → `.approvals.prodDeployPatterns[]` (strings only; non-strings skipped). Daemon-only `--prod-deploy-patterns` extras are NOT visible to the hook, by decision (D2 below): `project.json` is the only per-project channel.
5. **Fail-safe direction — never silently allow.** Malformed/unreadable `project.json` → defaults only + one stderr line. Defaults file missing → treat as a broken install: `ask` on every Bash call with a "guard misconfigured" reason. `jq` absent → match patterns against the raw stdin payload text (substring globs still hit the JSON-escaped command).
6. **Mode table is measured, not assumed.** The Claude Code hooks reference says `ask` "displays the permission prompt even when the tool is in an allow rule or when auto-mode would normally skip the prompt"; behaviour in `bypassPermissions` and headless `-p` is not settled by the docs. Phase 1 is a spike that measures it; phase 2 encodes the result as a `decision_for_mode()` table (`ask` where honoured, `deny` where not).
7. **Burn-in follows `docs/GATE-HARDENING.md`.** Two rules, per-rule mode like `rule_mode()` in `bash-shape-guard.sh`: `ask` (enforced from day one — a false positive costs one local prompt) and `deny-fallback` (starts in `warn`: logs + still emits `ask`; flips to `block` only from a filled GATE-HARDENING row, because a false deny breaks headless plan runs). Log: `prod-deploy-guard.jsonl`, same record shape and path resolution as `bash-shape-guard.sh`'s `guard_log_file()`.
8. **Ordering with the daemon.** An `ask` produces a native prompt, which raises a `PermissionRequest`, which the swarmery shim can approve remotely unless sibling phase 2's `local-only` hand-off has shipped. So the release (phase 4) depends on sibling phase 2 being merged.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Spike: does PreToolUse `ask` force a prompt, per mode | `phase-1-ask-mode-spike.md` | — |
| 2 | Core hook, canonical pattern list, behavioural tests | `phase-2-core-hook.md` | 1 |
| 3 | Daemon parity test against the canonical list | `phase-3-daemon-parity.md` | 2, sibling needs-you-queue phase 2 |
| 4 | Release: semver, docs, burn-in row, quality gate | `phase-4-release-quality-gate.md` | 3 |

**Critical path:** 1 → 2 → 3 → 4 (strictly sequential; 3 additionally waits on the sibling plan's phase 2 merge).

**Branches:** `feat/prod-deploy-ask-p<N>-<slug>` off `main`, one PR per phase (phase 1 may ship only the probe script + matrix fixture).

## Cross-cutting risks

- **`ask` ignored in bypass / headless** — mitigated by phase 1 measurement and the `deny-fallback` rule; if neither `ask` nor `deny` is honoured in a mode, phase 1 records the finding and phase 2 documents it as a known gap.
- **False positives** from broad defaults. Mitigated by D1 (bare `--prod` / `--production` dropped); remaining broad globs such as `Bash(*kubectl*prod*)` cost one local prompt each. Any later list change must touch Go + txt together (parity test).
- **Neutrality** — no brand tokens in `plugins/**`; `scripts/scan-flavor.sh` must stay clean.
- **Shared checkout** — other agents commit here; each phase works in its own worktree and stages explicit paths.
- **Installed plugins come from the cache** — live testing uses `claude --plugin-dir plugins/core`, never re-registering the marketplace.

## Pre-mortem

1. *The hook ships but `ask` silently proceeds in `-p` plan runs* → phase 1 measures `-p` explicitly and checks whether the hook can detect headless (`CLAUDE_CODE_ENTRYPOINT` in hook env); phase 2's table keys off what was measured.
2. *Bash glob semantics drift from Go `globMatch`* → one shared `cases.tsv`, run by both test suites (phases 2 and 3), including newline, `?`, `[` and case cases.
3. *Remote approval of the escalated prompt* → phase 4 refuses to release until sibling phase 2 is on `main` (criterion checks `prodguard.go` exists on `main`).

## Operator decisions (2026-10-06)

The four questions this plan opened are answered:

- **D1 — tighten the default list now.** Drop bare `Bash(*--prod*)` and `Bash(*--production*)` from both the txt list and the sibling plan's `DefaultProdDeployPatterns` (both edited). `npm ci --production` and `yarn install --production` become `no-match` rows in `cases.tsv`; `deploy … --prod` stays caught by `Bash(*deploy*prod*)`. A deploy CLI without the word "deploy" is a per-project `approvals.prodDeployPatterns` entry.
- **D2 — `project.json` is the only per-project channel.** Daemon-only `--prod-deploy-patterns` extras do not reach the hook; no `SWARMERY_PROD_DEPLOY_PATTERNS` session env.
- **D3 — v1 matches the `Bash` tool only.** MCP or other deploy tools are a later follow-up, taken up when a real one appears; non-`Bash(…)` entries in `prodDeployPatterns` are ignored by the hook (the daemon still honours them).
- **D4 — deny in non-interactive contexts.** If phase 1 shows `ask` does not block in headless/`-p` runs, every prod-deploy match there is denied, which blocks headless production deploys entirely — intended. If phase 1 shows headless cannot be told apart from interactive inside the hook, phase 2 denies wherever `ask` was measured as non-blocking. The `deny-fallback` rule still follows `docs/GATE-HARDENING.md` burn-in (warn → block from a filled row); D4 fixes the target, not the rollout.

## Definition of Done

- [ ] Phase 1 matrix committed at `scripts/tests/fixtures/prod-deploy-ask/matrix.json` with every mode `honoured | ignored | inconclusive`.
- [ ] `bash /Volumes/Work/swarmery/scripts/tests/prod-deploy-guard.test.sh` and the Go parity test pass on `main`.
- [ ] `plugins/core/.claude-plugin/plugin.json` and marketplace `metadata.version` bumped; `scripts/scan-flavor.sh` clean.
- [ ] `docs/GATE-HARDENING.md` carries a `prod-deploy-guard.sh` section with both rules.
- [ ] Phase 4 Completion Report pastes the gate outputs; `plan/SUMMARY.md` written.
