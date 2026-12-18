# Design — Plugin drift visibility

**Task id:** `2026-07-28-plugin-drift-visibility`
**Repo:** `/Volumes/Work/swarmery` → `tools/swarmery` (Go daemon + React SPA)
**Status:** spec approved, plan pending

---

## 1. Objective

Make a plugin that is enabled but not actually loadable **visible before it costs a session**, instead of being discovered by noticing that agents silently disappeared.

## 2. The incident this comes from

On 2026-07-28 a session in `/Volumes/Work/swarmery` lost all 40 `core@swarmery` agents. Nothing in the dashboard, the statusline, or the session indicated a problem — `@agent-…` autocomplete simply returned nothing.

Reconstructed timeline:

| When | Event |
|---|---|
| 2026-07-26 15:22 | `42ff127 chore(core): bump core to 2.4.0` — marketplace catalog moves past the cached version |
| 2026-07-27 00:36 | Marketplace clone fast-forwards to `4ff4f9d` (reflog of `~/.claude/plugins/marketplaces/swarmery`) |
| — | Version 2.4.0 is never fetched into `~/.claude/plugins/cache/swarmery/core/` (only `1.2.0` and `2.2.0` exist there) |
| 2026-07-28 09:54 | Cache GC writes `core/2.2.0/.orphaned_at` (`1785221650433`); the previously loaded copy is gone |

Root cause: `.claude/settings.json` carries `enabledPlugins: {"core@swarmery": true}`, but `enabledPlugins` only **enables an already-installed** plugin. The sole install record for `core@swarmery` in `~/.claude/plugins/installed_plugins.json` is `scope: project`, `projectPath: /Volumes/Work/ProjectA/scripts`, version `1.2.0`. For this project the plugin was never installed at all; it had been resolving purely through a cached copy that the GC finally reclaimed.

The dashboard could not have shown this: `GET /api/projects/{id}/plugins` (`internal/api/project_plugins.go:120-127`) merges exactly two inputs — the marketplace catalog and `enabledPlugins` — and renders `core · on` regardless of whether anything is installed.

## 3. Scope

**In scope:** detection of plugin drift across **all marketplaces** (not just `@swarmery`), passive status in the project plugins card, an aggregate signal in the sidebar health line and the System findings view, an outbound webhook event, an in-session warning at SessionStart, and a one-click repair action.

**Out of scope:** managing plugin installation beyond `install`/`update` of an already-catalogued plugin; any change to marketplace publishing; anything in `plugins/**` (this is a `tools/swarmery` change only, so the neutrality scan does not apply).

## 4. Data sources

Three inputs, resolved per project:

```
claude plugin list --json --available     →  installed[]: id, version, scope, projectPath,
  (exec, ~300 ms, cwd = project.path)          enabled, installPath, notes[]
                                              available[]: pluginId, name, description,
                                                           marketplaceName  (NO version)

marketplaces/<mkt>/plugins/<name>/        →  catalogue version of each pack
  .claude-plugin/plugin.json

projectscan.ReadPluginState(path, nil)    →  this project's enabledPlugins
```

### 4.1 Why the CLI and not the cache directory

Reading `.orphaned_at` / `.in_use` markers directly is tempting — that is literally how the incident was diagnosed — but those are undocumented Claude Code internals. If a marker is renamed, a file-scraping detector keeps returning "no drift" and quietly resumes lying, which is the exact failure this feature exists to prevent. `claude plugin list --json` is a supported contract, is ~300 ms, and already ships some diagnostics of its own in `notes[]`, e.g.:

> `lsp-pack@swarmery` → *"Disabled in ~/.claude/settings.json but still loads — project settings enable it, which overrides your user setting"*

`available[]` carries **no version field**, so "catalogue ahead of installed" must come from each pack's own `plugin.json` in the clone. This matches the note already in `internal/marketplace/marketplace.go:15-17` ("The manifest carries no per-plugin version — pack versions live in each pack's own plugin.json"); `marketplace.Read` gains an optional per-pack version read.

### 4.2 Resolution rule (the bug, stated precisely)

A plugin `X@mkt` enabled by a project at path `P` counts as **available** iff `installed[]` contains an entry with `id == "X@mkt"` and either:

- `scope == "user"`, or
- `scope == "project"` **and** `canonical(projectPath) == canonical(P)`.

Path canonicalisation must reuse the same normalisation that already fixes project attribution (symlinks, `/Volumes` vs `/private/var` on macOS). Without it `projectPath` will not match and every project-scoped plugin reports as missing.

Applied to the incident: `core@swarmery` has `scope=project, projectPath=/Volumes/Work/ProjectA/scripts`; for `/Volumes/Work/swarmery` it does not resolve → `plugin_enabled_not_installed`.

## 5. Rules

| Rule | Severity | Condition |
|---|---|---|
| `plugin_enabled_not_installed` | error | Project settings enable `X@mkt`, no `installed[]` entry resolves per §4.2 |
| `plugin_version_behind` | warn | `installed.version` is lower than the pack's `plugin.json` version in the clone |
| `plugin_cache_orphaned` | warn | `installPath` does not exist, or contains `.orphaned_at` |
| `plugin_note` | info | Passthrough of a Claude Code `notes[]` entry |
| `plugin_detector_unavailable` | error | The detector itself could not run (see §8.1) |

Deliberately excluded:

- *"installed but not enabled"* — a normal, intentional state; would be pure noise.
- *"marketplace clone not pulled recently"* — during the incident the clone was **fresh** (pulled 2026-07-27 00:36) while the cache was stale, so this rule would not have caught the real failure.

`plugin_cache_orphaned` does read the internal marker, but only as a corroborating warn on a path the CLI itself reported — never as the primary detector, and never as the basis of an `error`.

## 6. Architecture

New package `internal/plugindrift`, holding detection and repair, with no knowledge of HTTP or React:

```go
type Finding struct { Target, Rule, Severity, Message string }

func (d *Detector) Scan(projects []Project) ([]Finding, error)
func (d *Detector) Repair(plugin, marketplace, scope, dir string) (string, error)
```

The exec call is behind an injected runner interface so tests never need a real `claude` binary.

### 6.1 Persistence — reuse, do not duplicate

Findings are written to the existing `config_lint_findings` table (`internal/store/migrations/0001_init.sql:86-94`), which is already a generic findings store with an active/resolved lifecycle: while a rule keeps firing, the single active row is refreshed in place; a rule that stops firing gets `resolved_at`; a rule that fires again after a resolve INSERTs a new row, preserving history (`internal/sysscan/lint.go:12-19`).

**No schema migration is required.**

Target encoding extends the convention already documented in the column comment (`agent:12 | skill:3 | claude_md:<path>`):

```
plugin:<name>@<marketplace>|<project path>
```

The lifecycle sync helper is extracted from `internal/sysscan/lint.go` into a shared `internal/findings` package, unchanged in behaviour, leaving `sysscan` and `plugindrift` as two callers. Because the sync is **per rule** (`linterRules` at `lint.go:44-56` syncs each owned rule independently), two writers with disjoint rule names cannot resolve each other's rows.

This is the deciding trade-off. Extending `sysscan` itself was rejected: `sysscan` scans one `~/.claude` registry of agents/skills/hooks, whereas drift is a project × plugin matrix, and teaching `sysscan.Config` about projects and the `claude` CLI would blur the package. A separate findings table was also rejected: it would duplicate the lifecycle logic and its tests, and add a second UI surface where one already exists.

### 6.2 Scheduling

A dedicated 5-minute ticker in the daemon, alongside `procwatch.Ticker` (`cmd/swarmery/main.go:864-875`).

Not attached to the `sysscan` fsnotify watcher: `~/.claude/plugins/` churns on every marketplace pull, and an exec per filesystem event is wasted work.

## 7. Surfaces

### 7.1 Project plugins card

`projectPluginDTO` (`internal/api/project_plugins.go:49-56`) gains `status: "ok" | "missing" | "behind" | "orphaned"` and a `detail` string. `ProjectPlugins.tsx:117-141` renders a chip beside the on/off toggle.

For the incident, the `core` row reads:

```
core   missing · enabled here, installed only for /Volumes/Work/ProjectA/scripts
```

The existing "enabled-but-unknown pack" branch (`project_plugins.go:128-137`), which today smuggles an explanation into the `description` field, folds into this same status model.

### 7.2 Sidebar health line

`GET /api/health` gains `pluginDrift: {error: n, warn: n}`. `HealthFooter.tsx` already polls it every 60 s (`POLL_MS`, line 8) and only needs a badge when the counts are non-zero. No new polling.

### 7.3 System / Insights

**Correction to an earlier assumption.** Findings do *not* render in the System view for free. There is no generic target renderer: every consumer joins the table on a kind-specific target expression — `lf.target = '<kind>:' || t.id` (`internal/api/system.go:283`) to badge agents and skills, and `f.target = 'agent:' || a.id` (`internal/api/system_insights.go:350`) for dead agents. A `plugin:` target matches neither join, so plugin findings would simply be invisible there. Nothing breaks; nothing appears either.

Since the health badge gives a count but no way to see *which* projects are affected, the cross-project view is worth its cost explicitly: `systemInsightsDTO` (`internal/api/system_insights.go:90-93`) gains a `pluginDrift` array built the same way `deadComponents` is, and `InsightsTab` renders it as one more section. This is the only surface that answers "which of my projects are broken right now".

### 7.4 Webhook

New `notify.EventPluginDrift` in `KnownEvents` (`internal/notify/notify.go:22-31`), fired **only when a new active row is INSERTed** at severity `error` — not on every pass. Deduplication is a property of the lifecycle: while a rule keeps firing its row is refreshed in place, so no event repeats.

### 7.5 SessionStart injection

`POST /api/hooks/session-start` (`internal/api/prockill.go:64-91`, routed at `internal/api/routes.go:142`) today always returns 204.

Hard constraint: the shim's `sessionStartTimeout` is 2 s (`internal/hookshim/shim.go:41`), and a detection pass is an exec. Therefore **the endpoint never scans inline** — it answers from the last persisted pass (a plain SELECT) and kicks an asynchronous refresh.

When the project has active `error` findings it returns 200 with an `additionalContext` payload; otherwise it keeps returning 204. The shim (`shim.go:105-113`) prints it on stdout as SessionStart additional context. An older shim that ignores the body is unaffected.

Only `error` findings inject, and the text is capped at a few lines: this is injected into every affected session and costs tokens on each one.

Note that these hooks are wired in `.claude/settings.local.json` to `~/.swarmery/bin/swarmery hook …` — they do **not** live in `core`, so the warning still fires in exactly the case that matters, when `core` itself is the missing plugin.

### 7.6 Repair action

`POST /api/projects/{id}/plugins/{name}/repair`, behind the same fence as the existing PUT — `requireLocalOrigin` at the route plus `onboardCfg.Roots` containment (`project_plugins.go:111-116`).

Runs, with `cmd.Dir` set to the project path and a 60 s timeout:

```
claude plugin install <name>@<mkt> --scope project     # status: missing
claude plugin update  <name>@<mkt> --scope project     # status: behind
```

Both subcommands accept `-s, --scope <user|project|local>`. The response returns the combined output plus the recomputed status. The UI states **"restart required to apply"** — taken verbatim from `claude plugin update --help`; the repair takes effect in the next Claude Code session, matching the existing copy on the plugins card.

## 8. Risks

### 8.1 `claude` not on the daemon's PATH — most likely way this breaks

The daemon runs under launchd with a stripped environment, so `exec.LookPath("claude")` may fail even though the binary is on the user's interactive PATH. Mitigation: a `--claude-bin` flag, defaulting to PATH → `~/.local/bin/claude` → `/opt/homebrew/bin/claude`.

**A detector that cannot run must report `plugin_detector_unavailable` at severity `error` — never an empty result.** The same applies to a `claude plugin list --json` payload that fails to parse. A feature whose entire purpose is eliminating silent surprises must not itself fail silent; rendering "no findings" when detection never ran would reproduce the original bug one level up.

### 8.2 CLI output shape

`claude plugin list --json` is a supported interface but not a frozen one. Unmarshalling is tolerant of unknown fields and strict about the fields the rules depend on (`id`, `version`, `scope`, `projectPath`, `installPath`); a missing required field surfaces via §8.1 rather than degrading quietly.

### 8.3 Cost

One ~300 ms exec per 5-minute tick, plus one asynchronous pass per session start. Negligible.

## 9. Testing

- `plugindrift`: table-driven rule tests over a fake `claude plugin list` JSON fixture and a fixture clone tree in `t.TempDir()`, with the exec runner stubbed — CI never needs a real `claude`. Mandatory cases: project-scoped install with a **foreign** `projectPath` (the incident, as a regression test), user-scoped install (resolves), version behind, orphaned `installPath`, and detector-unavailable.
- `internal/findings`: the existing `internal/sysscan/lint_test.go` suite is the regression net proving the lifecycle extraction is behaviour-preserving.
- API: repair fence and status merge, following the style of `internal/api/project_plugins_test.go`.
- Web: `tsc --noEmit` via `npm run build`.
- The gated 70% Go coverage floor in `.github/workflows/swarmery-ci.yml` holds.

## 10. Definition of Done

On this machine, before any repair is run:

- [ ] The plugins card for `/Volumes/Work/swarmery` shows `core · missing` with the foreign-`projectPath` detail.
- [ ] `GET /api/health` reports `pluginDrift.error >= 1`.
- [ ] Starting a Claude Code session in `/Volumes/Work/swarmery` prints the drift warning as session context.
- [ ] A configured webhook receives one `plugin_drift` event, and does not receive a duplicate on the next tick.

After repair:

- [ ] The repair button installs `core@swarmery` for this project, the card returns to `ok`, `pluginDrift.error` drops to 0, and a new session offers `@agent-tech-lead` in autocomplete.
