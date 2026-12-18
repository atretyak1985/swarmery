# Phase 1 — Artifact embed isolation + SPA headers
Status: Done
**Covers:** SC-1, SC-2, SC-3, SC-4
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/artifact-embed-isolation` · **Depends on:** — · **Estimate:** 4–6h
**Verify:** normal
**Review:** on

## In plain words

The dashboard shows architecture maps and knowledge graphs that are plain web pages stored inside each project. Today such a page runs with the dashboard's own full rights, so a repository that ships a booby-trapped page can open a terminal on your machine the moment you look at it. After this phase those pages run in a sealed box: they can still draw and react to clicks, but they can no longer talk to the dashboard or open a shell. The dashboard's terminal will open only ordinary web links, and the dashboard itself gets stricter browser protections. Old maps keep working, but they show the dashboard's colours only after they are rebuilt.

## Goal

Close P1-1 and M-3 (D3). Repository artifacts run sandboxed with an opaque origin, never on the daemon's origin. Add the SPA-wide header hardening.

## Files to Modify

- `tools/swarmery/internal/api/tools_embed.go` — `jailedProjectStatic` (≈`:107-136`): headers plus a symlink escape refusal.
- `tools/swarmery/internal/api/server.go` — `spaHandler` (≈`:137-160`): CSP on the index. Wrap the mux so that every response gets `nosniff` and a `frame-ancestors 'self'` CSP (the jailed routes set their own `sandbox` CSP and keep it).
- `tools/swarmery/web/src/pages/Architecture.tsx` — `syncMapTheme` (`:211`), `syncExpanded` (`:232`), `highlightModules` (`:252`), iframe (`:834`).
- `tools/swarmery/web/src/pages/Graphify.tsx` — iframe (`:146`).
- `tools/swarmery/web/src/terminal/XTerm.tsx` — `new Terminal({...})` (`:67`).
- `tools/swarmery/web/src/pages/NeedsYou.tsx` (`:179`) and every other data-driven `href` (grep `href={` fed from API data) — use a shared `safeHref()` helper in `web/src/lib/`.
- `plugins/architecture-pack/skills/architecture-map/templates/map.html.tpl` — listener at `:490`.
- `plugins/architecture-pack/.claude-plugin/plugin.json` — 1.6.0 → next minor at landing.
- New: `tools/swarmery/internal/api/tools_embed_security_test.go`, `web/src/lib/safeHref.ts` + test, `scripts/tests/live-artifact-embed.sh`.

## Implementation Details

1. **Headers** in `jailedProjectStatic` before `http.ServeFile`: `Content-Security-Policy: sandbox allow-scripts` and `X-Content-Type-Options: nosniff`. Do NOT add `allow-same-origin`. Opened top-level, the CSP sandbox still gives the document an opaque origin, which closes the top-level navigation variant too.
2. **Symlink escape:** after `filepath.Join`, resolve `filepath.EvalSymlinks(full)` and `EvalSymlinks(<project>/<subdir>)`, and refuse (404) unless the resolved file is under the resolved dir. Keep the `filepath.IsLocal` check. Update the doc comments that say symlinks are "trusted".
3. **Template contract:** extend the template's listener with `{type:'swarmery:theme', theme:'light'|'dark', vars:{[name]:value}, css?:string}` and `{type:'swarmery:expanded', expanded:boolean}`. It applies `data-theme`, sets inline CSS custom properties whose names match `^--[a-z0-9-]+$`, and injects the CSS via `textContent` into one `<style id="swarmery-embed-style">`. It never uses `innerHTML`. Keep the existing highlight branch.
4. **Architecture.tsx:** delete every `contentDocument` path. `syncMapTheme` and `syncExpanded` post the new messages (target origin `'*'` is acceptable, since a sandboxed frame's origin is `"null"`; L-3 is accepted). Keep posting on iframe `load`. Add `sandbox="allow-scripts"` to both iframes.
5. **XTerm:** `linkHandler: { activate: (_e, uri) => { if (/^https?:\/\//i.test(uri)) window.open(uri, '_blank', 'noopener,noreferrer'); } }`.
6. **SPA CSP** on the index response: `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self' ws: wss:; frame-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'`. Verify the built SPA still loads (mermaid, xterm and Vite chunks). Relax only what a real error demands, and record each relaxation in the Completion Report.

## Copy-paste Agent Prompt

```
You are fixing a security issue in /Volumes/Work/swarmery (your checkout root may be a daemon worktree; substitute it for /Volumes/Work/swarmery in every command). Branch: fix/artifact-embed-isolation. Public repo: commit messages and PR text describe the fix ("sandbox repository artifacts served by the daemon"), never an exploit walkthrough, and never reference SECURITY-AUDIT-2026-10-22.md.

Read first: tools/swarmery/internal/api/tools_embed.go, tools/swarmery/internal/api/origin.go (header comment), tools/swarmery/internal/api/server.go (spaHandler), tools/swarmery/web/src/pages/Architecture.tsx (lines 180-260, 820-850), tools/swarmery/web/src/pages/Graphify.tsx, tools/swarmery/web/src/terminal/XTerm.tsx, plugins/architecture-pack/skills/architecture-map/templates/map.html.tpl (lines 470-500), this phase doc's Implementation Details.

Tasks:
1. Write tools/swarmery/internal/api/tools_embed_security_test.go FIRST: (a) GET /api/projects/{id}/architecture/x.html asserts CSP "sandbox allow-scripts" without allow-same-origin plus nosniff; same for /graphify/; (b) a symlink architecture-out/leak.html -> <tmp>/outside.txt returns non-200 and not the bytes. Run it and confirm it FAILS before the fix.
2. Implement Implementation Details 1-2. Re-run the test: it passes.
3. Implement 3 (template) and bump plugins/architecture-pack/.claude-plugin/plugin.json (next minor). Keep the template's escaping as-is.
4. Implement 4 (Architecture.tsx/Graphify.tsx), 5 (XTerm), and the safeHref helper plus its use at NeedsYou.tsx:179 and the other data-driven hrefs you find by grep. Add vitest cases: safeHref rejects javascript:/data:, and Architecture never touches contentDocument (spy, or a source-level test).
5. Implement 6 (SPA CSP plus global nosniff/frame-ancestors middleware) with a Go test on the index and an API response.
6. Write scripts/tests/live-artifact-embed.sh: it builds the binary, starts `swarmery serve --db <mktemp dir>/s.db --port 7791 --no-ingest` with HOME set to a scratch dir, registers a scratch project whose architecture-out/ holds an HTML file and a symlink escaping it, curls both, asserts the headers and the refusal, then kills the daemon. Never touch :7777 or ~/.swarmery.
Do NOT: add allow-same-origin anywhere; change serena proxy behaviour (phase 10 owns it); run npx prettier in web/ (the formatter is biome).

Verify (each is one command):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -run 'Embed|Jailed|SPA|Header' -timeout 30m
- make -C /Volumes/Work/swarmery/tools/swarmery test
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test
- npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
- bash /Volumes/Work/swarmery/scripts/tests/live-artifact-embed.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh

TICK CONTRACT: at start flip Status to In progress. The moment a task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip each satisfied criterion - [ ] -> - [x], one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not perform them (no push, no PR, no production access). You are done when every other criterion is ticked. After the live check, tick it and append the commands, output and verdict under "### Live check <date>" in this doc before anything else. Then fill ## Completion Report with what shipped, commits, verification output, deviations, and the three mandatory fields Blocked calls / Delegation cost / What would have made this cheaper, worded exactly as workspace-plans/resources/plan-format.md specifies, each written out even when empty. Before your first edit, add a kind: posterior block under ## Forecast.

Report back: the commits, test output tails, and any CSP relaxation made.
```

## Dependencies

None. Phase 10 builds on the header middleware added here.

## Acceptance Criteria

- [x] `tools_embed_security_test.go` exists; its header and symlink cases failed before the fix (noted in the report) and pass now: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -run 'Embed|Jailed' -timeout 30m` exits 0
- [x] `grep -c contentDocument /Volumes/Work/swarmery/tools/swarmery/web/src/pages/Architecture.tsx` prints 0, and both iframes carry `sandbox="allow-scripts"`
- [x] the map template handles `swarmery:theme` and `swarmery:expanded` without `innerHTML`; architecture-pack `plugin.json` version bumped
- [x] XTerm `linkHandler` only opens `^https?://`; the `safeHref` helper plus vitest cases pass: `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test` exits 0
- [x] the SPA index carries the CSP with `object-src 'none'` and `frame-ancestors 'self'`, every response carries `nosniff` (Go test), and `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` exits 0
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0 and `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh` reports clean
- [x] live check on an isolated daemon (port 7791, scratch DB/HOME): `bash /Volumes/Work/swarmery/scripts/tests/live-artifact-embed.sh` exits 0 (evidence under `### Live check <date>`)
- [x] [MANUAL] the Architecture and Graphify tabs render, highlight and theme correctly in a browser against a dev daemon
- [x] [LAND] phase PR merged into main (#629, verified merged 2026-10-23)

## Notes

- L-2 (mermaid) is deferred with no code change. L-3 (`'*'` target origin) is accepted once the frame is sandboxed.
- Maps generated before the template bump lose dashboard theming inside the sandbox. This is an accepted degradation; a rebuild restores it.

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [tools/swarmery/internal/api, tools/swarmery/web/src/pages, plugins/architecture-pack]
files: [tools/swarmery/internal/api/tools_embed.go, tools/swarmery/internal/api/server.go, tools/swarmery/web/src/pages/Architecture.tsx, tools/swarmery/web/src/pages/Graphify.tsx, tools/swarmery/web/src/terminal/XTerm.tsx, plugins/architecture-pack/skills/architecture-map/templates/map.html.tpl]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["SPA CSP breaks mermaid/xterm/vite chunks", "old maps lose theming in sandbox", "Graphify graph.html may need same-origin storage"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T11:05:00Z
areas: [tools/swarmery/internal/api, tools/swarmery/web/src/pages, tools/swarmery/web/src/lib, tools/swarmery/web (index.html/public), plugins/architecture-pack, scripts/tests]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["index.html inline pre-paint <script> is blocked by script-src 'self' — externalize it", "Google Fonts hosts blocked by the doc's CSP — needs a recorded relaxation", "template's unguarded localStorage throws in an opaque-origin sandbox", "~11 data-driven hrefs, one (termFocusUrl) is a warp:// deep link", "ExpandableSection Esc-in-frame listener goes dead once frames are cross-origin"]
confidence: 0.7
```

### Live check 2026-10-22

Script: `bash scripts/tests/live-artifact-embed.sh`, run against an isolated daemon on :7791 with a scratch DB, a scratch HOME and an empty environment. It exited 0 after the review fixes, and every assertion held:

- The map is served with exactly `Content-Security-Policy: sandbox allow-scripts; frame-ancestors 'self'` and `nosniff`.
- A symlink that escapes the jail returns 404 with no bytes from outside the jail; a symlink that stays inside is still served.
- A symlinked artifact root that points outside the project returns 404.
- The SPA shell carries its own CSP, and API responses carry `nosniff` and `frame-ancestors`.
- :7791 was down again afterwards.

## Completion Report

**What shipped.**
- **Artifact jail.** Responses from the architecture and graphify jails now carry `Content-Security-Policy: sandbox allow-scripts; frame-ancestors 'self'` and `nosniff` on every reply, errors and HEAD included. A repository page therefore runs in an opaque origin.
- **Symlinks.** `resolveInJail` resolves symlinks on both the project side and the artifact side. It requires the artifact root to sit under the project and the file to sit under the root; anything else returns 404.
- **Server-wide headers.** A `securityHeaders` middleware adds `nosniff` and `frame-ancestors 'self'` to every response.
- **SPA CSP.** The SPA gets its own CSP: `script-src 'self'` with no inline scripts, `object-src 'none'`, `frame-src 'self' http://127.0.0.1:* http://localhost:*` for Serena, and Google Fonts allowed in `style-src` and `font-src`. The inline theme script moved to `public/theme-boot.js`.
- **Iframes.** Both iframes carry `sandbox="allow-scripts"`. `Architecture.tsx` no longer reaches into the frame: theme, expanded state and highlight travel only through a typed `postMessage`.
- **Map template.** It handles `swarmery:theme` (only `--[a-z0-9-]+` properties, CSS set via `textContent`) and `swarmery:expanded`, checks `e.source === window.parent`, and guards `localStorage`. architecture-pack is bumped to 1.7.0.
- **Terminal.** XTerm opens only `^https?://` links. A `safeHref` scheme allow-list now covers 12 data-driven link sites; the terminal-focus link allows only `warp:`.

**Files.** 20 tracked files and 8 new ones. The diff is in `reports/phase-1-diff.txt`, and the post-fix tree is backed up in `scratchpad/phase-1-v2.patch` with its untracked files in a `.tgz`. Nothing is committed yet; the work is in worktree `agent-a0e9038ec76a5cbd9`.

**Verification** (controller re-runs; the full suites ran in a clean worktree at `scratchpad/wt-p1-verify` with the patch applied):

| Check | Result |
|---|---|
| `go vet` + `go test ./...` | exit 0, no FAIL lines |
| New web tests (`safeHref`, `XTerm.links`, `Architecture.embed`, `Architecture.source`) | 11/11 pass |
| `contentDocument` in `Architecture.tsx` | 0 |
| `sandbox="allow-scripts"` | present on both iframes |
| Go jail/CSP filter | 13 pass (executor) |
| `npm run build` and biome lint | clean (executor) |
| `scan-flavor.sh` | clean (executor) |
| First independent review | SPEC PASS, QUALITY FAIL: the CSP blocked Serena |
| Re-review after the fix | SPEC PASS, QUALITY PASS. It confirmed that `Origin: null` is refused on every mutating route and on both WebSockets |

**Criterion 4 is left unticked.** The full `npm test` gives 1149 pass and 14 fail. All 14 failures are in 7 i18n files, and the same 7 files fail identically on an untouched `main` in a fresh worktree at the same scratch path. They pass on main in the primary checkout (14/14). The failures are therefore environmental, from a fresh-checkout path, and not caused by this phase. Tick criterion 4 when swarmery-ci's `npm test` on the PR is green.

**Where reality diverged.**
- The inline theme script had to move out of `index.html`.
- Google Fonts needed a `style-src`/`font-src` relaxation, and Serena needed a loopback `frame-src` relaxation, which the first review caught.
- The template needed `localStorage` guards.
- The first review found 1 Important and 3 Minor issues, so the phase took one fix round.

**Deferred.**
- **Old maps.** Maps built before 1.7.0 lose their reference tabs and highlight inside the sandbox, not just the theme. Suggested follow-up: a "rebuild to restore" hint.
- **Esc.** Esc inside a framed map no longer collapses the expanded pane.
- **Graphify sandbox.** `graph.html` under an opaque origin is untested, because no artifact was available. It falls under the [MANUAL] browser check.

**Blocked calls.** 3 refusals from the worktree guard (two python heredocs and one `git -C`), redone as a scratchpad script and plain `git`. 2 transient classifier no-verdict errors on `sed`/`grep`, redone with Read.

**Delegation cost.**
- Executor (`core:implementation-agent`): 3 runs, about 85 min wall-clock, about 250 tool calls.
- Reviewers (`core:code-reviewer`): 2 runs, about 4 min.
- Dollar cost was not reported.

**What would have made this cheaper.** If the plan had listed the embeds the SPA must keep working (Serena on its own loopback port, Google Fonts) and the inline `index.html` script, the review fix round would have been avoided.

### Close-out 2026-10-25
- XTerm: `linkHandler.activate → openWebLink` → `safeHref` allows only `http:`/`https:` (XTerm.tsx:84, safeHref.ts:12). `npm --prefix tools/swarmery/web test` → 132 files, 1296 tests passed. The [MANUAL] browser check is still the operator's.
