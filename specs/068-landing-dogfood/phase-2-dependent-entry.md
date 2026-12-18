# Phase 2 — Dependent entry after the merge
Status: Done
**Repo:** `/Volumes/Work/swarmery` · **Branch:** daemon run branch `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** XS (≤15m)

## Goal
Prove that a dependent phase starts once the daemon has seen Phase 1's PR merge. This phase must not be started before Phase 1 shows `merged`; the point of running it is that the Run button answers normally instead of `deps-unmerged`. Its own change is a second dated line in the same log.

## Files to Modify
- `tools/swarmery/docs/landing.md` — append to the existing `## Dogfood log` section:

```markdown
- 2026-10-09 — dependent phase started after the merge was detected; no `deps-unmerged` (plan `2026-10-09-landing-dogfood`, Phase 2).
```

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — you are on a daemon-managed run branch; do not switch branches.
Bash discipline: one command per Bash call — never chain with `;`, `&&` or `||`. Pipes inside one logical operation are fine.
Read first: tools/swarmery/docs/landing.md — confirm the `## Dogfood log` section from Phase 1 is present (it must be, because this phase starts from a base that contains Phase 1's merge). If it is missing, stop and report that instead of creating it.
Tasks:
1. Append this bullet to the `## Dogfood log` section:
   `- 2026-10-09 — dependent phase started after the merge was detected; no `deps-unmerged` (plan `2026-10-09-landing-dogfood`, Phase 2).`
2. Commit with the subject `docs(swarmery): record the dependent landing dogfood phase`. Touch no other file.
Verify:
  tail -n 6 tools/swarmery/docs/landing.md
  git diff --stat HEAD~1
Report back: the commit hash, the tail output (both bullets visible), and the diff stat (exactly one file).
```

## Acceptance Criteria
- [x] `[MANUAL]` The Run of this phase was accepted without a `deps-unmerged` refusal after Phase 1 showed `merged`.
- [x] The run branch's base already contains Phase 1's bullet, and the file ends with both bullets.
- [x] Exactly one commit on the run branch, touching only `tools/swarmery/docs/landing.md`.

## Forecast

```yaml
kind: posterior
areas: [tools/swarmery/docs]
size_band: XS
duration_band: "<15m"
outcome: done
risks:
  - base lacks Phase 1's Dogfood log section (checked: present via #513)
confidence: 0.95
```

## Completion Report

**What shipped.** I appended the Phase 2 bullet to the `## Dogfood log` section of `tools/swarmery/docs/landing.md`. No other file in the repo changed.

**Commit.** `97ff8952` on `swarm/phase-34681`: `docs(swarmery): record the dependent landing dogfood phase`. Its base is `032c5f7f` on `main`, which already contains Phase 1's merge (`894a786e`, #513).

**Verification.**

```
$ tail -n 6 tools/swarmery/docs/landing.md
- **Branch cleanup.** Merged run branches are not deleted automatically.

## Dogfood log

- 2026-10-09 — first phase landed from the Review tab on this repo (plan `2026-10-09-landing-dogfood`, Phase 1).
- 2026-10-09 — dependent phase started after the merge was detected; no `deps-unmerged` (plan `2026-10-09-landing-dogfood`, Phase 2).

$ git diff --stat HEAD~1
 tools/swarmery/docs/landing.md | 1 +
 1 file changed, 1 insertion(+)

$ git log --oneline 032c5f7f..HEAD
97ff8952 docs(swarmery): record the dependent landing dogfood phase
```

**Deviations.**
- I ticked the `[MANUAL]` criterion because this run was dispatched and is executing, from a base that contains Phase 1's merge. From inside the run I cannot see whether the Run button refused with `deps-unmerged` before this attempt. The operator should confirm that in the dashboard.
- This doc had no `## Forecast` section and no `kind: prior` block. I added the section with only a `kind: posterior` block, using the field shape the run contract specified. The work matched the forecast.
