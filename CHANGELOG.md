# Changelog

All notable changes to this repository are recorded here, in
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format.

Two things ship from this repository on separate clocks:

- **The control plane** (`tools/swarmery/`) is released by raising its version in
  `main` or pushing a `swarmery-v*` tag. The version headings below are its releases.
- **Marketplace plugins** each carry their own semver in
  `plugins/<name>/.claude-plugin/plugin.json` and reach consumers through
  `/plugin update`, not through these tags. Current: `core` 3.12.0,
  `infra-pack` 2.0.0, `architecture-pack` 1.6.0, `iot-pack` 2.0.0,
  `uav-pack` 2.0.0, `web-pack` 2.0.0, `claude-eng-pack` 1.1.1,
  `graphify-pack` 1.1.1, `lsp-pack` 1.0.0, `jira-pack` 0.7.0,
  `design-pack` 0.5.0, `accounts-pack` 0.3.4, `graft-pack` 0.1.0. The
  marketplace's `metadata.version` tracks `core`.

## [Unreleased]

### Added

- **How to unblock a phase that did not land.** A refused push or PR now shows the
  steps that clear it, with one button when the dashboard can do it itself (remove
  the extra files, sign in and try again); the raw error is folded under Details.
- **A switch for the notch widget.** Settings → This machine turns the macOS notch
  companion off and on; off holds after a restart and after `make install`.
- **A count of opened pages.** The daemon counts how often each dashboard page is
  opened, per day, in the local database only: a route pattern and a number, no
  project, address or content. `GET /api/page-views?days=30` returns the counts.
- **Open projects as tabs.** Tabs above the page switch between the projects you
  opened and return to the page you left in each. × or a middle click closes a tab,
  **+** opens another project; the project name in the sidebar is now a plain title.
- **Refresh in the + menu.** Opening **+** fetches the project list again, and a button
  beside the search does it on request, so a project attached while the app is open
  appears without restarting it.
- **Update buttons in the desktop app.** Settings → Updates and the tray menu
  show a newer app or daemon release and install it after a confirmation: the
  app checks the update's signature and restarts, the daemon goes through the
  built-in `install.sh` and `swarmery install`. A daemon built from source is
  never offered a release.
- **Update a daemon built from source.** Settings → Updates, in a browser too,
  shows the new commits in `main` and rebuilds and restarts the daemon after a
  confirmation. It builds in `~/.swarmery/source`, not in your checkout.
- **Releases from a merge.** Merging a PR that raises the version of the control
  plane or the desktop app releases it; pushing a tag still works.
  `scripts/release.sh app|daemon` does the whole release in one command.

### Changed

- **Today, a plan, a phase and a session look and read the same way.** One bar means
  the same thing everywhere: green is done, part-filled green is running, red is
  stuck, amber is only what waits on you. Today leads with what waits on you. A phase
  opens on its state and its six steps; stopping it is now on the phase page, not in
  the plan's row.
- **A permission is answered inside its session.** The command, Allow and Deny sit
  above the message box instead of at the top of the page.
- **Small windows.** Under 1100 px an open plan, phase or session takes the whole
  width with a link back to the list, and the session's context opens on a button.
  On a phone a project has the same bottom bar as the all-projects pages.
- **Project tabs and window buttons in the title bar (macOS app).** The tabs start
  where the sidebar ends and move closer to the window buttons when it is collapsed.
  The buttons stay grey until the pointer is over them. The grey buttons need a new
  version of the app; an older one keeps the system's.
- **The sidebar shows no versions.** The app and daemon versions stay in the status
  bar and in Settings; the sidebar's footer still turns red when the daemon is
  unreachable.
- **Projects have a square tile.** In the sidebar's project switcher a colored tile
  with the project's first letter replaces the dot.
- **A worktree's `node_modules` is its own directory of links.** `npm ci` and
  `npm install` in a run's worktree no longer touch your checkout. Before, `npm ci`
  there emptied its `node_modules`.
- **The complexity router asks for less effort.** Large phases and cards run on
  Opus at `medium` and the largest at `high`, instead of `high` and `xhigh`. An
  effort in the phase doc still wins, and a repeat after a failed check still gets
  at least `high`.
- **The router no longer counts a finished phase as a failure** because it left a
  criterion for you. That had pushed almost every phase towards the dearer models.
- **A review shows what it cost** in `GET /api/reviews`.
- **The notch companion keeps no request cache on disk.** When that cache could
  not be written, every request added three errors to `notch.err.log`.
- **The daemon's logs stop growing without end.** When `swarmery.out.log` or
  `swarmery.err.log` passes 100 MB, its newest 20 MB move to `<name>.1` and the
  file starts again. The daemon checks at start and every hour.
- **Phase guard lets a run read.** A Bash command that only reads (`ls`, `cat`,
  `grep`, `sed -n`, `git diff`, joined by pipes) may name a protected path.
  Writes, and commands the guard does not recognise, are still refused
  (`core` 4.3.0).
- **The daemon's background calls cost less.** Triage, handoff notes, trajectory
  scores, lessons, plan retellings and the other calls that only return text now
  run without tools and without prompt caching. Cache writes nobody read were 82%
  of their cost. Set `DISABLE_PROMPT_CACHING=0` for the daemon to keep caching.
- **Lessons, handoff notes and plan retellings run on Haiku 5.5.** On the
  same stored prompts it did about as well as Sonnet 5 for 3% to 7% of the
  price. Lessons now use medium effort. Trajectory scores stay on Sonnet 5. Set
  `SWARMERY_LESSON_MODEL`, `SWARMERY_HANDOFF_MODEL` or
  `SWARMERY_PLAIN_MODEL` to go back.
- **Phase, plan and planning runs start with less context.** They no longer load
  your personal plugins and skills from `~/.claude/settings.json`, nor your
  claude.ai connectors (mail, chat, documents); verification runs drop the
  connectors too. Your `~/.claude/CLAUDE.md` and your options for `core`,
  `guard-pack` and `swarmery-link` still reach the run. The personal settings
  stay when a run depends on something else there: an API key helper, `env`, deny
  rules, `PreToolUse` hooks, `core` or `guard-pack` enabled only there, files in
  `~/.claude/rules`, imports in that `CLAUDE.md`, or a plan handed to an agent you
  picked. Set `ENABLE_CLAUDEAI_MCP_SERVERS=true` for the daemon to keep the
  connectors.

- **Board tasks and routines run on Sonnet 5.6.** It costs the same per token as
  Sonnet 5 and half as much for cached text. Choosing `sonnet` for a plan or a
  phase now means 5.6 too; a phase doc that names `claude-sonnet-5` keeps it.
  Haiku calls (the account check, the reply extractor, the router's
  smallest tier) moved to Haiku 5.5. Phases, plans and
  verification stay on Opus 5.5.
- **Reviewers and the test-writer know their time limit.** Their prompts now name
  the minutes they have, so a review that runs out of time reports what it covered
  instead of losing everything.
- **Phases run at medium effort, and think harder only when that was not enough.**
  A phase whose doc and request name no effort now runs at `medium` instead of
  `high`; a re-run after a failed check, a return or an unfinished run gets at
  least `high` (`SWARMERY_PHASERUN_RETRY_EFFORT`). The planner writes `medium`
  for ordinary phases too (`core` 4.2.3).
- **A phase run stops at $30 and asks.** `SWARMERY_PHASERUN_MAX_USD` caps one run
  with its continuations. A run that reaches it waits in the Inbox with the
  amount spent; the answer continues the same branch. The autopilot never gives
  that answer. `0` turns the cap off.
- **Subagents of phase and plan runs default to Sonnet 5.6.** Only the ones whose
  definition and caller name no model, in practice the general-purpose agent.
  Set `CLAUDE_CODE_SUBAGENT_MODEL` for the daemon to choose another.
- **Skills state what the result must satisfy instead of asking for a re-check.**
  The "Self-check before returning" lists of 45 skills are now plain requirements;
  lines that only repeated the output format or the length budget are gone.
- **Phase and plan runs start without Claude Code's bundled skills, page
  publishing, session schedules and scripted workflows.** Project and plugin skills stay. Setting
  `CLAUDE_CODE_DISABLE_BUNDLED_SKILLS`, `CLAUDE_CODE_DISABLE_ARTIFACT`,
  `CLAUDE_CODE_DISABLE_CRON` or `CLAUDE_CODE_DISABLE_WORKFLOWS` for the daemon
  overrides it. Phase runs also leave out four tools they never use, and a run in a
  worktree under your home folder no longer gets `~/.claude/CLAUDE.md` twice.
- **Phase runs can be sandboxed, per project.** With a `sandbox` block in
  `.claude/project.json` the operating system lets a run's commands write only
  inside its worktree and the listed caches and reach only the listed hosts; the
  file tools are held in too. A block that cannot be read stops the run instead of
  running it without the sandbox. Off by default (`core` 4.3.0).
- **A finished plan is tried in a browser, once.** When every phase of a plan is
  done, a session starts the app with all of them in it, uses what the plan was
  meant to deliver and keeps screenshots; the result waits in the Inbox under
  "Can wait" and never blocks or re-runs a phase. It runs only for a project whose
  `.claude/project.json` has a `liveCheck` block, and only when the plan touched
  the paths named there (`core` 4.3.0).
- **`core` 4.2.2: two contradictory rules are gone.** `tech-lead` delegates work
  that is parallel, large or would flood its context and does the small rest
  itself; review stays independent. `run-plan` lets an executor commit on its own
  run branch when the phase doc or the run asks for it.

### Removed

- **The local classifier.** All its questions only ever watched: 18,353 answers in
  two months changed nothing. Gone with it: `internal/decide`, `swarmery decide
  eval`, `GET /api/decisions/labels/{uuid}`, the label chips on a session, the
  Advisor hints built on them, every `SWARMERY_DECIDE_*` setting and the
  `run_needs_operator` notification, which only it could send (a saved event list
  that names it still works). Runs end exactly as before, and the stored rows stay.
- **Improve, its trial runs and the whole-system analysis.** Nothing new had come
  out of them since October 7 and no trial run was ever started. Gone with them:
  the **Improve** buttons, agent-change proposals in Needs you and on Health →
  Advisor, `/api/retro/report`, `/api/retro/analysis` and `/api/retro/proposals`,
  the `SWARMERY_IMPROVE_*`, `SWARMERY_RETROANALYSIS_*` and proposal-probe
  settings, and the `system-improver` skill (`core` 4.4.0). Scorecards, friction,
  lessons and Advisor recommendations stay, and so do the stored rows.
- **The nightly triage and the classifier's checking page.** In two months the
  triage did almost nothing but grade a classifier nobody acted on. Gone with it:
  `swarmery triage`, the `inbox-triage` routine, *Closed by the agent* on Needs
  you, **run triage** and *noise* on Health → Friction, Learning → The classifier,
  the `SWARMERY_TRIAGE_*` settings, and the classifier labels in `/inbox-tidy`
  (`core` 4.3.1). A leftover variable is named in the log
  and ignored. If you seeded the routine, delete it on the Routines page.
- **Two functions with no data.** `swarmery evals-import` and the suggested
  options for a waiting reply (`serve --reply-extract`) never had a row.
- **Two hooks that only wrote a log.** `bash-shape-guard` and
  `agent-routing-guard` stopped nothing, and Claude never saw their warnings
  (`core` 4.3.0). The counts are in `docs/GATE-HARDENING.md`.

### Fixed

- **A plan that is still working stays in Active.** A plan moved to Done as soon as
  every criterion was ticked and verified, even while a phase sent back for a fix
  was running again or the plan's run was still reviewing and merging. It now moves
  once its run, its phases and their verifications have all stopped.
- **A project with a separate specification store is no longer listed twice.** Sessions
  an agent runs in the project's folder of such a store count towards the linked code
  checkout instead of making a second project with the same name. Rows made earlier
  stay until you archive them; pin one to keep it separate. Projects that do share a
  name now show their paths in the project menus.
- **The `[LAND]` tick of a merge seen by a refresh is kept.** When a refresh of the
  phase's PR, not the background check, was first to see the merge, the tick of a
  merged plan's phase was written into the mirror and lost at its next sync, so the
  phases after it did not start. It now goes to the plan's record and is logged.
- **Ticking a criterion while a phase is being checked.** The refusal said the phase
  was still running although its work was done; it now says that the review and
  verification hold the document and to tick it once they end.
- **A run of one phase ends with that phase.** The orchestrator of a single phase was
  resumed twice over the open criteria of the plan's other phases, and Run stayed
  disabled on them meanwhile. It is now measured on its own phase, and no plan run
  is resumed for a `[MANUAL]` criterion or a PR that waits to be merged.
- **A landed phase keeps its ticks and report.** The `[LAND]` tick and dashboard
  edits of a merged plan could start from the phase document as it was before the
  phase landed, so the plan's record PR un-ticked the criteria and removed the
  Completion Report. They now start from what the run left; an edit made after the
  phase landed shows at once, and one made before waits for the phase's PR.
- **A planner per project.** Switching project tabs on the New plan page no longer
  carries one project's error, idea or running state onto another, so planners can be
  started in several projects at once. An unsent idea waits in its own project.
- **A phase's local branch stays until its PR lands.** The worktree cleanup deleted
  it as soon as its commits were on `origin` or in the next phase's branch, and the
  autopilot could then not merge the PR ("no judged head commit").
- **Autopilot no longer leaves its own decisions to you.** When a phase stops on a
  decision the autopilot may answer and its orchestrator is gone, the daemon starts
  an orchestration of that phase to answer it, once per decision. Steps only the
  operator can take become `[MANUAL]` instead of a question that holds the plan.
- **Links open from the desktop app.** Clicking a link to another site, such as a
  phase's PR, did nothing; it now opens in your browser.
- **Costs of the newer models.** The pricing table now has Opus 5.6, Sonnet 5.5
  and 5.6, Haiku 5.5 (with its higher rates for prompts over 100,000 tokens), and
  Fable and Mythos 5.1 and 5.2. They were billed at an older model's rates or not
  at all; run `swarmery recost` once after updating to correct stored costs.
- **Every phase run sees how to stop and ask.** The prompt demanded a
  `kind: stop` block but showed its shape only for phases with a guard.

### Security

- **Symlinks in a plan can no longer reach outside the repository.** The daemon
  does not index or serve a `specs/NNN-slug` plan that is a symlink (or sits in a
  symlinked `specs/`), plan reports skip linked phase docs, and a plan doc or its
  `.backups/` linked out of the plan dir fails the write instead of being followed.
- **The source browser and the planning wizard check links the same way.** The diff
  of a deleted file behind a symlink out of the project is refused instead of being
  read from the other repository, and the wizard's plan dir may not be a symlink.

## [0.2.3] - 2026-12-21

### Added

- **Desktop app for macOS and Windows (control plane; `tools/desktop`, plan 097).**
  A Tauri 2 shell that opens this daemon's dashboard in its own window, already
  unlocked, with a tray badge for what needs you and system notifications. On a
  machine without a daemon it installs one in a click from the `scripts/install.sh`
  bytes compiled into it; on Windows the daemon runs in WSL2. `GET /api/health`
  now reports `desktopBridge`, the bridge version the app checks before it
  connects — a daemon older than this release shows the app's "daemon too old"
  screen. `scripts/install.sh` now picks the newest `swarmery-v*` release
  rather than the repository's latest release.
- **Autopilot by default, and for a single phase (control plane).** The run
  panel opens on `autopilot`. Starting one phase now asks how in a small dialog —
  autopilot (the default) or a plain run; on autopilot the daemon starts an
  orchestration narrowed to that phase (`POST /api/epics/{taskId}/run` with
  `phaseId`), which starts it with the chosen model and effort, answers the stops
  the autopilot policy allows, opens the change request and ends.
- **Plan autopilot (control plane; core 3.47.0).** A fifth way to start a
  whole-plan run: `autopilot` is an orchestrated run that answers the decisions
  its phase runs raise, so a plan runs from its first phase to its last without
  the operator. The orchestrator answers through one gated endpoint
  (`POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/autopilot`)
  and the daemon, not the prompt, decides what it may answer: never a
  `protected-path` or `access-error` stop, never an answer that widens a guard
  or waives a gate, never an agent's option that deletes, skips or disables
  something, and at most three answers per phase. Every answer is written to the
  phase doc as `autopilot: <reason>` and to `autopilot_answers` (migration
  0153). The switch is per plan and can be turned off from the running-plan line
  while the run is in flight. Merging stays a human's. The `run-plan` skill's
  route D gains an Autopilot section.
- **Design judgement in design-pack (0.6.0).** A new `design-studio` skill and
  three thin commands cover the half of design work the pack did not: deciding
  what the design should be. `/design-review` scores an existing page on eight
  dimensions with evidence and a brand-blind test, read-only; `/design-new`
  mines the product's own world for three contrasting routes, writes a
  `DESIGN.md` and builds the picked one; `/design-redesign` does the same over
  an existing page while keeping its content and wiring. All three end in a
  dependency-free static `slop-scan.mjs` (floor / reflex / info tiers, tested
  by `scripts/tests/design-slop-scan.test.sh`), screenshots and a style census
  from `capture.mjs` at 1440/768/390, and a fresh-eyes review.
- **SEO and GEO in three pull requests (web-pack 1.5.0).** The new `seo-geo`
  skill audits what a site serves to search engines and AI assistants (canonical,
  `robots.txt`, sitemap, `noindex`, Open Graph, JSON-LD, duplicate hosts), sends
  the owner one recommendation, and after a yes implements a technical base,
  structured data and answer-first pages as draft pull requests, each verified
  on a production build. `/seo-geo [site-url|repo-path]` is its thin entry point.
- **Reviewers are briefed blind (core 3.32.0).** `run-plan` gains rule 14: a
  round-1 reviewer, or a repeat the operator asks for, gets the phase doc
  without its `## Completion Report`, the executor's posterior forecast and
  earlier `## Review` rounds — never the executor's final message or the
  orchestrator's own opinion — and the task is worded neutrally. Ticks stay as
  claims to check; rule 9's Look-first lines and the round-2 brief are the
  named exceptions. `plan-format.md` documents what the reviewer is shown, and
  `code-reviewer`'s headless input describes the blind doc and its
  `INPUT NOTE`.
- **`/inbox-tidy` clears the Inbox from evidence (core 3.31.0).** A new core
  command reads the Inbox's sources (lesson candidates, retirements, advisor
  findings, plan reviews, classifier questions), decides each one from what the
  daemon and the repos record, and writes the decisions through `swarmery api`.
  It never confirms a low-confidence lesson, never touches approvals,
  agent-change proposals or alerts, and leaves a classifier question unanswered
  when the session's own record does not settle it. `--dry-run` prints the
  decision table without writing.
- **Fable 5.2 is the current fable.** The planner's and the phase-run picker's
  `fable` now resolve to `claude-fable-5-2`, the dashboard labels say 5.2, and
  `claude-fable-5-2` renders as `fable` (5.1 keeps rendering for history).
  core 3.28.2: `model-tier.sh` takes the bare `fable` alias as generation 52, so
  a session pinned to `fable` that lands on 5.1 reads as a fallback.
- **The learning loop says what it does not know (harness2 learning upgrades).**
  Every lesson's measured effect now carries a verdict (`helped`, `hurt`,
  `no_effect`, `confounded`, `insufficient`) with the confounders that muddied
  it, a retirement is only proposed on `no_effect` or `hurt`, and injection
  ranks unmeasured lessons by freshness instead of a score (#704). Lesson
  generation returns at most one lesson with a confidence and its reason, or a
  stated reason for none; a `low` one needs a second click (#705). Improve
  proposals pick the cheapest form on a skill → script → subagent → hook →
  always-on ladder, may answer KEEP_BASE, and label each hunk procedure or
  knowledge; the parser fails a proposal that skips any of it (#706). An
  approved proposal can be probed with its agent's promptfoo suite against the
  base, with a blind judge only on ties and a USD cap (#709), and optionally on
  the frozen bench through a plugin copy (#718). Two lint rules,
  `skill_missing_helper` and `always_on_budget`, join the config linter (#707).
  All of it is advisory: nothing activates a lesson or applies a proposal
  without the operator.

### Changed

- **jira-pack's delivery pipeline reroutes off the removed agents (jira-pack
  0.8.0).** `jira-task-runner`, `jira-delivery` and `jira-escalation`
  dispatched `@debugger` and `@planner` directly as part of the automated,
  budget-gated `/jira-fix` pipeline — a real behavioral dependency on the two
  agents core 4.0.0 removed, not a doc reference. Defect fixes (and a
  `class: change` red test that turns out to need root-cause diagnosis) now
  route to `@implementation-agent`, instructed to load the `debugger` skill
  before touching any code; `jira-delivery`'s own `jira.budget` is the sole
  external gate on that dispatch now, since the skill carries no enforcement
  of its own. The `too-large` path now invokes the `planner` skill via the
  Skill tool, whose `context: fork` frontmatter forks it the same way
  dispatching a separate agent used to. See `docs/MIGRATION-core-4.md`'s
  "Domain packs" section.
- **Six core generalists become skills (core 4.0.0, major).** `architect`,
  `debugger`, `planner`, `ui-developer`, `system-improver` and `test-runner`
  are no longer agents — core keeps only the seven agents its README
  decision AD-1 names (tech-lead, implementation-agent, researcher,
  code-reviewer, security-auditor, test-writer, verification-agent).
  `planner`, `architect` and `system-improver` are now `context: fork`
  skills (self-contained tasks that isolate the same way a dispatched agent
  did); `debugger` and `ui-developer` are inline knowledge skills loaded by
  whoever is already editing the code; `test-runner`'s run/report contract
  (the `VERDICT:` grammar) folded into the `testing` skill. `tech-lead`'s
  routing, `run-plan`, evals, and docs were updated to the skill-based
  invocation; the marketplace's `metadata.version` follows this major bump.
- **Unused domain-pack specialists become skills (uav-pack 2.0.0, web-pack
  2.0.0, infra-pack 2.0.0, iot-pack 2.0.0).** Eleven agents that never ran as
  agents in the measured usage window are now knowledge skills any session
  loads on demand: `edge-python-specialist` → `edge-python`,
  `telemetry-processor` → `telemetry-processor`, `embedded-systems` and
  `mavlink-specialist` merge into the existing `embedded-systems` and
  `mavlink-integration` skills, `i18n-specialist` → `i18n`,
  `landing-page-specialist` → `landing-page`, `seo-specialist` merges into the
  existing `seo-geo` skill (see its new "Quick fixes" section),
  `iot-data-specialist` → `iot-data`, and `gitlab-ci-specialist`,
  `helm-deployment`, `keycloak-specialist` merge into the existing
  `gitlab-ci-cd`, `deployment`, and `keycloak` skills respectively. No
  `agents/` directory remains in any of the four packs.

### Fixed

- **Stepping down from fable to opus is no longer blocked (core 3.14.1).**
  `lib/model-tier.sh` ranked fable and mythos level with opus and then compared
  generation numbers across families, so `claude-fable-5-1` → `claude-opus-5-5`
  read as an upgrade (51 < 55) and `pre-model-switch.sh` refused it with "no
  recorded validation" in every session that started on fable. fable and mythos
  now rank above opus in both the hooks and `internal/modelid.FamilyTier`, and
  generations compare only within one family, as `modelid.IsFallback` already
  did. A move from opus up to fable is now gated like any other upgrade, and the
  dashboard's "fell back" chip now lights for a session that went fable → opus.

## [0.2.2] - 2026-10-19

### Added

- **Criterion classes in plan docs (`core` 3.12.0).** A phase criterion that
  closes a push / PR / merge is prefixed `[LAND]`; one only a human can perform
  is `[MANUAL]`. The daemon settles a run against the executable criteria only
  (a run with just `[LAND]` left ends `done` and the phase is ready to land),
  refuses to start a phase whose open criteria are all `[MANUAL]`
  (409 `manual-only`) or whose `Earliest:` date is ahead (409 `not-yet-earliest`),
  lists manual-only phases in Needs you, ticks `[LAND]` when the branch lands
  through the Review tab, and offers a "looks like a landing/manual criterion"
  hint with a one-click marker in the Plans Criteria tab. `**Verify:**` and
  `**Review:**` header rows are now part of the planner contract (L/XL default
  to `normal` / `on`). Phase-run baseline report (`swarmery phase-report`,
  `GET /api/phaseruns/report`, Health → Phase runs) and the phase reopen ledger
  (`POST /api/epics/{taskId}/phases/{phaseId}/reopen`) landed in #518; the
  verifier spawns with a non-asking permission mode (#519); the phase-run router
  can run active for tier M via `swarmery install --route-phaserun active` (#520).
- **Production deploys ask first, even when allowlisted or in bypass mode (core 3.11.0,
  #480, #483, #485).** A new `PreToolUse(Bash)` hook, `prod-deploy-guard.sh`, answers
  `permissionDecision: "ask"` for any command that matches a production-deploy pattern,
  so Claude Code shows its own confirmation dialog in the terminal regardless of allow
  rules, auto mode or `bypassPermissions`. In a headless `-p` run nobody can answer, so
  the call is denied, which is the intended result — **this includes daemon plan and
  phase runs, dispatched cards and scheduled `-p` jobs**: a deploy step they used to run
  unattended now fails, and there is no switch to turn the guard off (project patterns
  only add). Run such deploys from an interactive session. Patterns come from
  `hooks/lib/prod-deploy-patterns.txt` plus the project's
  `approvals.prodDeployPatterns` in `.claude/project.json`, in the daemon's
  `Tool(argGlob)` grammar. A Go parity test keeps that list identical to the daemon's
  `DefaultProdDeployPatterns`, and both matchers run the same
  `scripts/tests/fixtures/prod-deploy-patterns/cases.tsv`. Every failure path asks
  rather than allows: a missing defaults file asks on every Bash call, a malformed
  `project.json` falls back to the defaults, and without `jq` the hook matches against
  the raw payload. The hook never emits `allow`. The mode table comes from
  `scripts/tests/prod-deploy-ask-probe.sh` (claude 2.1.291, headless legs measured,
  interactive legs pending). Burn-in follows `docs/GATE-HARDENING.md`: rule `ask` is
  enforced from this release, and rule `deny-fallback` stays in `warn`. Decisions are
  logged to `prod-deploy-guard.jsonl`, which `scripts/guard-hits.sh --log` reads.
- **The task modal's agent picker groups agents by role (core 3.10.0, design-pack 0.5.0,
  infra-pack 1.5.0, iot-pack 1.3.0, jira-pack 0.7.0, uav-pack 1.4.0, web-pack 1.4.0).**
  Every pack with agents now ships `agents/roles.json` (`{"<agent>": "<role>"}`, role ∈
  `orchestrate | implement | review | research | ops | domain`); agent frontmatter is
  unchanged. A project can add its own `.claude/agents/roles.json`. The daemon's
  `GET /api/agents/hub` reads the file next to each agent (`role`, `domain` when missing)
  and reports `enabledInProject` against the project's effective `enabledPlugins`. The
  picker's first option is now `Без агента — лише стейджі playbook`, agents sit in one
  `<optgroup>` per role, packs disabled in the project are hidden, a project override
  gets a badge, the `· global` suffix is gone, and a search box appears past 12 agents.
  `scripts/tests/agent-roles.test.sh` fails CI when an agent has no role or a role names
  a missing agent.
- **Explainer pages from a document: `/visualize` and the `visual-explainer` skill (architecture-pack 1.6.0).**
  The skill turns a markdown file, several files or an explanation from the conversation into
  one self-contained HTML page: a plain-language thesis, one diagram, chart or table per
  chapter, glossary tooltips, and a side drawer for the technical depth. Pages start from
  `templates/explainer-shell.html` — overridable per project at
  `.claude/templates/explainer-shell.html` — which owns navigation, theming, the drawer,
  tooltips, tabs, a step-through player, scenario switches and filters, and never parses a
  string as HTML. `scripts/check.mjs` (static) and `scripts/probe.js` (inside the page) measure
  the result at 1440 and 400 px in light and dark; `scripts/serve.mjs` serves just that one page
  on 127.0.0.1 and stops by itself. System fonts by default, so the file works offline. Covered
  by `scripts/tests/visual-explainer.test.sh`, which runs `probe.js` in headless Chrome.
- **Plain-language plan summary (core 3.9.2).** `session-closeout` now also
  writes `plan/SUMMARY.md`: the overview the dashboard shows at the top of a
  plan's Summary tab. It covers what the task was, what was built and how it
  works, where to see it, and what is left, written for the operator rather than
  as an engineering record (`resources/plan-summary-format.md`).
- **An "onboarded only" filter on the Projects page (#388).** It is on by default.
  The daemon computes a per-project `onboarded` bit (on `GET /api/projects`):
  the project is managed and not nested under another managed project. `/`,
  `$HOME` and the onboarding roots never count as that parent. When the filter
  hides everything, the empty state says how many projects are hidden. The
  Health table follows the filter, and the System project stays visible.
- **Channel probes G1–G3 and a `--setting-sources` census (#393).** They cover
  which config channels Claude Code actually reads for plugin MCP servers, and
  which twelve daemon spawn seams close the user settings tier. Details:
  `tools/swarmery/docs/claude-cli-config-channels.md`.

### Changed

- **planner switches from reading to writing before its turn ceiling (core
  3.10.1).** A new "Turn budget" section caps code reading at ~60% of
  `maxTurns`, has the agent write `plan/README.md` first and then one phase doc
  per turn, and records still-unknown facts as open questions. Before this, a
  wide brief could spend all 40 turns on research and leave no file on disk.
- **Agent effort from a measured sweep (core 3.9.0).** An Opus 5.5 effort sweep
  over the eval suites (low / medium / high) set: tech-lead, planner,
  code-reviewer and security-auditor to `medium` (same pass rate as `high`,
  25–35% fewer output tokens); implementation-agent stays `high` (the only
  effort that passed the checkbox-progress contract in both runs); debugger
  moves from sonnet/high to opus/medium (100% vs 0%); architect stays `high`
  (no suite yet). The sweep runs on a Claude subscription via
  `evals/providers/claude-cli.js` and `evals/sweep/run.sh`.

### Fixed

- **The SessionStart hooks find the active task card again (core 3.9.7).**
  `session-start.sh`, `task-session-log.sh` and `session-context-bridge.sh`
  selected the active task by grepping its README for the substring `Status:`,
  but the card `agent-work.sh init` writes said `- **Статус**: active` and the
  daemon's said `- **Status**: active` — neither contains that substring (the
  colon follows the closing `**`), so the in-flight banner stayed empty, the
  explicit task↔session link was never written and the bridge could carry a
  finished task's NEXT.md into a cold session. The canonical status line is now
  `- **Status**: <value>`: `agent-work.sh init` and the README card template
  write it, and the daemon's lifecycle inserts it on a card that has none.
  Every reader accepts it alongside the legacy `**Статус**` label and the
  hand-written `Status:` / `**Status:**` forms: the three hooks,
  `agent-work.sh pause|resume|complete|restore|list|index|metrics` (which edit
  a legacy card in place and keep its label) and the daemon's card parser.
  Guarded by `scripts/tests/task-card-status.test.sh`, which drives the real
  `init` against the real hooks.
- **Linux `make install` restarted the service on the old binary.** The
  Makefile installed the rebuilt daemon into `~/.local/bin/swarmery`, while the
  `systemd --user` unit that `swarmery install` writes and the hook entries that
  `swarmery hooks install` writes both run `~/.swarmery/bin/swarmery` — so the
  restart brought the previous build back up and every hook kept using it.
  `make install` now installs into `~/.swarmery/bin` on both platforms, with the
  same copy-then-rename as macOS, restarts the unit whenever the user manager
  has it loaded, and prints the build the service came back up on. The
  control-plane README now says that a release install (`scripts/install.sh`
  only replaces `~/.local/bin/swarmery`) needs a `swarmery install` afterwards
  so the service and hooks pick up the new binary — the installer prints that
  reminder when it finds a service definition — and its Rollback section no
  longer claims an older binary refuses a newer database: migrations are
  forward-only and an older binary opens the newer schema without complaint,
  so an incompatibility shows up as runtime SQL errors and the clean rollback
  is restoring the pre-upgrade snapshot.
- **Micro-plans go into the onboarded workspace (#386).** A dispatched card's
  micro-plan used to go into a duplicate tree. It now goes into the project's own
  workspace namespace: the most recently scanned mapping, the same one its repo
  is resolved from. The path is fenced to the workspace root, with
  `<root>/<slug>` as the fallback. Dashboard onboarding registers a new project
  under the onboarding slug, and it never renames an existing project's slug,
  because worktree names and session attribution depend on it.
- **Modal exits no longer lose typed input silently (#389).** All eight
  dashboard modals now go through one `useDiscardGuard` hook, and "dirty" means
  "differs from the opened or pre-filled value". The confirm dialog takes focus,
  keeps Tab inside itself, and closes only itself on Esc or a backdrop click.
  The task modal closes only once its save has succeeded.
- **The statusline's memory count uses Claude Code's own project-directory
  encoding (#393, core 3.9.3).** Memory is no longer counted for the wrong
  account.
- **`agent-work.sh` on Linux (core 3.9.1).** Task mtimes are read with the
  probed `stat` dialect instead of an `||` fallback that GNU `stat -f` never
  reached, so `list`/`index` stop reporting filesystem blocks as dates (#373).

### Security

- **A binding file tracked by git no longer picks the account (#392).** Every
  consumer of the binding now ignores a `.claude/settings.local.json` that git
  tracks: spawns, `swarmery account which|env|exec` and the dashboard. The
  project runs under the default account and gets no secret-store variables.
  The check fails closed. It also covers every symlink on the way to the file,
  and it is ignored the same way when git is missing, times out after 2 s or
  errors. The warning names the cause, and the dashboard's account card shows it
  (`ignoredReason` on the binding DTO). Docs: `accounts-pack` 0.3.4 (README
  Known edges, `/account`).

## [0.2.1] - 2026-09-24

### Added

- **Predictive learning loop + local decision classifier (shadow).** Swarmery
  now learns from where its agents' expectations were wrong, even though the
  model's weights do not change. Everything is advisory and local, and nothing
  gates a run or a merge on it.
  - *Forecasts.* A phase doc may carry a `## Forecast` block. The planner writes
    a prior and the executor writes a posterior before its first edit, covering
    areas, files, size and duration bands, outcome, risks and confidence. It is a
    prediction, not a limit. A posterior written after the run's first edit is
    stamped post hoc and excluded from calibration.
  - *Actuals and surprise.* Every phase run records what it actually did
    (`phase_actuals`): git numstat of the run branch, cost, outcome, verify
    verdict, unexpected test failures, continuations and model fallback. A
    deterministic surprise vector and a 0..1 index (`phase_surprise`) compare
    that record with the forecast. A Plans chip and a "Forecast vs actual" tab
    show the index; above `SWARMERY_SURPRISE_NOTIFY` it raises a notify event,
    and an opt-in auto-verify can fire. The retro digest cites
    `[E:phase:<id>]`.
  - *Lessons.* A surprising run that explains its divergence yields 0–2
    area-scoped lesson candidates, each citing evidence present in its input.
    Only the operator's accept makes a lesson active. Active lessons are
    injected into headless phase and plan prompts whose forecast areas overlap
    them, under a hard token budget, and every injection is recorded. A lesson
    can be promoted into the area's nested `CLAUDE.md` on a review branch.
    Effectiveness (area surprise before vs after activation) drives ranking and
    retirement proposals: ineffective, stale, unused or superseded. A proposal
    auto-retires after 14 days without a response.
  - *Calibration.* `/api/calibration` and `swarmery calibration` report forecast
    accuracy per agent, model, effort and project, hiding groups under 20
    samples. The monthly `model-upgrade` routine reads it.
  - *Decision classifier.* `internal/decide` asks cheap typed questions around
    runs, never inside them. The backends are rules, then a local
    OpenAI-compatible server. A claude haiku backend exists but is off, and
    it answers only questions that opt in to leaving the machine; D1 and D2
    don't opt in yet. It asks D1 (how did
    this run end?) after the completion loop's rules, and D2 (session labels)
    for advisor and retro. Both default to shadow, every call is audited in
    `decisions`, and with `SWARMERY_DECIDE_URL` unset nothing changes. A
    third question, D3 (why did a surprising run diverge?), labels the run's
    own divergence paragraph; it is shadow by default (`SWARMERY_DECIDE_D3`).
  - *Core.* The new read-only `area-lessons` skill, plus forecast contracts in
    the planner and executor prompts (core 3.8.0).

- **Opus 5.5 readiness.** Eight phases of work for a model that thinks on every
  turn and follows named stops. The short version: costs are honest again,
  every headless run says out loud which model and how hard, "done" is decided
  by evidence instead of an exit code, a safeguard downgrade is a visible event
  rather than a silent one, and the prompt layer stopped asking Claude to
  narrate its reasoning.
  - *Cost.* Cache writes are priced per TTL — Claude Code writes 1h cache, and
    billing all of it at the 5m rate under-charged every such write by 37.5%.
    Fast-mode turns bill at their own `-fast` SKU. Old transcripts price exactly
    as before until `swarmery backfill --rebuild-text` replays them to learn
    their split, after which `swarmery recost` reprices them.
  - *Runs.* All 14 headless spawn sites pin `--model` and `--effort`; `routines`
    had been sending no model at all, so every tick ran on the account default.
    A run that exits 0 with criteria unticked and no blocked line is resumed in
    the same session, at most twice, inside its own wall-clock budget.
  - *Safeguards.* `model_refusal_fallback` is ingested, turns carry
    `stop_reason`, and a run that ends in a refusal is stamped blocked with the
    reason. The hooks stopped reporting a fallback on nearly every dispatch, and
    stopped vetoing the downgrades they were never meant to block.
  - *Prompts.* One stop/continue rule across `CLAUDE.md`, tech-lead,
    implementation-agent and run-plan; subagent claims are accepted on evidence
    rather than on an artifact existing; review returns blockers only. The
    domain packs lost 23 `<thinking>` instructions and 97 `[PE/…]` tags.

- **Three new packs.** `jira-pack` — ticket triage with mandatory reproduction,
  writeback and code delivery, gated by its own CI contract test.
  `design-pack` — a `/design-implement` workflow with a self-contained pixel
  verification runtime. `accounts-pack` — a multi-account terminal surface and
  the `swarmery account` CLI.
- **Multi-account support end to end.** Account discovery and per-project
  binding (`internal/claudeacct`), an OAuth connect flow with a write-once
  credential handoff, per-account quota fan-out in the usage modal, and a
  statusline chip that warns when a session is running under the wrong account.
  Every spawned `claude` process now runs under the project's bound account.
- **Plan revision.** Saved plans can be revised through the dashboard: a
  revise-mode planning session stages a proposal, and the operator reviews a
  diff and applies it under a conflict guard. Markdown stays the source of truth.
- **Specs and coverage.** A plan may carry a `spec.md` of `SC-n` criteria; phase
  docs declare which they cover, and an uncovered criterion gates the plan run.
- **`internal/runcore`.** One spawn primitive and one shared run budget behind
  the five engines that used to each own their own; a busy pool answers 409.
- **Phase verification.** A phase run can ask to be graded before its worktree
  goes; a failed grade reads as a blocker beside the outcome, never as a second
  status. An unverified phase reads as unverified rather than as done.
- **Task board.** Three lanes, cards captured from a session, dispatch as a
  chosen agent, labels, and a review section with diff, re-run, land and discard.
- **Worktree janitor.** Classifier, sweep, salvage and journal, an inventory
  endpoint, a settings panel, and `swarmery worktrees clean`.
- **Retrospectives.** The retro window exports as one report plus a
  deterministic digest, and the `@system-improver` agent turns that digest into
  a cited, human-gated analysis that can become a plan.
- **Documentation as a gate.** Every registrable agent, skill and command now
  carries a `# How to use` block; `scripts/docgen/` generates and checks them,
  and CI fails on a gap (106/106 today).
- **A public landing page** under `site/`, deployed by GitHub Pages, with Open
  Graph assets so shared links render a preview card.
- **A binary installer.** `scripts/install.sh` detects os/arch, resolves the
  latest release, verifies `SHA256SUMS` and installs to `~/.local/bin` — no Go
  or Node toolchain. `scripts/install-swarmery.sh` remains the source path.
- **Generated counts.** `scripts/docgen/counts.sh` derives every published
  number from the corpus, `apply-counts.sh` splices them into the README and the
  landing page, and CI fails on drift.
- **New CI gates.** Component reference integrity (dead skill/doc refs, pinned
  models, ignored frontmatter), a Claude Code version floor, pack-requirements
  schema sync, a portable-shell scanner, and the counts drift check. The shell
  test suite is now discovered rather than listed.
- **Model-upgrade governance.** A `PreModelSwitch` gate and `PostModelSwitch`
  recorder, a monthly model-upgrade routine, and a version-floor gate.

### Changed

- **`design-pack` 0.4.0.** The pack's main skill is renamed `design-implement`
  → `design-build`, because a plugin that ships both a command and a skill under
  the same name registers them under one key and one of the two is dropped —
  `design-pack` was the only pack in the marketplace with that collision, and
  the casualty was `/design-implement` no longer being offered in the slash-command
  picker. `/design-implement` stays the entry point and its arguments are
  unchanged; only the skill it hands control to has a new name.

- **License split.** The plugin framework (`plugins/`, `scripts/`, `overlays/`,
  `docs/`, `site/` and the repository root) is now **Apache-2.0**; the control
  plane under `tools/swarmery/` stays **PolyForm Noncommercial 1.0.0**, with its
  text moved to `tools/swarmery/LICENSE`. The root `NOTICE` names both regions.
- **`core` 3.0.0 (breaking).** Forty-two agents consolidated into thirteen
  judgment-style agents; eight duplicate commands retired; skills moved to
  progressive disclosure. See `docs/MIGRATION-core-3.md`.
- Executors must write a phase Completion Report into the phase doc itself —
  a hard gate, because a report elsewhere is invisible to the operator.
- Planners must emit per-step tickable acceptance criteria: one dispatch, one
  checkbox; aggregates only as final gates.
- `SubagentStop` writes the delegation ledger, so orchestrators stop
  hand-keeping it.
- A Bash shape guard refuses malformed commands, worktree escapes and ambiguous
  git calls before the classifier sees them.
- Restricted agent classes are enforced rather than declared, and every model
  reference is an alias rather than a pinned id.

### Fixed

- The retro judge was scoring its own scoring runs.
- The task ↔ session link had no live writer; sessions were never attached.
- Headless runs could not write, test or commit — every spawn now declares its
  permission mode, guarded by a test.
- Session queries materialised a full turns scan every time.
- A plan or phase ran in the project root rather than in its declared repo.
- Two migration files could claim the same version; the daemon now refuses to
  start instead.
- Checkboxes inside code fences were counted as plan progress.
- Phantom sessions were minted from title-only transcripts.
- BSD-only shell shapes broke on Linux, so several suites had never run green
  off macOS.
- Open Dependabot and CodeQL alerts closed.

## [0.2.0] - 2026-07-31

First tagged release of the control plane, with binaries for
`{darwin,linux}-{amd64,arm64}` and a `SHA256SUMS` manifest.

### Added

- Session indexing from `~/.claude/projects/` into local SQLite, served as a
  dashboard on `:7777` from a single Go binary with an embedded React SPA.
- A permission-approval queue: hook shim, long-poll backend, approvals screen,
  live nav badge, and `AskUserQuestion` answered from the dashboard.
- Task dispatch — headless spawns into git worktrees, with gates, sentinels and
  auto-verification.
- Planning mode, epics rollup with a dependency graph, routines (cron, webhook
  and manual), playbooks, an embedded per-worktree terminal, an agent hub, a
  system hub, memory and per-project insights, and six curated themes.
- Cost and usage analytics, retro scorecards with a friction board and advisor
  recommendations, and per-agent run history.
- The marketplace itself: `core` plus the first domain packs, the workspace CLI
  (`agent-work.sh`), the neutrality ratchet, and the overlay schema.

[Unreleased]: https://github.com/atretyak1985/swarmery/compare/swarmery-v0.2.3...HEAD
[0.2.3]: https://github.com/atretyak1985/swarmery/compare/swarmery-v0.2.2...swarmery-v0.2.3
[0.2.2]: https://github.com/atretyak1985/swarmery/compare/swarmery-v0.2.1...swarmery-v0.2.2
[0.2.1]: https://github.com/atretyak1985/swarmery/compare/swarmery-v0.2.0...swarmery-v0.2.1
[0.2.0]: https://github.com/atretyak1985/swarmery/releases/tag/swarmery-v0.2.0
