# Phase 4: Notify run_needs_operator by default

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `swarm/phase-<id>` (the run's own) · **Depends on:** — · **Effort:** high · **Estimate:** <30m

## Objective

`--notify-events` defaults to `approval_requested` only (`tools/swarmery/cmd/swarmery/main.go:1408`), so `run_needs_operator` (a headless run that stopped to ask the operator) never reaches a phone unless configured. Include it in the default.

## Design

- Change the default in `cmd/swarmery/main.go` to `approval_requested,run_needs_operator` (use the constants from `internal/notify`). Keep `SWARMERY_NOTIFY_EVENTS` overriding it.
- Update the flag's help text and `tools/swarmery/README.md` (or the docs page that lists notify events) to name both.
- Test: the default event set contains both, and an explicit env value still replaces it. If the default is computed inline in `main.go`, move it to a small function in `internal/notify` so it can be tested.

## Agent prompt

> Implement phase 4 of the plan `2026-09-24-retro-follow-ups` in `/Volumes/Work/swarmery`.
> Read this doc first, then the files it names.
> Implement the Design exactly, then run the commands in the acceptance criteria and
> paste their output into the Completion Report.

> Work only in your worktree (a checkout of `/Volumes/Work/swarmery`). Commit with a
> conventional commit. Do NOT push, open PRs, merge, or run a package install.
> Before your first edit, add a `kind: posterior` block beside the prior in this
> doc's `## Forecast` section. Report back by filling `## Completion Report`,
> including a short "Where reality diverged" paragraph.

## Acceptance criteria

- [x] **4.1** A test asserts the default set is exactly `{approval_requested, run_needs_operator}` and that `SWARMERY_NOTIFY_EVENTS` overrides it.
- [x] **4.2** `grep -n run_needs_operator tools/swarmery/cmd/swarmery/main.go tools/swarmery/internal/notify/*.go` shows it in the default.
- [x] **4.3** `go test ./internal/notify ./cmd/swarmery` is green.

## Forecast

```yaml
kind: prior
written_at: 2026-09-24T13:30:00Z
areas: [tools/swarmery/cmd/swarmery, tools/swarmery/internal/notify]
size_band: XS
duration_band: <30m
outcome: done
risks: ["docs page listing events lives elsewhere"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-09-24T12:50:00Z
areas: [tools/swarmery/cmd/swarmery, tools/swarmery/internal/notify, tools/swarmery/README.md]
size_band: XS
duration_band: <30m
outcome: done
risks: ["no docs page lists notify events today — README gains a new short section instead of an edit", "Config.withDefaults hard-codes the same default and must switch to the shared DefaultEvents"]
confidence: 0.9
```

## Completion Report

**Shipped** — commit `bb527aeb` `feat(swarmery): notify run_needs_operator by default` on this run's branch (not pushed).

- `tools/swarmery/internal/notify/notify.go` — new `DefaultEvents = [approval_requested, run_needs_operator]` (built from the constants) and `EventsSetting(getenv)`, which returns `SWARMERY_NOTIFY_EVENTS` when set (replacing the default) and otherwise the joined `DefaultEvents`. `Config.withDefaults` falls back to a copy of `DefaultEvents` too, so the flag and a zero `Config` share one source of truth.
- `tools/swarmery/cmd/swarmery/main.go:1408` — the `--notify-events` default is now `notify.EventsSetting(os.Getenv)` (was `envOr("SWARMERY_NOTIFY_EVENTS", notify.EventApprovalRequested)`). The help text now lists `run_needs_operator`, which it had omitted, and names the default.
- `tools/swarmery/internal/notify/notify_test.go` — new `TestEventsSetting`: with the env var unset the result is exactly `approval_requested,run_needs_operator`, and with it set the env value replaces the default; the default also validates and survives `withDefaults`. `TestWithDefaultsEvents` expectations are updated to the new default.
- `tools/swarmery/README.md` — new "Notifications (webhook)" section listing every event, the new default, and the fact that an explicit value replaces the default.

**Verification**

```
$ gofmt -l ./internal/notify ./cmd/swarmery      # (no output)
$ go vet ./internal/notify ./cmd/swarmery        # (no output)
$ go test ./internal/notify ./cmd/swarmery
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/notify	1.484s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/cmd/swarmery	2.141s
$ go test ./internal/notify -run 'TestEventsSetting|TestWithDefaultsEvents' -v -count=1
--- PASS: TestWithDefaultsEvents (0.00s)
--- PASS: TestEventsSetting (0.00s)
$ grep -n run_needs_operator cmd/swarmery/main.go internal/notify/*.go
internal/notify/notify.go:41:	EventRunNeedsOperator = "run_needs_operator"
internal/notify/notify_test.go:65:	if got, want := EventsSetting(env("")), "approval_requested,run_needs_operator"; got != want {
internal/notify/notify_test.go:76:	if strings.Join(cfg.Events, ",") != "approval_requested,run_needs_operator" {
cmd/swarmery/main.go:1409:		"comma-separated events to send: ... run_needs_operator (default: approval_requested,run_needs_operator; env: SWARMERY_NOTIFY_EVENTS replaces the default)")
```

(For 4.2, the default itself is `DefaultEvents` in `notify.go`, built from the `EventRunNeedsOperator` constant, so the raw string appears only on the constant line. The help text on `main.go:1409` names it as the default.)

**Deviations / deferrals**

- No full `make test` run. Only the two packages this phase touches were run, as the criteria specify.
- The live daemon is not reinstalled. Anyone who already sets `SWARMERY_NOTIFY_EVENTS` keeps their own list, because the env value replaces the default. They must add `run_needs_operator` themselves to get it.
- `run_needs_operator` still only fires when the D1 decision classifier is in ACTIVE mode (see the `notify.go` constant comment). The new default makes delivery automatic but does not make the event fire more often.

**Where reality diverged**

The prior's risk was right, but not in the way it expected. No docs page lists notify events anywhere: not in `tools/swarmery/README.md`, not in the repo docs. So instead of editing an existing list, I wrote a new README section. The flag help text was also stale: it had never listed `run_needs_operator` at all. I also moved the zero-`Config` fallback in `withDefaults` onto the same `DefaultEvents`, so the flag default and the library default cannot drift apart.

