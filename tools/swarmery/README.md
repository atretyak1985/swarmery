# Swarmery — control plane

Local control plane for Claude Code agent systems: a single Go daemon + embedded
React SPA. It indexes session transcripts from `~/.claude/projects/` into local
SQLite and serves a live dashboard at `http://localhost:7777`. Fully local — no
cloud, no account, no telemetry.

**Dashboard** — ten places in one sidebar, each for all projects or one
(`/p/<slug>/…`). Walkthrough: [docs/guides/guide-dashboard.md](docs/guides/guide-dashboard.md);
screenshots: [docs/TOUR.md](../../docs/TOUR.md).

- **Today** — the home: this week's loop (Plan → Run → Measure → Learn → Change), what waits on you, what runs now, and the day in detail (wait time, per-project lanes, notable sessions).
- **Inbox** — every decision waiting on the operator: permission requests and `AskUserQuestion`, lessons, advisor recommendations, agent-change proposals, classifier checks. Rules and history at `/approvals/manage`.
- **Sessions** — every session across all projects, day-grouped and live; each opens to **Chat · Timeline · Diffs**. Guide: [docs/guides/guide-sessions.md](docs/guides/guide-sessions.md).
- **Plans** — New plan (Planning Mode) · Plans · Board · Playbooks. A board card you run is dispatched to a headless agent in its own worktree, with a one-phase micro-plan in the project's workspace. Guide: [docs/guides/guide-plans.md](docs/guides/guide-plans.md).
- **Health** — Overview · Agents · Friction · Estimates · Advisor · Cost & tokens over one date range: per-agent scorecards, the friction board, a deterministic advisor with a tracked recommendation lifecycle (`proposed → accepted → adopted → verified`), and cost analytics. Reference: [docs/retro.md](docs/retro.md).
- **Learning** — Lessons · The classifier · Forecast honesty · Proof. Classifier setup: [docs/guides/guide-decisions.md](docs/guides/guide-decisions.md).
- **Knowledge** — a project's Memory, Architecture map, and the Serena / Graphify dashboards.
- **Docs** — the guides and reference docs, rendered in-app.
- **System** — the full Claude config graph across global, project and plugin-cache scopes: Agents · Skills · Plugins · Hooks · Routines · Insights, with lint badges and version history.
- **Settings** — Appearance · Accounts · Notifications · Projects. Only onboarded projects are listed by default; untick *onboarded only* for the rest. A project's own settings (packs, plugin config, account) are at `/p/<slug>/settings`. Appearance → **Language** switches the dashboard between English and Ukrainian (kept per browser, no reload; daemon and agent-written text stays English); adding a string: [web/README.md](web/README.md#adding-a-user-visible-string). Guide: [docs/guides/guide-getting-started.md](docs/guides/guide-getting-started.md).
- **Usage** — the header's `◔` chip and its modal: the operator's live Claude subscription quota (5-hour session, weekly, per-model weekly) read from their own local `claude` login, with a pace marker against elapsed window time. Reference: [docs/usage.md](docs/usage.md).

Design reference: [swarmery-design.md](swarmery-design.md) ·
[UI mockup](docs/design/swarmery-ui-mockup.html).

## Build & run

```bash
make build          # snapshot docs → vite bundle → go:embed → single ./swarmery binary
./swarmery serve    # listens on :7777 (override with SWARMERY_PORT)
# or: make install  # copy into ~/.swarmery/bin + restart the installed service (see below)
(cd web && npm test) # the web app's unit/component tests (vitest + jsdom); swarmery-ci runs them too
```

Under launchd the daemon starts with `PATH=/usr/bin:/bin:/usr/sbin:/sbin`. `serve`
widens its own PATH once at boot with the tool dirs that exist on the machine
(`~/.local/bin`, `~/.npm-global/bin`, `~/bin`, bun/cargo/volta/fnm, the newest nvm
node, `~/.claude/local`, Homebrew, `/usr/local/bin`) so the `claude` it spawns can
start `npx`/`uvx`-based MCP servers. `SWARMERY_SPAWN_PATH=/dir1:/dir2` (bake it
into the plist like any other knob) prepends extra dirs verbatim.

## Install as a service, and upgrading it

`swarmery install` copies **the binary it is run from** to `~/.swarmery/bin/swarmery`,
writes the service definition — a launchd plist on macOS
(`~/Library/LaunchAgents/com.swarmery.daemon.plist`), a `systemd --user` unit on
Linux (`~/.config/systemd/user/swarmery.service`) — with its start command pointing
at that copy, and starts or restarts the service. The hook entries that
`swarmery hooks install` and `swarmery onboard` write into a project's
`.claude/settings.local.json` invoke the same `~/.swarmery/bin/swarmery hook …`
path, never whichever binary happened to run the install. Variables already baked
into the definition survive a re-run (`swarmery install -h` lists the flags that
set them).

That one path is what makes an upgrade a two-step on a machine that runs the
service. Installing a release — `scripts/install.sh`, the one-liner in the repo-root
README — only replaces `~/.local/bin/swarmery` and starts nothing; the service and
the hooks keep running the previous copy under `~/.swarmery/bin` until you re-run
the installer **from the new binary**:

```bash
curl -fsSL https://raw.githubusercontent.com/atretyak1985/swarmery/main/scripts/install.sh | bash
swarmery install        # re-point the service (and with it the hooks) at the new binary
swarmery version        # the build you just installed …
swarmery status         # … and, first line, the build the daemon now runs (GET /api/health "build")
```

`scripts/install.sh` prints that reminder itself when it finds a service definition
on the machine.

From a source checkout, `make install` does the copy-then-rename into
`~/.swarmery/bin` and the restart itself (`launchctl kickstart -k` on macOS,
`systemctl --user restart` on Linux) and prints the build the service came back up
on. It leaves the service definition alone — change baked variables with
`swarmery install --<flag> …`, not with `make install`. With no service loaded yet
it drops the binary in place and names the setup command. The one exception is
the complexity router: with `SWARMERY_ROUTE_PHASERUN` and/or
`SWARMERY_ROUTE_POLICY` set in its environment, `make install` ends in
`swarmery install --route-phaserun=… --route-policy=…` instead of the restart
(see [docs/routing-active.md](docs/routing-active.md)).

### Updating from Settings

A daemon built from source can also update itself: **Settings → Updates** shows
how many new commits in `main` change the daemon, and a button that, after a
confirmation, builds `main` and runs `make install`. It needs the same tools as a
build by hand (git, make, Go, Node) on the service's `PATH`.

- It builds in a clone of its own, `~/.swarmery/source` (about 500 MB after the
  first build), and never touches your checkout.
- A failed build changes nothing. The output is in `~/.swarmery/logs/update.log`.
- No button when the running build has uncommitted changes or a commit `main` does
  not have: the update would drop that code.
- The restart closes dashboard terminals and can interrupt agents.
- Only the dashboard can start it. `swarmery api`, which agents may use, is
  refused (`internal/api/daemon_update.go`).

## Security model

The daemon binds loopback (`--bind 127.0.0.1`). There, reads are open to
whoever can reach it (bound wider, they are not: see **Binding wider**); every
write and upgrade needs a credential — the link token for
non-browser clients, a dashboard session for the browser (below). A browser
also lends the user's loopback reach to every page it renders, so two fences
stand in front of the API (`internal/api/origin.go`). Both derive "this
daemon" from the address it actually listens on, and both are extended only by
`SWARMERY_TRUSTED_ORIGINS` (comma-separated `scheme://host[:port]`;
`swarmery install --trusted-origins …` bakes it into the service definition):

- **Origin.** Every write, the `/api/ws` live stream and the terminal upgrade
  refuse a browser `Origin` other than the daemon's own — scheme, host **and
  port**. A page on `http://localhost:5173` (another dev server, an SSH
  port-forward) is as foreign as one on the internet; opt it in if it must
  drive the daemon (`make dev` does so for the vite dev server). The terminal
  also refuses a request with no `Origin` at all.
- **Non-browser clients authenticate.** A write or a `/api/ws` upgrade that
  carries no `Origin` (the hook shim, `swarmery api`, `swarmery console`,
  `swarmery triage run`, the notch companion) must be signed with the link
  token in `~/.swarmery/link-token` (`Authorization: Swarmery-HMAC …`; the
  token itself never goes on the wire, see `docs/mods-link-protocol.md`), or it
  gets `401`. The legacy `Bearer <token>` form sends the token itself; it is
  deprecated, accepted on a loopback listener only (each answer carries
  `Deprecation: true`, and the first use per process is logged), and removed
  in swarmery-v0.3.0. On loopback, plain reads need no credential. Scripts write through
  `swarmery api <METHOD> <path> [--data …]` instead of raw `curl`.
- **The dashboard authenticates with a session token.** The daemon's own
  `Origin` is no proof of a browser — any local process can send it — so a
  write, the `/api/ws` live stream and the terminal upgrade that carry it
  also need a dashboard session (`X-Swarmery-Session: <token>` on HTTP; the
  subprotocol entry `swarmery.session.<token>` next to `swarmery.v1` on a
  WebSocket, where the daemon selects exactly `swarmery.v1`), or link auth.
  Without one they get `401 {"code":"dashboard_locked"}`. The browser never
  holds the link token: `swarmery open [--session <uuid>] [--port <n>]` (or
  the notch) signs a one-use unlock ticket with it and opens
  `http://127.0.0.1:<port>/#swarmery-unlock=<ticket>` — the daemon's bound
  address literal, never the name `localhost`, which may resolve to `::1`
  first (a daemon bound to another loopback literal is opened with
  `--url http://[::1]:7777`); the dashboard redeems
  the ticket at `POST /api/session/unlock` (valid for 2 minutes, once) for a
  session valid 30 days. The ticket is bound to the origin it opens
  (`http://127.0.0.1:<port>`), and the unlock accepts only that `Origin`: the
  listener's own address literal. A dashboard reached as `localhost` or
  through a `SWARMERY_TRUSTED_ORIGINS` alias is never unlocked (`403`; the
  browser keeps a session per origin, so such a page stays read-only) — open
  the dashboard with `swarmery open`, which uses the literal address. The
  locked banner's **Unlock** button does the same without a terminal:
  `POST /api/session/open` (the listener's own address-literal `Origin`, one
  per 10 s) makes the daemon run its own `swarmery open`, so the ticket goes
  to a new tab of the default browser and never to the caller. Before
  minting a ticket, `swarmery open` and the notch make the listener prove it is
  the daemon (a signed `GET /api/link/health` whose answer must carry a valid
  `X-Swarmery-Sig`): with the daemon down, or another process on its port,
  `swarmery open` exits `2` and the notch opens the plain URL, without a
  ticket. Sessions are stateless HMACs
  under the link token, so `swarmery link token --rotate` signs every
  dashboard out. The URL never appears in a process's argv (which every
  local user can list): `swarmery open` hands the browser the path of a 0600
  launcher page in `~/.swarmery/run/` (0700) that replaces itself with the
  URL, and deletes it about 10 seconds later (a page left behind is swept on
  the next run). `swarmery open --print` prints the URL instead of opening it.
  The daemon logs one line per successful unlock — its time and the remote
  address (`session: dashboard unlocked at <RFC 3339 UTC> from <addr>`), never
  the ticket or the session — so an unlock you did not make shows up in the
  daemon's log. A page that holds a session asks `GET /api/session` at boot and
  whenever a socket is refused before it opened (`204` the session verifies,
  `401 {"code":"dashboard_locked"}` it does not, always `401` on an exposed
  listener); on a `401` it drops the session and shows the locked banner, so
  a rotated link token is noticed without a failed write.
- **Residual risk: the daemon's port while the daemon is down.** The
  dashboard's origin is `http://127.0.0.1:<port>`, not the process behind it.
  A local process that binds the daemon's port while the daemon is not running
  serves pages on that same origin, and those pages can read the session the
  browser stored for it (and use it once the daemon is back). `swarmery open`'s
  listener proof keeps such a process from being handed a fresh ticket, but
  it cannot protect a session already stored. Keep the daemon under its
  service manager (`swarmery install`: launchd on macOS, `systemd --user` on
  Linux) so its port is not left free, and if you suspect it was,
  `swarmery link token --rotate` signs every dashboard out.
- **Binding wider.** `serve --bind` with a non-loopback address refuses to
  start until a link token exists (`swarmery link token` mints it): exposed,
  the daemon must never fall back to trusting a missing `Origin`. Exposed (a
  non-loopback `--bind`, or a connection that arrived on a non-loopback
  address), an `Origin` header proves nothing either — any client can send
  the daemon's own — so an exposed daemon serves only signed clients: every
  `/api/*` request, reads included, must be signed with the link token
  (`Swarmery-HMAC`), or it gets `401`. Only `GET /api/health` and the
  dashboard's static shell (`/`, `/assets/*`, the client-side routes), which
  carry no data, answer unsigned. The `Bearer <token>` form is refused there
  outright (`401`: it would send the token in cleartext), a dashboard session
  is not accepted (and `POST /api/session/unlock` mints none), and the
  terminal (`/api/term/ws`) is refused even for a signed request. The browser
  dashboard therefore cannot load data from an exposed daemon; signed clients
  (`swarmery api`, `swarmery console`) keep working. The notch's reads are
  unsigned today, so point it at a loopback daemon.
- **Host.** Every route — reads included — refuses a `Host` header that does
  not name the daemon: a loopback name or address on the bound port, the
  listener's own address (`--bind 192.168.1.5` is reached as
  `192.168.1.5:7777`), or the host of a trusted origin. This closes DNS
  rebinding, where a page re-points its own name at `127.0.0.1` and reads the
  API as same-origin. Reaching the daemon by any other name or port — a
  hosts-file alias, a reverse proxy that forwards the original `Host`, a
  tunnel on another port — needs that origin opted in, for every client.
  That includes a routine's webhook sender (`POST /api/hooks/routine/…` is
  token-gated and exempt from the Origin fence, not from this one).

Both fences answer `403 {"error": …}` before any handler runs.

### Agent spawn environment

| Env | Values | Default | What it does |
|---|---|---|---|
| `SWARMERY_AGENT_SCRUB_VCS_TOKENS` | `0` \| `off` \| unset | unset (**on**) | Agents spawned through `internal/runcore` (board dispatch, verify, planning, plan runs and phase runs) lose the **environment-carried** code-host tokens `GH_TOKEN`, `GITHUB_TOKEN`, `GH_ENTERPRISE_TOKEN`, `GLAB_TOKEN`, `GITLAB_TOKEN` and the config-dir overrides `GH_CONFIG_DIR`, `GLAB_CONFIG_DIR`, whether they came from the daemon's own env or an account/estate secret store. On by default; `0`, `off`, `false` or `no` opts out and leaves the environment untouched. The daemon's own landing path (`internal/repoprovider`) runs from the daemon process and is never scrubbed. See the notes below the table. |
| `SWARMERY_TEST_WORKERS` | positive integer \| `off` \| unset | `max(1, (CPUs − 2) / SWARMERY_MAX_RUNS)` — 3 on 16 CPUs with the default 4 runs | The test-worker budget of ONE spawned session, sized so `SWARMERY_MAX_RUNS` sessions testing at once fit the machine. Every spawn through `internal/runcore` gets `SWARMERY_TEST_WORKERS=<n>` (read by the PreToolUse hook), `GOFLAGS` with `-p=<n>` appended, and — once the daemon has installed `~/.swarmery/lib/cpu-cap.cjs` at startup — `SWARMERY_CPU_CAP=<n+1>` plus `--require=<that file>` appended to `NODE_OPTIONS`, a preload that caps `os.cpus()` / `os.availableParallelism()`, which is what jest, vitest and playwright size their default pools from. `NODE_OPTIONS` and `GOFLAGS` are appended to, never replaced; a lower value already in the env is kept. `off` injects none of it. An invalid value logs one startup warning and means the default. The boot log says `test worker budget: <n> per session; … (cpus=…, ram=…, max runs=…, source=…)`. A stored setting overrides it (`profile.default.workers` on Settings → Resources) — see [the resource pool guide](docs/guides/guide-resource-pool.md). |
| `SWARMERY_SESSION_MEM_MB` | positive integer (MB) \| `off` \| unset | `floor(RAM_MB × 0.75 / SWARMERY_MAX_RUNS)` — 9216 on 48 GB with 4 runs | The memory budget of one session's whole process tree (claude, its descendants and tagged escapees), carried into every runcore spawn as `SWARMERY_SESSION_MEM_MB` for the hook and the watchdog. Total RAM is read without cgo (`sysctl -n hw.memsize` on macOS, `MemTotal` in `/proc/meminfo` on Linux); when it cannot be read the rule is `off` with a startup warning. The daemon never shrinks a Node heap (`--max-old-space-size` is not injected). An invalid value logs a warning and means the default. A stored setting overrides it (`profile.default.mem_mb`) — see [the resource pool guide](docs/guides/guide-resource-pool.md). |
| `SWARMERY_CMD_TIMEOUT` | Go duration (`45m`, `1h`) \| `off` \| unset | `30m` | The wall-clock limit of one Bash-tool command subtree that runs a test or build runner (jest, vitest, playwright, turbo, nx, tsc, eslint, `go test`); servers started with `run_in_background` and no runner are exempt. Carried into every runcore spawn as `SWARMERY_CMD_TIMEOUT` (the resolved value, e.g. `30m0s`, or `off`). Zero, negative or unparsable values log a warning and mean `30m`. A stored setting overrides it (`cmd.timeout`) — see [the resource pool guide](docs/guides/guide-resource-pool.md). |
| `SWARMERY_MAX_RUNS` | positive integer \| unset | `4` | How many runs (board task runs, phase runs, plan runs, re-verifications) the daemon admits at once; the divisor of the per-session test-worker and memory budgets above. An invalid value logs a warning and means `4`. A stored setting overrides it (`sessions.max`) — see [the resource pool guide](docs/guides/guide-resource-pool.md). |
| `SWARMERY_POOL_WORKERS` | positive integer \| unset | `max(1, CPUs − 2)`, lifted to the default share × `SWARMERY_MAX_RUNS` when that is larger | The test workers all pooled runs may reserve together (`pool.workers`). A run that does not fit is refused with `409 no-free-run-slot`, never queued. An invalid value logs a warning and means the default. A stored setting overrides it — see [the resource pool guide](docs/guides/guide-resource-pool.md). |
| `SWARMERY_POOL_MEM_MB` | positive integer (MB) \| unset | `floor(RAM_MB × 0.75)`, lifted the same way; the memory rule is off when RAM cannot be read | The memory all pooled runs may reserve together (`pool.mem_mb`). Same refusal and fallback as above. A stored setting overrides it — see [the resource pool guide](docs/guides/guide-resource-pool.md). |
| `SWARMERY_NODE_DIR` | a directory holding an executable `node` \| unset | unset — the first `node` on the daemon's PATH as widened by `SWARMERY_SPAWN_PATH` and the spawnpath probes (`~/.local/bin`, `~/.npm-global/bin`, …, `/opt/homebrew/bin`, `/usr/local/bin`) | The ONE `node` every session spawned through `internal/runcore` runs on. Resolved once at boot; its dir is moved to the head of each session's `PATH` (exactly once), so `node`, `npm` and `npx` — MCP servers included — resolve to the same toolchain for the daemon's lifetime. This is deliberately not the login shell's choice (the daemon never runs the login shell): a tool that drops a `node` symlink into `~/.local/bin` wins over Homebrew's, so set this to the dir your terminal's `node` lives in (`dirname $(command -v node)`) when the two differ. A dir without an executable `node` logs a warning and falls back to the PATH. The boot log says `node: <bin> [-> <target>] <version> (source=override\|spawnpath; …)`; each spawn writes the pinned binary, its version, the source and the head of the PATH the child received to `session_runtime`, and `GET /api/sessions/{id}` returns `runtime {nodePath, nodeVersion, pathSource}`. No `node` found: nothing is pinned and `nodePath` is `""`. |
| `SWARMERY_VERIFY_PERMISSION_MODE` | `acceptEdits` \| `auto` \| `bypassPermissions` \| `manual` \| `dontAsk` \| `plan` \| `off` | `SWARMERY_PERMISSION_MODE`, else `dontAsk` when the phase doc declares a Verify block, else `bypassPermissions` | The `--permission-mode` of the read-only verifier (board tasks and `**Verify:**` phases). When the graded contract has a Verify block (`Verify …:` followed by one command per bullet), the verifier runs least-privilege: `dontAsk` with `--allowedTools Read,Grep,Glob`, read-only git (`git diff/log/show/status`) and one `Bash(<cmd>*)` rule per declared command, and its prompt says that a denied check is `inconclusive`, never `fail`. Without a block (every board card) the model picks its checks, so it keeps the fallback `bypassPermissions`. Whatever the mode, the verifier runs with `--disallowedTools Edit,Write,MultiEdit,NotebookEdit` plus the daemon-API rules. `off` omits the flag. An invalid value logs a warning and means the site default. |
| `SWARMERY_REVIEW_PERMISSION_MODE` | as above | `SWARMERY_PERMISSION_MODE`, else `dontAsk` | The `--permission-mode` of the phase and plan reviewers (`**Review:** on`). They run with `--allowedTools Read,Grep,Glob`: a reviewer reads, it never runs a command. They used to share the verifier's knob. |
| `SWARMERY_PLANNING_PERMISSION_MODE` | as above | `SWARMERY_PERMISSION_MODE`, else `dontAsk` | The planner runs in the operator's **primary checkout**, so it gets `dontAsk` with `--allowedTools Read,Grep,Glob,Bash(git log*),Bash(git show*),Edit(//<workspace root>/**)` (a revise run: `Edit(//<its scratch dir>/**)`): it can read anything and write only the plan files. The PROCEED turn, a resume, carries the same list. |
| `SWARMERY_RESUME_PERMISSION_MODE` | as above | the ORIGINAL site's knob (e.g. `SWARMERY_PLANNING_PERMISSION_MODE` for the wizard's PROCEED turn), then this one, then `SWARMERY_PERMISSION_MODE`, then the mode of the run being resumed | A resume inherits the mode and lists of the session it continues: an executor's `bypassPermissions` plus deny list, the planner's or a reviewer's allow-list. A session swarmery did not spawn (an operator's own terminal session) gets **no** permission flag, and no knob can widen it past `dontAsk`/`plan` — never `bypassPermissions`. |
| `SWARMERY_AGENT_DENY_RULES` | `0` \| `off` \| unset | unset (**on**) | The `bypassPermissions` executors (dispatch, phase runs, plan runs, provisioning, executor resumes) carry `--disallowedTools` with `Bash(git push*)`, the MUTATING `gh pr` / `glab mr` subcommands (`create`, `merge`, `close`, `reopen`, `edit`/`update`, `ready`, `review`/`approve`, `comment`/`note` — `view`, `list`, `diff` and `checks` stay allowed) and the daemon-API rules for the daemon's own port. Routines carry the same list WITHOUT the daemon-API rules: an operator-authored routine may drive the daemon — except the resource-pool settings: every executor, orchestrating plan run and routine also carries the pool deny rules (`Bash(swarmery api*resource-pool*)`, its `*/swarmery` path form and its `command swarmery` form), so no session reads or changes the pool settings (see [the resource pool guide](docs/guides/guide-resource-pool.md#who-can-change-the-settings)). No core skill an executor runs reads the daemon API (`area-lessons` is operator-invoked only; headless runs get their lessons in the prompt). Deny rules are the one kind of rule `bypassPermissions` still honours; they match the command as written, so they are a guard, not a sandbox. `0` drops the list. |
| `SWARMERY_REVIEW_TIMEOUT_MIN` | positive integer (minutes) | the verifier's timeout (`SWARMERY_VERIFY_TIMEOUT_MIN`, 15) | The hard kill timer of the read-only reviewer session (`**Review:** on` phases and the plan branch review — see [Reviewing a phase](#reviewing-a-phase)). A reviewer that runs out of time is recorded `inconclusive` / `reviewer-timed-out`. A non-numeric, zero or negative value keeps the default. |
| `SWARMERY_TESTWRITER_PERMISSION_MODE` | as `SWARMERY_REVIEW_PERMISSION_MODE` | `SWARMERY_REVIEW_PERMISSION_MODE`, else `dontAsk` | The `--permission-mode` of the strict test-writer stage (an effective quality of `strict` with `**TDD:** on`): an independent session that writes the phase's failing tests and commits them before the executor starts. It runs on its own allow-list — the read tools, `Write`/`Edit` on the project's `tdd.suites` test globs, the suites' commands and `git add`/`git commit` — and a write outside the globs fails the stage. Read live at every stage. |
| `SWARMERY_TESTWRITER_TIMEOUT_MIN` | positive integer (minutes) | `SWARMERY_REVIEW_TIMEOUT_MIN`, then `SWARMERY_VERIFY_TIMEOUT_MIN`, then 15 | The hard kill timer of the test-writer stage's session, read live at every stage. A stage that runs out of time fails, and the phase goes to the operator with cause `test-writer`; the executor does not start. |

**Headless runs trust the repository's `.claude/`.** A `claude -p` spawn skips the trust dialog and runs the hooks in the repository's `.claude/settings.json` in every permission mode, `dontAsk` and `plan` included (measured on Claude Code 2.1.308). Any repository the daemon spawns an agent in can therefore run code on this machine through its committed hooks, whatever the defaults above say. Register only repositories whose `.claude/` you trust. Note too that a headless run exits 0 even when calls were denied; a denial is visible only in the run's transcript.

Notes on `SWARMERY_AGENT_SCRUB_VCS_TOKENS`:

- **It is not a full credential boundary.** Dropping `GH_CONFIG_DIR`/`GLAB_CONFIG_DIR` sends `gh`/`glab` back to their default config (`~/.config/gh`, `~/.config/glab-cli`) and the system keyring, where `gh auth login` keeps the operator's token, and agents inherit `HOME`. An operator logged in that way is still reachable from an agent.
- **Skills lose access only if the token came from the environment.** Skills that call `gh`/`glab` themselves (`commit-push-pr`, `jira-delivery`) stop working only when their access came from an environment-carried token. A `git push` over SSH is unaffected.
- **Not every spawn goes through `runcore`, so not every spawn is scrubbed.** These paths compose their own env with `claudeacct.SpawnEnvResolved` and are unaffected by the flag:
  - `internal/routines/runner.go` (routines)
  - `internal/api/resume.go` (session resume)
  - `internal/systemspawn/systemspawn.go` (the one-shot system spawns: decide, triage judge, lessons, extract, handoff, improve, retro analysis, trajectory judge, reply extractor, account probe)
  - `internal/provision/runner.go` (provisioning)

The session budget (`SWARMERY_TEST_WORKERS`, `SWARMERY_SESSION_MEM_MB`, `SWARMERY_CMD_TIMEOUT`) is added at the same point as the scrub, after it, so it reaches the same `runcore` spawns and not the four paths above.

The node pin (`SWARMERY_NODE_DIR`) and its `session_runtime` record are applied at the same point, last, and likewise reach only the `runcore` spawns. Claude Code's Bash tool inherits the session's `PATH` (measured: a phase-run session's Bash `PATH` is the daemon's spawnpath order verbatim, plugin `bin` dirs appended), so Bash calls inside a session resolve the pinned `node` too — unless the operator's shell rc files reorder `PATH` in Claude Code's shell snapshot.

## Test worker budget

A test runner given no worker flag sizes its pool from the CPU count (jest and
vitest: cores − 1, playwright: cores / 2, `go test`: one package per core). Two
agent sessions that each "run the tests" on one machine then ask for twice the
machine. The budget gives every session a fixed share and enforces it in four
layers: a core-plugin hook that rewrites the command before it runs, the
daemon's spawn environment, a daemon watchdog that stops a command that still
breaks the budget, and a teardown that kills what a session left behind.

**The budget.** Per session, sized so that `SWARMERY_MAX_RUNS` sessions testing
at once fit the machine:

| Budget | Formula | 16 CPUs, 48 GB, 4 runs | Override |
|---|---|---|---|
| Test workers | `max(1, floor((CPUs − 2) / SWARMERY_MAX_RUNS))` | 3 | `SWARMERY_TEST_WORKERS=<n>` \| `off` |
| Memory of the session's process tree | `floor(RAM_MB × 0.75 / SWARMERY_MAX_RUNS)` | 9216 MB | `SWARMERY_SESSION_MEM_MB=<n>` \| `off` |
| Wall clock of one test/build command | 30 minutes | 30m | `SWARMERY_CMD_TIMEOUT=<duration>` \| `off` |

Set these on the daemon (the launchd plist or systemd unit, like every other
`SWARMERY_*` knob); they are read once at startup and logged as
`test worker budget: <n> per session; memory: <m> MB per session tree; command timeout: <d> (cpus=…, ram=…, max runs=…, source=…)`.
`off` switches that one rule off. The [Agent spawn environment](#agent-spawn-environment)
table above has the exact parsing rules.

**What a daemon session receives.** Every spawn through `internal/runcore`
gets `SWARMERY_TEST_WORKERS`, `SWARMERY_SESSION_MEM_MB`, `SWARMERY_CMD_TIMEOUT`,
`GOFLAGS` with `-p=<n>` appended, `SWARMERY_CPU_CAP=<n+1>` and
`--require=~/.swarmery/lib/cpu-cap.cjs` appended to `NODE_OPTIONS` (a preload
that caps `os.cpus()` and `os.availableParallelism()`, which reaches runners
nested under `pnpm → turbo → jest` that no flag can reach),
`SWARMERY_RUN_SESSION=<uuid>` (the teardown tag) and the pinned `node` dir at
the head of `PATH`. `NODE_OPTIONS` and `GOFLAGS` are only appended to; a lower
value already in the environment is kept. The daemon never sets
`--max-old-space-size`.

**The hook** (`plugins/core/hooks/test-worker-budget.sh`, Bash `PreToolUse`).
It reads the command an agent or any of its subagents is about to run,
including package-manager scripts (`npm test`, `pnpm run test`, `yarn`, `bun`)
whose `package.json` script starts jest, vitest or playwright, and `turbo` / `nx`
runs. It rewrites the command to carry the limit, for example
`npm test` → `npm test -- --maxWorkers=3` and `pnpm turbo run test` →
`pnpm turbo run --concurrency=1 test -- --maxWorkers=3`, through `updatedInput` without a
permission decision, so the rewrite never widens permissions. When no safe
rewrite exists it blocks (exit 2) with the corrected command in the message.
Three more rules ride on the same rewrite:

- **Heap before parallelism.** When `--max-old-space-size × processes` exceeds
  the memory budget, the hook lowers workers first, then turbo/nx task
  concurrency, down to 1 each, and keeps the requested heap (a smaller heap can
  fail `tsc` or a test, which would change the results). Only when one parent
  and one worker at that heap still exceed the budget does it block, naming the
  requested heap, the budget and the largest heap that fits.
- **Inline `NODE_OPTIONS`.** `NODE_OPTIONS=… <cmd>`, `export NODE_OPTIONS=…`
  and `env NODE_OPTIONS=… <cmd>` replace the session value, which would drop
  the daemon's preload. The hook appends every daemon entry the inline value
  lacks, keeping the command's own entries and quoting.
- **Outside the daemon** (an interactive session in a project that enables
  `core@swarmery`) the hook uses a local default of
  `max(1, floor((CPUs − 2) / 4))` workers, merges nothing, and checks heaps only
  when the operator exported `SWARMERY_SESSION_MEM_MB` in their own shell.
  `SWARMERY_TEST_WORKERS=off` in that shell switches the hook off.

**The watchdog** (`internal/procbudget`). Every 2 s the daemon takes one
`ps` snapshot and sums each session's process tree: the descendants of its
`claude` process plus any process carrying its `SWARMERY_RUN_SESSION` tag. A
breach must hold for two samples in a row. It then stops only the offending
Bash-tool command (the shell that `claude` started, and everything under it):
SIGTERM, then SIGKILL after 5 s. The session itself keeps running. The
offender is the command with the most workers, the most memory, or the one
whose runner passed `SWARMERY_CMD_TIMEOUT`. A breach with no test or build
runner in it is logged once and never acted on, and a `run_in_background`
server with no runner is exempt from the time limit. Interactive sessions are
sampled for the dashboard only; `SWARMERY_WATCHDOG_INTERACTIVE=1` on the daemon
opts them into enforcement at the daemon's default budgets.

**The limit notice** (`plugins/core/hooks/test-budget-notice.sh`, Bash
`PostToolUse` and `PostToolUseFailure`). A command the watchdog stops ends in a
non-zero exit that looks like an ordinary crash. Before it signals, the
watchdog appends one JSON line to
`${SWARMERY_RUN_DIR:-~/.swarmery/run}/<uuid>/limit-events.jsonl`
(`{"ts","limit":"workers|memory|time","observed","budget","unit","command","rerun","pid"}`).
The hook is active only when the daemon has set `SWARMERY_RUN_SESSION`; it
renames the file before reading it, so each event is delivered once, and hands
the agent the message, including a command to rerun within the limit, as
`additionalContext`. With nothing pending it costs one `[ -s file ]` test. The
delivered files stay beside it as the record of what the agent was told. The
watchdog and the hook both honour `SWARMERY_RUN_DIR`.

**Teardown.** When a daemon session ends, times out or is stopped, and when an
adopted run's process disappears, the daemon kills the processes that provably
belong to it: the run's process group (as before), a snapshot of its process
tree taken before the group kill, and every process whose environment carries
the exact entry `SWARMERY_RUN_SESSION=<uuid>` (read from the process table, not
from argv or paths, since worker argv can name the main checkout). SIGTERM,
then SIGKILL after 3 s. A process's start time is re-checked before each signal,
so a reused pid is skipped; the daemon, its parent and pid 1 are never
signalled; a failed scan kills nothing.

**Node.** A tool that drops a `node` symlink into `~/.local/bin` wins over
Homebrew's on the daemon's `PATH`, because the daemon never runs the login
shell, so sessions could run on a different `node` than the operator's
terminal. The daemon resolves `node` once at boot and puts its dir first on
every session's `PATH`; set `SWARMERY_NODE_DIR` (see the table above) to pick
the dir yourself. Each session's `node` path, version and source are recorded
and returned by `GET /api/sessions/{id}` as `runtime`.

**Dashboard.** A running session the watchdog has stats for shows a chip with
its process count, workers against the budget and memory; it turns amber over
budget. The sessions API carries the same data as `procTree`.

**Checking a project.** `swarmery check test-limits [--project <dir>] [--json]`
(and `GET /api/projects/{id}/test-limits`) lists the places in a project that
start test workers with no limit: jest, vitest and `playwright test` calls in
`package.json` scripts, runner configs without `maxWorkers` / `workers`, a
`turbo.json` whose scripts pass no `--concurrency`, an `nx.json` without
`parallel`. It only reads files; it changes nothing.

**Which sessions are affected.**

| Session kind | Hook (core plugin) | Daemon env (workers, memory, timeout, PATH) | Watchdog | Notice | Teardown | Dashboard tree stats |
|---|---|---|---|---|---|---|
| Daemon-dispatched `claude -p` (board dispatch, phase and plan runs, verify, planning) and its subagents | yes, if the project enables `core@swarmery` | yes | yes | yes | yes | yes |
| Interactive session in a project with `core@swarmery` enabled, and its subagents | yes, local default budget; `SWARMERY_TEST_WORKERS=off` opts out | no | no, unless the daemon sets `SWARMERY_WATCHDOG_INTERACTIVE=1` | no | no — not a Swarmery session | read-only, when its pid is known |
| Interactive session without the core plugin | no | no | no | no | no | read-only, when its pid is known |

**Known gaps.**

- An interactive session opted in with `SWARMERY_WATCHDOG_INTERACTIVE=1` can be
  stopped by the watchdog but gets no notice: it carries no
  `SWARMERY_RUN_SESSION`, so the notice hook stays inactive. The agent sees only
  the non-zero exit.
- Routines, session resume, the one-shot system spawns and provisioning build
  their own environment, so they carry no tag or node pin (same boundary as the
  token scrub), and no budget — except a routine's `ai-prompt` step, which is
  told the `default` profile's budget (see the resource pool guide).
- A `package.json` script that sets `NODE_OPTIONS=` itself drops the preload;
  the hook sees only the command the agent typed, not the script body. The
  watchdog still enforces the tree total.
- turbo's strict env mode strips `SWARMERY_CPU_CAP`, so for multi-task turbo
  commands that fall back to the preload it may not reach jest. The hook's
  `--concurrency=1` rewrite and the watchdog still apply.
- When the preload prefix is the only layer that can reach a command, it
  changes the command's leading tokens, so an allow-listed command can prompt
  for permission in an interactive session (fails closed).
- The hook's cheap pre-filter lets through payloads over 64 KB, and a runner
  name preceded by CR, FF or VT, without checking them (fails open).
- vitest's `threads` pool workers are threads, invisible to `ps`; a vitest main
  process counts as one worker.
- Teardown misses an escaped process that cleared its environment when the
  session ends on its own (the tree snapshot is taken only on a stop), an
  escaped Apple platform binary on macOS (its environment cannot be read),
  adopted runs started by a daemon from before the tag existed, other OS users'
  processes, and every platform but macOS and Linux.
- `swarmery check test-limits` has no rule for `go test ./...` yet.

## Backup & restore

The daemon's operational database (`~/.swarmery/swarmery.db` by default — sessions,
approvals, cost-tracking, the config-registry graph) is the one piece of local
state with no external source of truth. Snapshot it with:

```bash
swarmery backup                       # → ~/.swarmery/backups/swarmery-<timestamp>.db
swarmery backup --out /path/to/snap.db
```

`backup` uses SQLite `VACUUM INTO`, so it is **safe to run while the daemon is
serving** (brief read lock, no downtime) and yields a single self-contained file
with no `-wal`/`-shm` sidecars. Schedule it from cron/launchd for a rolling
history.

**A pre-migration snapshot must not come from `swarmery backup` of a newer
binary.** `backup` opens the source through `store.Open`, which applies any
pending migration as a side effect — so it would snapshot the already-migrated
shape. Before installing a binary that adds a migration, take the snapshot with
`sqlite3 ~/.swarmery/swarmery.db "VACUUM INTO '<path>'"` (or with the OLD binary's
`swarmery backup`).

## Switching accounts

Two terminal commands move work between Claude Code accounts. Neither contacts
the daemon; both read the database through a no-migrate handle.

```bash
swarmery account switch <key> [--estate <root>] [--force] [--clear-pins] [--dry-run]
swarmery account move-session <uuid> --to <key> [--from <key>] [--cwd <path>] \
    [--project-dir <name>] [--force] [--overwrite] [--dry-run]
```

- `switch` re-binds a whole **declared estate** (a root whose
  `.claude/settings.local.json` carries `swarmery.estate`) to `<key>`. It refuses
  a path under no estate (use `swarmery account use <key> --path <dir>` for one
  directory), and refuses an account whose quota headroom is unknown — no fresh
  `account_quota` row — unless `--force`. Descendant pins are listed as
  *redundant* (same account as the estate) or *disagreeing* (a deliberate
  override, never cleared); `--clear-pins` sweeps redundant pins only on a run
  that keeps the payer (`switch <current-key> --clear-pins`). The estate's
  credential store is reported as a count, never a name or a value.
- `move-session` finds `<uuid>.jsonl` under the source account's
  `projects/*/`, copies it, its `<uuid>/` directory and the project `memory/`
  into the same-named directory of `<key>`'s config dir (never moving),
  re-points the session's `sessions.account`, and prints the resume command.
  Identical destination files (size + SHA-256) are left alone; a destination
  file that DIFFERS refuses the whole move, listing every such path, unless
  `--overwrite`, which first renames each to `<name>.pre-move-<UTC timestamp>`.
  Files land via temp file + fsync + rename; symlinks are never copied (listed
  as refused/skipped), and a symlinked destination directory refuses the move.
  Re-running a finished move is a one-line no-op. The directory name is located
  on disk, never computed from the session's cwd. A live session is refused
  unless `--force`.

The headroom `switch` gates on is recorded by the daemon's **quota poller**:
every `SWARMERY_QUOTA_INTERVAL` (default `10m`; `0` or `off` disables it, with
one log line and no requests) it reads each account's usage windows into
`account_quota`. A failed read writes nothing, so absence stays "unknown".
Usage-limit hits are recorded in `account_limit_hits` from transcript error
records as they are ingested.

## Retention (prune)

Old sessions' raw rows (turns/events/file_changes) can be rolled up into
`daily_rollups` and deleted — session headers stay browsable (`pruned=1`) and
analytics keeps counting the pruned days from the rollups:

```bash
swarmery prune --older-than 90d --dry-run   # count ONE pass per table (recommended first)
swarmery prune --older-than 90d             # roll up + delete + VACUUM, one bounded pass
```

`--older-than <Nd>` is required; prefer stopping the daemon first (prune
deletes rows and VACUUMs the same WAL).

**One invocation is one bounded pass.** Both the real run and `--dry-run` are
capped at **300 sessions** (`internal/prune.MaxSessionsPerPass`): the store runs
a *single* SQLite connection, so an unbounded pass over a real backlog is a
multi-minute all-or-nothing transaction that every HTTP handler and every ingest
write queues behind — and killing it rolls the whole thing back, so a restart
loop makes no forward progress at all. When more sessions are waiting than one
pass can take, the CLI says so and you run it again:

```
  capped at 300 sessions this pass — more remain; run again to continue the backlog
  note: each pass ends with its own VACUUM (a full rewrite of the database file), so a multi-pass drain pays that rewrite once per run
```

Two consequences worth planning around:

- **`--dry-run` reports the bounded slice, not your backlog.** `sessions marked:
  300` alongside the capped line means "at least 300", never "exactly 300".
  There is no flag that counts the whole backlog; ask SQLite directly instead.
  This is a plain `SELECT` — it changes no data, and it is safe to run while the
  daemon is serving (WAL readers do not block the writer):

  ```bash
  cutoff=$(date -u -v-90d +%Y-%m-%dT%H:%M:%S.000Z)   # GNU: date -u -d '90 days ago' +…
  sqlite3 ~/.swarmery/swarmery.db \
    "SELECT COUNT(*) FROM sessions
      WHERE pruned = 0 AND ended_at IS NOT NULL AND ended_at < '$cutoff';"
  ```

  Divide by 300 to get the number of passes still owed. Use the same window here
  and in `--older-than`, or the two numbers describe different backlogs.

  Two things *not* to reach for:

  - `swarmery backup`, to get a scratch copy to count on. It opens the source
    through `store.Open`, which applies pending **migrations** to your live
    database as a side effect. It is the right tool for snapshots (see
    [Backup & restore](#backup--restore)), not for a read-only question.
  - A `?mode=ro` URI, to make the read explicitly read-only. The database is in
    WAL mode, and SQLite cannot create the `-shm` file a WAL connection needs
    when it is opened read-only — so on a cleanly-closed store (no `-wal`/`-shm`
    sidecars present) it fails with `unable to open database file (14)` rather
    than answering.
- **Each pass VACUUMs.** VACUUM rewrites the *entire* database file, so draining
  a 5,000-session backlog is 17 invocations and 17 full-file rewrites — not one
  delete plus one VACUUM. On a large store, schedule the drain accordingly, or
  let the daemon's daily tick do it: the tick never VACUUMs (see below), so it
  costs no rewrites, it just does not reclaim the space either.

### Scheduled prune (the daemon)

The CLI above is the manual, one-off path. While `swarmery serve` is running it
also prunes **once a day**, on the same maintenance tick as revision retention,
so telemetry no longer grows without bound if nobody remembers to run the CLI:

```bash
SWARMERY_RETENTION_DAYS=60   # default; 0 disables scheduled pruning entirely
```

Values `1..13` are raised to `14` with a warning: `/api/projects/health` reads
live tables only (never `daily_rollups`) for its week-over-week comparison, so a
shorter window would make `costPrevWeekUsd` silently go null.

Three differences from the CLI, all deliberate:

- **The first pass is delayed 5 minutes after startup** (`prune.FirstTickDelay`),
  then it repeats every 24h. Startup is exactly when ingest is replaying
  transcripts over the store's single SQLite connection, and a prune fired
  inline there contends with that replay — on a large store the operator gets an
  unresponsive dashboard and no log line for minutes. So **"I restarted the
  daemon and nothing pruned" is correct behaviour for the first five minutes**,
  and a restart cycle shorter than five minutes never prunes at all: each restart
  resets the timer. If you are waiting on retention, either wait out the delay
  (the `retention prune:` line below is the confirmation) or run the CLI, which
  has no such delay. Startup-time messages — `retention prune: disabled` and the
  `SWARMERY_RETENTION_DAYS` clamp warning — are *not* delayed: the window is
  resolved immediately, only the work is deferred.
- The daemon **never VACUUMs**. VACUUM rewrites the whole database file and
  blocks every writer; the daemon is a live writer. Space is reclaimed on the
  next manual `swarmery prune`, not by the daily tick.
- It logs one line per pass even when nothing expired, because at one line a day
  that line is the only evidence retention is alive:

```
retention prune: sessions=191 turns=34228 events=43446 file_changes=4559 rollups=180 (cutoff 2026-07-20T09:35:34.849Z)
retention prune: capped at 300 sessions/pass — backlog remains, continuing next pass
retention prune: disabled
```

The tick is bounded by the same 300-session cap as the CLI, so on a large
backlog it drains ~300 sessions **per day** and logs the `capped` line until it
catches up. That line means candidates genuinely remain beyond this pass; its
absence means the daemon is caught up. To drain a big backlog faster, run the
CLI repeatedly (accepting one VACUUM per pass) rather than waiting on the tick.

**Restore** is stop-copy-start (SQLite has no live in-place restore):

```bash
swarmery uninstall          # or: launchctl stop … / kill the `swarmery serve` process
cp ~/.swarmery/backups/swarmery-<timestamp>.db ~/.swarmery/swarmery.db
rm -f ~/.swarmery/swarmery.db-wal ~/.swarmery/swarmery.db-shm   # drop stale WAL sidecars
swarmery install            # or restart `swarmery serve`
```

## Rollback

Releases are cut by merging a PR that raises `Version` in
`internal/version/version.go`, or by pushing the matching `swarmery-v*` tag (see
[`.github/workflows/swarmery-release.yml`](../../.github/workflows/swarmery-release.yml)).
Either publishes versioned binaries + `SHA256SUMS` on a GitHub Release. To roll a
local build back to a known-good version:

```bash
git checkout <last-good-tag>   # e.g. swarmery-v0.1.0  (git tag -l 'swarmery-v*')
make build
```

Back up the database **before** upgrading (above) whenever the new version adds a
schema migration, because there is no way back through the schema itself.
Migrations are forward-only and an older binary does **not** refuse a newer
database: `store.Open` only checks that the migrations it embeds are recorded in
`schema_migrations`, ignores the newer rows, and starts on whatever schema is
there. A migration that merely added tables or columns goes unnoticed; one that
renamed, dropped or constrained something the older code touches surfaces later as
runtime SQL errors (`no such column`, `NOT NULL constraint failed`) on the affected
pages and ingest paths, not as a refusal at startup. To roll back cleanly, restore
the pre-upgrade snapshot (stop-copy-start, above) rather than running the older
binary on the migrated database.

## Excluding throwaway projects

Spike/e2e runs under `/tmp` would otherwise pollute the dashboards. The
`--exclude-projects` flag (env `SWARMERY_EXCLUDE`, default
`/tmp/*,/private/tmp/*`) takes comma-separated path globs; a cwd is excluded
when a glob matches it or any ancestor directory. Both tracking channels
honor it:

- the **JSONL scanner** skips matching project dirs on backfill, rescan, and
  fsnotify tail — deleted data cannot rescan itself back in;
- the **hooks channel** still serves permission requests from excluded cwds
  (the fail-open decision flow is untouched: the daemon answers 204 and the
  shim falls back to the native dialog), but persists no session/project rows.

Exclusion gates row *creation* only — rows that already exist are never
deleted by code; remove them with a one-off SQL cleanup. Set
`SWARMERY_EXCLUDE=''` to disable.

## Reviewing a phase

A phase doc opts into an independent code review with one header row:

| Doc header | Values | Default | What it does |
|---|---|---|---|
| `**Review:**` | `on` \| `off` (synonyms `yes`/`true`, `no`/`false`/`none`) | `off` | After the run settles `done` or `partial`, and before the verifier, a second read-only headless session (core's `code-reviewer` contract, opus) reads the phase doc and the run's diff and answers with `P0`/`P1` findings and one `VERDICT:` line. It runs with `--disallowedTools Edit,Write,MultiEdit,NotebookEdit,Bash`, and the worktree is fingerprinted before and after: any change voids the verdict as `inconclusive` / `reviewer-mutated-tree` and the tree is restored. A `fail` appends `## Review findings (<date>)` to the doc and re-runs the phase once (`review_fix_round` 0 → 1); a second `fail` is recorded and nothing more re-runs. An unrecognised value logs a warning and means `off`. |

When every phase of a plan has finished, one **plan branch review** reads all
the phases' run branches together, focused on the seams between phases. It is
advisory: it never blocks, never re-runs, and lands in the Inbox under
**reviews** until acknowledged. The same tips are reviewed once; a moved tip is
a new review. Every review is a `phase_reviews` row (migration 0106); the
phase panel's **Runs** tab shows the phase's latest one.

| Route | What it returns |
|---|---|
| `GET /api/reviews?scope=phase\|plan&unacked=1[&taskId=N][&limit=N]` | Review rows, newest first (`limit` default 100, max 500); 400 on a bad value. The Inbox reads `?scope=plan&unacked=1`. |
| `POST /api/reviews/{id}/ack` | Stamps `ackedAt` (idempotent) and returns the row; 404 unknown, local origin only. |
| `GET /api/epics/{taskId}/phases/{phaseId}/reviews` | The phase's own reviews, newest first; 404 when the phase is not in that plan. |

## Landing a phase

A finished plan phase (or a reviewed board card) lands from the dashboard: a
push sends its run branch to `origin`, and the change-request action also opens
a pull request on GitHub or a merge request on GitLab (GitLab.com and
self-hosted). Every label the UI shows — "Open PR" / "Open MR", "PR #12" /
"MR #12" — comes from the provider the daemon detected (the API's `terms`),
never from a guess in the browser.

The operator guide, [docs/landing.md](docs/landing.md), covers the lifecycle
(none → ready → pushed → pr_open → merged, or returned), the three Review
buttons, every 409/422 code with its remedy, and what is deferred. Signing the
daemon in is covered in [docs/vcs-login.md](docs/vcs-login.md). To keep agents
from seeing environment-carried VCS tokens, see `SWARMERY_AGENT_SCRUB_VCS_TOKENS`
under [Agent spawn environment](#agent-spawn-environment).

**Requirements.** `git` on the daemon's PATH, plus the host's CLI: `gh` ≥ 2.40
for GitHub, `glab` ≥ 1.40 for GitLab. The daemon uses the CLI's own login
(`gh auth login --hostname <host>` / `glab auth login --hostname <host>`); the
project banner names the exact command when it is missing or expired.

**Signing in from the dashboard.** Instead of the CLI login, the banner's
*Sign in* gives the daemon a token of its own — an OAuth device code entered
in any browser, or a pasted personal access token — stored in
`~/.swarmery/secrets/vcs-<host>.env` (0600). The device code needs an OAuth
application registered once per host and its client id; see
[docs/vcs-login.md](docs/vcs-login.md) for the registration steps, where the
token lives and how to revoke it.

| Variable | Default | Effect |
|---|---|---|
| `SWARMERY_GITHUB_CLIENT_ID` | unset | Client id of a GitHub OAuth App with Device Flow enabled; enables the device-code sign-in for GitHub hosts. Overridden per host by `swarmery.vcs.clientIds.<host>` in `.claude/settings.local.json`. |
| `SWARMERY_GITLAB_CLIENT_ID` | unset | Application id of a non-confidential GitLab application with scope `api`; enables the device-code sign-in for GitLab hosts. Same per-host override. |

**How the provider is detected** — first match wins, read from `origin`:

1. `vcs.provider` in the project's config (below) — `github` or `gitlab`;
2. the host itself: `github.com` → GitHub, `gitlab.com` → GitLab;
3. an SSH remote's alias resolved through `ssh -G <alias>` (your
   `~/.ssh/config`), and the providers' port-443 endpoints
   (`ssh.github.com`, `altssh.gitlab.com`) mapped to their canonical hosts;
4. a probe of an unknown HTTPS host's `GET /api/v4/version` — an answer means
   self-hosted GitLab (the probe never guesses GitHub: GitHub Enterprise hosts
   are configured explicitly with `vcs.provider: "github"`);
5. otherwise the banner asks once — *"Which service hosts `<host>`?"* — and
   stores the answer as `swarmery.vcs.provider` in
   `.claude/settings.local.json` (`PUT /api/projects/{id}/vcs/provider`).

**Configuration.** Shared defaults live in the `vcs` block of
`.claude/project.json`; `.claude/settings.local.json` overrides any key per
machine under `swarmery.vcs`:

```jsonc
// .claude/project.json (committed)
{ "vcs": { "provider": "gitlab", "baseBranch": "main" } }

// .claude/settings.local.json (local, wins per key)
{ "swarmery": { "vcs": {
  "provider": "gitlab",       // github | gitlab
  "baseBranch": "develop",    // change-request target; empty = the host's default branch
  "allowPushToBase": false    // let a run branch that IS the base branch be pushed
} } }
```

| Key | Default | Effect |
|---|---|---|
| `swarmery.vcs.provider` / `vcs.provider` | auto-detect | Pins the provider (`github` \| `gitlab`). |
| `swarmery.vcs.baseBranch` / `vcs.baseBranch` | host's default branch | Target branch of the PR/MR. |
| `swarmery.vcs.allowPushToBase` / `vcs.allowPushToBase` | `false` | Without it, landing a run branch that is the base branch is refused (409). |
| `swarmery.vcs.clientIds.<host>` | unset | OAuth client id for the device-code sign-in on that host; wins over `SWARMERY_GITHUB_CLIENT_ID` / `SWARMERY_GITLAB_CLIENT_ID`. |

`vcs.forkRemote` is reserved: the fork workflow is not supported yet, and a
project that sets it is refused (409) rather than pushed somewhere surprising.

**What the daemon never does.** A push is never forced and never retried (a
diverged remote branch is a 422 that tells you how to rebase), and merge policy
stays with you on the PR/MR page: `--force`, `--squash` and
`--remove-source-branch` are never passed. Every failure answers 422 with the
exact command that finishes the job by hand; tool output is passed through
redaction, so a token a CLI echoes (`ghp_…`, `glpat-…`) never reaches the
browser.

**Status and merge.** Once a phase's PR/MR is open, the daemon reads its
status every 3 minutes (first pass 30 s after boot; up to 20 change requests
per tick, the longest-unread first) with `gh pr view` / `glab mr view`, and the
Review tab shows it as chips — CI, review, state — with a **Refresh** button
(`POST /api/epics/{taskId}/phases/{phaseId}/landing/refresh`) for an
immediate read. When the change request merges, the phase moves to `merged` and
its landed date is the merge time. A change request closed without merging keeps
the phase at `pr_open`, with a `closed` chip: what that means for the phase is your call. The
daemon never deletes a branch and never ticks a criterion on merge. A
rejected credential marks the project's sign-in expired, so the banner asks for
a fresh login.

| Env | Values | Default | What it does |
|---|---|---|---|
| `SWARMERY_LANDPOLL_INTERVAL` | Go duration (`5m`, `1h`) \| `0` | `3m` | How often the daemon reads open PR/MR status. `0` disables the poller (the Refresh button still works); an invalid value falls back to `3m` with a boot warning. The boot log says `landpoll: every 3m0s` or `landpoll: disabled`. |

## Resource pool

Every run the daemon starts — board task runs, phase runs, plan runs and
re-verifications — reserves a share of one machine-wide pool before it starts:
one session from `sessions.max`, its kind's test workers and its kind's memory.
A run that does not fit is refused at once with `409 no-free-run-slot` (never
queued) and the budget a run is told is fixed for its lifetime. Verifiers,
planners and routine `ai-prompt` steps carry a budget but reserve nothing;
interactive sessions are never admitted or limited by the pool.

The settings (stored > env > default) live on the dashboard's **Settings →
Resources** tab, operator-only: no agent session and no `swarmery api` call can
read or change them. Every key, its env variable, default, bounds, the
recommended preset, the phase-doc `**Resources:**` row and the known limitations
are in [docs/guides/guide-resource-pool.md](docs/guides/guide-resource-pool.md).

## Daemon settings

Every `SWARMERY_*` key the daemon reads is listed on **Settings → This machine → Daemon
settings**, with its effective value, its source (stored > env > default) and its
reload mode (`live` on the next read, `restart` after a daemon restart). Editable
keys are changed there and recorded in a change log; binaries, paths, trust and
credentials (`CLAUDE_BIN`, for example) stay environment-only, and secrets show
only set/unset. The full catalogue — every key at every scope (machine, project,
phase), its type, default, reload mode and editability — is generated into
[docs/settings.md](docs/settings.md) by `go run ./cmd/settingsdoc`; `make test`
fails when it drifts.

## Notifications (webhook)

`--notify-url` (env `SWARMERY_NOTIFY_URL`) turns on an outbound webhook;
`--notify-template` picks the body shape (`generic`, `ntfy`, `telegram`).
`--notify-events` (env `SWARMERY_NOTIFY_EVENTS`) chooses what is sent — any
comma-separated mix of `approval_requested`, `approval_expired`,
`session_completed`, `session_error`, `plugin_drift`, `phase_surprise`,
`run_needs_operator`, `phase_stalled`. The default is `approval_requested,run_needs_operator`:
the two moments a human is blocking work (a pending tool approval, a headless
run that stopped to ask the operator). An explicit value **replaces** the
default rather than extending it, so keep both names in the list when adding
others. `approval_expired` also fires for approvals a daemon restart orphaned
(the hook died with the old process, so the request can no longer be answered
from the dashboard) — the body says so, and the answer belongs in the terminal.

`phase_stalled` comes from the stalled-phase detector (below): exactly one
event per (phase, reason), with `{taskId, phaseId, stage, reason,
sinceMinutes, sessionUuid}` on the generic JSON body beside the usual
title/body.

### Stalled phases

Every 60 s the daemon looks at each plan phase with a stage in flight and finds
the **active** one — the executor while the run is running, else the reviewer
whose verdict is not recorded yet, else the verifier whose verification is still
running — then flags it as stalled when:

- **no-turns** — its session is open but has produced no turn for
  `stallMinutes` (`config/guards.json`, default 20). A phase doc whose header
  names a playbook with an override (`**Playbook:** long-tests`, 60 min by
  default) gets that threshold instead;
- **ended** — its session is over but left nothing behind: the executor no
  Completion Report on a run that never settled, the reviewer no verdict, the
  verifier no finished verification record;
- **permission-pending** — a permission request of that session has waited
  longer than `stallMinutes`.

A stall shows as a «stalled: <stage> — <reason> <N min>» badge on the phase card
and as a `stalled_phase` item in **Needs you** (a permission-pending one is folded
into the approval it waits on, with an «open phase» link), and fires one
`phase_stalled` webhook. The `stall_notices` table is the dedupe ledger: a row
per (phase, reason) while the condition holds, cleared when it clears, so a
recurrence notifies again. Notification only — nothing is restarted or killed.

| Env | Values | Default | What it does |
|---|---|---|---|
| `SWARMERY_STALL` | `0` | on | `0` disables the detector. The boot log says `swarmery stall detector started (…)` or `… disabled`. |
| `SWARMERY_GUARDS` | path to a JSON file | embedded `config/guards.json` | Replaces the whole guards document (`stallMinutes`, `playbookOverrides`, …). An unreadable or incomplete file disables the detector with an error in the boot log rather than falling back. |

## Complexity routing

Before a board card or a plan phase spawns, the daemon scores how complex it is
(prompt size, dependencies, risky paths, the planner's forecast, project
history), maps the score to a tier `S`/`M`/`L`/`XL`, and picks a **model**,
**effort** and — for cards — **playbook** from a per-tier policy
(`internal/route`). Every pick is written to `route_decisions` with its signals,
score, reasons, what actually ran and which rung won; outcomes, verify verdicts
and cost are joined in lazily. Learning → **Forecast honesty** → **routing** (`/learning?tab=honesty`) shows the
per-tier and per-model outcome and cost; a group stays hidden until it has 20
runs.

| Env | Values | Default | What it does |
|---|---|---|---|
| `SWARMERY_ROUTE_DISPATCH` | `off` \| `shadow` \| `active` | `shadow` | Board-card dispatch. `shadow` records the pick and changes nothing; `active` applies it where nobody chose explicitly; `off` skips the router entirely. An invalid value logs a warning and means `shadow`. |
| `SWARMERY_ROUTE_PHASERUN` | `off` \| `shadow` \| `active` | `shadow` | Plan phase runs, same semantics. Bake it with `swarmery install --route-phaserun <mode>`; `install` refuses any other value. |
| `SWARMERY_ROUTE_POLICY` | absolute path to a JSON file | unset (in-code `DefaultPolicy`) | Overrides weights, tier cut-offs and per-tier picks; the file is decoded on top of the defaults, so it names only what it changes. Shared by both surfaces and re-read on every run. A set path that cannot be read or parsed is an error: the router records nothing and spawns keep their `off` values. Bake it with `swarmery install --route-policy <path>`, which refuses a relative path or a file that does not load. `config/route-policy.phaserun.json` is the shipped phase-run policy. |

In `active` the route pick takes the slot just above the env/default rung and
never beats an explicit choice:

- dispatch model: card → playbook `model:` → **route** → default;
  effort: **route** → `SWARMERY_DISPATCH_EFFORT` → default;
  playbook: card → **route** (else the old length/deps heuristic; `review-heavy`
  is never picked automatically);
- phase model / effort: request → doc `**Model:**` / `**Effort:**` → **route**
  → env → default.

`applied=1` on a row means *any* route rung won (model, effort or playbook);
`won_rung` names the rung that won the **model** ladder only. Because route
effort is the top dispatch effort rung, every `active` dispatch row is
`applied=1`. `haiku` resolves to its full model ID inside `internal/route`; it
is deliberately not offered in the planner's model picker.

A card's cost sums every playbook stage's session inside the run's window
(explicitly linked sessions only). Known limit: the composer's resume takes its
effort from `SWARMERY_RESUME_EFFORT`, not from the routed effort.

### Shadow → active runbook

1. Leave both surfaces on `shadow` (the default) for at least two weeks.
2. Open Learning → Forecast honesty → routing (`/learning?tab=honesty`). Flip a surface only when every
   visible tier has n ≥ 20 and tier `S`'s failure rate is not worse than the
   model it replaces (the "picked vs ran" table is the evidence).
3. Bake the switch into the service definition — `make install` alone only
   restarts the service and never changes its environment. For phase runs:
   `SWARMERY_ROUTE_PHASERUN=active SWARMERY_ROUTE_POLICY=<abs path>/config/route-policy.phaserun.json make install`,
   or `swarmery install --route-phaserun active --route-policy <abs path>`.
   Dispatch has no install flag yet: add `SWARMERY_ROUTE_DISPATCH` to the
   definition's environment by hand; every later reinstall keeps it. Verify with `launchctl print gui/$(id -u)/com.swarmery.daemon | grep ROUTE`
   and the next row's `route_decisions.mode` — the daemon logs no
   `route: mode=` line. [docs/routing-active.md](docs/routing-active.md) is the
   full enable / verify / rollback runbook for phase runs.
4. Roll back by setting the surface to `off` — identical to pre-feature
   behaviour, pinned argv-for-argv by `TestRouteOffGolden` — or back to
   `shadow` to keep recording.

## Nightly inbox triage

`config/routines/inbox-triage.json` ships a routine, `inbox-triage-nightly`,
that labels the classifier queue every night at 03:30 without the operator. Its
one `command` step runs
`swarmery triage run --kinds classifier --cap 60 --trigger schedule --wait`:
a triage run on the running daemon limited to **the classifier kind**, and to
**at most 60 sessions a night**. It writes classifier labels and records its
verdicts; it does not accept lessons, dismiss recommendations or decide anything
else in the inbox. A machine
asleep at 03:30 runs it once on wake (`catchUp: run_one`).

The daemon never seeds it by itself. Seed it once, from `tools/swarmery/`
(idempotent by name — seeding again updates the same routine):

```bash
swarmery routine seed --from config/routines/inbox-triage.json
```

Two ways to stop it:

- **Disable the routine** on the Routines page (`enabled=false`): the scheduler
  never fires it again; every other routine keeps running.
- **`SWARMERY_ROUTINES=0`** in the daemon env stops the scheduler for every
  routine. A manual **Run now** on the Routines page still works with the
  switch off — on purpose: the switch stops what fires on its own, not what the
  operator asks for.

The two subcommands behind it:

| Command | What it does | Exit codes |
|---|---|---|
| `swarmery triage run [--kinds <a,b>] [--project <slug>] [--cap <n>] [--trigger operator\|schedule] [--wait] [--wait-timeout <dur>] [--port <n>] [--url <base>]` | Starts a run on the running daemon over HTTP (never opens the database). `--wait` polls it every 5 s until it ends and prints `triage run <id>: ok · applied N · suggested N · skipped N · failed N · $X.XX`; `--wait-timeout` (default 50m) stops waiting, not the run. | `0` the run ended ok, **or another run was already active** (the work is being done) · `1` the run ended failed, it no longer exists (404 on the poll), the wait timed out, or the command was cancelled (SIGINT/SIGTERM) · `2` usage, or the daemon is unreachable |
| `swarmery triage check [--run <id>] [--strict-leftovers] [--db <path>]` | Read-only audit (opens the database without migrating, `query_only`): the run's status is `ok` and its counters match its verdict rows — both always strict. The classifier sessions still queued in the run's **own scope** (its project, or the whole fleet) are split into four buckets: **covered by this run** (a `sample`/`skipped`/`failed`/`rejected`/`suggested`/`undone`/`undoing` verdict from it on a queued decision — `applied` does not count, an applied label takes the question out of the queue; `undone` does, the operator took the label back), **held by an earlier run** (the engine's own blocking rule, applied to each queued decision over the runs with a lower id: a `sample`/`suggested`/`undone`/`undoing` verdict, a `skipped` one from the 7 days before this run started, or three `failed`/`rejected` ones in those 7 days — so this run skipped the session and wrote no row), **arrived after the run started**, and **unexplained** (listed by session). Unexplained sessions fail the check only with `--strict-leftovers`; without it they are informational, since a run that stopped at its cap leaves them too. Queue decisions the classifier cannot reach — no session, or a session not ingested — are counted for information and never fail the check. A run whose kinds exclude `classifier` skips the queue checks. Default run: the newest fleet-wide run the operator started. | `0` everything matches · `1` a mismatch, or no such run · `2` usage or database error |

## Weekly memory review

`config/routines/memory-review.json` ships a second routine, `memory-review-weekly`,
that turns "read your memory every Friday" into a dated record in `routine_runs`.
Every Friday at 09:00 it runs two `command` steps over **every non-archived
project**, both read-only:

1. `swarmery memory lint --all` — the stale-fact report: auto-memory lines that
   still call a PR open when the project's git history already carries its merge.
   A report, not a gate (exit 0 with findings); `continueOnFailure: true` so a
   crash in the lint does not hide the next step.
2. `swarmery memory consolidate --all` — a consolidation **dry-run** per project:
   which closed entries would leave the always-loaded `MEMORY.md`, and which are
   held back. `--all` refuses `--yes` by design — the routine can only plan; moving
   files stays a per-project operator call (`--project <path> --yes`).

A project with no auto-memory prints `(no auto-memory at <path>)` in both steps.
A machine asleep on Friday morning runs it once on wake (`catchUp: run_one`); the
run's step output keeps a bounded tail, enough for a weekly glance on the
Routines page.

The daemon never seeds it by itself. Seed it once, from `tools/swarmery/`
(idempotent by name — seeding again updates the same routine):

```bash
swarmery routine seed --from config/routines/memory-review.json
```

Disabling and the `SWARMERY_ROUTINES=0` switch work exactly as for
`inbox-triage-nightly` above.

## GitHub inbox

`config/routines/github-inbox.json` ships a third routine, `github-inbox`, that
turns new GitHub issues and pull-request comments into board drafts without
anyone copying them. Every two hours (minute 15) it runs two steps:

1. `swarmery ghinbox sync --all` — for every non-archived project whose
   `.claude/project.json` carries a `prReview` block (the review-pack contract:
   `owner` + `repos`), it reads every repo in `prReview.repos` and keeps **one
   triage card per open issue or PR** that is new, or got a comment, since the
   **start** of the routine's last successful run (24 hours back on the first
   run; the start, not the finish, so a comment posted while that run was still
   busy is not lost — the overlap is deduped). Each card is labelled
   `github:<owner>/<repo>#<n>`, carries origin `github`, and quotes the item's
   opening text and its newest 10 comments (`<ts> @author: … — <link>`) under a
   header saying the quoted text is data, not instructions. A new comment
   rewrites the card and returns it to `triage` with a `new-comment` marker,
   from any column except a run the dispatcher owns (`in_progress`, or a card
   holding a worktree), which keeps its column. Cards are never written to
   `todo`, so nothing starts on its own; closed items are left alone; bot
   comments do not count. More than 500 entries in one listing are cut to the
   newest 500 and the project line says so.
2. An `ai-prompt` step on Haiku that turns the sync's report into one sentence
   per project. It sees that report through `{{prev_output}}` (below), as
   data, and is told to decide nothing and run no tools; the sync prints counts, labels and
   repo names only — never a title or a comment — because that text reaches the
   model verbatim.

**Token requirement.** The sync reads with the GitHub token in the daemon's own
credential store (`~/.swarmery/secrets/vcs-github.com.env`, written by the
project banner's *Sign in* — see [docs/vcs-login.md](docs/vcs-login.md)), with
an isolated `GH_CONFIG_DIR`, through `repoprovider.ReadOnlyGH`: `gh api` GET
requests only, every write form refused before `gh` runs. It never falls back to
the operator's own `gh` login. A project without a stored token is skipped with
an explicit line (`<slug>: skipped — no GitHub token stored for github.com …`),
and that line — like every project line — lands in `routine_runs.detail`
(step output keeps its tail; the project lines are printed last for that reason).

| Command | What it does | Exit codes |
|---|---|---|
| `swarmery ghinbox sync (--project <id\|slug> \| --all) [--since <RFC3339>] [--dry-run] [--db <path>]` | Syncs one project, or every project with a `prReview` block. Writes the cards straight into the database (the board shows them on its next read). `--dry-run` opens the database read-only and prints every card it would write — label, title, link and description — then the project lines. | `0` synced or skipped · `1` a repository could not be read or a write failed (the run fails, so the next window does not move past it) · `2` usage or database error |

The daemon never seeds it by itself. Seed it once, from `tools/swarmery/`:

```bash
swarmery routine seed --from config/routines/github-inbox.json
```

`internal/routines.ShippedSeedFiles` registers every file under
`config/routines`; a test fails when the directory and the list disagree.

**Step handoff.** The summary step uses the routine step handoff described
under [Weekly skill audit](#weekly-skill-audit): an `ai-prompt` step gets the
previous step's full output wherever its prompt says `{{prev_output}}` (empty
for a first step), and a `command` step reads it from the file named in
`$SWARMERY_PREV_OUTPUT`; past 1 MiB only the tail is handed over. It is how a
model step summarises a command step without tools of its own — and since that
output reaches the model verbatim and in full, a step feeding one must not print
untrusted text.

Disabling and the `SWARMERY_ROUTINES=0` switch work exactly as for
`inbox-triage-nightly` above.

## Weekly skill audit

The linter files four advisory usage rules into `config_lint_findings`, shown in
the System hub's Insights tab: `agent_dead` and `skill_dead` (info — no use in
30 days), `skill_desc_similar` (warn — two skill descriptions whose token Jaccard
reaches `skillSimilarityThreshold` in `config/guards.json`) and
`session_skill_load_high` (warn — a project whose p95 of distinct skills loaded
per session exceeds `sessionSkillLoadP95`). Usage is matched by **name** — the
Skill tool's `input.skill`, a slash command's `<command-name>`, a subagent's
`subagent_type`, and a skill a running agent preloads through its frontmatter
`skills:` — because the ingester never fills `events.skill_id` /
`events.agent_id`. A skill injected by a hook (a SessionStart hook that pastes a
skill body) leaves no such trace and reads as unused. `swarmery skill-audit [--json]` prints the same audit on
demand; `--similarity` and `--p95` override the thresholds for one run.

`config/routines/skill-audit.json` ships `skill-audit-weekly`: every Monday at
09:00 it runs `swarmery skill-audit --json`, hands the JSON to a `haiku` prompt
that writes the report, and saves it to
`<workspace root>/swarmery/workspace/retro/skill-audit-<date>.md` — the
framework's own workspace, never a consumer project's. The save step fails the
run when one of the five sections (Unused agents, Unused skills, Similar
descriptions, Skills per session, Before a new agent, extend one of these) is
missing, but keeps the file for reading. Each step reads the previous step's
full output: a `command` step from the file named in `$SWARMERY_PREV_OUTPUT`, an
`ai-prompt` step wherever its prompt says `{{prev_output}}`. Nothing is deleted
or merged. Seed it once:

```bash
swarmery routine seed --from config/routines/skill-audit.json
```

## Daily worktree cleanup

The worktree janitor never removes a `keep-unmerged` worktree: its branch has
commits main does not. `swarmery wtcleanup` narrows that pile to the worktrees
whose plan phase or board card is closed and proves, per worktree, that the
content is already in main — `landing` (the phase's `landing_state` is
`merged`) or `content-diff` (`git merge-tree --write-tree` of main and the
branch, then `git diff --stat` against main, is empty — tried against the
remote's main first, then the local one; new objects go to a scratch directory,
never into the repository). A closed worktree without a proof is counted, never
offered.

| Command | What it does |
|---|---|
| `swarmery wtcleanup scan [--db <path>] [--json] [--out <file>]` | Read-only (query_only, no migrations): candidates per repository by proof kind, plus why the other kept worktrees are not candidates. |
| `swarmery wtcleanup propose [--db <path>] [--json]` | Scans, then stores the result as the open proposals the Needs-you **Worktree cleanup** card lists. Removes nothing. |
| `swarmery wtcleanup apply --id <proposal> --path <worktree> [--path …]` | The card's **Remove selected** from a terminal: proof required, salvage branch `salvage/<branch>-<ts>` written first, idempotent. |

Removal happens only after the operator's click (`POST
/api/worktree-cleanup/{id}/apply`) or that `apply` command, through the
janitor's `ForceUnmerged`, which writes the salvage branch before it removes
anything and journals the verdict `force-unmerged`.

`config/routines/worktree-cleanup.json` ships `worktree-cleanup-daily`: every
day at 03:30 it runs the scan (keeping the last report in
`~/.swarmery/wtcleanup/last-scan.json`), hands its JSON to a `haiku` prompt
through `{{prev_output}}` for a one-paragraph summary per repository, and runs
`propose`. It never removes a worktree. Seed it once:

```bash
swarmery routine seed --from config/routines/worktree-cleanup.json
```
