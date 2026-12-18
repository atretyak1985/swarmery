# Phase 1 — Claude OAuth usage client (`internal/usage`)

Status: **LANDED** — 12/12 criteria ticked. Merged to `origin/dev` **and `origin/main`** as `86ddbda`
(*feat(swarmery): add internal/usage — live Claude subscription quotas*), confirmed with
`git merge-base --is-ancestor`. All 12 files of `internal/usage/` are present on the `dev` tip and the
package sits at 97.7% coverage. The `2966d23` this doc was written against was superseded, never merged.
One later correction to this phase's code landed separately: the `scopes` gate (now `claude.go:215`) is
permissive for an absent/empty scope list — Phase 3's residual, which reached `dev` inside `ef36e20`.
*(Status header refreshed 2026-07-30, run 6 — the previous "Done (committed, not landed)" predated the
operator landing this work.)*

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (Go module `tools/swarmery`) |
| **Branch (actual)** | `swarm/plan-72` — **not** `feat/usage-modal-live-quotas`, which has never existed. Phase 3 renames/pushes the branch. |
| **Commit** | `2966d232af32709f39ca88962221af77c49cbe84` (parent `1b0ae17`) |
| **Depends on** | — |
| **Blocks** | Phase 2 (consumes the package), Phase 3 (lands it) |
| **Estimate** | ~4h (actual: ~4h) — HIGH confidence, measured |

## Objective

Create `tools/swarmery/internal/usage`: a self-contained package that resolves the operator's local
Claude OAuth credential, calls Anthropic's subscription-usage endpoint, and returns a typed provider
snapshot with per-window pace. No HTTP handler, no DB access, no daemon wiring in this phase — the
package must be independently unit-testable against an `httptest` server.

## Design

### New files

```
tools/swarmery/internal/usage/
  types.go        # Provider / Window / Pace + JSON tags (the wire contract)
  pace.go         # CalculatePace, FormatDuration  (pure)
  creds.go        # credential resolution: file paths → macOS keychain
  claude.go       # Client: token refresh + GET /api/oauth/usage + payload parse
  types_test.go / pace_test.go / creds_test.go / claude_test.go
  testdata/
    usage-full.json        # five_hour + seven_day + limits[] (Fable)
    usage-legacy.json      # five_hour + seven_day_opus/seven_day_sonnet
    usage-session-only.json# five_hour with no resets_at (fallback path)
    credentials.json       # fake credential file (obviously fake token)
```

### `types.go` — the wire contract

These structs are serialized verbatim by Phase 2, so the JSON tags are the API contract.

```go
package usage

// Pace compares consumption against elapsed time inside a window, in
// percentage points (Fusion semantics: percentUsed - percentElapsed).
type Pace struct {
	Status         string  `json:"status"` // "ahead" | "on-track" | "behind"
	PercentElapsed float64 `json:"percentElapsed"`
	Message        string  `json:"message"`
}

// Window is one quota window (session, weekly, per-model weekly, or an
// operator-configured telemetry estimate).
type Window struct {
	Key         string  `json:"key"`   // stable id for React keys + hide prefs
	Label       string  `json:"label"` // "Session (5h)", "Weekly", "Weekly (Fable)"
	PercentUsed float64 `json:"percentUsed"`
	PercentLeft float64 `json:"percentLeft"`
	ResetText   string  `json:"resetText,omitempty"`   // "resets in 3h 30m"
	ResetMs     int64   `json:"resetMs,omitempty"`     // ms until reset
	ResetAt     string  `json:"resetAt,omitempty"`     // RFC3339
	WindowMs    int64   `json:"windowDurationMs,omitempty"`
	Pace        *Pace   `json:"pace,omitempty"`
	Source      string  `json:"source"`                // "oauth" | "estimate"
	Used        int64   `json:"used,omitempty"`        // estimate provider only
	Limit       int64   `json:"limit,omitempty"`       // estimate provider only
}

// Provider is one card in the Usage modal.
type Provider struct {
	Name    string   `json:"name"`   // "Claude"
	Status  string   `json:"status"` // "ok" | "error" | "no-auth"
	Error   string   `json:"error,omitempty"`
	Plan    string   `json:"plan,omitempty"` // "Max" | "Pro" | "Team"
	Source  string   `json:"source"`         // "oauth" | "estimate"
	Windows []Window `json:"windows"`
}
```

### `pace.go` — ported from `Fusion/packages/dashboard/src/usage.ts:116`

```go
const paceThresholdPoints = 5.0

// CalculatePace returns nil when the window lacks timing data or has already reset.
func CalculatePace(percentUsed float64, resetMs, windowMs int64) *Pace {
	if resetMs <= 0 || windowMs <= 0 {
		return nil
	}
	used := math.Min(100, math.Max(0, percentUsed))
	elapsed := 100 - (float64(resetMs)/float64(windowMs))*100
	delta := used - elapsed
	p := &Pace{PercentElapsed: math.Round(elapsed)}
	switch {
	case delta > paceThresholdPoints:
		p.Status, p.Message = "ahead", fmt.Sprintf("%d%% over pace", int(math.Round(math.Abs(delta))))
	case delta < -paceThresholdPoints:
		p.Status, p.Message = "behind", fmt.Sprintf("%d%% under pace", int(math.Round(math.Abs(delta))))
	default:
		p.Status, p.Message = "on-track", "On pace with time elapsed"
	}
	return p
}
```

`FormatDuration(d time.Duration) string` mirrors `usage.ts:183`: `"now"` → `"45s"` → `"12m 30s"` →
`"3h 30m"` → `"5d 6h"`. Only the two most significant units, and the smaller unit is dropped when
zero.

> **Naming note:** `ahead` means *burning faster than linear* (Fusion's label, rendered red/warning);
> `behind` means *under pace* (rendered positive/green). Keep Fusion's vocabulary so the strings the
> operator sees match the reference exactly, and comment it — the words read backwards at first pass.

### `creds.go` — credential resolution

```go
type Creds struct {
	AccessToken      string
	RefreshToken     string
	ExpiresAt        int64    // unix millis; 0 = unknown
	Scopes           []string
	SubscriptionType string
	RateLimitTier    string
}
```

Resolution order (first hit wins), all failures silent:

1. `$CLAUDE_CONFIG_DIR/.credentials.json` when `CLAUDE_CONFIG_DIR` is set.
2. `~/.claude/.credentials.json`
3. `~/.config/claude/.credentials.json`
4. macOS only: `exec.CommandContext(ctx, "security", "find-generic-password", "-s", "Claude Code-credentials", "-w")`
   with a 5-second timeout. Guard with `runtime.GOOS == "darwin"`.

The JSON in every source is `{"claudeAiOauth": {...}}`; accept a bare object at the root too
(Fusion's `creds?.claudeAiOauth || creds`, `usage.ts:974`). Field names are camelCase
(`accessToken`, `refreshToken`, `expiresAt`, `scopes`, `subscriptionType`).

`LoadCreds(ctx)` returns `(*Creds, error)`; a missing credential is `(nil, ErrNoCreds)` — a sentinel,
not a failure. Honour the opt-out: when `SWARMERY_USAGE_OAUTH=0`, return `ErrDisabled` without
touching the filesystem or keychain.

**Hard constraint:** nothing in this package may `log` a `Creds` value or any field of it. Add a
`String()` method on `Creds` returning `"usage.Creds{redacted}"` so an accidental `%v` is safe.

### `claude.go` — the fetcher

```go
type Client struct {
	HTTP     *http.Client         // default: 15s timeout
	Now      func() time.Time     // test seam
	APIBase  string               // default "https://api.anthropic.com"
	AuthBase string               // default "https://platform.claude.com"
	LoadCreds func(context.Context) (*Creds, error) // test seam

	mu             sync.Mutex
	refreshedToken string // in-memory only, daemon lifetime
}

func (c *Client) Fetch(ctx context.Context) Provider
```

`Fetch` never returns an error — it returns a `Provider` whose `Status` carries the outcome, so one
broken provider can never break the endpoint.

Constants, copied from Fusion (`usage.ts:349-369`) with the exact values:

```go
const (
	oauthUsagePath   = "/api/oauth/usage"
	tokenPath        = "/v1/oauth/token"
	oauthClientID    = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
	anthropicBeta    = "oauth-2025-04-20" // without this header the endpoint 401s
	userAgent        = "swarmery-dashboard"
	maxRetries       = 3
	initialRetryWait = time.Second
)
```

Flow:

1. `LoadCreds`. `ErrDisabled` → `Provider{Status:"no-auth", Error:"usage OAuth disabled (SWARMERY_USAGE_OAUTH=0)"}`.
   `ErrNoCreds` → `Provider{Status:"no-auth", Error:"No Claude credentials — run `claude` to log in"}`.
2. Scope check: `scopes` must contain `user:profile`, else `no-auth` with
   `"Claude token missing user:profile scope — re-run `claude` login"`.
3. Plan inference from `subscriptionType` (title-cased) or `rateLimitTier`
   (`max`→`Max`, `pro`→`Pro`, `team`→`Team`) — `usage.ts:988`.
4. Token selection: the in-memory refreshed token if present, else the stored one. Treat a token
   expiring within 60 s as expired and refresh first.
5. `GET {APIBase}/api/oauth/usage` with
   `authorization: Bearer …`, `anthropic-beta: oauth-2025-04-20`, `user-agent: swarmery-dashboard`.
   - `401/403`: refresh once (if a refresh token exists and the current token is not already the
     refreshed one), then retry. Otherwise → `error` with
     `"Claude auth rejected — run `claude` to re-login"`.
   - `429`: retry up to 3 attempts, honouring `Retry-After` (seconds) or exponential backoff from 1 s.
   - other non-200 → `error` with `HTTP <status>: <scrubbed 120-char body snippet>`.
6. Parse (below), attach pace to every window that has both `ResetMs` and `WindowMs`, return
   `Status:"ok"`.

Refresh: `POST {AuthBase}/v1/oauth/token`, `content-type: application/json`, body
`{"grant_type":"refresh_token","refresh_token":…,"client_id":oauthClientID,"scope":"<space-joined scopes>"}`.
A 200 with `access_token` caches it under `c.mu`; anything else returns "no new token" and the caller
degrades. **Never write the result back to disk or keychain.**

### Payload parsing

Decode into `map[string]json.RawMessage` and walk tolerantly (Anthropic ships several shapes; see
`usage.ts:1110-1192`).

Named windows, in this order:

| Key (+ fallbacks) | Label | Window |
|---|---|---|
| `five_hour`, `session` | `Session (5h)` | 5 h |
| `seven_day` | `Weekly` | 7 d |
| `seven_day_sonnet` | `Weekly (Sonnet)` | 7 d |
| `seven_day_opus` | `Weekly (Opus)` | 7 d |

Per window: percentage from the first present of `utilization`, `percent_used`, `percentUsed`,
`used_percent`, `usage_percent`. Reset instant from the first present of `resets_at`, `reset_at`,
`resetAt`, `resetsAt`, `reset_time` — accepted as RFC3339, as unix seconds, or as unix millis (guard:
values below `1e12` are seconds). Clamp percentages to `[0,100]`; `PercentLeft = 100 - PercentUsed`.

**Session fallback** (`usage.ts:1126`): when the 5-hour window has no usable reset instant, set
`ResetMs = 5h`, `ResetAt = now+5h`, `ResetText = "resets in 5h"`, so the row still renders a pace
marker. Do **not** apply this fallback to weekly windows.

**Generic `limits[]` walk** — this is where `Weekly (Fable)` in the reference screenshot comes from.
For each element with `scope.model.display_name` set, a finite `percent`, and
`group == "weekly" || strings.HasPrefix(kind, "weekly")`, emit `Weekly (<display_name>)` with a 7-day
window. Skip any label already emitted by the named-key pass (dedupe by label).

`Key` is a slug of the label (`session-5h`, `weekly`, `weekly-fable`) — stable across refreshes so the
UI's hide-preferences survive.

## Agent prompt (copy-paste)

> **Historical.** This phase is complete; the prompt below is kept as the record of what was
> dispatched. It ran headless and landed on `swarm/plan-72`, not on the branch it names.

```
Repo: /Volumes/Work/swarmery   Branch: feat/usage-modal-live-quotas (create from dev)
Working dir for all Go commands: /Volumes/Work/swarmery/tools/swarmery

Read first:
  - /Volumes/Work/swarmery/CLAUDE.md (the tools/swarmery exception + hard rules)
  - /Volumes/Work/Fusion/packages/dashboard/src/usage.ts lines 34-200, 320-436, 901-1199
    (this is the reference implementation you are porting to Go)
  - tools/swarmery/internal/api/usage.go (the estimate-only implementation being superseded)
  - tools/swarmery/internal/cost/ (package layout + test conventions to match)

Task: create the package tools/swarmery/internal/usage with files types.go, pace.go, creds.go,
claude.go and their tests, exactly as specified in
<workspace>/2026/07/28/usage-modal-live-quotas/plan/phase-1-claude-oauth-usage-client.md.

Numbered tasks:
 1. types.go — Provider/Window/Pace structs with the JSON tags given in the plan doc.
 2. pace.go — CalculatePace (percentage-point delta, ±5pt threshold) and FormatDuration.
 3. creds.go — Creds struct with a redacting String(); LoadCreds(ctx) walking
    $CLAUDE_CONFIG_DIR/.credentials.json, ~/.claude/.credentials.json,
    ~/.config/claude/.credentials.json, then (darwin only, 5s timeout)
    `security find-generic-password -s "Claude Code-credentials" -w`.
    Sentinels ErrNoCreds and ErrDisabled (SWARMERY_USAGE_OAUTH=0).
 4. claude.go — Client with HTTP/Now/APIBase/AuthBase/LoadCreds test seams and an in-memory
    refreshed-token cache. Fetch(ctx) Provider: never returns an error, encodes every outcome in
    Status ("ok"|"error"|"no-auth"). 429 retry with Retry-After + exponential backoff, one refresh
    attempt on 401/403, tolerant payload parsing including the generic limits[] walk.
 5. testdata fixtures: usage-full.json (five_hour + seven_day + limits[] with a Fable weekly),
    usage-legacy.json (seven_day_opus/seven_day_sonnet), usage-session-only.json (five_hour with no
    resets_at), credentials.json (obviously-fake token string).
 6. Tests using httptest.Server + a fixed Now: happy path window set and ordering; the limits[]
    Fable window; label dedupe; the session no-resets_at fallback; 429-then-200 retry; 401 →
    refresh → 200; 401 with no refresh token → status "error"; missing creds → "no-auth";
    SWARMERY_USAGE_OAUTH=0 → "no-auth"; missing user:profile scope → "no-auth"; plan inference from
    subscriptionType and from rateLimitTier; CalculatePace table test across ahead/on-track/behind
    and the reset/zero-window guards; FormatDuration table test.

Hard constraints:
 - Never log, persist, or return a token. Creds.String() must redact. Body snippets in error strings
   are truncated to 120 chars and must have any "Bearer <...>" substring scrubbed.
 - No network access in tests — everything goes through httptest and the LoadCreds seam.
 - Nothing outside tools/swarmery/internal/usage/ changes in this phase. Do not touch
   internal/api/usage.go yet.
 - Package doc comment must record the policy reversal described in the plan README
   ("Policy note — supersedes the 2026-06 OAuth spike"), including the SWARMERY_USAGE_OAUTH=0 opt-out
   and the reason the node-pty fallback is not ported.

Verify (all must pass, from tools/swarmery):
  go vet ./internal/usage/...
  go test ./internal/usage/... -cover      # expect >= 85% for this package
  make test

Report back: the coverage percentage for internal/usage, the list of window labels produced from
usage-full.json, and any Anthropic payload shape you had to guess rather than copy from Fusion.
```

## Acceptance criteria

- [x] `tools/swarmery/internal/usage` exists with `types.go`, `pace.go`, `creds.go`, `claude.go` and
      per-file tests; nothing outside the package is modified.
- [x] `go test ./internal/usage/... -cover` reports **≥ 85%** and `make test` passes.
      *(actual: 98.1%; `make test` all packages ok)*
- [x] `CalculatePace` matches Fusion: ~~28% used at 22% elapsed → `on-track`~~ **[CORRECTED — see below]**;
      19% used at 25% elapsed → `behind` / `"6% under pace"`; 60% used at 20% elapsed → `ahead` /
      `"40% over pace"`; a window with `resetMs <= 0` or `windowMs <= 0` → `nil`.

      > **Criterion defect corrected during execution (2026-07-29).** As originally written this
      > criterion was internally self-contradictory: it demanded `on-track` for a **+6**-point delta
      > (28@22) *and* `behind` for a **−6**-point delta (19@25). Under the ±5-point threshold this
      > phase's own §Design code block mandates — a verbatim port of Fusion's `calculatePace` —
      > **no symmetric threshold can satisfy both clauses**. The §Design code block was ruled
      > authoritative (there was no design freedom to exercise, only an arithmetic typo in the prose).
      > Correct expectation: **28% used at 22% elapsed → `ahead` / `"6% over pace"`**. The other three
      > clauses pass exactly as written; all four were verified independently by the controller and by
      > a fresh reviewer, and `TestCalculatePaceFusionParity` replays Fusion's own test vectors.
- [x] `FormatDuration` produces `now`, `45s`, `12m 30s`, `3h 30m`, `5d 6h` for the corresponding inputs.
- [x] Parsing `testdata/usage-full.json` yields, in order: `Session (5h)`, `Weekly`, `Weekly (Fable)`,
      each with a non-nil `Pace` and a populated `ResetAt`.
- [x] A `limits[]` entry whose label duplicates a named-key window is skipped (no double row).
- [x] `usage-session-only.json` yields a `Session (5h)` row with `ResetText == "resets in 5h"` and a
      non-nil `Pace`.
- [x] A 429 response followed by a 200 succeeds within `maxRetries`; the test asserts the request count.
- [x] A 401 followed by a successful refresh and a 200 yields `Status == "ok"`; the refreshed token is
      reused on the next `Fetch` without a second refresh call.
- [x] With `SWARMERY_USAGE_OAUTH=0` set, `LoadCreds` performs **no** filesystem or `security` call
      (assert via a temp `HOME` containing a credential file that must not be read) and `Fetch`
      returns `Status == "no-auth"`.
- [x] `fmt.Sprintf("%v", creds)` contains neither the access token nor the refresh token.
- [x] The package doc comment carries the policy-reversal rationale and the opt-out env var.

### Carried forward — the two Minor review findings (both → Phase 6 `[VERIFY]`)

The Phase-1 review returned 0 Critical, 0 Important, **2 Minor**. Both are payload-shape gaps that
only a live Anthropic response can settle, so both are named explicitly in
`phase-6-hardening-and-release.md` §1 rather than carried as "deferred items":

- **M1 — `seven_day_fable` is not parsed as a named key.** Fusion still tries it
  (`usage.ts:1158`, with fallbacks `seven_day_claude_fable` / `fable` / `seven_day_fable_5`), but its
  own FNXC note records a live probe disproving the key, so this port takes Fable from the generic
  `limits[]` walk instead. **If Anthropic ever ships `seven_day_fable` as a named key, this client
  silently misses that window.** `[VERIFY]` against a live payload in Phase 6.
  — **SETTLED 2026-07-30 (run 5): the risk is not realised on today's payload.** Live against the
  operator's logged-in credential the response carries a populated `weekly-fable` window
  (`Weekly (Fable)`, 95% used, reset instant and pace present) sourced through exactly the generic
  `limits[]` walk this port relies on. Nothing is being missed: the Fable window arrives. What remains
  true is the conditional half of the finding — IF Anthropic later promotes it to a named key the
  generic walk is what keeps working, so the named-key gap costs nothing today. Evidence is
  BEHAVIOURAL, not a raw key inventory: the daemon deliberately exposes no raw upstream body (there is
  no `?raw=`/debug passthrough in `internal/api/usage.go`), so "which key name arrived" is not
  observable without an unsupervised credentialed probe. The observable contract — the window is
  present and populated — is what the finding was about, and it holds.
- **M2 — Fusion's `resetsAtTime` reset-key alias is not accepted.** The §Design table above specifies
  `resets_at / reset_at / resetAt / resetsAt / reset_time`; Fusion's list additionally carries
  `resetsAtTime`. Harmless if never emitted; a window would silently lose its reset instant (and
  therefore its pace marker) if it is. `[VERIFY]` against a live payload in Phase 6.
  — **SETTLED 2026-07-30 (run 5): no window lost its reset instant, so the alias is not emitted for
  any window we receive.** All three live windows carry a parsed `resetAt` (`2026-07-30T16:09:59Z`,
  `2026-08-01T13:59:59Z`, `2026-08-01T14:00:00Z`) together with `resetMs`, `resetText` and a populated
  `pace` object. Since a `resetsAtTime`-only window would have surfaced as a missing reset instant and
  a missing pace marker, the absence of that symptom across every window is the direct evidence. Same
  caveat as M1: this is the observable consequence, not a key inventory of the raw body.

### Defect found downstream, fixed in Phase 3

`claude.go:150` gates on `hasScope(creds.Scopes, "user:profile")`, which rejects a credential whose
`scopes` key is **absent** — not merely one that lacks the scope. The `~/.claude/.credentials.json`
written on this machine has no `scopes` key at all, so a genuinely logged-in operator gets
`no-auth: "Claude token missing user:profile scope"` and never a live reading. Discovered during
Phase 2 live verification; it is the single thing standing between the shipped endpoint and
Definition-of-Done item 2. Fixed in `phase-3-consolidate-and-land.md` task 3, not here, because it
lands with the review of the same commit.

## Completion Report

**Shipped.** `tools/swarmery/internal/usage` — 12 files, 2 660 lines (1 979 Go, 91 JSON fixtures),
standard library only, no new module dependency: `types.go` (wire contract), `pace.go`
(`CalculatePace`, `FormatDuration`), `creds.go` (resolution order + redacting `String()` + keychain
reader), `claude.go` (`Client.Fetch`, token refresh, 429/401 policy, tolerant parsing, error
scrubbing), a test file per source file, and four `testdata` fixtures.

**Commit.** `2966d232af32709f39ca88962221af77c49cbe84` — *feat(swarmery): add internal/usage — live
Claude OAuth subscription quotas*, on `swarm/plan-72`, parent `1b0ae17`. **Not pushed, not merged.**

**Verification** (from `<isolate>/tools/swarmery`): `gofmt -l ./internal/usage/` clean; `go vet
./internal/usage/...` clean; `go test ./internal/usage/... -cover` = **98.1%** against an ≥85% target
(46 top-level tests, 134 with subtests); `make test` green across 47 packages. Re-run independently by
the reviewer with `-race -count=1`. Four uncovered statements, all provably defensive.

**Review.** Fresh reviewer, two verdicts, both APPROVED (spec + quality). 0 Critical, 0 Important,
2 Minor — see "Carried forward" above. The reviewer independently re-derived the criterion-3
arithmetic and concurred with the controller ruling.

**Deviations.** (1) Acceptance criterion 3's `28@22 → on-track` clause was a self-contradictory typo;
the §Design algorithm was implemented and the criterion annotated in place — see the annotation on
criterion 3. (2) Root payload decodes as `map[string]json.RawMessage`, per-window as `map[string]any`
— same tolerance, less ceremony. (3) Added an unexported `sleep` seam on `Client` so 429 backoff is
asserted at zero wall-clock cost. (4) Added exported `Status*`/`Source*`/`Pace*` constants (Phase 2
consumes `SourceEstimate`). (5) Added `securityBin` + `keychainCreds` test seams and a package
`TestMain` that redirects `HOME` — a **safety** requirement, without which `go test` on a macOS box
would hit the operator's real login keychain. (6) `readKeychainCreds` carries no `runtime.GOOS` guard
internally (the guard is in `LoadCreds`) so it stays testable on Linux CI. (7) The 401/429 error
strings are swarmery's own, because Fusion's fall through to the out-of-scope node-pty scrape.

**Execution note.** The headless isolate was provisioned at `c95ab77`, one commit behind the briefed
base `1b0ae17` (delta: docs only). The controller reconciled by copying the package onto the plan
worktree and re-verifying there before committing. This mismatch is the first symptom of the
isolation defect that later halted Phase 2 — see the plan README's risk table.
