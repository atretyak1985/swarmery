# Phase 4 — Marketplace documentation

**Repo:** `/Volumes/Work/swarmery`
**Branch:** `feat/ui-explainers-and-docs`
**Depends on:** — **fully independent.** Touches only `docs/*.md`, sharing no file with phases 1–3, so it can run first, last, or concurrently.
**Estimate:** ~1h

---

## Objective

Write down the marketplace mechanics that currently exist only as tribal knowledge — most
importantly the distinction that costs people the most time: **`plugins/**` in this repo is not what
your session runs.**

## The gap, measured

Verified by grep over `docs/*.md` before writing this plan:

| Topic | Current coverage |
|-------|------------------|
| `~/.claude/plugins/cache` | **nowhere** |
| `--plugin-dir` | **nowhere** |
| Drift — `enabledPlugins` listing a pack that is not installed | **nowhere** |
| `/plugin update` | one passing mention (`ONBOARDING.md:98`) |
| semver bump → adoption | one table cell (`EXTENDING.md:12`), one list item (`EXTENDING.md:25`) |

`docs/PLUGINS.md` explains *which* packs exist and *how to switch one on* thoroughly. What it never
explains is **how an enabled pack physically reaches a session**, which is where the confusion
actually lives.

Note that `CLAUDE.md` does describe cache-vs-`--plugin-dir` under "Self-hosting" — but that section
is written for someone working *on* this repo. Consumers never read it, and `docs/` is what the
dashboard serves at `/docs`.

---

## Tasks

### Task 1 — "How a plugin reaches your session" in `PLUGINS.md`

**Files:** Modify `docs/PLUGINS.md`

- [x] **Step 1: Confirm the insertion point**

Run: `grep -n "^## \|^---" docs/PLUGINS.md | head -8`
Expected: `## Enabling and disabling` around line 5, followed by a `---` before
`## core — the mandatory baseline`.

- [x] **Step 2: Insert the new section**

Place it immediately **after** the `## Enabling and disabling` section and **before** the `---` that
precedes `## core`. It answers the question the previous section provokes.

````markdown
## How a plugin reaches your session

Enabling a pack does not copy any file into your project. The path from this repo to a running
session has four steps, and knowing them explains almost every "my change did not take effect"
report.

1. **The marketplace manifest** — `.claude-plugin/marketplace.json` in this repo lists every plugin
   and the directory it is published from. Each plugin's own version lives in
   `plugins/<pack>/.claude-plugin/plugin.json`. (Corrected during execution: the manifest's only
   `version` key is `metadata.version`; the per-plugin entries carry name/source/description only.)
2. **Your project opts in** — `enabledPlugins` in the project's `.claude/settings.json` names the
   packs it wants, as `"<pack>@swarmery": true`.
3. **Claude Code installs into its cache** — on session startup, enabled packs are fetched from the
   marketplace into `~/.claude/plugins/cache`.
4. **The session loads from the cache** — never from a local checkout.

**Step 4 is the one that surprises people.** Editing `plugins/core/agents/<agent>.md` in a clone of
this repo changes nothing about a running session, because the session is reading its own cached copy.

### Getting your changes into a session

| You want | Do this |
|----------|---------|
| Test an uncommitted plugin change, right now | `claude --plugin-dir plugins/core` — repeatable, one `--plugin-dir` per pack. This is the way to run work that is not committed and released, and it affects only that session. |
| Ship a change to every consumer | Bump the plugin's `version` in `plugins/<name>/.claude-plugin/plugin.json`, push, then run `/plugin update` in each consumer. |
| Refresh your own machine's cache after committing locally | `scripts/sync-cache.sh` rsyncs each `plugins/<pack>/` over the matching installed version directories under `~/.claude/plugins/cache/swarmery/` (packs that are not installed are skipped; `.claude-plugin/` is excluded). Designed to run from a `post-commit` hook, but it rewrites the shared cache for **every** project on the machine — prefer `--plugin-dir` when you only want to try something out. |

**Bump the semver.** Consumers adopt a plugin by version. A change pushed without a version bump is
a change no consumer will ever pull, and the failure is silent — `/plugin update` simply reports
nothing to do.

### When enabled and installed disagree

`enabledPlugins` records intent; the cache records reality. They come apart in ordinary ways:

- a pack was enabled in `settings.json` but no session has started since, so it was never fetched;
- a pack was renamed or removed from the marketplace while a consumer still lists it;
- a project was copied from another project along with its `settings.json`.

The symptom is an agent or command that "should exist" and does not. Check what is actually
installed under `~/.claude/plugins/cache` before debugging the pack itself.

### Overriding instead of forking

A component in a project's own `.claude/` **wins** over a plugin component with the same name. That
is the supported way to change a pack's behaviour for one project — not editing the cache, and not
forking the pack. When a second project needs the same change, promote it upward instead; see
[EXTENDING.md](EXTENDING.md).
````

- [x] **Step 3: Verify the markdown still renders**

Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery && make copy-docs && go run ./cmd/swarmery serve &
sleep 3 && curl -s localhost:7777/api/docs/plugins | head -c 200
kill %1
```
Expected: JSON containing the doc's markdown, including the new section.

- [x] **Step 4: Commit**

```bash
cd /Volumes/Work/swarmery
git add docs/PLUGINS.md
git commit -m "docs: explain how an enabled plugin actually reaches a session"
```

---

### Task 2 — Make the payoff test in `ONBOARDING.md` explicit

**Files:** Modify `docs/ONBOARDING.md`

The closing section already prescribes the right ritual but assumes the reader knows why each step
matters.

- [x] **Step 1: Confirm the target**

Run: `grep -n "The payoff test" docs/ONBOARDING.md`
Expected: one line (~96).

- [x] **Step 2: Replace that section**

```markdown
## The payoff test (prove porting is dead)
1. Bump the `version` in `plugins/core/.claude-plugin/plugin.json`; push.
2. In each consumer: `/plugin update`.
3. Confirm the change lands in every project with **zero per-project file copying**.

This is the whole reason swarmery exists — verify it explicitly once ≥2 consumers are live.

Two things make this test fail, and both are silent:

- **No version bump.** Consumers adopt by version. Without the bump, `/plugin update` reports
  nothing to do and everyone stays on the old copy.
- **Testing against a local checkout.** A session runs the pack from `~/.claude/plugins/cache`, not
  from `plugins/**` in a clone. To try uncommitted work, start the session with
  `claude --plugin-dir plugins/core`. See [PLUGINS.md](PLUGINS.md#how-a-plugin-reaches-your-session).
```

- [x] **Step 3: Commit**

```bash
cd /Volumes/Work/swarmery
git add docs/ONBOARDING.md
git commit -m "docs: spell out the two silent failure modes of the payoff test"
```

---

### Task 3 — Cross-link from the concepts doc

**Files:** Modify `tools/swarmery/docs/concepts.md`

Only do this task if phase 3 has landed; otherwise skip it and note the skip in your report.

- [x] **Step 1: Check whether the file exists**

Run: `ls tools/swarmery/docs/concepts.md`
If it does not exist, skip to Task 4.

- [x] **Step 2: Append a pointer at the end of the file**

```markdown
---

Plugin and marketplace mechanics — how an enabled pack reaches a session, why a semver bump is
mandatory, and what `--plugin-dir` is for — live in [PLUGINS.md](plugins).
```

- [x] **Step 3: Confirm the drift test still passes**

The appended block adds no `##` heading, so the bijection is untouched.

Run: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/docsfs/ -run Glossary`
Expected: PASS.

- [x] **Step 4: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/docs/concepts.md
git commit -m "docs(swarmery): link concepts to the marketplace mechanics"
```

---

### Task 4 — Neutrality review

The neutrality ratchet (`scripts/scan-flavor.sh`) scans `plugins/` only, so nothing here is caught
automatically. This is a manual read, not a script.

- [x] **Step 1: Run the scan anyway, to confirm it is unaffected**

Run: `cd /Volumes/Work/swarmery && bash scripts/scan-flavor.sh`
Expected: `✓ clean`. (It should be, since this phase changed no file under `plugins/`.)

- [x] **Step 2: Read the new prose for brand and domain tokens**

Re-read every paragraph added in Tasks 1–3. Confirm there are no company names, product names,
internal repo names, environment aliases, or cloud regions — and no domain vocabulary (drones,
wearables, and so on). Use neutral placeholders such as `<project>` and `<pack>` throughout.

- [x] **Step 3: Confirm nothing under `plugins/` was touched**

Run: `cd /Volumes/Work/swarmery && git diff --name-only dev...HEAD -- plugins/ | wc -l`
Expected: `0`.

---

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   (marketplace docs live in docs/)
Branch: feat/ui-explainers-and-docs

Read first:
  - <task-dir>/plan/README.md
  - docs/PLUGINS.md        (whole file — you are inserting one section into it)
  - docs/ONBOARDING.md     (the closing "payoff test" section)
  - docs/EXTENDING.md      (the graduation rule you will cross-link to)
  - CLAUDE.md              ("Self-hosting" — the cache/--plugin-dir facts, written
                            for contributors; you are restating them for consumers)

Execute Tasks 1–4 of phase-4-marketplace-docs.md in order, committing after each.

Rules:
  - This phase touches docs/*.md and (optionally) tools/swarmery/docs/concepts.md.
    Nothing else. If you find yourself editing plugins/** or any source file, stop.
  - Do not restructure PLUGINS.md. One new section, in the specified position.
  - Task 3 is conditional on phase 3 having landed. If concepts.md is absent,
    skip it and say so.
  - Prose uses neutral placeholders (<project>, <pack>). No brand or domain tokens.

Verify before reporting:
  bash scripts/scan-flavor.sh                        # must print "clean"
  git diff --name-only dev...HEAD -- plugins/ | wc -l  # must be 0
  grep -c "plugin-dir" docs/PLUGINS.md docs/ONBOARDING.md

Report back: commit SHAs, whether Task 3 ran or was skipped, and any place where
the existing docs contradicted what you wrote.
```

## Acceptance criteria

- [x] `docs/PLUGINS.md` carries a `## How a plugin reaches your session` section, positioned after "Enabling and disabling" and before the per-pack sections.
- [x] That section states plainly that a session loads from `~/.claude/plugins/cache`, not from a local checkout.
- [x] `--plugin-dir`, `/plugin update`, the mandatory semver bump, and `scripts/sync-cache.sh` are each documented with the situation that calls for them.
- [x] Enabled-vs-installed divergence is described with its three ordinary causes and its symptom.
- [x] The project-local override mechanism is documented and cross-linked to `EXTENDING.md`.
- [x] `docs/ONBOARDING.md`'s payoff test names both silent failure modes and links to the new PLUGINS.md section.
- [x] `concepts.md` links to the marketplace mechanics (or the skip is reported).
- [x] `git diff --name-only dev...HEAD -- plugins/` is empty; `scripts/scan-flavor.sh` prints `✓ clean`.
- [x] The new prose contains no brand or domain tokens.
