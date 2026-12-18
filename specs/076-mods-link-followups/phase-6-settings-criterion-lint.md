# Phase 6 — Dashboard lint: settings-file criteria
Status: Done
**Covers:** SC-9
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/settings-criterion-lint` · **Depends on:** 5 · **Estimate:** S (2–3 h)
**Verify:** off
**Review:** off

## Goal

This is the dashboard half of retro lesson 5. On the Plans Criteria tab, an
unticked criterion that names a settings file gets a non-blocking hint when its
phase doc cites no config-channel reference. The trigger was mods-swarmery-link
criterion 75, which targeted `settings.local.json`, a file that Claude Code never
reads for `pluginConfigs`.

## Files to Create / Files to Modify

- `tools/swarmery/web/src/pages/plans/CriterionLint.tsx`:
  - Add `SETTINGS_FILE_RE = /(?<![\p{L}\p{N}_.])(settings\.json|settings\.local\.json|\.claude\.json|managed-settings\.json|pluginConfigs|--settings)(?![\p{L}\p{N}_])/iu`.
  - Add `looksLikeUncitedSettingsCriterion(label: string, docText: string): boolean`.
    It is true when the label matches and `docText` contains neither
    `config-channels` nor `claude-cli-config-channels`.
  - Render a second hint ("Names a settings file — cite where Claude Code reads it
    (config-channels)") for an unticked criterion. It has no button: it is a hint
    only.
- The parent that renders `CriterionLint` (find it with
  `grep -rn "<CriterionLint" tools/swarmery/web/src`) passes the phase doc's
  markdown as a new `docText` prop. Use the `PlanDoc` content field that the
  Criteria tab already has, and add nothing to the API.
- `tools/swarmery/web/src/pages/plans/CriterionLint.test.tsx`: cases for a match
  with no citation (hint shown), a match with a citation (no hint), a ticked
  criterion (no hint), and no match (no hint).
- Lingui catalogs: `web/src/locales/{en,uk}/plans.po`, with the uk string
  translated. Run the project's extract/compile scripts (see `web/package.json`).

## Implementation Details

- Follow the pattern of the existing `LANDING_OR_MANUAL_RE`, including the
  Unicode-aware lookarounds explained at the top of the file.
- Formatting: biome only. **Never run `npx prettier` in web/.** It rewrites quotes
  and breaks the glossary drift test.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (if isolated, replace this prefix with your worktree root everywhere). Branch: feat/settings-criterion-lint from origin/main.
Read first: tools/swarmery/web/src/pages/plans/CriterionLint.tsx + .test.tsx; the component that renders <CriterionLint>; tools/swarmery/web/src/api/types.ts (PlanDoc); tools/swarmery/web/package.json (scripts: lint, test, i18n extract/compile); plugins/core/skills/workspace-plans/resources/config-channels.md (phase 5).

Tasks:
1. Regex + helper + hint + docText prop wiring.
2. Tests (4 cases).
3. Lingui en/uk.
4. Verify.

Verify (file-backed):
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test -- CriterionLint
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run lint
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build

Do NOT: add a daemon endpoint; block anything; run prettier; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines) incl. the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: test counts, i18n missing count.
```

## Dependencies

Phase 5 (the `config-channels` resource name the hint cites).

## Acceptance Criteria

- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test -- CriterionLint` passes with the 4 new cases
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run lint` exits 0
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` exits 0 and the uk catalog has 0 missing strings
- [x] [LAND] PR for feat/settings-criterion-lint merged into main

## Notes

The hint is per criterion but reads the whole doc, so one citation anywhere in the
phase doc silences it.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [web/src/pages/plans, web/src/locales]
files: [web/src/pages/plans/CriterionLint.tsx, web/src/pages/plans/CriterionLint.test.tsx]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["PlanDoc content not available where the lint renders"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-10-19T17:00:00Z
areas: [web/src/pages/plans, web/src/pages, web/src/locales]
files: [web/src/pages/plans/CriterionLint.tsx, web/src/pages/plans/CriterionLint.test.tsx, web/src/pages/Plans.tsx, web/src/locales/en/plans.po, web/src/locales/uk/plans.po]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["the existing LAND/MANUAL early return must not swallow the new hint", "lingui extract --clean may churn unrelated catalog entries"]
confidence: 0.85
```

## Completion Report

**Shipped** on `feat/settings-criterion-lint` (base origin/main `4e7b23e9`), commit `b3e7589c` (local, not pushed):

- `tools/swarmery/web/src/pages/plans/CriterionLint.tsx`: adds `SETTINGS_FILE_RE` (the plan's regex, verbatim, with the same Unicode-aware lookarounds as `LANDING_OR_MANUAL_RE`; the lookbehind also refuses `.`), the exported `looksLikeUncitedSettingsCriterion(label, docText)`, a required `docText` prop, and a second hint with no button ("Names a settings file — cite where Claude Code reads it (config-channels)", `data-testid="criterion-lint-settings"`). A ticked criterion renders nothing. The two hints are independent, so a criterion can show both.
- `tools/swarmery/web/src/pages/Plans.tsx`: passes `docText={doc ?? ''}`. That is the `usePlanDoc` content the Criteria tab already holds, so the API is unchanged.
- `tools/swarmery/web/src/pages/plans/CriterionLint.test.tsx`: the existing props gain `docText`. New tests cover the helper (6 positive labels, 3 negative, both citations silence it) and the 4 required component cases: a match with no citation shows the hint and no button; a match with a citation shows nothing; a ticked criterion shows nothing; no match shows nothing. One extra case checks that both hints render together.
- `tools/swarmery/web/src/locales/{en,uk}/plans.po`: one new msgid, with the uk translation "Називає файл налаштувань — вкажіть, звідки Claude Code його читає (config-channels)".

**Verification** (run in the worktree with `npm --prefix <ROOT>/tools/swarmery/web`):
- `test -- CriterionLint`: 1 file, 36/36 passed.
- `run lint`: "Checked 388 files … No fixes applied." Exit 0.
- `run i18n:check`: plans 634/634, uk missing 0. All four catalogs have 0 missing.
- `run build`: tsc and vite build passed ("✓ built in 3.21s"). Exit 0.
- Full `test`: 105 files and 1113 tests passed. No flakes.

**Deviations:** none from the doc. Phase 5's `config-channels.md` is not on main yet. The hint only matches the literal citation names, so nothing depends on that file.

**Where reality diverged:** I expected to run biome to format the file, but the web package's `biome.json` has the formatter disabled, so I fixed the JSX indentation by hand.

**Blocked calls:** 2. The first, `git -C <worktree> status`, was refused by the worktree guard; I re-ran it without `-C`. The second, a biome format run, failed: config conflict, then formatter disabled. Neither cost any work.
**Delegation cost:** none. This was a leaf run with no subagents.
**What would have made this cheaper:** a note in the phase doc that biome's formatter is off in web/, which would have saved three failed format attempts.

**Landing (orchestrator, 2026-10-19):** re-verified at `b3e7589c` in a clean worktree: CriterionLint 36/36, full web 1113/1113, lint, i18n:check (no catalog drift), build, root gates (39/39 suites), `make build`, `go vet`; the Go suite's three failures (api TestListApprovals / TestResume…, claudeprobe) passed re-run alone (load flakes; no Go touched). PR https://github.com/atretyak1985/swarmery/pull/596 (base main), un-stacked from phase 5 (only the literal resource name is needed).
