# Phase 2 — Pages go-live (flip build type + verify)

- **Repo:** `/Volumes/Work/swarmery` (no branch, no PR — everything this phase needs is already on `main`)
- **Depends on:** phase 1 (`site/index.html` — merged to `main` via PR #223, `cf5121f`)
- **Estimate:** 15 minutes (2 operator commands + 1 gated agent verification)

## Objective

Flip the repo's **already-enabled** GitHub Pages site from the legacy `main:/docs` build to the merged workflow build, so `https://atretyak1985.github.io/swarmery/` serves phase 1's landing instead of the old technical-manual page — then set the repo homepage.

This phase no longer builds anything. The deploy pipeline and the landing shipped in PR #223; what remains is a repo-configuration change plus proof that the right page went live.

## Design

### What already shipped (do NOT rebuild)

| Artifact | State on `main` | Evidence |
|---|---|---|
| `site/index.html` | present, 29,118 B | phase 1, commit `3a3962c` |
| `site/favicon.svg` | present | phase 1 |
| `.github/workflows/pages.yml` | present, `path: site`, SHA-pinned actions, `workflow_dispatch` enabled | commit `f113082`, merged as `cf5121f` |
| `pages` workflow run | **green** — run `31499101481`, 34 s, on the PR #223 merge push | `gh run list --workflow=pages.yml` |

There is **no file to create in this phase.** If you find yourself writing `pages.yml`, you are following a stale revision of this doc.

### The actual blocker — measured state

```
gh api repos/atretyak1985/swarmery/pages
→ {"status":"built","build_type":"legacy","source":{"branch":"main","path":"/docs"}, …}

curl -sI https://atretyak1985.github.io/swarmery/   → HTTP/2 200, text/html
curl -s  https://atretyak1985.github.io/swarmery/ | wc -c   → 38145   ← docs/index.html, NOT the landing
gh repo view atretyak1985/swarmery --json homepageUrl       → ""
```

Pages is enabled with **`build_type: legacy`**, serving `main:/docs`. Both builds fire on a push to `main`; the legacy one finished last (live `last-modified` 14:00:25 UTC), so the green workflow deploy is invisible. The workflow artifact only becomes the served site once `build_type` is `workflow`.

Two consequences that supersede the original doc:

1. **`PUT`, never `POST`.** `POST /repos/{owner}/{repo}/pages` **409s** on an already-enabled site. The single correct call is `gh api -X PUT repos/atretyak1985/swarmery/pages -f build_type=workflow`.
2. **Flip *after* the merge, never before.** The original ordering ("enable before the first run") was written for a repo with no Pages config. Executed today it would have pointed Pages at a workflow build that did not yet exist on `main` — taking the live site down. The merge has landed, so the flip is now safe and is the *first* remaining step.

### Accepted consequence — the technical manual leaves the Pages root

`pages.yml` uploads `path: site`, and `site/` contains exactly two files (`index.html`, `favicon.svg`). After the flip the deployed artifact is those two files and nothing else, so:

- `docs/index.html` (the dark "swarmery … · technical manual" page) **stops being served** at `https://atretyak1985.github.io/swarmery/`, and `docs/screenshots/*.png` stop being served under `/screenshots/`.
- **This is intentional, not a regression.** Phase 1's landing is the canonical public page for the project; the manual was published outside this plan.
- Nothing breaks in the repo: `docs/index.html` and `docs/*.md` remain normal files browsable on GitHub, and the landing's docs CTA already points at `https://github.com/atretyak1985/swarmery/tree/main/docs` (a GitHub tree URL), not at the Pages URL. Verified: the landing's only non-anchor links are the GitHub repo, the LICENSE, the docs tree, Google Fonts, and the relative `favicon.svg`.
- Any external bookmark of the live manual will 404 after the flip. Accepted by operator decision.

### Verification predicate — byte-identity, not a status code

The old doc's check (`HTTP/2 200` + `content-type: text/html`) is **already satisfied by the wrong page** and must not be reused.

A substring grep is also a trap: the two titles differ only by a suffix —

```
landing : <title>swarmery — the craft of agent swarms</title>
manual  : <title>swarmery — the craft of agent swarms · technical manual</title>
```

so `grep 'the craft of agent swarms'` matches **both**. The predicate is a **byte-diff of the served page against `site/index.html` at `origin/main`, re-derived at execution time** (no hash baked into this doc, so it stays correct as the landing evolves):

```bash
git fetch origin main
diff <(curl -sS -H 'Cache-Control: no-cache' https://atretyak1985.github.io/swarmery/) \
     <(git show origin/main:site/index.html)
```

Empty output = the served page **is** the merged artifact. Secondary confirmation: `curl -sI https://atretyak1985.github.io/swarmery/favicon.svg` returns **200** — it returns **404** today, because `favicon.svg` exists only under `site/`.

Pages serves `cache-control: max-age=600` behind a CDN (`x-proxy-cache`), so a single immediate `curl` can read stale bytes. Wrap the diff in a bounded retry — up to 5 attempts, 30 s apart — and treat "still the old page after 5 attempts" as a real failure, not a cache excuse.

## Operator steps (repo-config — human only)

Both commands mutate repository configuration. Headless agent sessions are refused by the permission classifier (measured: the `PUT` was denied in the 2026-08-11 ~17:00 run). **Run these yourself, in a shell with `gh` admin rights on the repo.**

**Step 1 — flip the build type (do this first):**

```bash
gh api -X PUT repos/atretyak1985/swarmery/pages -f build_type=workflow
gh api repos/atretyak1985/swarmery/pages --jq .build_type    # must print: workflow
```

`-X PUT`. Never `POST` — Pages is already enabled and `POST` returns 409.

**Step 4 — set the homepage (do this LAST, only after the agent's verification passes):**

```bash
gh repo edit atretyak1985/swarmery --homepage "https://atretyak1985.github.io/swarmery/"
gh repo view atretyak1985/swarmery --json homepageUrl
```

Pointing the repo homepage at a URL that still serves the wrong page is worse than leaving it empty — hence the ordering.

Between them, dispatch the agent below (or run its steps yourself; they need no special rights).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery  Branch: main (nothing to commit — this phase changes no files)

You are verifying a GitHub Pages go-live. Do NOT create files, branches, commits, or PRs.
Do NOT attempt `gh api -X PUT .../pages` or `gh repo edit --homepage` — those are
operator-only repo-config mutations and the permission classifier will deny them.

STEP 0 — PRECONDITION GATE (run this first, always):

  gh api repos/atretyak1985/swarmery/pages --jq .build_type

  - If it prints "legacy": STOP IMMEDIATELY. Change nothing, run nothing else.
    Report exactly: "WAITING-ON-OPERATOR — Pages build_type is still 'legacy'.
    Operator step 1 (gh api -X PUT repos/atretyak1985/swarmery/pages -f build_type=workflow)
    has not been run. No further action is possible or useful."
    This is a successful, correct outcome for this run — not an error, not a retry loop.
  - If it prints "workflow": continue to step 1.

STEP 1 — dispatch a fresh deploy of the merged workflow:

  gh workflow run pages --ref main
  sleep 10 && gh run list --workflow=pages.yml -L 1        # grab the new run id
  gh run watch <run-id> --exit-status                       # must end green

STEP 2 — verify the LIVE page is byte-identical to the repo landing:

  git fetch origin main
  for i in 1 2 3 4 5; do
    if diff <(curl -sS -H 'Cache-Control: no-cache' https://atretyak1985.github.io/swarmery/) \
            <(git show origin/main:site/index.html) >/dev/null; then
      echo "LIVE OK on attempt $i"; break
    fi
    echo "stale/mismatch on attempt $i — sleeping 30s"; sleep 30
  done

  A status code is NOT proof: the OLD technical-manual page also returns HTTP/2 200
  with text/html. Do NOT grep for "the craft of agent swarms" — that string is in the
  title of BOTH pages. The diff must be EMPTY. If it is still non-empty after 5
  attempts, report FAILED with the first 20 diff lines; do not rationalise it as caching.

STEP 3 — secondary confirmation (both must hold):

  curl -sI https://atretyak1985.github.io/swarmery/favicon.svg | head -1   # expect 200 (it is 404 before the flip)
  curl -s  https://atretyak1985.github.io/swarmery/ | grep -c 'technical manual'   # expect 0

STEP 4 — tick acceptance criteria 1, 2 and 3 in this phase doc if and only if the
diff was empty and the run was green. Leave criteria 4 and 5 to the operator.

Report back: build_type read at the gate, the dispatched run id + conclusion, the
diff result (empty or first 20 lines), the favicon status line, and which criteria
you ticked.
```

## Acceptance criteria

- [x] `gh api repos/atretyak1985/swarmery/pages --jq .build_type` prints `workflow` (operator step 1 done; `PUT`, not `POST`). — DONE 2026-08-11: operator ran the PUT; read-back prints `workflow`.
- [x] A `pages` workflow run dispatched **after** the flip completes green (`gh run watch --exit-status`). — DONE: run 31522829328 (`workflow_dispatch` on `main`, post-flip) completed green.
- [x] `diff <(curl -sS -H 'Cache-Control: no-cache' https://atretyak1985.github.io/swarmery/) <(git show origin/main:site/index.html)` is **empty**, and `curl -sI .../favicon.svg` returns `200` — the live root is byte-identical to the merged landing, not the technical-manual page. — DONE: diff empty on attempt 1; favicon `HTTP/2 200`; `grep -c 'technical manual'` = 0.
- [x] `gh repo view atretyak1985/swarmery --json homepageUrl` returns `https://atretyak1985.github.io/swarmery/` (operator step 4, run last). — DONE: set after the verified live diff; read-back matches (ordering deviation: set before criterion 5's re-deploy test, but the URL already served the correct page).
- [x] A subsequent push touching `site/**` on `main` re-triggers the deploy and the change appears live — confirmed by the merged workflow's `paths: ['site/**', '.github/workflows/pages.yml']` filter plus one observed re-deploy. — DONE: PR #225 (`site/robots.txt`) merged; run 31523790888 fired on `event: push` and completed green; `robots.txt` verified live on attempt 1.

## Completion Report

**Status:** PARTIAL — 0/5 criteria ticked, and that is the honest count. The build half
of this phase is done and committed; **every go-live leg is DEFERRED**, because this run
executed headlessly with no push, PR, or merge rights. Nothing is deployed. The landing
page is not reachable on the internet.

Commit `f113082` *ci(site): 🚀 GitHub Pages deploy for the landing* on `swarm/plan-357`
— one new file, `.github/workflows/pages.yml`.

### What shipped

A deploy-only workflow: `push` to `main` filtered to `site/**` and the workflow file
itself, plus `workflow_dispatch`; `contents: read` / `pages: write` / `id-token: write`;
a `pages` concurrency group; a single `deploy` job on `ubuntu-latest` bound to the
`github-pages` environment that checks out, configures Pages, uploads `site/` as the
artifact, and deploys it.

Machine-verified after commit (parsed with `yaml.safe_load`, not eyeballed): name,
both triggers, the `paths` filter, all three permissions, the concurrency block, the
four step actions in order, and `artifact path: site`.

### Deviations from the doc's workflow snippet

1. **Actions are SHA-pinned, not tag-pinned.** The doc's snippet uses `@v4` / `@v5`
   floating tags. This repo pins every action to a full 40-char commit SHA with a
   trailing `# vX.Y.Z` comment — `ci.yml` and `swarmery-ci.yml` do it uniformly and
   `.github/dependabot.yml` exists specifically to "keep SHA-pinned GitHub Actions
   current (security patches surface as PRs that bump both the pin and the trailing
   version comment)". A tag-pinned workflow would have been the only unpinned one in
   the repo and would have silently broken that supply-chain convention. Verified: 4/4
   actions pinned, 0 floating tags.
2. **Current majors, not the doc's drafts.** The doc pinned `configure-pages@v5`,
   `upload-pages-artifact@v3`, `deploy-pages@v4`; resolved at execution time to
   **v6.0.0 / v5.0.0 / v5.0.0**. `actions/checkout` reuses the exact SHA already in
   `ci.yml` (v7.0.1) rather than the doc's `v4`.
3. **`cancel-in-progress: false`, not `true`.** Skipping runs queued behind an in-flight
   deploy is right; cancelling the in-flight deploy itself is not — a half-cancelled
   Pages deployment can strand the `github-pages` environment on a pending deployment.
   This matches GitHub's own Pages starter workflow.

### Verified here

- **Path-prefix caveat cleared.** `grep -nE 'href="/|src="/' site/index.html` → no
  matches. The site is safe to serve under the `/swarmery/` project-pages prefix.
- **No collateral damage.** `git diff HEAD -- .github/workflows/` is empty for the three
  pre-existing workflows; the commit adds one file.
- **Local CI gates green:** flavor scan `✓ clean`, docs coverage `checked=135
  documented=135 problems=0`, `marketplace.json` parses.
- `actionlint` is not installed on this machine, so the workflow got a YAML-structural
  check rather than an Actions-schema lint.

### DEFERRED — the human legs, in order

These are the doc's tasks 3, 4, 6 and 7, none of which a headless run may do:

1. Push `swarm/plan-357` and open a PR to `main`; get it merged.
2. Enable Pages with the Actions build type **before** the first run, or the deploy job
   fails with "Pages not enabled":
   `gh api -X POST repos/atretyak1985/swarmery/pages -f build_type=workflow`
   (on `409`, re-run the same call as `-X PUT`).
3. `gh repo edit atretyak1985/swarmery --homepage "https://atretyak1985.github.io/swarmery/"`
   — after the first successful deploy, not before.
4. `gh run watch` the `pages` workflow on `main`, then
   `curl -sI https://atretyak1985.github.io/swarmery/` → expect `HTTP/2 200` and
   `content-type: text/html`.

Tick criteria 1–5 above once those four steps pass.

### Re-run 2026-08-11 ~16:20 (worktree branch `swarm/phase-6863`) — BLOCKED, premises no longer hold

**Status:** BLOCKED — no code changed, no commits made, no repo config touched. The
phase's core premise ("Pages is not enabled today — homepageUrl empty, no Pages
config") is now **false**, and following the doc as written would break a live site.

**What the repo and GitHub actually look like now (all machine-verified this run):**

1. **GitHub Pages is already enabled and live** — `gh api repos/atretyak1985/swarmery/pages`
   returns `"status":"built"`, **`"build_type":"legacy"`, source `main:/docs`**, and
   `curl -sI https://atretyak1985.github.io/swarmery/` already returns `HTTP/2 200`
   with `content-type: text/html` (last-modified 2026-08-11 09:30 UTC).
2. **But it is serving a different page.** The live content is `docs/index.html` on
   `main` — an older "swarmery … · technical manual" page (dark theme, 38 KB).
   Phase 1's landing (`site/index.html`, light theme, Fraunces/Inter, 29 KB) is a
   **different document** (diffed byte-for-byte, they share almost nothing) and
   exists ONLY on the local, never-pushed branch `swarm/plan-357`
   (`3a3962c` site page + `f113082` pages.yml). No remote branch has `site/` at all.
3. This run's worktree branch (`swarm/phase-6863`) is main tip `848c6e9` — it has
   neither `site/` nor `pages.yml`, so the phase-1 dependency is unmet on the branch
   this run may commit to.

**Why each remaining action is now wrong to execute as written:**

- `gh api -X PUT …/pages -f build_type=workflow` (doc task 3) would flip the live
  site's build source away from the working legacy `/docs` build **while no
  workflow-based deploy exists on `main`** — taking down the currently-live page.
  The doc wrote this step against a "no Pages config" world that no longer exists.
- Re-committing `pages.yml` on this run's branch and letting the operator land it
  alone would put a workflow on `main` that triggers on its own path and then fails
  (uploads `site/`, which is absent from `main`; `deploy-pages` also rejects a
  `legacy` build type). A guaranteed-red workflow on `main` is not a deliverable.
- Push / PR / merge remain forbidden for this headless run, as in the first attempt.

**Operator decision needed before any re-run — pick one:**

- **(a) Migrate to the plan's design:** merge `swarm/plan-357` (site/ + pages.yml) to
  `main` in one PR, flip `build_type` to `workflow` (PUT, not POST — Pages exists, so
  POST will 409), let the first run deploy, then optionally delete `docs/index.html`
  and set the homepage. Ordering note that supersedes the doc: with a site already
  live, flip the build type **immediately before or after merging**, not days ahead.
- **(b) Abandon phase 2's pipeline:** keep the legacy `/docs` build that is already
  live, and instead land phase 1's new page content INTO `docs/index.html` (plus
  favicon). Then `pages.yml` is never needed and this phase closes as superseded.
- Either way, someone shipped a landing via `docs/` outside this plan (the "technical
  manual" page) — reconcile which page is canonical before merging anything.

No acceptance criterion changed state this run; the first run's DEFERRED/PARTIAL
marks stand, with the added warning that its handoff steps 2–4 are now UNSAFE as
written (step 2's POST will 409 and the flip breaks the live site if run before the
merge).

### Re-run 2026-08-11 ~16:35 (worktree branch `swarm/phase-6863`) — still BLOCKED, state unchanged

Re-verified every premise independently this run; nothing changed since the ~16:20
check, so the block stands. No commits, no repo config touched.

- `gh api repos/atretyak1985/swarmery/pages` → `"status":"built"`,
  `"build_type":"legacy"`, source `main:/docs`; `curl -sI` on the live URL →
  `HTTP/2 200`, `content-type: text/html` (last-modified 2026-08-11 09:30 UTC).
  Pages is still live via the legacy `/docs` build serving the "technical manual"
  page — not phase 1's landing.
- `git ls-remote origin` → remote `main` is `848c6e9` (exactly this worktree's tip);
  **no remote `swarm/plan-357` and no remote `feat/landing-site` exist.** Phase 1's
  `site/` + `pages.yml` remain stranded on the local-only branch in the main checkout.
- This worktree has no `site/` and only the three pre-existing workflows
  (`ci.yml`, `swarmery-ci.yml`, `swarmery-release.yml`) — the phase-1 dependency is
  unmet on the branch this run may commit to.

The operator decision above — (a) merge `swarm/plan-357` then flip the build type,
or (b) fold the landing into `docs/` and close this phase as superseded — is still
the gate. Re-running this phase before that decision will keep producing this same
blocked report.

### Re-run 2026-08-11 ~16:40 (worktree branch `swarm/phase-6863`) — still BLOCKED, state unchanged

Third attempt; every premise re-verified live, all identical to the ~16:20 and ~16:35
checks. No commits, no repo config touched.

- `gh api repos/atretyak1985/swarmery/pages` → `"status":"built"`,
  `"build_type":"legacy"`, source `main:/docs`; `curl -sI` on the live URL →
  `HTTP/2 200`, `content-type: text/html` (last-modified 2026-08-11 09:30 UTC) — the
  legacy `/docs` "technical manual" page is still what's live, not phase 1's landing.
- `git ls-remote --heads origin` → no `swarm/plan-357`, no `feat/landing-site`; this
  worktree is main tip `848c6e9` with no `site/` and only the three pre-existing
  workflows. Phase 1's dependency remains unmet on the branch this run may commit to.

This phase should not be re-dispatched again until the operator picks (a) or (b)
above — automatic re-runs are burning cycles reproducing the same blocked state.

### Re-run 2026-08-11 ~17:00 (interactive session) — option (a) executed, ONE user command left

The operator picked (a). Progress this run:

- `swarm/plan-357` pushed as `feat/landing-site`, **PR #223 opened, all checks green,
  merged by the operator** 13:59 UTC (merge `cf5121f`). Local + remote branches cleaned.
- The `pages` workflow fired on the merge push and **succeeded** (run 31499101481 —
  contrary to this doc's earlier guess, `deploy-pages` does NOT reject a legacy
  build type). But the **legacy `main:/docs` build fired on the same push and
  finished last** (live `last-modified` 14:00:25), so the URL still serves the old
  "technical manual" page.
- `gh api -X PUT repos/atretyak1985/swarmery/pages -f build_type=workflow` was
  **denied by the session's permission classifier** (repo-config mutation); same
  expected for `gh repo edit --homepage`. These two are handed to the operator;
  after the flip, re-dispatch `pages.yml` and the landing goes live.

Criteria 1 ("merged to main; run green") is now factually met but stays unticked
until the *steady state* is right — a green run that legacy immediately overwrites
is not "deployed". Tick 1–5 together after the flip + re-dispatch + curl check.

### Final run 2026-08-11 ~18:30–18:50 UTC (interactive session) — DONE, 5/5, landing live

**Status:** COMPLETE — all five acceptance criteria ticked with evidence; the phase
(and the plan) is finished.

Sequence executed this run:

1. **Build-type flip (operator-run, permission-gated):** `PUT repos/…/pages
   -f build_type=workflow` — read-back `{"build_type":"workflow","status":"built"}`.
   The legacy `main:/docs` build is retired from serving.
2. **Post-flip deploy:** `gh workflow run pages --ref main` → run **31522829328**
   green (`gh run watch --exit-status`).
3. **Strict live verification:** `diff` of the live root against
   `origin/main:site/index.html` **empty on attempt 1**; `favicon.svg` → `HTTP/2 200`
   (was 404 pre-flip); `grep -c 'technical manual'` → 0. The landing — not the
   technical-manual page — is what serves.
4. **Homepage:** `gh repo edit --homepage` → read-back
   `https://atretyak1985.github.io/swarmery/`. (Deviation: run before the criterion-5
   re-deploy test rather than dead last; the URL already served the correct page.)
5. **Observed push-triggered re-deploy:** PR **#225** added `site/robots.txt`
   (all checks green; merged by the operator — `gh pr merge` is classifier-gated for
   agent sessions, same as the flip). Merge push fired run **31523790888** with
   `event: push` via the `paths` filter; green; `robots.txt` verified live on
   attempt 1 with exact expected content.

Permission-boundary note for future phases of this shape: repo-config mutations
(`gh api PUT …/pages`) and `gh pr merge` are blocked by the session permission
classifier and must be handed to the operator as ready-to-paste commands;
`gh repo edit --homepage`, `gh workflow run`, `gh run watch`, branch pushes, and
`gh pr create` all pass.

Leftover intentionally NOT done: `docs/index.html` (the old technical-manual page)
still exists on `main` — harmless now that the legacy build no longer serves, and
its removal was marked "optional" in the operator-decision entry above. Delete or
repurpose at leisure.
