# Phase 3 — One-root worktree contract in the daemon

**Covers:** SC-7, SC-8, SC-9, SC-11
**Depends on:** — (independent of Phases 1-2; touches only `tools/swarmery/**`)
**Repo:** `/Volumes/Work/swarmery`
**Estimated:** ~1.5 days

## Objective

Make "work only in this worktree" a statement an executor can actually obey: give it
exactly one root, put the plan document **inside** that root, and stop instructing it to
edit a file by an absolute path outside the repo. Then close the class — every prompt
builder in the daemon, not just the one that was reported — with a scanner test that
fails if a future site reintroduces the instruction.

## Agent prompt (copy-paste)

> You are working in the swarmery repository at `/Volumes/Work/swarmery`, in the Go module
> under `tools/swarmery` (module `github.com/atretyak1985/swarmery/tools/swarmery`). Read
> `CLAUDE.md` first.
>
> **Background.** The dispatched-agent execution contract currently tells the agent that
> its plan document *"is outside the repo; use the absolute path"* — while the same
> contract's first line says *"Work ONLY here"*. That contradiction is what the retro
> measured as 56 isolation errors, 4 plan-read refusals, 3 HANDOFF-file writes, and an 81%
> error rate for `implementation-agent`.
>
> **Read these first:**
> - `tools/swarmery/internal/dispatch/prompt.go` — `contractTemplate`, line ~25 carries the
>   offending instruction; `BuildStagePromptDoc` is the entry point.
> - `tools/swarmery/internal/phaserun/prompt.go` — line ~33 carries the **same**
>   instruction for the plan-run path. Both must change; fixing only one leaves the other
>   broken identically.
> - `tools/swarmery/internal/playbooks/render.go` — exposes the absolute doc path to
>   playbook bodies as the `{task_doc}` template variable.
> - `tools/swarmery/internal/worktree/configsync.go` — the precedent you are copying:
>   `syncUntrackedConfig` lends files from the source checkout into a fresh worktree at the
>   tail of `Acquire`, because `git worktree add` only materializes committed files.
> - `tools/swarmery/internal/dispatch/service.go` (`mintMicroPlan`, ~line 713, and
>   `runPlaybook`, ~line 857) — where the doc path is produced and threaded into the prompt.
>
> **Task A — materialize the doc inside the worktree.** Add a sibling of
> `syncUntrackedConfig` in `internal/worktree` that copies a given plan/phase document
> into a fixed in-tree location (use `.swarmery/plan/<basename>` under the worktree root;
> ensure the directory exists). It returns the path **relative to the worktree root**.
> Wire it into the acquisition/spawn path used by both `dispatch` and `phaserun`, so both
> get the same treatment.
>
> **Task B — copy the report back. This is the criterion that matters most.** When the run
> finishes — on the success path **and** on the blocked/failed path — copy the in-tree
> document back over the workspace document that the dashboard reads. The dashboard renders
> the workspace copy's `## Completion Report` section and nothing else; if the agent's
> report stays inside the worktree, the operator sees "no summary of the work written" over
> work that shipped. Handle the case where the agent never touched the copy (do not clobber
> the workspace doc with an identical or empty file — compare before writing, and log what
> you did).
>
> **Task C — rewrite the contract text.** In both `dispatch/prompt.go` and
> `phaserun/prompt.go`:
> - State the single root explicitly and say that **every path the agent uses must be
>   inside it** — no absolute paths outside the worktree root, for reads or writes.
> - Point at the plan document by its **worktree-relative** path.
> - Keep everything else the contract already promises (tick the checkboxes, fill
>   `## Completion Report`, write it on the blocked path too, the `Swarm-Task-Id` trailer,
>   the honest-exit sentinels, the "dependencies are lent as symlinks, do not run a package
>   install" paragraph).
> - Update `playbooks/render.go` so `{task_doc}` resolves to the in-tree relative path, and
>   check every playbook body that uses it.
> - The existing tests in `internal/dispatch` and `internal/phaserun` pin the old wording —
>   update those expectations as part of this change. That is expected, not a surprise.
>
> **Task D — close the class with a scanner test.** Add a test (suggested:
> `tools/swarmery/internal/promptguard/promptguard_test.go`, or an equivalent location that
> CI runs) that walks every `.go` file under `tools/swarmery/internal/**`, finds string
> literals that build an agent prompt, and **fails** if any of them instructs an agent to
> use an absolute path outside its worktree — match on the shape of the instruction
> (`outside the repo`, `use the absolute path`, and an absolute-path-to-a-doc instruction
> next to a document reference), not on one exact sentence. Sites that legitimately need an
> out-of-tree absolute path must be listed in an explicit exemption table **with the reason
> recorded next to each entry**, and the test must also fail when an exemption is stale —
> i.e. the listed site no longer matches — so the table cannot rot into a rubber stamp.
>
> **Do not** touch anything under `plugins/**` — that is Phases 1-2.
>
> **Verify before you finish** (one operation per call):
> - `cd tools/swarmery` then, as separate calls: `go vet ./...` ; `go test ./...`
> - `go test ./internal/dispatch` and `go test ./internal/phaserun` explicitly
> - `go test ./internal/worktree`
> - confirm the new scanner test fails when you temporarily reintroduce the old sentence
>   (do this, observe the failure, then revert it — a guard that has never failed is not
>   known to work)
> - `make build`
>
> Commit with a conventional-commit message, one sentence, no attribution trailers.

## Acceptance criteria

- [x] The execution contract in `tools/swarmery/internal/dispatch/prompt.go` names one root, forbids absolute paths outside it, and references the plan document by a worktree-relative path. **(SC-7)**
- [x] The same change is made in `tools/swarmery/internal/phaserun/prompt.go`, and `{task_doc}` in `tools/swarmery/internal/playbooks/render.go` resolves to the in-tree relative path. **(SC-7)**
- [x] A plan/phase document is copied into `.swarmery/plan/` inside the worktree for both the dispatch and the plan-run paths, following the `syncUntrackedConfig` precedent. **(SC-7)**
- [x] The in-tree document is copied back to the workspace document on the success path **and** on the blocked/failed path; a `## Completion Report` written in-tree is visible in the workspace copy. Covered by a test. **(SC-8)**
- [x] The copy-back does not clobber the workspace document when the agent never edited the copy, and logs which branch it took. **(SC-8)**
- [x] A scanner test walks every prompt-building site under `tools/swarmery/internal/**` and fails on a reintroduced out-of-tree absolute-path document instruction. **(SC-9)**
- [x] The scanner's exemption table records a reason per entry and fails on a stale entry. **(SC-9)**
- [x] The scanner test was observed failing against a deliberately reintroduced violation, and the reintroduction was reverted. **(SC-9)**
- [x] `go vet ./...`, `go test ./...` and `make build` all pass in `tools/swarmery`; the gated 70% coverage floor holds. **(SC-11)**

## Completion Report

**Status:** done. Commit `22d9e18` on `feat/fleet-guardrails`.

**What shipped**

- `internal/worktree/plandoc.go` — `LendPlanDoc` copies the doc to
  `.swarmery/plan/<basename>` inside the worktree and returns the **relative**
  path; `ReturnPlanDoc` copies it back; `ReturnPlanDocLogged` wraps it with the
  house logging so every caller records which branch it took.
- `internal/dispatch/prompt.go` + `internal/phaserun/prompt.go` — the contract
  now opens with "This worktree is your ONE root: every path you read or write
  must be inside it", names the doc by its worktree-relative path, and states
  that edits are copied back (so the agent knows why editing the lent copy is
  what reaches the operator).
- `internal/playbooks/render.go` — `{task_doc}` documents and carries the
  relative path.
- Wiring: `phaserun` lends before building the prompt and returns in
  `runAndHandle`'s defer **before** `removeWorktree`; `dispatch` lends at the
  top of `runPlaybook` and returns via a `defer`, which is what makes "every
  exit path" true across its five returns without auditing each one.
- `internal/promptguard/promptguard_test.go` — the class scanner.
- `internal/worktree/plandoc_test.go` — 6 tests.

**Both scanner directions were observed failing**

- Reintroducing "it is outside the repo; use the absolute path" into
  `phaserun/prompt.go` → `FAIL … internal/phaserun/prompt.go:promptTemplate —
  says "outside the repo"`. Reverted; green again.
- Adding a bogus exemption → `FAIL … exemption "internal/gone/prompt.go:nope"
  no longer matches any prompt site`. Reverted; green again.

There is also `TestScannerActuallyMatches`, which pins the heuristics on
synthetic input so the scan can never pass vacuously over a corpus it has
stopped reading.

**Judgement calls worth recording**

- **Match on shape, not sentence.** The scanner looks for `outside the repo`,
  `outside the worktree`, `use the absolute path`, `by absolute path`,
  `its absolute path`. A paraphrase of the instruction is the same bug, and
  pinning one exact sentence would let a reword through while looking rigorous.
- **Only prompt text is scanned.** A literal qualifies via `promptMarkers`
  ("you are ", "your ", "do not ", "the document", …), so SQL, log lines and
  ordinary paths never enter the scan. Asserted in both directions.
- **A lend failure omits the doc paragraph rather than falling back to the
  absolute path.** That is the existing posture for a mint failure — an
  instruction about a file the agent cannot reach is worse than no instruction —
  and `phaserun` still inlines the doc's CONTENT, so it degrades to a read-only
  view rather than to no run.
- **`ReturnPlanDoc` refuses an empty copy.** An empty file is damage, not an
  edit, and the workspace doc is the only record of the work.
- The `stubWt` test double gained an optional `root` so the micro-plan test runs
  against a REAL worktree directory; without it the test would have asserted the
  degraded docless path instead of the one it is about.

**Verification**

```
go vet ./...                          → clean
go test ./...                         → all packages ok
go test ./internal/dispatch           → ok      go test ./internal/phaserun → ok
go test ./internal/worktree           → ok      go test ./internal/promptguard → ok
gated coverage (excl. cmd, web, docsfs) → 81.6% (floor 70%)
make build                            → binary built
```

**Note on R6** — the pinned prompt expectations in `internal/dispatch` and
`internal/phaserun` were updated as the plan predicted; that was the change
being made, not collateral damage.
