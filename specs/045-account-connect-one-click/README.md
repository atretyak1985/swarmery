# Account connect that actually connects — implementation plan

**Started:** 2026-08-12 · **Status:** archived

**Task id:** `2026-08-12-account-connect-one-click`
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Spec:** [`spec.md`](spec.md) — SC-1 … SC-10
**Planner:** implementation-planner scope (5 phases, Go + React + store migration + a
measurement spike)

---

## Objective

Make *Connect* on a Claude account mean one thing that is true: the account's quota is
readable **and** the `claude` CLI runs under it. Prove it with an authoritative probe,
fall back to an interactive login when the cheap path fails, persist the verdict, and put
a permanent, non-hover signal in front of the operator whenever the project's effective
account is not ready.

## Architecture decisions

**A1 — The handoff reverses a recorded invariant, so it re-measures it first.**
`internal/api/accounts.go:14-27` and `internal/claudeacct/provision.go:5-26` both state
that swarmery writes no CLI credential material, citing a 2026-08-06 spike on CLI 2.1.220.
Phase 1 re-runs that measurement on the installed CLI and records the result in the repo,
because the whole plan rests on two of its facts:

1. a non-empty `CLAUDE_CONFIG_DIR` with no credential of its own fails outright and does
   **not** fall back to the default account — this is what makes the probe meaningful;
2. the CLI's own store deletes `<dir>/.credentials.json` after a successful Keychain write
   — this is what makes a **write-once** handoff safe and a refreshing writer unsafe.

If (2) no longer holds, Phase 2 degrades to "handoff plus an explicit ownership note" and
the PTY fallback (Phase 3) becomes the primary path. The plan does not stall on it.

**A2 — The credential swarmery already holds is the right one to hand over.**
`internal/usage/login.go:7-45` documents that swarmery's PKCE flow uses the CLI's own
`client_id`, `TOKEN_URL`, redirect and scope set, extracted from the CLI bundle (2.1.220)
and independently confirmed by the refresh grant in `claude.go`. The stored credential
(`~/.swarmery/credentials/<account>.json`, `internal/usage/store.go`) already has the same
JSON shape the CLI writes — `parseCreds` reads both. So the handoff is a file copy of a
shape both sides already agree on, not a new credential format.

**A3 — Write-once, one owner.** After the handoff swarmery never rewrites
`<configDir>/.credentials.json`. Rotation keeps happening only in swarmery's own store
(`store.go`, the ownership rule in its header). This is the concrete guarantee behind SC-7.

**A4 — `runnable` is a new, separate state — it does not redefine `connected`.**
`accountDTO.Connected` (`internal/api/accounts.go:88-91`) stays tri-state and keeps its
current meaning ("quota readable"), because the macOS default-account honesty property in
that file header depends on it. `runnable` is added alongside, fed by the probe verdict,
also tri-state (unknown = never probed).

**A5 — The probe is authoritative, therefore rare.** A controlled
`CLAUDE_CONFIG_DIR=<dir> claude` invocation with a short timeout, classified against the
CLI's own `Not logged in · Please run /login` / exit 1 behaviour. It runs on connect,
after a PTY login, and on an explicit operator re-check — never per API request. Between
those, the persisted verdict is the answer, and real dispatch/verify failures update it
for free (D5, Phase 4).

**A6 — The PTY fallback reuses shipped infrastructure.** `internal/term` already starts a
PTY with an env delta (`Manager.Start(cwd, env, cols, rows)`, `ptyEnv`), and
`internal/api/term.go:84-91,257-271` already runs the dock shell under a project's Claude
account via `claudeacct.EnvFor`. The fallback is an account-scoped variant of that path
(`claudeacct.EnvForAccount`, as used by `internal/dispatch/runner.go:171` and
`internal/verify/runner.go:110`) plus the frontend dock in `web/src/terminal/`.

**A7 — Run-truth costs nothing.** Dispatch and verify already spawn `claude` under the
account (`internal/dispatch/runner.go:166-171`, `internal/verify/runner.go:105-110`). A
run that dies on "not logged in" is a free authoritative probe; Phase 4 classifies it and
writes the same verdict row.

**A8 — The global signal is a banner, not only a chip.** D1 chose a permanent signal;
`UsageChip.tsx:114-118` proves a tooltip is not one. The banner renders under the header in
both shells (`web/src/App.tsx:266`, `web/src/workspace/WorkspaceShell.tsx:42` are the
existing header anchors) and carries cause + action inline.

**A9 — Migration numbering must be resolved at execution time.** `main` currently ends at
`internal/store/migrations/0051_task_dispatch_truth.sql`, but two unmerged branches claim
`0052` and `0053` (plan-revision and spec-driven planning). Phase 1 takes the next free
slot after listing the directory **and** checking those branches, and re-checks immediately
before merge.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Spike + authoritative probe + verdict store | `phase-1-probe-and-verdict.md` | — |
| 2 | Write-once credential handoff | `phase-2-credential-handoff.md` | 1 |
| 3 | One-click connect + PTY fallback | `phase-3-connect-and-fallback.md` | 1, 2 |
| 4 | Run-truth: dispatch/verify demote a dead account | `phase-4-run-truth.md` | 1 |
| 5 | Global banner + account surfaces + terminal path | `phase-5-ui-signal.md` | 1, 3 |

**Critical path:** 1 → 2 → 3 → 5. Phase 4 depends only on Phase 1's verdict store and can
run in parallel with 2/3. Phase 5's banner needs Phase 3's connect action to link to, but
its read-only half (showing the state) needs only Phase 1.

## Cross-cutting risks

| Risk | Mitigation |
|------|-----------|
| The CLI stops migrating/deleting `<dir>/.credentials.json`, leaving two writers | A3 write-once policy + Phase 1 re-measurement; if it regresses, PTY fallback becomes primary and handoff is dropped — Phase 3 ships both paths anyway |
| The probe costs subscription tokens on every connect | Probe uses the cheapest invocation that still authenticates; Phase 1 measures and records the actual cost, and the probe is event-driven only (A5) |
| Probe output classification is brittle to CLI wording changes | Classify on exit status first, wording second; every classifier case is table-tested with recorded fixtures, and an unrecognised failure maps to `unknown`, never to a false "ready" |
| Migration slot collision with unmerged branches | A9 — pick at execution time, re-check before merge |
| Credential material leaking into responses/logs/DB | SC-10; extend the existing no-secrets tests to every new endpoint and to the verdict row (verdict stores a status + timestamp + short reason, never a token) |
| Banner becomes noise on machines with one account | Banner renders only when the scoped project's effective account is *not ready*; `connected: null` / unknown never renders as failure (SC-6) |
| `swarmery-ci.yml` does not gate PRs into `dev` | Run `make test` and the coverage gate locally before opening each PR (known repo trap) |

## Definition of Done

- All ten SC criteria in `spec.md` are ticked, each by the phase that declares it.
- `cd tools/swarmery && make test` passes (`go vet` + `go test ./...`), and the gated
  coverage floor (70%, excluding `cmd/swarmery`, `web`, `internal/docsfs`) is not lowered.
- `cd tools/swarmery/web && npm run build` passes (includes `tsc --noEmit`).
- The reversed invariant is documented where it was asserted: `internal/api/accounts.go`
  and `internal/claudeacct/provision.go` headers state the new rule, the evidence, and the
  write-once guarantee — no stale comment claims swarmery never writes credential material.
- Phase 1's measurement is committed as a dated evidence note in the repo docs
  (`tools/swarmery/docs/`), so the next reader does not have to re-derive it.
- Each phase doc's `## Completion Report` is filled in by its executor.
