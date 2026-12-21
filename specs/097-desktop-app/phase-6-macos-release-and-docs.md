# Phase 6 — Реліз для macOS і документація
Status: Done
**Covers:** SC-22, SC-30, SC-34
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 5 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard

## In plain words

Тег `desktop-vX.Y.Z` тепер збирає один універсальний dmg для Apple Silicon та Intel, рахує контрольні суми і створює реліз, не позначаючи його «останнім». Окремий CI збирає застосунок на кожну зміну в `tools/desktop/`. README застосунку пояснює встановлення, перший запуск непідписаної збірки, мінімальні версії ОС і зв'язок із демоном.

## Goal

`desktop-ci.yml`, `desktop-release.yml` (macOS leg), `tools/desktop/README.md`, the root README and CLAUDE.md entries, and the `desktop` TDD suite (AD-11, FR-21, FR-27).

## Out of scope

- No tag is created (operator's call).
- No signing or notarization (D-5).

## Files to Create / Files to Modify

- Create `.github/workflows/desktop-ci.yml`, `.github/workflows/desktop-release.yml`.
- Create `tools/desktop/README.md`; modify `README.md` (Quick start), `CLAUDE.md` (exception note + commands), `.claude/project.json` (`tdd.suites` → `desktop`).

## Implementation Details

- CI: matrix `macos-latest` (bundle `app`) and `windows-latest` (bundle `nsis`, from phase 8); checks LF endings of `scripts/install.sh`, runs core tests, clippy `-D warnings`, `npx tauri build --bundles …`. Only actions already pinned in the repo (checkout, setup-node, cache).
- Release: the tag must equal `tauri.conf.json` `version`; `make universal` → `Swarmery-<v>-macos-universal.dmg`; `SHA256SUMS`; `gh release create --latest=false`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/097-desktop-app/README.md (Decisions, AD-1…AD-11), spec.md, data-model.md, contracts/, this doc.
Then read: .github/workflows/notch-ci.yml, notch-release.yml, swarmery-release.yml, contracts/release-artifacts.md.
Tasks: the Files and Implementation sections of this doc.
Do NOT: push a tag; add a third-party action; touch plugins/.
Verify:
  python3 -c "import yaml; [yaml.safe_load(open(f)) for f in ['.github/workflows/desktop-ci.yml', '.github/workflows/desktop-release.yml']]"
  node -e "JSON.parse(require('fs').readFileSync('.claude/project.json'))"
  bash scripts/scan-flavor.sh
TICK CONTRACT: at start flip Status to In progress. Tests first, committed alone and failing (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no tag, no access to the operator's machines); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

5

## Acceptance Criteria

- [x] Both workflow files parse as YAML and use only actions already pinned elsewhere in `.github/workflows/` (checkout v7.0.1, setup-node v7.2.0, cache v6.1.0)
- [x] `desktop-release.yml` fails when the tag differs from `tauri.conf.json` `version`, names the dmg `Swarmery-<version>-macos-universal.dmg`, writes `SHA256SUMS`, and creates the release with `--latest=false`
- [x] `tools/desktop/README.md` covers install on both OSes, the unsigned first launch (Gatekeeper, SmartScreen), minimum OS versions (macOS 12, Windows 10 1809+), and the app↔daemon relation (SC-30, docs half)
- [x] `.claude/project.json` parses and has the `desktop` suite (`cargo test --manifest-path core/Cargo.toml`, cwd `tools/desktop`); `bash scripts/scan-flavor.sh` → `✓ clean`
- [x] [LAND] `desktop-ci.yml` green on `macos-latest` for the plan's PR
- [ ] [MANUAL] a `desktop-v*` tag on a commit before the Windows leg existed publishes only the dmg and `SHA256SUMS` (SC-34), and the dmg starts on Apple Silicon and on Intel (quickstart A3.4, SC-22)
- [x] [LAND] phase PR merged into main

## Risks

- The universal target needs both Rust targets on the runner; `make universal` adds them with `rustup target add`.

## Guard

```yaml
kind: guard
protected_paths:
  - "plugins/**"
  - "tools/swarmery/internal/store/migrations/*.sql"
  - "tools/swarmery/internal/linksig/**"
  - "tools/swarmery/internal/api/origin.go"
  - "tools/swarmery/cmd/swarmery/open_cli.go"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report

**Shipped (SC-30 docs half, SC-22/SC-34 workflow; running a real tag is [MANUAL]).** CI and release workflows, the app README, the root README paragraph, CLAUDE.md exception + commands, the `desktop` TDD suite.

**Verification:** YAML parse ok; `project.json` parses; `scan-flavor.sh` → `✓ clean — no project/domain tokens remain`.

**Deviations:** because this plan was executed in one cloud thread, the Windows leg of `desktop-release.yml` (phase 9) lands in the same PR, so SC-34 ("a release before the Windows part publishes only the dmg") can only be checked on a commit of this branch's history, not on main. The macOS job creates the release first and the Windows job only uploads to it, so a failing Windows job still leaves a valid macOS release.

**Decisions not in the doc**
- `--latest=false` on `gh release create`, stronger than "no explicit latest" — .github/workflows/desktop-release.yml
- The CI also runs clippy with `-D warnings` — .github/workflows/desktop-ci.yml

not implemented: none.

**Blocked calls**
none

**Delegation cost**
none

**What would have made this cheaper**
A Tauri 2 API note in research.md (remote capabilities at run time, `on_new_window`, the notification plugin's desktop `on_action` and its no-op `remove_active` on macOS/Windows) would have saved reading the crate sources.
