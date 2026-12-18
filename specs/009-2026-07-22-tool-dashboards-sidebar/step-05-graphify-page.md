# Step 05 — Graphify page + post-merge ops

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/tool-dashboards` · **Depends on:** steps 03–04 · **Estimate:** 1 h

## Objective

`/graphify` page: dropdown of graphify-pack projects, iframe of the static `graph.html` via the jailed static route, honest states for missing graph/viz. Post-merge ops list to make it real on this machine.

## Design

**Files:**
- Create: `tools/swarmery/web/src/pages/Graphify.tsx`
- Modify: `tools/swarmery/web/src/App.tsx` — add `<Route path="/graphify" element={<Graphify />} />` (the nav item itself was wired in step 04, gated off `graphify.projects.length > 0`).

`Graphify.tsx` (reuse `fetchTools`, `ToolsGraphifyProject` from step 04; ProjectPlugins idioms):
- Load `fetchTools`; dropdown over `graphify.projects` (label `name ?? slug`); selection kept by id, default first project with `hasViz`.
- Info row: `builtAt` via `fmtAgo` («graph built 2h ago»); when `hasGraph && !hasViz` → dashed hint «graph.json exists but no visualization — run `/graphify <repo>` (without --no-viz) to generate graph.html»; when `!hasGraph` → «no graph yet — run `/graphify` in this repo».
- Iframe only when `hasViz`: `<iframe src={project.vizPath} title="Graphify visualization" className="h-[calc(100vh-180px)] w-full rounded-xl border border-line bg-surface" />`.
- No rebuild button (v1 — the daemon does not run graphify; YAGNI, revisit if asked).

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/tool-dashboards (steps 01-04 on branch).
Work only inside tools/swarmery/web.

Read first:
- tools/swarmery/web/src/pages/Serena.tsx (page idioms from step 04 — mirror them)
- tools/swarmery/web/src/App.tsx (route registration)

Tasks: implement step-05-graphify-page.md exactly. Then:
  cd tools/swarmery/web && npm run build   # zero TS errors
Commit: git commit -m "feat(swarmery): graphify visualization page behind pack-gated sidebar item"

Report: status, build tail, files, commit hash.
```

## Acceptance criteria

- [ ] `npm run build` green; `/graphify` renders all three states (viz / graph-no-viz / no-graph) — mock covers them.
- [ ] Iframe uses the same-origin `vizPath` only when `hasViz`.

## Post-merge ops (operator, this machine)

- [ ] Merge PR → `cd tools/swarmery && make install` (worktree route if the checkout is busy).
- [ ] Regenerate swarmery viz: `cd /Volumes/Work/swarmery && graphify update .` (WITHOUT `--no-viz`) so `graphify-out/graph.html` exists.
- [ ] `SWARMERY_ONBOARD_ROOTS` already set for the daemon (toggles work) — serena start/stop inherits the same fence, nothing to configure.
- [ ] Smoke: sidebar shows graphify (graphify-pack enabled for swarmery) and serena appears once any project enables lsp-pack; start serena for a project from the page and see the embedded dashboard.
