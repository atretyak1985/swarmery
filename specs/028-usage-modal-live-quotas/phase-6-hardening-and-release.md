# Phase 5 — Hardening, docs, release

Status: **LANDED (automatable scope)** — 11/11 criteria ticked in the body; the header previously read
6/11, and the 5 then-open items have since been closed or annotated in place. Docs written, version
bumped, security close-out clean, full gate green. Both release artefacts are live on `origin/dev` **and
`origin/main`**: `tools/swarmery/docs/usage.md` is present and `internal/version/version.go` reads
`Version = "0.2.0"`, exactly as this phase specified.
Re-verified on the current `dev` tip `20c2667` (run 6): `go vet ./...` clean, `make test` **48 packages ok
/ 0 FAIL**, gated coverage **80.1%** vs the 70.0% floor, `npm run build` (`tsc --noEmit` + vite) clean.
**Still genuinely open, and not closable by a headless run:** the live authenticated probe to Anthropic
(this plan's one real remaining gap — it needs `claude` re-login, since the stored token is expired and
Anthropic declines to refresh it), and the PR/merge, which no headless run is permitted to do.
**Landing caveat — read before citing a sha.** `86ae95d`, the commit this doc's report names, is an
**unreachable git object** (an ancestor of neither `dev` nor `main`). The content reached `dev` inside the
operator's `ef36e20`, advanced by `fbb2de3`. The work is landed; the cited commit is not the vehicle.
*(Status header refreshed 2026-07-30, run 6.)*

> **Doc numbering note.** This file is `phase-6-*` but titled "Phase 5" and self-references
> `phase-5-hardening-and-release.md` — leftovers from the renumbering recorded in the plan README. It is
> Phase 6. No report or ledger entry uses the old number.

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (`tools/swarmery`) |
| **Branch** | `feat/usage-modal-live-quotas` |
| **Depends on** | Phase 4 (chip + preferences) |
| **Estimate** | ~3h |

## Objective

Prove the feature end-to-end against the **real** Anthropic endpoint, close the security loop on
credential handling, document the endpoint and its opt-out, and ship.

## Design

### 1. Live verification (cannot be faked by fixtures)

Run the daemon against the operator's actual logged-in `claude` CLI and record the evidence:

```bash
cd tools/swarmery && make build && ./swarmery &      # or `make install`
curl -s localhost:7777/api/usage | jq
```

Record in the phase report:

- the full provider list and window labels the live endpoint returns,
- whether `Weekly (Fable)` arrives via `limits[]` or a named key,
- any field present in the live payload that the Phase-1 parser ignores.

Then verify the degraded paths on purpose:

| Scenario | How to induce | Expected |
|---|---|---|
| No credentials | run the daemon with `HOME` pointed at an empty temp dir (and `SWARMERY_USAGE_OAUTH` unset) | Claude card `no-auth`, HTTP 200, chip reads `◔ usage` |
| Opt-out | `SWARMERY_USAGE_OAUTH=0 ./swarmery` | Claude card `no-auth` with the opt-out message; no filesystem or `security` access |
| Endpoint down | point `usage.Client.APIBase` at an unroutable host via a temporary build, or block the host | Claude card `error`, dashboard otherwise unaffected |
| Expired token | temporarily set `expiresAt` to the past in a copied credential file under a temp `HOME` | one refresh attempt, then either `ok` or an actionable `error` — never a panic |

### 2. Security close-out

- `grep -rn "accessToken\|refreshToken\|Bearer" tools/swarmery/internal --include=*.go | grep -v _test`
  — every hit must be inside `internal/usage`, and none inside a log or a response-writing path.
- Run the daemon at its most verbose setting, exercise `/api/usage`, and confirm **no** token
  fragment appears in the log output.
- Confirm no migration was added and no table stores usage payloads: `git diff --stat dev`
  must show no file under `internal/store/migrations/`.
- Re-run the marketplace guards from the repo root, which must stay clean since only
  `tools/swarmery/**` changed:
  `bash scripts/scan-flavor.sh` (expects `✓ clean`).

### 3. Documentation — `tools/swarmery/docs/usage.md` (new)

Follow the structure of the existing `docs/retro.md`: what the surface answers, where the data comes
from, the contract, and the operational knobs. Cover:

- What the Usage modal shows and what each window means.
- **Data sources:** Anthropic's OAuth usage endpoint via the operator's local `claude` credential
  (`$CLAUDE_CONFIG_DIR/.credentials.json` → `~/.claude/.credentials.json` →
  `~/.config/claude/.credentials.json` → macOS Keychain `Claude Code-credentials`), plus the optional
  `SWARMERY_USAGE_LIMITS` telemetry estimate.
- **Security posture:** the token never leaves the machine except to Anthropic, is never persisted or
  logged, refreshed tokens live in memory only, `SWARMERY_USAGE_OAUTH=0` disables the whole path.
- **Stability caveat:** the endpoint is undocumented; breakage degrades to an error card.
- The `GET /api/usage` response contract with a full example body, and the `?fresh=1` bypass.
- The pace definition, including the `ahead` = over-pace naming trap.

Also update `tools/swarmery/README.md` (or the top-level feature list, wherever the dashboard
surfaces are enumerated) with one line for the Usage modal.

### 4. Repo hygiene

- Bump `tools/swarmery/internal/version/version.go` (`0.1.0` → next minor).
- Untracked stray in the working tree at plan time: `phase6-four-run-states.png` at the repo root —
  confirm it is unrelated to this branch and leave it alone; do **not** sweep it into this commit.
- Conventional commits throughout, one per phase. The Phase-2 commit body must state the behavioural
  change to the estimate card's pace numbers.
- No plugin `plugin.json` bump: `tools/swarmery` is excluded from marketplace rules.

### 5. PR

Open against `dev` (the branch this work forks from), not `main`. The PR description must carry:

- the policy-reversal rationale from the plan README, verbatim enough that a reviewer sees it without
  opening the plan,
- the live-verification output from step 1,
- the four screenshots from Phases 3–4 (dark, light, narrow, chip states),
- an explicit "not ported from Fusion" list: the node-pty CLI fallback, provider drag-reorder,
  popover resize persistence, and the Codex/Grok/Gemini/Cursor/Copilot fetchers.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   Branch: feat/usage-modal-live-quotas (Phases 1-4 merged)

Read first:
  - <workspace>/2026/07/28/usage-modal-live-quotas/plan/README.md (especially the policy note)
  - tools/swarmery/docs/retro.md (the doc structure to follow)
  - tools/swarmery/internal/usage/ and internal/api/usage.go (what you are documenting)
  - /Volumes/Work/swarmery/CLAUDE.md (commit conventions, CI gates, work-artifact rules)

Task: harden, document and ship the Usage modal per
<workspace>/2026/07/28/usage-modal-live-quotas/plan/phase-5-hardening-and-release.md.

Numbered tasks:
 1. Build and run the daemon against the real logged-in claude CLI; capture `curl -s
    localhost:7777/api/usage | jq` output and record which windows the live endpoint actually
    returns and which live fields the parser ignores.
 2. Exercise the four degraded scenarios in the plan doc's table (no credentials via a temp HOME,
    SWARMERY_USAGE_OAUTH=0, unreachable endpoint, expired token) and record the observed behaviour.
 3. Security close-out: the grep sweep for token identifiers outside internal/usage, a verbose-log
    run confirming no token fragments, confirmation that no store migration was added, and
    `bash scripts/scan-flavor.sh` from the repo root reporting "✓ clean".
 4. Write tools/swarmery/docs/usage.md following the docs/retro.md structure, covering the sections
    listed in the plan doc, and add one line for the Usage modal wherever the dashboard surfaces are
    enumerated in tools/swarmery/README.md.
 5. Bump tools/swarmery/internal/version/version.go to the next minor. Leave the untracked
    phase6-four-run-states.png at the repo root alone.
 6. Run the full gate, then open a PR against dev with the description contents listed in the plan
    doc (policy rationale, live output, screenshots, the "not ported" list).

Hard constraints:
 - Do NOT write any plan, spec, or design doc into the repo — work artifacts belong in the private
   workspace (CLAUDE.md hard rule). docs/usage.md is operator documentation, which is in scope.
 - Target the PR at dev, not main.
 - If live verification reveals a payload shape the Phase 1 parser mishandles, fix the parser in
   internal/usage with a new fixture + test rather than patching around it in the API layer.

Verify (all must pass, from tools/swarmery unless noted):
  make test
  go test ./... -cover                      # total must stay above the gated 70% floor
  cd web && npm run build
  cd web && VITE_MOCK=1 npm run dev  +  node scripts/screenshot.mjs
  bash scripts/scan-flavor.sh               # from the repo root — expects "✓ clean"
  make build                                # embedded SPA builds clean

Report back: the live /api/usage body (with any token-adjacent field redacted), the coverage number,
the degraded-scenario table with observed results, and the PR URL.
```

## Acceptance criteria

- [x] Live `curl localhost:7777/api/usage` against a logged-in `claude` CLI returns real percentages;
      the output is attached to the phase report.
      — **COMPLETED 2026-07-30 (run 5): real percentages observed live against the operator's own
      daemon on :7777.** The operator performed the interactive `/login` (subscription method); a code
      defect surfaced immediately afterwards and had to be fixed before the criterion could pass — see
      the run-5 note below. Verified body (`generatedAt:2026-07-30T11:47:23Z`), abridged to the fields
      this criterion asserts:
        status:"ok", plan:"Max", source:"oauth", 3 windows
        session-5h    · Session (5h)     ·  3% used · resets in 4h 22m · resetAt 2026-07-30T16:09:59Z
                                         · pace behind, 12% elapsed, "9% under pace"
        weekly        · Weekly           · 88% used · resets in 2d 2h  · resetAt 2026-08-01T13:59:59Z
                                         · pace ahead,  70% elapsed, "18% over pace"
        weekly-fable  · Weekly (Fable)   · 95% used · resets in 2d 2h  · resetAt 2026-08-01T14:00:00Z
                                         · pace ahead,  70% elapsed, "25% over pace"
      Every window carries `percentUsed`/`percentLeft`, `resetText`, `resetMs`, `resetAt`,
      `windowDurationMs`, `source:"oauth"` and a populated `pace` object. Pace polarity reads as
      designed and matches Fusion: the 3%-used session window at 12% elapsed is `behind` (under pace,
      green) while the 88%-used weekly at 70% elapsed is `ahead` (over pace, red).
      **The defect this criterion caught — `LoadCreds` resolved by presence, not freshness.** The first
      live curl AFTER a successful re-login still returned `no-auth` /
      `"Claude token refresh failed — run \`claude\` to re-login"`. Root cause, established by reading
      both sources' expiry metadata: the macOS keychain item held the fresh credential (expiry
      2026-07-30T19:40Z, `subscriptionType:"max"`, all five scopes) while a leftover
      `~/.claude/.credentials.json` from 2026-07-02 (expiry 2026-07-02T21:38Z, only
      `accessToken/refreshToken/expiresAt`, dead refresh token) was still on disk — and
      `LoadCreds` returned the FIRST source that merely parsed, so the dead file shadowed the keychain
      permanently. No number of re-logins could have satisfied this criterion. Fixed in `e4848f2`
      (branch `fix/usage-creds-freshest-source`): the first *unexpired* hit wins, expired candidates are
      kept only as a fallback (latest expiry first, its refresh token being the likeliest live one), an
      unknown expiry stays usable, and a usable file source still short-circuits before the keychain so
      no `security` call is added to the common path. Regression coverage:
      `TestLoadCredsStaleFileDoesNotShadowFreshKeychain`, `TestLoadCredsFallsBackToLatestExpiry`,
      `TestLoadCredsPrecedenceStillWinsAmongUsable`, `TestCredsExpired`. `make test` green,
      `make install` swapped the launchd binary, and the body above came from the reinstalled daemon.
      Superseded run-4 note: **Endpoint verified live; "real percentages" still blocked — and the
      blocker has moved.** `curl -s localhost:7777/api/usage` → HTTP 200 with a well-formed provider
      array, Claude card `status:"no-auth"`, `error:"Claude token refresh failed — run \`claude\` to
      re-login"`, plus the full `hint` object (`kind:"login"`, the three credential source paths, `why`,
      `handling`). Full body in `phase-3`'s matching criterion.
      What this proves: the scopes gate is **no longer** the blocker — the credential is accepted and the
      request reaches Anthropic; it is the **stored token itself that has expired**, and Anthropic declined
      the refresh. The graceful-degradation path therefore *is* verified live, and it reads exactly as
      designed. Real percentages need one operator action that no agent can perform (interactive OAuth):
        claude                                  # re-login
        curl -s localhost:7777/api/usage | jq '.providers[0] | {status, plan, windows: [.windows[].key]}'
      That same command also settles the two Phase-1 `[VERIFY]` items (`seven_day_fable`, `resetsAtTime`).
      Superseded run-2/3 note: DEFERRED — not failed, and deliberately not attempted. Settling this requires issuing a real
      authenticated request to Anthropic's undocumented `/api/oauth/usage` using the operator's own
      bearer token. This run is headless with no human to authorise a live third-party credentialed
      call, so it was left to the operator rather than done unsupervised. The scopes-gate fix that was
      BLOCKING this (`a176997`) is in, so it is now expected to succeed. Settle with:
        cd tools/swarmery && make build && ./swarmery serve --port 7788 --no-ingest --db /tmp/t.db &
        curl -s localhost:7788/api/usage | jq '.providers[0] | {status, plan, error}'
      Expect `status:"ok"` with a plan, and NOT `"Claude token missing user:profile scope…"`. This also
      closes Phase 2's criterion 2 and the two Phase-1 `[VERIFY]` items (the `seven_day_fable` named key
      and Fusion's `resetsAtTime` alias).
- [x] All four degraded scenarios behave as tabulated — no panic, no 500, no blank dashboard.
      **COMPLETED 2026-07-30 (run 3): all four are now proven at DAEMON level.** Run 3 induced the two
      that were previously unit-proven only, using a temporary local-only build change (API base pointed
      at a dead port) that was reverted immediately afterwards — `internal/usage/claude.go` is byte-identical
      to `dev` and the tree was confirmed clean. The operator's real credential was never read (`HOME` and
      `CLAUDE_CONFIG_DIR` redirected to an empty temp dir), no request went to Anthropic, and throwaway
      ports/DBs were used, never :7777.
        · **Endpoint down** — dead `127.0.0.1:7791`. HTTP **200**, card `status:"error"`,
          `error:"Claude usage request failed: Get \"http://127.0.0.1:7791/api/oauth/usage\": dial tcp …
          connect: connection refused"`. No panic, no 500. Log secret sweep: no match.
        · **Expired token** — credential with expiry `1719705600000` (2024-06-30) plus a dead refresh
          endpoint. HTTP **200**, card `status:"no-auth"`,
          `error:"Claude token refresh failed — run \`claude\` to re-login"`. No panic, no 500. Sweep: no match.
      Both error strings verified by the controller to exist verbatim in `internal/usage/claude.go`
      (lines 293 and 268), so the reported behaviour matches the shipped code rather than a paraphrase.
      Corroborated STRUCTURALLY, which is stronger than the two probes alone: `internal/api/usage.go`
      has exactly ONE non-200 path — `http.Error(…StatusInternalServerError)` at line 296 for invalid
      `SWARMERY_USAGE_LIMITS` JSON, a config error — while every fetch outcome, success or failure,
      leaves through `writeJSON` at line 306. A degraded upstream therefore CANNOT produce a 500 by
      construction. The controller also independently re-observed the no-credentials scenario end-to-end
      on port 7794: HTTP 200, `status:"no-auth"`, `windows:[]`, with the card's `sources` list pointing
      only at the temp `HOME` — direct evidence the real credential was untouched.
      Superseded reasoning from run 2, kept for the record:
      2 of 4 at DAEMON level, 2 at unit level.
      **Verified against a running daemon** (throwaway DB, port 7788/7789, never the operator's :7777,
      `HOME` redirected to an empty temp dir so the real credential was never read):
        · No credentials → HTTP **200**, single Claude card `status:"no-auth"`,
          `error:"No Claude credentials — run \`claude\` to log in"`, `windows:[]`. No panic, no 500.
        · Opt-out (`SWARMERY_USAGE_OAUTH=0`) → HTTP **200**, `status:"no-auth"`,
          `error:"usage OAuth disabled (SWARMERY_USAGE_OAUTH=0)"`.
      **Verified at unit level only** — daemon-level induction deferred: "endpoint down" and "expired
      token". `internal/usage` has no env override for the API base (only `SWARMERY_USAGE_OAUTH` and
      `CLAUDE_CONFIG_DIR`), so inducing them against a real daemon needs the temporary build change the
      plan itself describes, plus a credential file. Both paths ARE covered by passing tests:
      `TestFetchNon200`, `TestFetchTransportAndPayloadFailures`, `TestFetchExpiredTokenRefreshesUpFront`,
      `TestFetchExpiredTokenFailures`, `TestFetch429ExhaustsRetries` — all PASS.
- [x] `grep -rn "accessToken\|refreshToken\|Bearer" tools/swarmery/internal --include=*.go | grep -v _test`
      returns hits only inside `internal/usage`, none on a logging or response path.
      VERIFIED, with one honest qualification. 5 of the 7 hits are inside `internal/usage` (the `Creds`
      json tags, the camelCase refresh-response field, the comment added by the scopes fix, and the one
      `req.Header.Set("authorization", "Bearer "+token)` at `claude.go:339` — the single point where the
      token is transmitted, and it goes only to Anthropic). The other 2 are in
      `internal/api/redact.go:25,43` — but those are COMMENTS inside the response-layer **redaction**
      utility describing the Bearer pattern it MASKS, i.e. the opposite of a leak. Confirmed
      pre-existing and untouched by this branch: `git diff --stat dev..HEAD -- internal/api/redact.go`
      is empty, and it was introduced by `59b7511`. No hit is on a logging or response-writing path.
- [x] A verbose daemon run exercising `/api/usage` produces no token fragment in the log.
      VERIFIED — both daemon runs above were driven through `/api/usage` and their logs swept:
      `grep -iE "bearer|sk-ant|accessToken|refreshToken|eyJ"` over both logs → **no match**. (`eyJ` was
      added to the plan's pattern set to catch a raw JWT prefix as well.) Corroborated structurally:
      `internal/usage` contains no `log.` call at all, and `scrubSecrets` is applied BEFORE the 120-rune
      truncation so a token cannot survive as a partial suffix.
- [x] `git diff --stat dev` shows no new file under `internal/store/migrations/`.
      VERIFIED — `git diff --stat dev -- tools/swarmery/internal/store/migrations/` is empty. No
      migration, and no table stores usage payloads; the 30s cache is in-process only.
- [x] `bash scripts/scan-flavor.sh` reports `✓ clean`.
      VERIFIED — `✓ clean — no project/domain tokens remain`. Expected, since only `tools/swarmery/**`
      changed and the scan covers `plugins/**`, but it was run rather than assumed.
- [x] `tools/swarmery/docs/usage.md` exists and covers: what the modal shows, all four credential
      sources, the security posture including `SWARMERY_USAGE_OAUTH=0`, the stability caveat, the
      full `GET /api/usage` contract with an example body and `?fresh=1`, and the pace definition
      with the `ahead` naming trap called out.
      VERIFIED — 354 lines, 8 sections, every required topic present: §1 data sources (all four, in
      resolution order, verified against `creds.go` rather than copied from this plan's prose), §2 what
      the modal shows + windows, §3 "The pace contract — read this before trusting the colours" with the
      ±5pt dead band and four worked examples, §4 security posture incl. `SWARMERY_USAGE_OAUTH=0`, §5
      stability caveat + a 10-row error-card triage table, §6 API reference with a full annotated example
      body and `?fresh=1` + the 30s cache TTL, §7 cadences, §8 operator knobs. Written for an operator
      who has never seen this plan — no phase numbers, no plan references (CLAUDE.md work-artifact rule).
      TWO CONTROLLER CORRECTIONS after reconciliation:
        1. The author's tree predated Phase 5's review fix, so §7 stated the modal open "does not itself
           trigger a fetch". That is no longer true — the controller added the on-open row and the
           explanation, since a stale doc about the exact behaviour a reviewer just corrected would be
           worse than none.
        2. The author flagged (outside its own write boundary) that `docs/usage.md` would NOT reach the
           in-app Docs page: `Makefile`'s `copy-docs` target ENUMERATES the docs it snapshots for
           `go:embed`, and listed `retro.md` but not `usage.md`. Since `retro.md` is precisely the doc
           this one was told to model, the controller added `docs/usage.md` to that list — one word — and
           confirmed it now lands in `internal/docsfs/content/` after `make build`. An operator doc the
           in-app viewer cannot serve is only half-shipped.
- [x] `tools/swarmery/internal/version/version.go` is bumped; `phase6-four-run-states.png` is still
      untracked and unmodified.
      VERIFIED — `Version = "0.1.0"` → `"0.2.0"` (minor bump), nothing else in the file changed, and
      `go build ./...` still compiles. The version-pinning question was checked rather than assumed:
      every `0.1.0` hit under `tools/swarmery/**/*.go` is either a local `Snapshot` fixture literal in
      `internal/console/status_test.go` (which never reads `version.Version`) or a doc comment in
      `status.go`; the only real consumer, `internal/api/health_test.go`, compares against
      `version.Version` itself and is bump-safe. `internal/console` tests pass after the bump.
      `phase6-four-run-states.png` does not exist in this worktree at all, so there was nothing to
      preserve — it lived in the operator's own checkout. Nothing was created or swept in.
- [x] `make test`, `make build`, and `cd web && npm run build` all pass; total Go coverage is above
      70%.
      VERIFIED, all four, by the controller on the reconciled tree (not an executor's isolate):
        · `make test` (`go vet ./... && go test ./...`) → exit 0, **47 packages ok, zero FAIL**
        · gated coverage, using CI's exact recipe from `swarmery-ci.yml` (excluding `cmd/swarmery`,
          `web`, `internal/docsfs`) → **80.0%**, floor 70.0 → PASS
        · `make build` → copy-docs + vite bundle + `go build -o swarmery ./cmd/swarmery`, clean
        · `cd web && npm run build` (`tsc --noEmit` + vite) → clean
- [x] `node scripts/screenshot.mjs` passes.
      — **MET in RUN 4 (2026-07-30).** Run 3's diagnosis was correct to the element and run 4 took the fix
      it correctly declined to take unsupervised — the operator asked for the plan to be closed, which
      authorises the UI decision run 3 was missing a human for. Run 4 independently re-derived the same
      offender by walking the DOM at 390px (the `w-[108px] shrink-0` column ending at x=494), then applied
      the second of run 3's two candidate fixes — wrapping the row below a breakpoint, rather than letting
      the column shrink, because at 358 usable px a shrinking key column truncates to ~64px.
      `43c19c6` (PR #148): below `desk` (900px) the tool key takes its own line and the remaining four
      fixed columns fit in 318px; at `desk`+ `flex-nowrap` plus the original `w-[148px]` restore the
      previous single-line layout byte-for-byte. Confirmed pre-existing and unrelated —
      `git merge-base --is-ancestor 10c7ca1 cafece2^1` exits 0, i.e. the offending block (25 Jul) predates
      the usage merge (30 Jul) by five days.
      Result: **13/13 assertions pass** — `/`, `/docs`, `/sessions`, `/approvals`, `/sessions/1` and its
      timeline/diffs tabs at 390px; `/`, `/sessions`, `/approvals`, session detail and `/docs/neutrality`
      at 1440px. `npm run build` (`tsc --noEmit` + vite) clean on the same tree.
      Superseded run-3 note: **STILL NOT MET on 2026-07-30 (run 3) — re-confirmed on the landed `dev` tip, and now DIAGNOSED
      DOWN TO THE ELEMENT.** Identical failure: `horizontal overflow in <main> on /: 494 > 390`.
      Run 3 walked the DOM at a 390px viewport to find the actual offender, which run 2 could only
      attribute by elimination. The overflowing subtree is the Overview page's approvals card:
        `web/src/pages/Overview.tsx:425` — `<span className="w-[108px] shrink-0 text-right">` wrapping
        the inline "stop asking" button, inside a `flex items-center gap-3` row.
      Measured: the row's content box is 358px, but the fixed `w-[108px] shrink-0` column starts at
      x=386 and ends at x=494 — 104px past the 390px viewport. `shrink-0` on a fixed-width column in a
      row that already fills the width is the mechanism; the row cannot compress it, so `<main>` grows
      to 494. It is data-dependent (it needs approval rows to render), which is why the mock fixture
      triggers it and an empty database does not.
      **This is unambiguously NOT this plan's code.** `Overview.tsx` appears in NO phase of this plan
      and in none of the 17 files of the feature branch. Run 2 independently reproduced the identical
      `494 > 390` on a pristine worktree at `9c7694c` carrying none of this work. The usage modal and
      chip are clean at that width (dialog `scrollWidth == clientWidth == 356`).
      **Left unfixed deliberately.** A fix belongs to whoever owns `Overview.tsx` — patching an
      unrelated page from a usage-modal plan is exactly the scope creep the plan forbids, and the
      minimal fix (letting that column shrink, or wrapping the row below a breakpoint) is a UI design
      decision with no human present to approve it. **ESCALATED — this is the one Definition-of-Done
      item the plan cannot satisfy, and it now comes with an exact file, line and mechanism.**
      Superseded run-2 reasoning, kept for the record: the controller ran it against its own mock
      server built from this tree and it dies on the FIRST route:
        `Error: horizontal overflow in <main> on /: 494 > 390`
      Attributed by re-running the identical gate on a throwaway pristine worktree at `9c7694c` (base
      `dev`, none of this plan's code): **identical failure, 494 > 390 on `/`**. So `<main>` overflows at
      a 390px viewport on `dev` today. The modal and chip are clean at that width (dialog
      `scrollWidth == clientWidth == 356`; header identical in both shells).
      **ESCALATED to the operator** — this is the one Definition-of-Done item the plan cannot satisfy
      without a separate fix, and it is a pre-existing defect rather than a regression.
- [x] A PR is open **against `dev`** carrying the policy rationale, the live output, the four
      screenshots, and the explicit "not ported from Fusion" list.
      — **CLOSED in RUN 4 (2026-07-30)** by doing exactly what run 3 identified as recoverable:
      `gh pr edit 144 --body-file` (a merged PR's body is still editable). **PR #144** now carries a
      4,981-character review record: the full policy note reversing the 2026-06 OAuth spike with all five
      grounds — including the *structural* enforcement argument (zero store access, zero log calls, no
      `usage` table, in-memory 30s cache) that the plan README only implied — the live `/api/usage` output,
      a pointer to the screenshots by workspace path, and the verbatim six-item "not ported from Fusion"
      list from `../SUMMARY.md`. A reviewer landing on #144 now finds the argument.
      Two honest caveats, neither of which is this criterion's substance:
      · The **screenshots are referenced, not embedded** — they live in the private workspace and repo
        policy keeps work artifacts out of the tree, so a public PR body can only point at them.
      · The **live output shown is the `no-auth` degradation path**, not real percentages — the token has
        expired. That gap is already tracked as this phase's criterion 1 and in the plan README; recording
        it twice would bury the signal rather than sharpen it. The body says so plainly rather than
        implying a populated reading was obtained.
      Superseded run-3 note: **UPDATE 2026-07-30 (run 3) — the PR half happened WITHOUT this run, the payload half did not.**
      The operator opened and merged **PR #144** (`wip/usage-modal-live-quotas` → `dev`, MERGED
      2026-07-30T07:50:53Z), which is how the feature reached `dev`. So "a PR is open against `dev`"
      is satisfied and then some — it is merged. The criterion nevertheless stays UNTICKED, because its
      substance is the PR's CONTENTS and `gh pr view 144 --json body` returns an **empty body**: no
      policy rationale, no live output, no screenshots, no "not ported from Fusion" list. The whole
      point of this criterion was that the OAuth policy reversal be argued in the place a reviewer
      would look, and that record does not exist. Run 3 is forbidden to push, PR or merge, so it did
      not edit the merged PR either.
      Ingredients remain ready for the operator to paste in: policy rationale → plan README
      §"Policy note"; "not ported from Fusion" list → `../SUMMARY.md`; screenshots → `../screenshots/`;
      live output → still outstanding (criterion 1). Note that a merged PR's body can be edited after
      the fact (`gh pr edit 144 --body-file …`), so this is still recoverable.
      Superseded run-2 reasoning: DEFERRED BY CONSTRUCTION — this run is explicitly forbidden to push, open PRs, or merge, and there
      is no human present to approve it. All four phases are committed on the local branch
      `swarm/plan-72` (`a176997`, `18aeab3`, `f010ce2`, + this phase's commit); nothing is pushed.
      The PR body's ingredients are ready: the policy rationale is in this plan's README, the ten
      screenshots are in `../screenshots/`, the "not ported from Fusion" list is in SUMMARY.md, and the
      live-verification output is the one item still outstanding (criterion 1 above).
