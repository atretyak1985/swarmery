# Security audit 2026-10-22 — remediation plan

**Started:** 2026-10-22 · **Status:** archived

## In plain words

On 2026-10-22 an audit of the whole repository found seven serious holes and about twenty smaller ones. In the worst of them, a file committed to a repository you clone could give a stranger a shell on your machine through the dashboard. In others, a background agent could reach far beyond its sandbox, a fake local server could approve every action an agent asks permission for, and passwords and tokens were saved in plain text in a database other users on the machine can read. This plan closes every serious hole and most of the smaller ones in twelve small, separately shippable steps. The fixes that touch the least go first. Each serious hole gets a test that reproduces it before the fix and passes after it. One step only measures how the agent tool behaves under each permission setting before the agents' defaults are changed. The last step is a fresh audit of everything that shipped. The main risk is breakage: stricter defaults and the new sign-in for local tools can stop flows that work today, so every step that changes behaviour updates all the tools that rely on the old behaviour at the same time.

## Objective

Fix all 7 P1, 11 Medium and 8 Low findings of `../security-audit.md` (audit of `main @ 8967f57c`), plus the daemon/SPA hardening items that ride along cheaply. Every P1 gets a regression test that fails before the fix and passes after it. Supply-chain and CI hardening items are deferred (see "Deferred").

## Decisions (operator may flip before execution)

| # | Decision (default adopted) | Alternative |
|---|---|---|
| D1 | P1-2: run a **spike** first (`phase-8`), measuring permission mode × spawn site with the core plugin's `templates/spike-matrix.md`. Then the spawns that run **bypassPermissions** today but need no file writes outside their own output (verify + phase review + plan review in `internal/verify`, `internal/phaserun/review.go`/`plan_review.go`, and planning in `internal/planning`, which runs with `Cwd` = the **primary checkout**) move to the least-privilege mode the spike proves workable headless (e.g. `dontAsk`/`default` + explicit `--allowedTools`). Worktree executors (`dispatch`, `phaserun`, `planrun`) keep bypassPermissions. VCS-token scrubbing (`internal/runcore/scrub.go`) is **on by default**, with an opt-out env. Planning never gets unrestricted Bash in the primary checkout. | Keep bypass everywhere and only scrub tokens; or make executors opt-in per project. |
| D2 | M-2: a mutating request **without an Origin** must carry link auth (D5). The daemon refuses a non-loopback `--bind` unless a link token exists. Every Origin-less client in the repo is updated in the same PR (`phase-11`). | Keep localhost trust and only refuse a non-loopback `--bind`. |
| D3 | P1-1: CSP `sandbox allow-scripts` + `nosniff` on jailed artifact responses, `sandbox="allow-scripts"` iframes, Architecture.tsx talks to the map **only via postMessage**, and symlinks escaping the artifact dir are refused. No separate port. | Serve artifacts from a second loopback port that no trust list contains. |
| D4 | M-1 serena: fence non-GET and upgrade requests with `requireLocalOrigin`. The CSP sandbox goes on the serena proxy **only if** a confirm-first check shows the serena dashboard still works sandboxed. Otherwise the serena iframe stays same-origin and the residual risk is recorded. | Move serena behind a separate origin (larger change). |
| D5 | P1-7 link authentication = **HMAC-signed requests and responses** (`Authorization: Swarmery-HMAC ts=…,nonce=…,sig=…` over method, path, timestamp, nonce and body hash; a response signature over nonce, status and body hash). The raw token never goes on the wire, so a squatter on `:7777` learns nothing it can replay or forge. A Unix socket is rejected: mods reach the daemon only through `$.http.fetch`. During the transition the daemon accepts both the bearer token and the signature, but every in-repo client signs. | Unix socket for Go/Swift clients and bearer for the mod (leaves the mod, the actual target, open). |
| D6 | P1-5: the ingest redactor reuses the 11 rule classes of `internal/api/redact.go` (moved into a shared `internal/redact` package). For Write/Edit/MultiEdit content and file-change diffs, only the literal token shapes run (classes 1–8 and 11). The contextual rules (`bearer`, `generic_key_value`) would mangle ordinary source code there (an assignment to a variable named token). Everything else gets all 11 classes. | All 11 classes everywhere, accepting mangled diffs. |
| D7 | Phase 11 review C1 (a forged own-`Origin` header passes the origin fence with no credential): when the daemon listens on a **non-loopback** address, every gated request — whatever its `Origin` — must carry link auth. Loopback keeps the browser-Origin trust model. (Operator decision 2026-10-22.) | A browser credential (HttpOnly SameSite=Strict cookie or CSRF token) that also closes the loopback other-user case. |
| D8 | Re-audit H1 (phase 14): a browser write or WebSocket upgrade on loopback must carry a **dashboard session token** in `X-Swarmery-Session` (WS: a `Sec-WebSocket-Protocol` entry). The token is held in origin-scoped `localStorage`, not a cookie, because cookies on `localhost` ignore the port. The SPA gets it by posting a link-token-signed unlock ticket from the URL fragment (`swarmery open`, the notch). The token is stateless (HMAC over the link token), lasts 30 days, survives restarts and is revoked by rotating the link token. (Orchestrator decision 2026-10-23, refining the re-audit's per-start-cookie sketch; operator may flip.) | HttpOnly SameSite=Strict cookie holding a per-start secret. |

## Corrections to the audit (found while reading the code)

1. **P1-2 spawn list is wrong in both directions.** extract, retroanalysis, lessons, trajjudge, triage, decide, plainsum, replyextract, handoff and improve pass **no** `--permission-mode` (default mode: headless auto-deny), so they are not on bypass. The sites that **are** on `claudeflags.Mode` → bypass are verify (incl. reviewer), planning, routines (`internal/routines/runner.go:109`), provision (`internal/provision/service.go:168`), and the composer resume (`internal/api/resume.go:65`), plus dispatch, phaserun and planrun. The spike covers all eight.
2. **P1-1 misses a third `contentDocument` use:** `syncMapTheme` (`web/src/pages/Architecture.tsx:212`) injects theme vars and the embed CSS. The map template's listener (`plugins/architecture-pack/skills/architecture-map/templates/map.html.tpl:490`) handles only `swarmery:highlight`. The fix therefore needs new `swarmery:theme`/`swarmery:expanded` messages in the template (architecture-pack bump). Maps already on disk lose dashboard theming until they are rebuilt.
3. **The P1-7 fix as written is insufficient.** "HMAC in the response with the shared token" does not help while the client sends that token as a bearer to whoever listens (`plugins/swarmery-link/hooks/lib/client.ts` `linkRequest`). The squatter then has the key. Hence D5.
4. **P1-7 `matchProd` does not exist in swarmery-link.** It lives in `plugins/guard-pack/hooks/prodguard.ts:52`, and `prod.json` is in guard-pack. swarmery-link needs its own vendored copy of the patterns plus a parity test.
5. **M-10 is confirmed live:** while planning, guard-pack refused a read-only `grep` because its arguments contained a production-deploy-shaped word.
6. **M-5 has one more writer** than listed: `/tmp/claude-hook-payload-debug.jsonl` (`subagent-start.sh:29`, `subagent-stop.sh:47`).
7. **`session-start.sh:208`** is really `:120` (`prev_session`) at this commit. The line numbers drift, but the finding stands.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Artifact embed isolation + SPA headers | `phase-1-artifact-embed-isolation.md` | — |
| 2 | Worktree symlink confinement | `phase-2-worktree-symlink-confinement.md` | — |
| 3 | Core hooks: injection fixes | `phase-3-core-hooks-injection.md` | — |
| 4 | Core hooks: path confinement + fail-closed guard | `phase-4-core-hooks-confinement.md` | 3 |
| 5 | Ingest redaction + DB file permissions | `phase-5-ingest-redaction-perms.md` | — |
| 6 | Signed link auth + client-side prod-deploy match | `phase-6-link-signed-auth.md` | — |
| 7 | guard-pack fence roots + pattern widening | `phase-7-guard-pack-fence.md` | — |
| 8 | Headless permission spike | `phase-8-headless-permission-spike.md` | — |
| 9 | Headless permission defaults | `phase-9-headless-permission-defaults.md` | 8 |
| 10 | Daemon API hardening | `phase-10-daemon-api-hardening.md` | 1 |
| 11 | Origin-less requests need link auth | `phase-11-originless-auth.md` | 6, 10 |
| 12 | Re-audit quality gate | `phase-12-reaudit-gate.md` | 1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 14, 15, 16 |
| 13 | Redact secrets in stored approval requests | `phase-13-approvals-redaction.md` | 5 |
| 14 | Dashboard session credential (re-audit H1) | `phase-14-dashboard-session.md` | 11 |
| 15 | Exposed listener: no bearer, no open reads (M1, M2) | `phase-15-exposed-listener-auth.md` | 14 |
| 16 | Redaction coverage, executor deny gaps, dompurify (M3, M4, M5) | `phase-16-redaction-deny-dompurify.md` | — |

Phases 1, 2, 3, 5, 6, 7 and 8 run in parallel. The critical path is **6 → 11 → 12** (or 1 → 10 → 11 → 12). Phase 9 waits on the spike's evidence.

**Re-audit follow-up (added 2026-10-23, operator-approved).** Phase 12's first re-audit failed on H1 (a forged Origin on loopback) and listed M1–M5 plus a critical dompurify advisory. Phases 14–16 close them. 14 and 15 are stacked on phase 11's branch (they edit the same `origin.go`/`routes.go`); 16 branches from main and runs in parallel. The new critical path is **11 → 14 → 15 → 12**.

## Cross-cutting rules for every phase

- **Public repo, responsible disclosure:** PR titles and descriptions describe the fix and the class of issue, never a step-by-step exploit path. They do not link the audit file. `SECURITY-AUDIT-2026-10-22.md` (untracked in the repo root) stays uncommitted until every P1 is merged (`phase-12`, `[MANUAL]`).
- **Semver:** every plugin change bumps that plugin's `plugin.json` to the next version above what is on `main` **at landing** (phases 3 and 4 both bump core; whichever lands second rebases and takes the next number). `.claude-plugin/marketplace.json` `metadata.version` tracks core.
- **Migrations** are named `NNNN_<name>.sql`, with NNNN allocated at landing (next above `main`'s highest; 0119 at plan time).
- **Web formatter is biome.** Never run `npx prettier` in `tools/swarmery/web` (it breaks the glossary drift test).
- `internal/api` tests may need `-timeout 30m` under load. Four tests are known to be load-flaky; re-run a lone failure by itself before treating it as real.
- `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh` stays `✓ clean`.
- Commands are written against `/Volumes/Work/swarmery`. An executor in a daemon worktree substitutes its own checkout root.

## Risks

1. **Behaviour breakage from stricter defaults** (phases 9, 11). A verifier that can no longer run tests, or a notch that can no longer resolve approvals, reads as a regression. Mitigation: the spike measures before the change; phase 11 lists every client by grep and has a live check.
2. **Rescrub of the 1.9 GB live DB wedging the daemon** (phase 5). Mitigation: the rescrub is not a SQL migration. It is a batched, resumable background worker (cursor persisted, small transactions, sleeps between batches), never run inside `store.Open`, so `swarmery backup` (which opens and migrates the source DB) never triggers it.
3. **Over-redaction corrupting stored code/diffs** (phase 5). Mitigation: D6 plus golden tests on Edit/Write payloads.
4. **Mod runtime lacks `crypto.subtle` or response headers** (phase 6). Mitigation: a confirm-first probe. The fallback is a vendored pure-TS HMAC-SHA256 tested against RFC 4231 vectors, with the signature in the body envelope.
5. **Parallel sessions in the shared checkout.** Executors run isolated (`isolation: worktree`) and stage explicit paths only.

## Deferred (with reason)

- Approvals write path (`internal/approvals` stores raw hook input): split out of phase 5 into `phase-13` by operator decision (2026-10-22). Not a dependency of phase 12's gate.

- L-2 mermaid `innerHTML`: already mitigated (`securityLevel: 'strict'` + DOMPurify). Phase 1's SPA CSP adds defence in depth. No code change.
- CI/supply-chain hardening (gitleaks image digest, `.gitleaks.toml` file allowlists, unsigned releases/provenance, `curl | bash` on the landing page, the `install.sh` quarantine strip, the notch release cache `restore-keys`, `check-latest: true`, replacing `robfig/cron/v3`): not exploit paths on the audited surface, and each needs its own release-process decision. Recorded as follow-ups in `plan/SUMMARY.md` by phase 12.
- "Not covered by the audit" areas (approvals internals, console, SSRF in landpoll/repoprovider, …): phase 12's re-audit scopes them as a separate pass.

## Definition of Done

- Every SC in `spec.md` is ticked. Phases 1–11 are merged into main, each with its regression tests green in CI.
- `make -C /Volumes/Work/swarmery/tools/swarmery test`, `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test`, `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh`, and every `scripts/tests/*.test.sh` touched pass on main after the last merge.
- An independent `core:security-auditor` re-audit of the merged diff returns no open P1. `../security-audit.md` carries a status per finding (fixed / deferred + reason).
- `plan/SUMMARY.md` is written. The audit report is committed to the repo only after every P1 is merged (operator).
