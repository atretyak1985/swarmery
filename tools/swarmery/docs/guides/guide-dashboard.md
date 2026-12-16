# The dashboard

The dashboard at `http://localhost:7777` is organised as ten **places** in one
sidebar. A place is a destination, not a page: each one gathers everything about one
question under tabs, so you look for *what you want to know*, not for which screen
happened to grow the feature.

```stats
10 | places in the sidebar | hot
2 | scopes — all projects, or one
1 | needs-you queue for everything waiting on you
⌘K | search and jump from anywhere
```

## Two scopes

Every place is read in one of two scopes:

| Scope | Address | What you see |
|---|---|---|
| **All projects** | `/`, `/sessions`, `/health`, … | The whole fleet on this machine |
| **One project** | `/p/<slug>/…` | The same places, narrowed to that project |

The **project switcher** at the top of the sidebar is the scope control: pick a
project to enter its `/p/<slug>/…` pages, or *All projects* to leave. Inside a
project the address *is* the filter, so there is nothing to keep in sync. Some fleet
pages (Sessions, for one) also carry a project chip (`● all projects ▾`) in their own
filter row, to narrow the list without leaving the fleet.

**Plans** and **Knowledge** only make sense inside one project. Under *All projects*
their rows are dimmed and open the project you visited last (or the project list,
if you have never opened one). **Docs** is the opposite: it documents swarmery
itself, so it always opens the same fleet-wide `/docs`.

## The places

The sidebar has three groups. The main group is the daily work:

| Place | Answers | Tabs |
|---|---|---|
| **Today** | What do I do now? | — |
| **Needs you** | What is waiting on my decision? | — (what blocks a session, then *Can wait*, then *Closed by the agent*) |
| **Sessions** | What are my agents doing, and what did it cost? | — |
| **Plans** | What is planned, queued and running in this project? | New plan · Plans · Board · Playbooks |

The **Improve** group is where the system gets better, not just busier:

| Place | Answers | Tabs |
|---|---|---|
| **Health** | How is the agent fleet doing, and what should change? | Overview · Agents · Friction · Estimates · Advisor · Cost & tokens |
| **Learning** | What has the system learned, and can it be trusted? | Lessons · The classifier · Forecast honesty · Proof |
| **Knowledge** | What does this project know about itself? | Memory · Architecture · Serena · Graphify |

The bottom group holds the machinery:

| Place | Answers | Tabs |
|---|---|---|
| **Docs** | How does swarmery work? | — (these guides and the reference docs) |
| **System** | What agents, skills, plugins, hooks and routines exist? | Agents · Skills · Plugins · Hooks · Routines · Insights |
| **Settings** | How is this machine set up? | Appearance · Accounts · Notifications · Projects |

A place's tab lives in the address (`?tab=…`, or `/system/<tab>`), so every view can
be linked and bookmarked. Only two rows carry a signal: **Needs you** shows how many
sessions are blocked on you, and **Sessions** shows a live dot while a session runs.

## Today

The home of both scopes. A clock line, then **The loop, this week** — five joined
stages, *Plan → Run → Measure → Learn → Change* — where any stage with something
waiting on you turns amber and links straight to it. Beside it, **Waiting on you**
(the top of Needs you) and **Live now** (running sessions). Below, **Today in
detail** keeps the full day view: how long agents waited on you, which tools caused
it (with an inline *stop asking* that writes an auto-approve rule), and the day's
notable sessions.

## Needs you

Everything that waits on you, in one list, oldest first: permission **approvals**,
questions a session asked instead of guessing, and phases a plan run stopped on.
These rows block a session — nothing runs until you answer — and only they count
towards the number on the sidebar badge.

Below them, never mixed in, two lower sections:

- **Can wait — nothing here blocks a session.** Advisor recommendations,
  agent-change proposals, alerts, plan reviews, lessons proposed for retirement and
  paused accounts. Each opens in its own detail with the consequence of every
  button, and with the agent's suggestion where it left one.
- **Closed by the agent** — the verdicts an agent applied to that lower section in
  the last 7 days. Each keeps an **undo**.

Lesson candidates and the classifier's answers are decided on **Learning**
(*Lessons* and *The classifier*), not here.

The list is on the left, the selected item on the right, and the keyboard does the work:

| Key | Action |
|---|---|
| `j` / `k` | Next / previous item — through the blocking rows, then on into the lower sections |
| `e` | Move focus onto the card's main button (allow once, answer, …); it never decides by itself |
| `x` | The card's secondary button (deny, dismiss) where it carries the key; nothing in the lower sections |
| `o` / `→` | Into the detail pane |
| `←` | Back to the list |

Answering a blocker opens the next one while one is left, then the first row that
can wait.

Approval rules and the decision history live one link away, on the
**manage** page (`/approvals/manage`). How approvals behave — the timeout,
the fail-open fallback, the rule glob — is covered in the [Sessions guide](guide-sessions.md).

## Sessions

Every transcript on the machine, grouped by day, live over a WebSocket. A plan run
collapses into one card inside its day and fans out on click. Search, status and
account chips narrow the list; a session opens into chat, timeline and diffs. The
[Sessions guide](guide-sessions.md) covers what the daemon reads and how cost is computed.

## Plans

Everything before and around a run: the Planning Mode interview (**New plan**),
the plans and their phases (**Plans**), single cards and the dispatcher (**Board**),
and the recipes cards run under (**Playbooks**). The [Plans guide](guide-plans.md) covers all four.

## Health

One date range for the whole place, shown in a status strip that answers three
questions: what this window looks like, what is waiting on you, and what changed
because of you. Then:

| Tab | What it shows |
|---|---|
| **Overview** | One sentence about the fleet, the agents that moved it, and the friction you can remove right now |
| **Agents** | Per-agent scorecards — runs, error rate, success rate, cost, p95 duration — each with **Improve** |
| **Friction** | Denied tools (with a one-click allow rule), the most repeated errors, approval wait times |
| **Estimates** | Estimated versus actual hours per workspace task, and the lessons your retrospectives recorded |
| **Advisor** | Evidenced recommendations from the deterministic rule engine, and the agent-change proposals awaiting a decision |
| **Cost & tokens** | Cost, tokens, runs and cache over time, broken down by project, model, account, agent and skill |

The [Retro reference](retro.md) explains every metric and advisor rule.

### The auto mode permission check

In auto mode, Claude Code clears every tool call with a permission check that runs
on Claude's servers. When that check fails to answer, the call is refused with
*"The server-side auto mode classifier gave no verdict"*, and after ten such
answers in a row the turn stops by itself. The cause is outside swarmery and nothing
here retries or resumes a session — the dashboard only makes the outage visible
while it is happening:

- **Overview** carries one line, *Auto mode permission check*: how many checks went
  without a verdict in the last hour, in how many sessions, and when the last one
  was. It reads *answering* when there were none.
- Three or more within ten minutes raise **one alert in Needs you** (under *Can wait*)
  for the whole burst. It has no button: it closes on its own after thirty minutes
  without a failed check. `SWARMERY_AUTOMODE_ALERT_MIN` changes the threshold
  (default `3`; read when the daemon evaluates, once a minute).

`GET /api/health` reports the same facts in `autoModeClassifier`:

| Field | Meaning |
|---|---|
| `noVerdictLastHour` | Tool calls refused for want of a verdict in the last hour |
| `sessionsLastHour` | Distinct sessions those calls belong to |
| `lastAt` | Timestamp of the newest such call; `null` when there is none |
| `alerting` | `true` while the `auto_mode_no_verdict` alert is open |

The numbers are recomputed at most every 30 seconds, and a read that fails reports
zeroes rather than failing the health endpoint.

## Learning

| Tab | What it shows |
|---|---|
| **Lessons** | Lessons drawn from runs that landed far from their forecast. Nothing becomes active without your accept; each active lesson carries a measured effect, and ineffective, stale or unused ones are proposed for retirement |
| **The classifier** | The optional local-model classifier: each question, its mode (off · watching · acting) and how often it agrees with what happened. The [Decisions guide](guide-decisions.md) covers setting it up |
| **Forecast honesty** | How well forecasts match outcomes, per group once a group has enough runs, and the routing report |
| **Proof** | The decisions you made and their measured effect |

Learning is fleet-wide: inside a project it shows the same data, and only its links
into Needs you follow the project.

## Knowledge

What one project knows about itself: its Claude Code auto-**Memory**, its
**Architecture** map, and the **Serena** and **Graphify** tool dashboards when those
packs are enabled.

## Docs, System and Settings

**Docs** is this page — guides first, then the reference docs.

**System** is the registry of the agent system itself: **Agents**, **Skills** (the
skills, commands and templates catalog), **Plugins** (a project's pack toggles),
**Hooks**, **Routines** (scheduled and webhook automation) and **Insights**.

**Settings** is machine-wide: **Appearance** (theme, daemon health, worktrees,
connectors), **Accounts** (your Claude accounts), **Notifications** (background
toasts) and **Projects** (the project list). A project's own settings — pack toggles,
archive, detach — are at `/p/<slug>/settings`.

**Settings → Resources** is the shared resource pool every daemon-started run draws
from: what is reserved and used right now, who holds it, the sessions the pool does
not govern, recent refusals, and the settings themselves — the session cap, the
test-worker and memory pools, each kind's share, the recommended preset and the
change log. How the pool behaves is in the [resource pool guide](guide-resource-pool.md).

**Settings → This machine → Daemon settings** lists every `SWARMERY_*` key the
daemon reads, grouped by area. Each row shows its effective value, where that value
comes from (**stored** by the dashboard, which overrides **env**, the daemon's
environment, which overrides the built-in **default**) and when a change takes
effect: **live** keys on their next read, **restart** keys only after a daemon
restart (a banner then gives the restart command; there is no restart button).
Editable keys get an inline editor that checks the value's type before saving, and
**Reset** drops a stored value. Binaries, paths, trust settings and credentials
(`CLAUDE_BIN`, for example) are locked — *set via environment only* — and a secret
shows only set / unset. Pool-owned keys link to **Resources**, where they are
edited. The change log sits below the list. Every key, its default and its reload
mode is in the generated [settings catalogue](../settings.md).

## Search from anywhere

**⌘K** (Ctrl+K elsewhere) opens a palette that searches sessions, message text,
files and projects as you type, plus a navigation section. Picking a file lists the
sessions that touched it — that is the reverse lookup from a file to the work that
changed it. ↑/↓ and Enter to go, Escape to close.

## Old addresses

Pages that became tabs keep their old addresses as redirects, so bookmarks and links
in older notes still land in the right place:

| Old address | Now |
|---|---|
| `/approvals` | Needs you → the pending permission requests |
| The retired decisions page, by its old tab | *approvals* → Needs you's permission requests · *advisor*, *proposals*, *alerts*, *reviews*, *retire* → Needs you → Can wait, opened on that kind · *handled* → Needs you → Closed by the agent · *classifier*, *lessons* → Learning → The classifier, Lessons · no tab → Needs you → Can wait |
| `/analytics` | Health → Cost & tokens |
| `/retro` | Health → Agents |
| `/lessons`, `/decisions` | Learning → Lessons, The classifier |
| `/routines` | System → Routines |
| `/projects` | Settings → Projects |
| `/p/<slug>/board`, `/planning`, `/playbooks` | Plans → Board, New plan, Playbooks |
| `/p/<slug>/memory`, `/architecture`, `/serena`, `/graphify` | Knowledge → the matching tab |
| `/system/toolkit` | System → Skills |
