# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this repo is

swarmery is a **Claude Code plugin marketplace** (`.claude-plugin/marketplace.json`), not an application. It ships one vendor-neutral **`core`** plugin plus opt-in domain packs (`uav-pack`, `iot-pack`, `web-pack`, `infra-pack`, `lsp-pack`, `claude-eng-pack`, `graphify-pack`, `graft-pack`, `architecture-pack`, `jira-pack`, `accounts-pack`, `design-pack`, `review-pack`, `guard-pack`, `swarmery-link`). Consumer projects enable plugins via their own `.claude/settings.json` and supply per-project flavor at runtime through `.claude/project.json` — nothing project-specific is ever baked into this repo.

There is no build step for the marketplace itself. "Source code" here is agent/skill/command markdown, bash hooks and CLI scripts, and JSON manifests.

**Exception — `tools/swarmery/`**: a Go + React control plane for monitoring Claude Code agent sessions — a single Go daemon with an embedded React SPA (go:embed) that indexes session transcripts from `~/.claude/projects/` into local SQLite and serves a dashboard on `:7777`. Own module (`github.com/atretyak1985/swarmery/tools/swarmery`), own build (`make build`), dedicated CI (`.github/workflows/swarmery-ci.yml`). It is NOT a plugin and is excluded from marketplace rules (neutrality scan covers `plugins/**` only). The committed `tools/swarmery/docs/plan/` tree is the **historical record of already-shipped phases only** — NEW plans, specs, and design docs go to `specs/NNN-<slug>/` at this repo's root (see "Work artifacts" below), never into `tools/swarmery/docs/plan/`.

**Exception — `tools/notch/`**: a native SwiftPM macOS 14+ companion for the `tools/swarmery` daemon above — a small tab docked to the right screen edge (Grammarly-style; `SWARMERY_NOTCH_PLACEMENT=notch` restores the original notch/top-edge placement) that expands into a side panel on its own when an operator is needed (a pending approval, a failed session). Zero external dependencies (`Package.swift` `dependencies: []`): reads `GET /api/sessions|/api/approvals|/api/usage` and the `GET /api/ws` event stream from the daemon and installs no Claude Code hooks of its own. Own module (`swift build`/`swift test`, no Xcode project), own CI (`.github/workflows/notch-ci.yml`, `macos-latest`, path-filtered to `tools/notch/**`), own release workflow (`.github/workflows/notch-release.yml` on `notch-v*` tags). It is NOT a plugin and is excluded from marketplace rules the same way `tools/swarmery` is (neutrality scan covers `plugins/**` only). Packaging/install ergonomics live in `tools/notch/Makefile` (`bundle`/`install`/`uninstall`/`restart`, mirroring `tools/swarmery/Makefile`'s copy-then-rename + `launchctl kickstart -k` pattern); see `tools/notch/README.md` for the Gatekeeper note (it ships unsigned).

**Exception — `tools/desktop/`**: a Tauri 2 desktop shell for macOS and Windows (plan `specs/097-desktop-app/`) that opens the `tools/swarmery` daemon's dashboard in its own window, unlocked (via `swarmery open --print`), with a tray badge polled from `/api/needs-you`, system notifications through `web/src/lib/desktopBridge.ts`, and one-click daemon install from the `scripts/install.sh` bytes compiled into it; on Windows the daemon lives in WSL2. Cargo workspace: `core/` (all logic, GUI-free, tests in `core/tests/`) + `src-tauri/` (binding) + `ui/` (static status screens). Own CI (`.github/workflows/desktop-ci.yml`, macOS + Windows, path-filtered to `tools/desktop/**` and `scripts/install.sh`) and release (`desktop-release.yml` on a merged `version` raise in `tauri.conf.json` or a `desktop-v*` tag). NOT a plugin; excluded from marketplace rules like `tools/notch`.

## Commands

Local equivalents of marketplace CI (`.github/workflows/ci.yml`):

```bash
# Validate all JSON manifests
node -e "JSON.parse(require('fs').readFileSync('<file>'))"   # marketplace.json, plugin.json, hooks.json, overlays/*.json

# Shell syntax + lint on all scripts (CI floor is -S error; default severity is the stricter local signal)
find plugins scripts -name '*.sh' -exec bash -n {} \;
find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error

# Hook behavioral tests
bash scripts/tests/protect-sensitive-files.test.sh

# Neutrality scan — must report "✓ clean" (token patterns come from gitignored
# .flavor-tokens / .flavor-tokens-domain files or FLAVOR_BRAND / FLAVOR_DOMAIN env vars)
bash scripts/scan-flavor.sh
```

CI also runs a gitleaks secret scan over full git history (`.gitleaks.toml`).

`tools/swarmery` (CI: `swarmery-ci.yml` enforces a **gated Go coverage floor of 70%**, excluding `cmd/swarmery`, `web`, `internal/docsfs`):

```bash
cd tools/swarmery
make build          # snapshot docs → vite bundle → go:embed → single ./swarmery binary
make test           # go vet ./... && go test ./...
go test ./internal/store -run TestName   # single test
make dev            # go daemon + vite dev server (proxies /api to :7777)
make install        # rebuild + swap the service-managed binary and restart it (launchd on macOS, systemd --user on Linux)

cd web && npm run build   # includes tsc --noEmit (React 19 + Vite 8 + Tailwind 4)
cd web && npm test        # vitest + jsdom, the web app's unit/component tests (also in swarmery-ci)
```

Releases of the control plane are cut by merging a raised `Version` in `tools/swarmery/internal/version/version.go`, or by pushing the matching `swarmery-v*` tag (`swarmery-release.yml`; `scripts/release-version.sh` decides). Raising the version is the operator's call.

`tools/desktop` (CI: `desktop-ci.yml`):

```bash
cd tools/desktop
make test           # cargo test --manifest-path core/Cargo.toml
make lint           # cargo clippy --workspace --all-targets -- -D warnings
make build          # .app/.dmg on macOS, NSIS installer on Windows (needs Rust + Node 22)
```

Agent evals (promptfoo golden tests for `tech-lead`, `commit-message`, `guardrail-checker` — not in CI, costs API tokens):

```bash
cd evals
export ANTHROPIC_API_KEY=…
npx promptfoo@latest eval        # run suite
npx promptfoo@latest view        # inspect results
```

CI also enforces that every `plugins/*/agents/*.md` has `name:` and `description:` frontmatter within the first 15 lines, starting with a `---` line.

## Layout

- `.claude-plugin/marketplace.json` — marketplace manifest listing all plugins.
- `plugins/<name>/.claude-plugin/plugin.json` — each plugin's manifest with **explicit semver** (bump it on any change so consumers adopt via `/plugin update`).
- `plugins/<name>/{agents,skills,commands,hooks,bin,templates}/` — components live at the plugin **root**, only `plugin.json` is under `.claude-plugin/`.
- `overlays/_schema/project.schema.json` — schema for consumers' `.claude/project.json`; `overlays/example/` is the reference overlay.
- `scripts/init.sh` — one-command consumer bootstrap (settings.json + project.json skeleton + workspace namespace).
- `plugins/core/bin/agent-work.sh` — project-aware service-data CLI (`setup|init|phase|pause|resume|complete|archive|restore|index|list|search|view|metrics|cleanup`). Its root is what `plugins/core/bin/service-root.sh` prints: the gitignored `.swarmery/workspace/` of the project's primary checkout (task dirs, sessions, logs, metrics); the old `AGENT_WORKSPACE_ROOT` + `AGENT_PROJECT` tree is read only as a fallback for a project whose data has not been moved yet (`swarmery migrate-plans`). Plans are never service data — they live in `specs/NNN-<slug>/` (see "Work artifacts" below).
- `tools/swarmery/` — Go + React session-monitoring control plane (see exception note above): `cmd/swarmery/`, `config/`, `internal/` (focused packages — `store`, `ingest`, `api`, `approvals`, `cost`, `sysscan`, `wsingest`, …), `web/` (React SPA), `testdata/fixtures/`, `docs/{jsonl-format.md,plan/}`. A saved plan is revised through the dashboard's revise flow (`tools/swarmery/docs/plan-revisions.md`): markdown stays the source of truth — a revision is a staged proposal until the operator applies it.

### Work artifacts (hard rule)

ALL new plans, specs, and design docs — including ones for `tools/swarmery` — live in THIS repo at `specs/NNN-<slug>/` (a consumer whose project root is not a git repository names the repository that keeps its `specs/` as `plansRepo` in `.claude/project.json`): a flat dir directly under the root `specs/` (no `plan/` subdir), `NNN` zero-padded to at least three digits and one past the largest number already taken — on disk, on the default branch, or on an unmerged `plan/*` branch — and `<slug>` a kebab slug **without a date prefix**. The planning wizard issues the number (`planhome.NextNumber`); a plan written by hand takes the next one the same way, and a number is never reused or changed. The plan id IS the dir name. `README.md` carries, directly under its H1, the row `**Started:** YYYY-MM-DD · **Status:** active` — the start date and the archive flag (archiving rewrites that row to `archived`; the folder never moves).

Plan structure, all at the top of the plan dir: `README.md` (objective, architecture decisions with real file paths, `## Constitution check`, the `| # | Phase | Doc | Depends on |` sequencing table + critical path, risks, Definition of Done); `spec.md` — the WHAT/WHY with `- [ ] **SC-n** — <criterion>` acceptance-criteria checkboxes (when present, each phase doc's header declares a `**Covers:** SC-…` line and the dashboard lints coverage); `research.md`; `checklists/requirements.md`; when the plan needs them `data-model.md`, `contracts/`, `quickstart.md`; the `phase-N-<slug>.md` docs, each with a self-contained copy-paste agent prompt, measurable acceptance criteria (a phase's Steps), and — as the doc's last section — an empty `## Completion Report` stub the executor fills when the phase's last criterion is ticked (the dashboard's phase Summary tab renders that section and nothing else; a doc without it shows "no summary of the work written" over work that shipped); `manifest.json`; and, once the last phase lands, `SUMMARY.md`. `step-NN-*.md` files are legacy read-compat only.

- **Three stages.** The dashboard's planning wizard writes a plan in three stages — `spec` (`research.md`, `spec.md`, `checklists/requirements.md`) → `plan` (`README.md` and the artifacts it needs) → `phases` (phase docs, `manifest.json`) — and stops after each: the operator approves the stage, fixes a file in place, or returns it with a remark (quoting the lines it is about) and the same stage is rewritten.
- **Plan states.** `local` — only on this machine (the wizard's draft in the checkout, or a dir git ignores, which is always local); `pr-open` — sent for review on branch `plan/NNN-<slug>` and not yet in the default branch: its phases do not start (`plan-unmerged`); `merged` — in the default branch, which the daemon reads through its own mirror.
- **Phase document modes.** `branch` — a merged plan's phase running in the repository that holds the plan edits `specs/NNN-<slug>/phase-N-*.md` in its own worktree, and the ticks and Completion Report travel in the phase's PR; `lend` — every other phase (a local plan's, or one running in another repository) gets a copy in its worktree that the daemon copies back when the run ends.
- **Edits outside a run.** The daemon never writes a merged plan straight into the default branch: a dashboard edit, an applied revision, a `[LAND]` tick or a decision answer goes onto the phase's run branch or into the plan's record branch `plan/NNN-<slug>-record`, which carries them in one PR; a phase whose doc has an edit not yet merged from there does not start (`plan-record-unmerged`).
- **Service data** — task dirs, sessions, logs, metrics, record overlays — lives in the project's gitignored `.swarmery/workspace/`, never in `specs/`.

The old private workspace trees (`…/workspace/working/{YYYY}/{MM}/{DD}/{slug}/plan/` and the older `workspace/plans/{YYYY}/…`) are frozen history: still read, never added to; `swarmery migrate-plans --dry-run` lists and `--apply` performs the move of their plans into `specs/`. `tools/swarmery/docs/plan/` stays the frozen record of shipped phases — no new planning artifacts there.

## Hard rules

The project's hard rules — vendor neutrality, the graduation rule, template resolution, plugin semver, operator gates and the work-artifacts location — are the numbered articles of `specs/constitution.md`, imported here:

@specs/constitution.md

## Working rhythm

Keep going while the work is still yours to do. When a step does not need the
operator, take it — a status note belongs in the same message as the next
action, never in a message of its own. Stop and ask only when you genuinely
cannot continue without the operator (an unresolved product decision, a missing
credential, the same blocker surviving two honest attempts), or before anything
destructive: deleting data, force-pushing, rewriting history, or changing
something outside this repository.

"Keep going" moves you through the work, never through a gate. Commits,
pushes, MRs, migrations and deploys stay the operator's call whenever they
already were, and permission prompts stay on. The one exception is a phase run
branch's change request on an autopilot plan, which the daemon merges itself
once every gate is green (`specs/constitution.md` C-5).

Close a run with these four headings, each written out even when the answer is
"none":

- **Blocked on me** — what needs the operator, and what it unblocks.
- **Changed** — files touched, and why.
- **Found** — what the work revealed that nobody asked about.
- **Unverified** — what you could not confirm, and what would confirm it.

## Self-hosting (dogfooding)

This repo is itself a swarmery consumer: `.claude/` is a **plain committed directory**
(no `agents/` repo + symlink — that pattern exists only for multi-repo consumer
workspaces sharing one overlay). `settings.json` enables `core@swarmery` from the
GitHub marketplace like any consumer; `project.json` names the project `swarmery`;
its plans live in this repo's `specs/` and its service data in the gitignored
`.swarmery/workspace/`; the statusline runs straight from source at
`plugins/core/statusline/`.

Installed plugins come from the **cache** (`~/.claude/plugins/cache`), so local edits
to `plugins/**` are NOT what the session runs. To test in-progress plugin changes,
load them live for one session:

```bash
claude --plugin-dir plugins/core                 # repeatable: --plugin-dir plugins/infra-pack …
```

`scripts/sync-cache.sh` rsyncs local `plugins/**` into the installed cache. The
hook that calls it is versioned at `scripts/git-hooks/post-commit` — install once
per clone with `git config core.hooksPath scripts/git-hooks`. The hook and the
script each check on their own (so a stale copy of either can't bypass the other)
that they run in the **primary worktree on `main`**: a linked worktree (daemon
phase runs, plan runs, subagent worktrees) or any other branch refuses and exits 0,
so unmerged plugin code never reaches the installed caches. Override a deliberate
"test my branch live" run with `SWARMERY_SYNC_CACHE_FORCE=1` (or `--force` on a
manual script run); `--plugin-dir` remains the preferred way
to test uncommitted or branch work live without touching any installed cache.

Never re-register the local checkout as a marketplace: `marketplace.json` `name` is
`swarmery`, and a local-path registration would **replace** the GitHub source globally,
breaking the `/plugin update` distribution path all consumers rely on.

## Conventions

- Conventional commits (`feat:`, `refactor!:`, `chore:`); semver bumps in `plugin.json` accompany plugin changes, with the marketplace `metadata.version` tracking the core version.
- Every real agent routing bug or output-contract regression should become a promptfoo test case in `evals/` (prefer `contains`/`regex` for hard contracts, `llm-rubric` for judgment calls).
- Every PR against this repo fills `.github/PULL_REQUEST_TEMPLATE.md` in full — GitHub only pre-populates it for a same-repo PR; `gh pr create` from a fork needs `--body-file` pointed at that same template, filled in, not skipped. The **Gates** section takes pasted command output, not "should pass" — run the commands in the template (`scripts/scan-flavor.sh`, `scripts/docgen/apply-counts.sh --check`, `scripts/docgen/check-coverage.sh`, `scripts/validate-agent-refs.sh`, `scripts/tests/*.test.sh`, plus `tools/swarmery`'s `make build && make test` when that tree is touched) and paste the real result for each.
