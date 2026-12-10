# The resource pool

Every agent session the daemon starts runs tests, builds and language servers on
the same machine. The resource pool is the one budget they share: before a run
starts the daemon checks that the machine has room for it, reserves the run's share
and gives the share back when the run ends. This guide explains how the pool
behaves, every setting behind it, and where its edges are. The settings themselves
live on **Settings → Resources**.

## What the pool is

There is **one pool per daemon** and it has three limits, each checked on its own:

| Limit | Unit | What a session reserves from it |
|---|---|---|
| Sessions | sessions | one session from the cap (`sessions.max`) |
| Test workers | workers | its kind's worker share |
| Memory | MB | its kind's memory share |

- **A session reserves its kind's share at admission and returns it on every
  exit** — success, failure or a stop. A run that does
  not fit any one of the three limits is not started at all.
- **A session's budget never changes while it lives.** The test-worker count, the
  memory limit and the command time limit a session is told are fixed when it is
  admitted; the hook and the process-tree watchdog enforce that same value until
  the session ends.
- **A settings change applies to the next admission.** Nothing reads the settings
  from the database at admission time — the daemon keeps the values in force in
  memory and re-reads them only when you save a change.
- **Lowering a limit stops nothing.** Runs already admitted keep their shares; the
  pool can show more reserved than its limit ("reserved exceeds the limit — new
  sessions are refused until runs finish"), and new admissions wait until enough
  runs have finished.

The share a session reserves comes from its **kind**: a board task run reserves the
`default` profile, a phase run the `phase` profile, a whole-plan run the `phase`
profile (or the `orchestrator` profile when it only orchestrates phase runs), and a
re-verification of a finished branch the `verify` profile.

## Settings

Every setting is a key in one closed set. A key with an environment variable falls
back to it when nothing is stored; a key without one (—) has only the stored value
and the built-in default. "CPUs" is the machine's CPU count and "RAM" its total
memory in MB; `off` switches that rule off where it is accepted.

| Key | Environment variable | Built-in default | Bounds | Unit | Meaning |
|---|---|---|---|---|---|
| `sessions.max` | `SWARMERY_MAX_RUNS` | `4`, or `6` while `lease.enabled` is on | 1–64 | sessions | How many sessions the pool admits at once. |
| `pool.workers` | `SWARMERY_POOL_WORKERS` | `max(1, CPUs − 2)`, lifted to `share × sessions.max` when the default share asks for more | 1–CPUs | workers | Test workers all pooled sessions may reserve together. |
| `pool.mem_mb` | `SWARMERY_POOL_MEM_MB` | `floor(RAM × 0.75)`, lifted to `share × sessions.max` the same way; off when RAM cannot be read | 512–RAM | MB | Memory all pooled sessions may reserve together. |
| `cmd.timeout` | `SWARMERY_CMD_TIMEOUT` | `30m` | `1m`–`24h`, or `off` | duration | Wall-clock limit of one test or build command inside a session. |
| `override.max_workers` | — | `pool.workers` | 1–CPUs | workers | The most workers a phase document may ask for. |
| `override.max_mem_mb` | — | `pool.mem_mb` | 512–RAM | MB | The most memory a phase document may ask for. |
| `lease.enabled` | `SWARMERY_LEASE_ENABLED` | `true` | `false`–`true` | bool | While true, the default/phase/verify kinds reserve 0 workers at admission and draw them from the heavy-command lease (`POST /api/lease/acquire`) while a command actually runs instead; false restores the pre-Phase-4 behaviour of reserving the full share up front. The `tdd` kind always reserves its worker regardless. Also raises the built-in `sessions.max` default to `6` (phase-5-pressure-gate), since admission now also checks the pressure gate below before it checks the fixed limits. |
| `pressure.enabled` | `SWARMERY_PRESSURE_ENABLED` | `true` | `false`–`true` | bool | While true, admission also checks the machine's real load and free memory (below) before a session starts, beside the fixed sessions/workers/memory limits above. |
| `pressure.load_factor` | `SWARMERY_PRESSURE_LOAD_FACTOR` | `1.5` | `0.5`–`4` | factor | Admission refuses while the 1-minute load average is above `load_factor × CPUs`. Once refused for load, admission resumes only once load has fallen to `0.9 × load_factor × CPUs` — a little hysteresis so admission does not flap right at the edge. |
| `pressure.min_free_mb` | `SWARMERY_PRESSURE_MIN_FREE_MB` | `4096` | 0–RAM | MB | Admission refuses while the machine's free RAM is below this floor. |
| `profile.default.workers` | `SWARMERY_TEST_WORKERS` | `max(1, floor(pool / sessions.max))`, where pool is a set `pool.workers`, else `max(1, CPUs − 2)` | 1–CPUs, or `off` | workers | Worker share of a board task run, and of every kind without its own value. `off` switches the worker rule off for every kind. |
| `profile.default.mem_mb` | `SWARMERY_SESSION_MEM_MB` | `max(1, floor(pool / sessions.max))`, where pool is a set `pool.mem_mb`, else `floor(RAM × 0.75)` | 256–RAM, or `off` | MB | Memory share of a board task run, and of every kind without its own value. `off` switches the memory rule off for every kind. |
| `profile.phase.workers` | — | `profile.default.workers` | 1–CPUs | workers | Worker share of a phase run and of a whole-plan run that executes phases itself. |
| `profile.phase.mem_mb` | — | `profile.default.mem_mb` | 256–RAM | MB | Memory share of the same runs. |
| `profile.orchestrator.workers` | — | `profile.default.workers` | 0–CPUs | workers | Worker share of a whole-plan run in orchestrate mode, which only starts phase runs. |
| `profile.orchestrator.mem_mb` | — | `profile.default.mem_mb` | 256–RAM | MB | Memory share of the same run. |
| `profile.verify.workers` | — | `profile.default.workers` | 1–CPUs | workers | Worker share of a re-verification, and the budget of the verifiers and reviewers listed under [Sessions the pool does not govern](#sessions-the-pool-does-not-govern). |
| `profile.verify.mem_mb` | — | `profile.default.mem_mb` | 256–RAM | MB | Memory share or budget of the same sessions. |
| `profile.planning.workers` | — | `profile.default.workers` | 0–CPUs | workers | Worker budget of a planning session (it reserves nothing). |
| `profile.planning.mem_mb` | — | `profile.default.mem_mb` | 256–RAM | MB | Memory budget of a planning session. |
| `profile.tdd.workers` | — | `1` — **not** the default share: the check's suite runs alone | 1–CPUs | workers | Worker share of the deterministic test-first check, which runs a project's own `tdd.suites` twice (at the run's first commit and at its tip) in a temporary worktree. Applied to the suite processes themselves (`GOFLAGS -p`, the CPU-cap preload), which run without the daemon's own `SWARMERY_*` variables. |
| `profile.tdd.mem_mb` | — | `profile.default.mem_mb` | 256–RAM | MB | Memory share of the same runs. |

With nothing stored and no `SWARMERY_POOL_*` variable set, every session gets
exactly the per-session budget the daemon gave before the pool existed: the share
is the old per-session value and the pool is that share times `sessions.max`.

A write is checked twice: the value against the key's bounds on this machine, then
the result against the other settings — no profile share may be larger than the
pool it draws from. A refused write answers `422` with one of `setting-unknown`,
`setting-invalid` (does not parse, or `off` where it is not accepted),
`setting-out-of-bounds` (with `min`, `max` and `unit`) or `setting-conflict`
(names the share and the pool).

## Where a value comes from

Each key resolves in a fixed order: **stored > environment > default**.

- **Stored** is what you saved on Settings → Resources. It wins over the daemon's
  environment.
- **Environment** is the daemon's own environment variable from the table above,
  read when the daemon starts. An invalid value logs one warning and is ignored.
- **Default** is the built-in formula.

The tab shows each value's source as a badge — `stored`, `env SWARMERY_…` or
`default`. **Reset** deletes the stored value (`DELETE
/api/resource-pool/settings/{key}`), and the key falls back to the environment, or
to the default when the environment says nothing.

Every change that moves a stored value writes one row to the **change log**: the
key, the old and new stored values, the old and new values in force, and the
origin — `api` for a change saved on the tab (or a Reset), `preset` for one written
by the recommended preset. Saving the value that is already stored logs nothing.

## The recommended preset

**Apply recommended preset** stores a set of values computed **from this machine at
the moment you apply it** — nothing in it is a constant shipped with the daemon.
The tab lists the keys whose value in force would change before you confirm.

With `cap` = `SWARMERY_MAX_RUNS` (else `4`; a stored `sessions.max` is ignored, so
applying the preset twice gives the same values), **while `lease.enabled` is off, or
RAM cannot be read**:

| Key | Preset value |
|---|---|
| `sessions.max` | `cap + 1` — one extra session for an orchestrator or a planner |
| `pool.workers` | `max(1, CPUs − 2)` |
| `pool.mem_mb` | `floor(RAM × 0.75)` |
| `profile.orchestrator.workers`, `profile.planning.workers` | `0` — these kinds run no tests |
| `profile.orchestrator.mem_mb`, `profile.planning.mem_mb` | `1024` |
| `profile.default.workers`, `profile.phase.workers` | `max(1, floor(pool.workers / cap))` |
| `profile.default.mem_mb`, `profile.phase.mem_mb` | `max(256, floor((pool.mem_mb − 1024) / cap))` |
| `profile.verify.workers` | `max(1, floor(pool.workers / cap))` |
| `profile.verify.mem_mb` | `max(1, floor(pool.mem_mb / cap))` |
| `profile.tdd.workers` | `1` — its suite runs alone, whatever the machine |
| `profile.tdd.mem_mb` | `max(1, floor(pool.mem_mb / cap))` |

**While `lease.enabled` is on and RAM is known** (the default, phase-5-pressure-gate),
`sessions.max` instead scales off the machine's memory pool, since admission now
also checks the pressure gate before any of these fixed shares: `sessions.max =
clamp(floor(pool.mem_mb / 4096), 2, 10)` — 9 on 16 CPUs / 48 GB. The worker formulas
above are unchanged (the lease zeroes the heavy kinds' reservation at admission
regardless of what is stored); every memory profile key becomes the equal share
`floor(pool.mem_mb / sessions.max)`, with no `1024` MB carve-out for the light kinds.

Every value is clamped into its key's bounds. When the machine's RAM cannot be read
the memory keys are left out.

The `1024` MB share of the light kinds is a fallback. The design sizes it from the
measured memory of real orchestrator and planning sessions — the 95th percentile
× 1.25, rounded up to 256 MB — once at least 30 samples exist; the probe found none,
so the fallback is what ships.

**The 0-worker slack.** A kind that reserves `0` workers is still told
`SWARMERY_TEST_WORKERS=1`, and the watchdog still holds it to one worker. A planner
or orchestrator that runs a test anyway therefore uses one worker the pool did not
count. Workers reserved and workers enforced differ on purpose: a budget of zero
would mean "no rule".

## Asking for a different share in a phase document

A phase that runs a repository-wide gate, or one that runs no tests at all, can ask
for its own share with a header row right after `**Effort:**`:

```markdown
**Resources:** workers=6 mem=16g
```

- `workers=<n>` — test workers, a whole number.
- `mem=<n>` or `mem=<n>m` is MB; `mem=<n>g` is GB × 1024.
- Either key may be left out; a key left out takes the `phase` profile's value. The
  pairs are space-separated; an unknown or repeated key does not parse.

**Bounds.** `workers` must be between 1 and the smaller of
`override.max_workers` and `pool.workers`; `mem` between 512 MB and the smaller of
`override.max_mem_mb` and `pool.mem_mb`. A request outside them, or a row that does
not parse, is refused with `409 doc-resources-invalid` before anything starts —
before the account checks, the pool, the worktree and any stamp. The body carries
`doc`, `declared`, `field`, `min` and `max`. A request is **never clamped** to fit:
fix the line in the document. A key whose rule is `off` is ignored with one log
line.

The phase shows both what its document requested and what its run was granted.

## When a session cannot start

**The pool rejects; it does not queue.** A run that does not fit is refused at once,
because parking a request until a share frees would turn an answer the operator can
act on into a hung call. Nothing is left behind: no worktree, no stamp, no
reservation.

A refused phase, plan or re-verification run answers `409` with code
`no-free-run-slot`. The body names the first limit the run did not fit:

| Field | Meaning |
|---|---|
| `resource` | `sessions`, `workers`, `memory`, or `pressure` (the machine is too busy right now — see below) |
| `limit` | that resource's limit, in its unit; unused for `pressure` |
| `reserved` | how much of it is reserved now; unused for `pressure` |
| `free` | `max(0, limit − reserved)`; for `pressure` it is the machine's free RAM in MB, only when the refusal was about memory (0 for a load refusal) |
| `requested` | how much this run asked for; for `pressure` it is `pressure.min_free_mb`, only when the refusal was about memory |
| `max` | the session cap in force, whichever resource was short |
| `holders` | the sessions holding the pool, each with `engine`, `id`, `since`, `uuid`, `kind`, `workers` and `memMb` |

**The pressure gate.** Beside the three fixed limits above, admission also checks the
machine's real load and free memory right now (`pressure.enabled`, on by default):
refused when the 1-minute load average is above `pressure.load_factor × CPUs`, or
free RAM is below `pressure.min_free_mb`. The refusal reads "machine busy (load
41/24)" or "machine busy (…MB free, need …MB)". A stale or missing host reading
fails open — admits — rather than blocking real work on a technicality, and once
refused for load the gate stays tripped until load falls to `0.9 ×
pressure.load_factor × CPUs`, so admission does not flap right at the edge.

Who tries again: the board dispatcher leaves the card where it is and retries on
its next pass; a whole-plan run in orchestrate mode tries the phase again on its
next pass; a run you started by hand is simply refused — start it again once a run
has finished.

The tab's **recent refusals** list shows the last 20 refusals with the resource,
what was free and what was requested. It lives in the daemon's memory and is empty
after a restart.

## Sessions the pool does not govern

The pool governs the three run engines and nothing else. What each kind of session
gets:

| Session | Reserves from the pool | Budget it is told |
|---|---|---|
| Board task run | yes — the `default` profile | its grant |
| Phase run | yes — the `phase` profile, or its `**Resources:**` request | its grant |
| Whole-plan run | yes — the `phase` profile, or `orchestrator` in orchestrate mode | its grant |
| Re-verification of a finished phase branch | yes — the `verify` profile | its grant |
| A phase's review and verify stages | no — they run inside the phase's reservation | derived from the phase's grant, never larger |
| Task auto-verify (the board task's verifier) | no | the `verify` profile |
| Planning (plan and revise sessions) | no | the `planning` profile |
| Routines — an `ai-prompt` step | no | the `default` profile |
| Plan branch review | no | the `verify` profile |
| One-shot helpers — `decide`, `triage`, `lessons`, `extract`, `handoff`, `improve`, `retroanalysis`, `trajjudge`, `replyextract`, `plainsum`, the account probe — and provisioning and session resume | no | none — they spawn without the session budget |
| Interactive sessions | no — **never admitted** | none from the pool |

The sessions that carry a budget but reserve nothing are listed on the tab under
**Not governed by the pool** while they run, with their kind and budget. They are
not counted in the pool's sessions, reserved or used totals, and a full pool never
refuses them: their own limits still apply (the per-project single flight of a
planner, a routine's concurrency, the verifier's cap). A routine's `command` and
`create-task` steps carry no grant.

**Interactive sessions are never admitted and never limited by the pool.** The
daemon does not spawn them, so it has nothing to admit. An interactive session in a
project with the core plugin still gets the plugin hook's local default budget
(see the daemon README, "Which sessions are affected").

## Who can change the settings

Only you, from the dashboard. Three independent layers keep every agent session
off the settings, reads included:

1. **The server fence.** Every `/api/resource-pool` route answers only the
   dashboard session the operator opened. A request carrying any `Authorization`
   header — the link token `swarmery api` signs with — or arriving on an exposed
   listener is refused with `403 operator_only`.
2. **Deny rules.** Every executor, orchestrating plan run and routine session is
   spawned with deny rules for `swarmery api` calls to a resource-pool path:
   `Bash(swarmery api*resource-pool*)`, `Bash(*/swarmery api*resource-pool*)` and
   `Bash(command swarmery api*resource-pool*)`.
3. **The CLI itself.** Inside a daemon-spawned session `swarmery api` refuses any
   path at or below `/api/resource-pool` — after decoding escapes, cleaning dot
   segments and folding case — before a request goes out.

The consequence: the settings cannot be scripted through `swarmery api`, not even
by you from a terminal. Use the tab.

## Known limitations

- **Dashboard only.** There is no CLI or scripted way to change the settings.
- **Deny rules match the command as written.** A path reached through a variable
  or an encoding passes the rules; the server fence and the CLI check still refuse
  it.
- **The 0-worker slack.** A kind that reserves 0 workers is still allowed one, so
  the real worker use can exceed the pool by one per such session.
- **Adopted runs can over-reserve.** After a daemon restart, runs that survived are
  adopted with the share they were admitted with, whatever the limits are now; the
  same holds after a limit is lowered. The tab shows the excess, and new admissions
  are refused until enough runs finish.
- **Recent refusals are in memory.** The list keeps the last 20 and is lost at
  restart.
- **Unpooled sessions are outside the pool's sum.** Verifiers, planners, routine
  steps and the plan branch review use CPU and memory the pool does not count; the
  one-shot helpers carry no budget at all.
- **The preset is per machine.** It is computed from this machine's CPUs and RAM;
  applying it on another machine gives other values, and a stored value is taken
  literally even if the machine has since become smaller.
