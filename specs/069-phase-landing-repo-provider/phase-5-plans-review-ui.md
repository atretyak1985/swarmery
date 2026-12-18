# Phase 5 — Plans UI: Review tab, landing chip, auth banner
Status: Done
**Covers:** SC-6, SC-11, SC-12, SC-13
**Repo:** `/Volumes/Work/swarmery` (web app `tools/swarmery/web`, plus one Go endpoint) · **Branch:** `feat/landing-5-plans-review-ui` · **Depends on:** 3 · **Estimate:** L (90m-4h)

## Goal
Surface the landing flow in the dashboard: a **Review** tab on the inline phase panel (commits, diff, verdict, landing strip, Push / Push + PR (Draft) / Return buttons), a landing chip on the phase card, a project-level "not signed in" banner, and an "Open PR/MR" action inside the `deps-unmerged` refusal. All labels come from the API `terms`.

## Files to Create
- `tools/swarmery/internal/api/vcs.go` — `GET /api/projects/{id}/vcs` → `vcsDTO{Provider, Host, Terms, Remote{URL, Present, Protocol}, Auth{Status, Login, Source}, BaseBranch, AllowPushToBase, Source}` built from `repoprovider.LoadConfig` + `Detect` + `provider.AuthStatus`; `expired` when any phase/card of the project has `landing_error` tagged not-authenticated newer than the last successful auth probe; cached 60s per project (map + mutex) so opening a project does not spawn `gh` every render. Test with FakeExec: github ok/cli, github missing, ssh remote + no token ⇒ `auth.status="missing"` with `remote.protocol="ssh"`.
- `tools/swarmery/web/src/pages/plans/PhaseReview.tsx` — props `{epic, phase, terms}`; loads `getPhaseReview(taskId, phaseId)`; renders: landing strip (state pill + PR link `${terms.changeShort} #${n}`), verify verdict chip (reuse the verdict chip used in `PhaseCard.tsx`), `DiffView` (commits, files, patch), action row: `Push`, `Push + open ${terms.change}` with a `Draft` checkbox, `Return to agent…` (textarea modal, disabled until text). Buttons disabled while `runState==='running'`. 422 responses render `error` + `hint` in a `<pre>` exactly like `TaskActions.tsx` does for cards; 409 codes map to inline sentences (`push-to-base-refused`, `fork-workflow-unsupported`, `phase-running`).
- `tools/swarmery/web/src/pages/plans/PhaseReview.test.tsx` — renders with mocked API: ready state shows three buttons; `pr_open` shows link text from `terms`; draft flag sent; 422 hint rendered; running disables buttons; return requires text.
- `tools/swarmery/web/src/components/DiffView.tsx` — presentational split of `workspace/TaskDiff.tsx` (takes `TaskDiff`-shaped data); `TaskDiff.tsx` becomes a thin fetch wrapper around it. Existing `TaskDiff` tests must keep passing.
- `tools/swarmery/web/src/components/VcsAuthBanner.tsx` + `.test.tsx` — reads `getProjectVcs(projectId)`; hidden when `auth.status==='ok'` or no remote; otherwise `"{terms.provider} repository · not signed in"` + button `Sign in` (opens `onSignIn` — Phase 8 provides the dialog; until then it links to a `<details>` with the `gh auth login --hostname <host>` / `glab auth login --hostname <host>` command and a "Re-check" button); SSH + missing token variant text: `"Push works over SSH; opening a {terms.change} needs a {terms.provider} token."`.
- `tools/swarmery/web/src/pages/plans/landingModel.ts` + `.test.ts` — pure: `landingLabel(state, terms)`, `canLand(phase)`, `prLinkText(landing, terms)`, `branchToPhaseId("swarm/phase-123") → 123`.

## Files to Modify
- `tools/swarmery/web/src/api.ts` — `getPhaseReview`, `landPhase(taskId, phaseId, body)`, `getProjectVcs(projectId)`; 422 bodies surfaced as `LandError extends Error {code, hint, detail}`.
- `tools/swarmery/web/src/api/types.ts` — `PhaseReview`, `PhaseLanding`, `VcsInfo`, `VcsTerms` (Phase 3 added `EpicPhase.landing`).
- `tools/swarmery/web/src/pages/plans/PhasePanel.tsx` — `PHASE_TABS` gains `{ id: 'review', label: 'Review' }` after `runs`; `PhaseTab` union updated; tab hidden (filtered) when `phase.runState==='idle'` and no `run_branch`.
- `tools/swarmery/web/src/pages/Plans.tsx` — `PhaseDetailPanel` (~line 2926-3147) renders `<PhaseReview>` for the new tab; pass `terms` from the project `vcs` query (fetched once per plan page via `useQuery`); plans deep-link tests (`Plans.deepLink.test.tsx`) extended with `?tab=review`.
- `tools/swarmery/web/src/pages/plans/PhaseCard.tsx` — landing chip: `ready` ⇒ "ready to land", `pushed` ⇒ "pushed", `pr_open` ⇒ link `PR #n` (from terms), `merged` ⇒ "merged ✓", `returned` ⇒ "returned to agent".
- `tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx` — mount `<VcsAuthBanner>` under the project header, above the page outlet.
- `tools/swarmery/web/src/api.ts:2249-2300` (`PhaseRunBranchError`) and the Plans.tsx component that renders `deps-unmerged` — add per-branch button `Open ${terms.changeShort}` when `branchToPhaseId(branch)` resolves to a phase of this epic; it calls `landPhase(…, {action:'pr'})` and re-renders the refusal with the resulting link.
- `tools/swarmery/internal/api/routes.go` — register `GET /api/projects/{id}/vcs`.

## Implementation Details
- No provider conditionals in React: the only allowed `github`/`gitlab` strings are TS type literals and an icon map keyed by `provider` (`lib/providerIcon.ts`). SC-11 is checked with the grep in the Verify block (a tiny script committed as `tools/swarmery/web/scripts/check-no-provider-branching.sh`).
- Follow the design system (`web/src/theme`, `components/ui.tsx`): mono meta line for the landing strip like `phasePanelSubtitle`; action buttons use the same primitives as `TaskActions.tsx`.
- Accessibility: buttons have `aria-busy` while a request is in flight; the Return modal traps focus (reuse the existing modal primitive in `components/ui.tsx`); keyboard Escape closes.
- Mock data: extend `web/src/mock/data.ts` with one phase in each landing state so `npm run dev` without a daemon shows every variant.

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/landing-5-plans-review-ui from main (Phase 3 merged). Web app: tools/swarmery/web (React 19, Vite, Tailwind 4, vitest; formatter is biome — NEVER run prettier). Go module for the one endpoint: tools/swarmery.
Read first: tools/swarmery/web/src/pages/plans/PhasePanel.tsx, PhaseCard.tsx, tools/swarmery/web/src/pages/Plans.tsx:2900-3160 (PhaseDetailPanel), tools/swarmery/web/src/workspace/TaskDiff.tsx and workspace/task/TaskActions.tsx (422 rendering), tools/swarmery/web/src/api.ts:2240-2320 (PhaseRunBranchError), tools/swarmery/web/src/api/types.ts (EpicPhase, TaskDiff), tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx, tools/swarmery/web/src/components/ui.tsx, tools/swarmery/internal/api/phase_landing.go, tools/swarmery/internal/repoprovider/provider.go.
Tasks:
1. Go: internal/api/vcs.go GET /api/projects/{id}/vcs (+60s cache, FakeExec tests), route.
2. api.ts + types.ts: getPhaseReview, landPhase, getProjectVcs, LandError, PhaseReview/PhaseLanding/VcsInfo/VcsTerms.
3. DiffView extraction; TaskDiff wrapper; existing TaskDiff tests green.
4. landingModel.ts (+tests), PhaseReview.tsx (+tests), Review tab in PhasePanel + Plans.tsx PhaseDetailPanel, deep-link test for ?tab=review.
5. PhaseCard landing chip; VcsAuthBanner (+tests) mounted in ProjectWorkspaceLayout; "Open PR/MR" buttons inside the deps-unmerged refusal.
6. web/scripts/check-no-provider-branching.sh (greps src/pages/plans, src/components/VcsAuthBanner.tsx for `=== 'github'|=== 'gitlab'|=== "github"|=== "gitlab"` and exits 1 on a hit); mock data for every landing state.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run 'TestProjectVcs'
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run lint
  bash /Volumes/Work/swarmery/tools/swarmery/web/scripts/check-no-provider-branching.sh
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines).
Report back: commits, the five verify outputs, PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phase 3 (review/land endpoints, `EpicPhase.landing`).

## Acceptance Criteria
- [x] `GET /api/projects/{id}/vcs` tests pass (ok/cli, missing, ssh+missing token) and the response is cached 60s (SC-12).
- [x] `PhaseReview.test.tsx` passes: ready ⇒ Push / Push + open <term> (+Draft) / Return; `pr_open` ⇒ link labelled from `terms`; 422 hint rendered; running ⇒ buttons disabled; return needs text (SC-6, SC-11).
- [x] `VcsAuthBanner.test.tsx` passes: hidden when ok; shown with `Sign in` when missing/expired; SSH variant sentence present (SC-12).
- [x] `deps-unmerged` refusal renders an `Open <term>` button per branch that maps to a phase, and clicking it calls `landPhase(action:'pr')` (test) (SC-13).
- [x] `check-no-provider-branching.sh` exits 0; `npm run build`, `npm test`, `npm run lint` green; existing `TaskDiff` and `Plans.*.test.tsx` tests unchanged and green (SC-11).

## Notes
Phase 8 replaces the banner's `<details>` command fallback with the real Sign-in dialog; keep `onSignIn` as an optional prop so that swap is one line.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# The reviewer hit its turn limit and was resumed once; scope_left is from SUMMARY.md.
kind: review
round: 1
verdict: FAIL
complete: false
scope_left: ["DiffView/TaskDiff", "PhaseCard", "mocks"]
findings:
  - id: R1-1
    type: correctness
    file: "tools/swarmery/web/src/pages/plans/PhaseReview.tsx"
    test_caught: false
    evidence: "cd9d3175 (PR #512); PhaseReview.test.tsx 'a land on phase A that resolves after the switch to B leaves B untouched'"
    note: "P1: an in-flight land on phase A could write its result onto phase B after up/down navigation."
  - id: R1-2
    type: quality
    file: "tools/swarmery/web/src/components/VcsAuthBanner.tsx"
    criterion: "SC-12"
    test_caught: false
    evidence: "fcf1ff07 (PR #512); VcsAuthBanner.test.tsx 'an unknown status (CLI missing, host unreachable) never claims \"not signed in\"'"
    note: "Non-blocking: an unknown auth status was shown as not signed in."
  - id: R1-3
    type: quality
    file: "tools/swarmery/internal/api/vcs.go"
    test_caught: false
    evidence: "7d9c60be (PR #512); TestProjectVcsConcurrentColdReadsShareOneProbe"
    note: "Non-blocking: no single-flight on the cold /vcs cache."
  - id: R1-4
    type: correctness
    file: "tools/swarmery/web/src/pages/plans/landingModel.ts"
    test_caught: false
    evidence: "e2e4b368 (PR #512); Plans.depsUnmerged.test.tsx 'keeps the Open buttons when the project /vcs fetch failed, labelled with the neutral terms'"
    note: "Non-blocking: the deps-unmerged Open buttons vanished when /vcs failed."
  - id: R1-5
    type: quality
    file: "tools/swarmery/web/scripts/check-no-provider-branching.sh"
    criterion: "SC-11"
    test_caught: false
    evidence: "340db9ca (PR #512)"
    note: "Non-blocking: ratchet gaps in the provider-branching check."
resolves: []
ids: []
drift: []
checked_callers: []
source: backfill
written_at: "2026-10-22T17:30:00Z"
```

## Forecast
```yaml
kind: prior
written_at: 2026-10-09T09:40:00Z
areas: [web/src/pages/plans, web/src/components, web/src/workspace, internal/api]
files: [web/src/pages/plans/PhaseReview.tsx, web/src/pages/plans/PhasePanel.tsx, web/src/pages/plans/PhaseCard.tsx, web/src/pages/Plans.tsx, web/src/components/DiffView.tsx, web/src/components/VcsAuthBanner.tsx, web/src/api.ts, web/src/api/types.ts, internal/api/vcs.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["Plans.tsx is 3660 lines — PhaseDetailPanel edit must stay surgical", "DiffView extraction may break TaskDiff snapshot tests"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-09T11:56:06Z
scope: part A (tasks 1-4); part B posterior (2026-10-09T12:15:39Z, size M, 30-90m, risks: deps-unmerged branches dropped by runConflictError; load-flaky vitest) recorded in the report below
areas: [internal/api, web/src/api, web/src/components, web/src/workspace, web/src/pages/plans, web/src/pages, web/src/lib]
files: [internal/api/vcs.go, internal/api/vcs_test.go, internal/api/routes.go, web/src/api.ts, web/src/api/types.ts, web/src/components/DiffView.tsx, web/src/workspace/TaskDiff.tsx, web/src/components/ui.tsx, web/src/pages/plans/landingModel.ts, web/src/pages/plans/PhaseReview.tsx, web/src/pages/plans/VerifyVerdictChip.tsx, web/src/pages/plans/PhasePanel.tsx, web/src/pages/plans/plansUrl.ts, web/src/pages/Plans.tsx, web/src/pages/Plans.deepLink.test.tsx, web/src/lib/useProjectVcs.ts]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["EpicPhase has no runBranch — Review-tab visibility must be approximated", "verdict chip lives in Plans.tsx not PhaseCard — needs extraction", "no react-query in the app — a small hook instead", "existing fixtures omit landing/runSessionUuid — model must tolerate undefined", "landing_error has no timestamp — expired rule needs an in-memory stamp"]
confidence: 0.7
```
<!-- posteriors written by the executors before their first code edit; transcribed by the orchestrator -->

## Completion Report

_Written by the orchestrator from three executor reports (part A, part B, review fixes) after re-running the gates itself._

**What shipped:**
- **Go:** `internal/api/vcs.go` serves `GET /api/projects/{id}/vcs`, returning:
  - `{provider, host, terms, remote{url (credentials stripped), present, protocol}, auth{status, login, source}, baseBranch, allowPushToBase, source, cliLogin}`.
  - It has a 60s per-project cache, single-flighted, with `?fresh=1` to bypass it.
  - Hooks: `InvalidateVcsCache(id)` and `MarkVcsAuthExpired(id)`.
  - `cliLogin` (`gh|glab auth login --hostname <host>`) is chosen in Go, so React never branches on the provider.
- **Web:**
  - `api.ts`: `getPhaseReview`, `landPhase`, `getProjectVcs(id, fresh?)`, `LandError`; `PhaseRunBranchError.branches` now carries the 409 `deps-unmerged` branches the app used to drop.
  - `lib/useProjectVcs.ts`.
  - `components/DiffView.tsx`, extracted; `TaskDiff.tsx` is now a thin wrapper.
  - `pages/plans/landingModel.ts`: `landingLabel`, `canLand`, `canReturn`, `hasReviewTab`, `prLinkText`, `branchToPhaseId`, `landingChip`, `NEUTRAL_TERMS`.
  - `PhaseReview.tsx`: landing strip, verdict chip, DiffView, Push / Push + open <change> + Draft / Return to agent…, with 409/422 rendering and `key={phase.id}` plus a phase-id guard on late responses.
  - `VerifyVerdictChip.tsx` (extracted from `Plans.tsx`).
  - A Review tab in `PhasePanel` with deep links.
  - A landing chip on `PhaseCard`.
  - `VcsAuthBanner` in `ProjectWorkspaceLayout`: not signed in / expired / sign-in status unknown / an SSH sentence, plus Re-check.
  - `DepsUnmergedActions`: "Open <changeShort>" for each branch that maps to a phase of the epic.
  - `web/scripts/check-no-provider-branching.sh`: case-insensitive, fails loudly on grep errors, 4 targets.
  - Mock data covering every landing state.

**Branches / commits:**
- Part A `feat/landing-5-plans-review-ui` (base `e9ab5d39`): 773c84af, 44cf80e1, ade9ae88, e4372abc.
- Part B `feat/landing-5b-plans-review-ui`: ea9a4b61, 23758a39, b57ceba4, a2742f3a, 33fc68c9.
- Integrated with Phase 4 as `feat/landing-int-5-4` (tip f79edaa1, Phase 4 cherry-picked cleanly).
- Review fixes `feat/landing-5c-review-fixes`: 7d9c60be, cd9d3175, fcf1ff07, e2e4b368, 340db9ca.
- **Stack tip `340db9ca` = Phases 1-5 + Phase 6 repoprovider half.**

**Verification (orchestrator re-run):**
- At e4372abc:
  - `TestProjectVcs*` 11/11 PASS
  - web build ✓
  - `npm test` 67 files / 830 tests pass
  - biome lint clean
  - provider-conditional grep empty
  - `go vet ./...` clean
- At 33fc68c9:
  - build ✓
  - lint clean
  - ratchet `clean (2 targets scanned)`
  - `npm test` 71 / 853 pass
- At 340db9ca:
  - build ✓ and biome lint clean
  - ratchet `clean (4 targets scanned)`
  - `go test -race ./internal/api -run TestProjectVcs` ok
  - `go vet ./...` clean
  - `npm test`, first full run: 1 load timeout (`Plans.deepLink` SC-4 stepping test); that file alone passed 34/34; second full run passed 71/71 files, 858/858 tests.
- Independent review (core:code-reviewer, which hit its turn limit and was resumed once): REQUEST_CHANGES.
  - P1: an in-flight land on phase A could write its result onto phase B after ↑/↓ navigation.
  - Non-blocking: "unknown" auth shown as "not signed in"; no single-flight on the cold cache; deps buttons vanished when `/vcs` failed; ratchet gaps.
  - All five were fixed with tests. The executor reported the P1 tests fail when the pre-fix code is put back.

**Deviations:**
- No react-query exists in the app, so a small hook is used instead.
- The verdict chip was extracted from `Plans.tsx`.
- The Review-tab visibility is approximated, because `EpicPhase` carries no `runBranch`.
- `ConfirmDialog` gained `confirmDisabled`.
- `cliLogin` and `?fresh=1` were added to the Go endpoint.
- The banner stays hidden for an unknown host with no CLI sign-in path (narrower than SC-12's literal "!= ok").
- The landing chip is hidden until `terms` loads.
- Mock epic 7010 gained a 5th phase.

**Unverified:** the visual look in a real browser (`npm run dev` with mocks was not run). The partial review did not open DiffView/TaskDiff, PhaseCard or the mocks; the existing TaskDiff tests pass unchanged.

**Blocked calls:** 3. The worktree-isolation guard refused heredoc edits; all were redone with Edit.
**Delegation cost:** 3 executors (~276k + ~239k + ~154k tokens) + 1 code-reviewer (~91k tokens, resumed once).
**What would have made this cheaper:** a phase doc stating that the app has no react-query, that `VerifyVerdictChip` lives in `Plans.tsx`, that `EpicPhase` has no `runBranch`, and that the `deps-unmerged` 409's `branches` were being dropped client-side.
