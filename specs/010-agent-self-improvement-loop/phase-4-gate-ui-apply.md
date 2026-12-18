# Phase 4 — Human gate UI + apply/PR pipeline

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/agent-improve-gate` (worktree from `main` AFTER phase 3 merges) · **Depends on:** phase 3 · **Estimate:** 1 d

## Objective

Dashboard shows diff proposals with rationale; approving one makes the daemon apply the diff on a fresh branch behind hard guardrails and open a PR via `gh`. Reject/failed paths are first-class. Never auto-merge.

## Design

### 4a. Apply pipeline — `internal/improve/apply.go`

`Service.Apply(ctx, proposalID)` — called on approve, runs async (same pattern as Generate), transitions `approved → applied` or `→ failed` with the failing gate named in `error`:

1. Load proposal; require status `approved`.
2. Re-read `agent_path`; sha256 must equal `base_sha256`, else fail `"agent changed since proposal"`.
3. Git ops against `Service.Repo` (the daemon's configured checkout — reuse however sysscan/marketplace locate the repo root; do NOT hardcode). All via `exec.CommandContext` with combined-output capture:
   - `git -C {repo} fetch origin main`
   - `git -C {repo} worktree add {tmpdir} origin/main -b agent-improve/{agent}-{yyyymmdd}` — isolation: never touch the user's working tree; `{yyyymmdd}` from the proposal's `created_at` (no wall-clock in tests).
   - write the diff to `{tmpdir}/.improve.patch`; `git -C {tmpdir} apply --check .improve.patch` then `git apply`; remove the patch file.
4. Guardrails, in order, inside the worktree (each failure → status `failed`, worktree pruned):
   1. `bash scripts/scan-flavor.sh` → stdout must contain `✓ clean`;
   2. frontmatter: changed file starts with `---` and has `name:` + `description:` within the first 15 lines (mirror the CI check — see `.github/workflows/ci.yml` agent-frontmatter step; implement in Go, don't shell to yq);
   3. `git -C {tmpdir} diff --numstat HEAD` total changed lines ≤120.
5. Semver: if only `plugins/core/**` changed, also bump patch level of `plugins/core/.claude-plugin/plugin.json` version in the same commit (read, bump, write; keep marketplace `metadata.version` in lockstep) — the PR must be adoptable via `/plugin update` without a follow-up.
6. `git -C {tmpdir} add -A && git commit -m "feat(core): improve {agent} agent (advisor-evidenced)" && git push -u origin {branch}`.
7. `gh pr create --repo {origin} --head {branch} --title "feat(core): improve {agent} agent" --body {generated}` — body embeds rationale + evidence summary + a "Verify plan" line ("advisor verifies behavior_failed_run_share ≥20% improvement 7 days after merge"). Capture the PR URL → `pr_url`, status `applied`.
8. `git worktree remove` always (defer).
9. `gh` missing/unauthenticated: leave status `approved`, store the error — Apply is idempotent and re-runnable from the dashboard (branch push tolerates re-run via `--force-with-lease` only on the SAME generated branch name).

### 4b. API

- `PATCH /api/retro/proposals/{id}` body `{"status":"approved"}` or `{"status":"rejected"}` — 422 unless current status is `proposed` (mirror the recommendations PATCH at `internal/api/retro.go:1023`); `approved` fires Apply async; sets `decided_at`.
- `POST /api/retro/proposals/{id}/apply` — manual re-run for the stuck-`approved` case (gh outage); 422 otherwise.

### 4c. Web (`tools/swarmery/web`)

- `src/api/types.ts`: `AgentChangeProposal` type mirroring the table (append-only additions).
- Retro page (`src/pages/Retro.tsx`): new "Proposals" card in the existing section layout — list rows (agent, status chip, created, PR link when applied) → detail panel: rendered unified diff (the repo already renders diffs somewhere via `internal/textdiff` on the Go side; on the web side follow however System Stage 1 renders file diffs — grep `diff` in `src/`; a simple pre-based +/- colorizer is acceptable if nothing reusable exists), rationale markdown, evidence link to the source recommendation card, Approve / Reject buttons (Approve shows a confirm dialog quoting the guardrails), Retry on `failed`, Re-run apply on stuck `approved`.
- Scorecard hook: "Improve agent" button on each agent scorecard (from phase 1's split UI) → `POST /api/retro/agents/{agent}/improve` → navigates to the proposal.

### 4d. E2E smoke (manual, scripted steps in PR description)

Seed a fake accepted R2 for a scratch agent file → generate (real `claude -p`) → approve → assert: branch pushed, PR opened (against a throwaway fork remote or `--dry-run`-style check on the real repo with immediate PR close), guardrails logged, recommendation untouched until merge. Document the transcript in the PR.

## Copy-paste agent prompt

```
Repo /Volumes/Work/swarmery, worktree branch feat/agent-improve-gate from fresh main
(phase 3 must be merged — verify internal/improve exists on origin/main; if not, STOP and report).

Read first:
- workspace plan: phase-4-gate-ui-apply.md (this file) — pipeline order and guardrails are normative
- tools/swarmery/internal/improve/ (whole package as merged in phase 3)
- tools/swarmery/internal/api/retro.go lines 1023-1128 (PATCH pattern to mirror)
- .github/workflows/ci.yml (agent frontmatter check to mirror in Go)
- scripts/scan-flavor.sh (what "clean" output looks like)
- tools/swarmery/web/src/pages/Retro.tsx + src/api/types.ts + src/api client module

Tasks (TDD, commit per green step):
1. apply.go with the 9-step pipeline; git/gh boundary behind a small Exec interface so tests fake it.
   Table tests: sha mismatch → failed; each guardrail failure → failed with gate name; gh error →
   stays approved + error stored; happy path → applied + pr_url; worktree always removed (assert via
   fake). Frontmatter checker gets its own unit tests (valid, missing name, name at line 16). Run
   cd tools/swarmery && go test ./internal/improve. Commit "feat(swarmery): guarded apply + PR pipeline".
2. Semver bump step with tests (2.2.0 → 2.2.1; marketplace lockstep). Commit
   "feat(swarmery): auto patch-bump core semver in improvement PRs".
3. API: PATCH /api/retro/proposals/{id} + POST .../apply with httptest coverage of 422 matrix.
   Commit "feat(swarmery): proposal decision endpoints".
4. Web: types + Proposals card + detail (diff render, rationale, approve confirm w/ guardrail text,
   reject, retry) + "Improve agent" scorecard button. cd tools/swarmery/web && npm run build green.
   Commit "feat(swarmery): proposal gate UI".
5. Gates: cd tools/swarmery && make test && make build. Then the manual e2e smoke from design 4d —
   ONLY the seed/generate/approve steps; do NOT merge the produced PR; close it after asserting and
   delete the branch. Paste the smoke transcript into the phase PR description.

Brief hygiene: return findings as text; Read before Edit; never retry a policy-blocked command
verbatim; no heredocs with embedded quotes — use the Write tool.

Report back: commit SHAs, test tails, smoke transcript, screenshot path of the Proposals UI if taken.
```

## Acceptance criteria

- [ ] Every guardrail has a failing test naming it in `error`; pipeline order pinned by test.
- [ ] `gh` outage leaves an idempotent re-runnable `approved` proposal; re-run succeeds against fake exec.
- [ ] PATCH matrix: proposed→approved ok, proposed→rejected ok, approved→rejected 422, applied→anything 422.
- [ ] Web builds; Proposals card lists/details/decides; Approve confirm quotes guardrails; scorecard button generates.
- [ ] Manual smoke: real PR created with rationale body + verify-plan line, then closed; transcript in PR description.
- [ ] `make test && make build` green; coverage floor holds; DoD items 3–4 of README satisfied.
