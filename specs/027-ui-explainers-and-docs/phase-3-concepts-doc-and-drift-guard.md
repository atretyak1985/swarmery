# Phase 3 — `concepts.md`, docs plumbing, heading anchors, drift guard

**Repo:** `/Volumes/Work/swarmery` · module `tools/swarmery`
**Branch:** `feat/ui-explainers-and-docs`
**Depends on:** Phase 1 (needs the registry's ids and terms). Independent of phase 2 — the two can run in parallel.
**Estimate:** ~2h

---

## Objective

Give every concept a long-form home, serve it at `/docs/concepts`, make `Read more →` actually land
on the right heading, and lock the registry and the doc together with a test that fails in both
directions.

## Design

### Why the drift test is Go, and why it lives in `internal/docsfs`

`tools/swarmery/web` has no JS test runner and this plan does not add one. The check is pure text
comparison over two committed files, so it works equally well from Go — and `internal/docsfs` is one
of the three paths the CI coverage gate already excludes
(`.github/workflows/swarmery-ci.yml:53` greps out `/(cmd/swarmery|web|internal/docsfs)/`), so a test
package there costs nothing in coverage math while still running under `make test`.

The two files it reads — `tools/swarmery/docs/concepts.md` and `tools/swarmery/web/src/lib/glossary.ts`
— are both **committed**. Only `internal/docsfs/content/` is gitignored, so the test is not affected
by whether `make copy-docs` has run.

### Heading anchors

`web/src/lib/markdown.tsx` renders every heading as a `<div>` with no `id`
(`const h = /^(#{1,4})\s+(.*)$/` → `out.push(<div className={…}>…</div>)`). Phase 3 changes the
element to a real `<h2>`–`<h5>` carrying `id={slugify(text)}` **while keeping the className
expression byte-identical**, because that renderer is shared by `/docs`, the Handoff card, plan docs
and the memory views — a styling change here is a four-surface regression.

Heading levels map `#`→`h2` … `####`→`h5`: the pane already renders the document title in its own
`<h1>` (`Docs.tsx`), so a markdown `#` must not produce a second `h1`.

---

## Tasks

### Task 1 — Heading ids in the markdown renderer

**Files:** Modify `web/src/lib/markdown.tsx`

- [x] **Step 1: Confirm the current shape**

Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web
grep -n "HEADING_SIZES\|^\s*// Heading." src/lib/markdown.tsx
```
Expected: the `HEADING_SIZES` map (~line 47) and the `// Heading.` comment (~line 164).

- [x] **Step 2: Add the slug helper next to `HEADING_SIZES`**

```ts
/** Heading id for in-page anchors: lowercase, non-alphanumeric runs collapsed
 * to a single dash, ends trimmed. Kept in sync with the glossary's doc.anchor
 * values by internal/docsfs/glossary_drift_test.go. */
function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}
```

- [x] **Step 3: Replace the heading branch**

Replace the `out.push(<div …>{renderInline(h[2] ?? '', key)}</div>)` call with a real heading tag
carrying an id. The className expression is copied across unchanged:

```tsx
    // Heading. Real h2–h5 (the pane owns the h1) with a slug id so /docs
    // deep links like /docs/concepts#handoff resolve.
    const h = /^(#{1,4})\s+(.*)$/.exec(line);
    if (h !== null) {
      flushParagraph(para, `${key}-p`, out);
      const level = (h[1] ?? '#').length;
      const text = h[2] ?? '';
      const Tag = (['h2', 'h3', 'h4', 'h5'] as const)[level - 1] ?? 'h5';
      out.push(
        <Tag
          key={key}
          id={slugify(text)}
          className={`mt-3 mb-1.5 font-semibold text-ink first:mt-0 ${HEADING_SIZES[level] ?? 'text-[13px]'}`}
        >
          {renderInline(text, key)}
        </Tag>,
      );
      i += 1;
      continue;
    }
```

- [x] **Step 4: Type-check**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit`
Expected: no output.

- [x] **Step 5: Confirm no styling drift**

Run: `cd /Volumes/Work/swarmery && git diff -- tools/swarmery/web/src/lib/markdown.tsx | grep '^[-+].*className'`
Expected: the removed and added `className` lines are character-identical apart from indentation.

- [x] **Step 6: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/lib/markdown.tsx
git commit -m "feat(swarmery): markdown headings render as h2-h5 with slug ids"
```

---

### Task 1b — Inline markdown links

**Files:** Modify `web/src/lib/markdown.tsx`

**Why this task exists.** `renderInline` (`markdown.tsx:12-43`) handles code spans, bold and italic
— and nothing else. There is no link case at all, so every markdown link in every doc the daemon
serves renders as the literal string `[text](url)`. This is pre-existing (`docs/PLUGINS.md` already
links to Serena's site) but it blocks *this* task specifically: `concepts.md` is built on
cross-references, and the "Read more →" affordance would land readers on a page whose own internal
links are broken text.

- [x] **Step 1: Confirm the gap**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && grep -c '](' src/lib/markdown.tsx`
Expected: `0` — no link syntax is handled.

- [x] **Step 2: Add the link alternative to the inline regex**

The link alternative must come **before** the emphasis alternatives so that a bracketed label
containing `*` cannot be mis-parsed. Replace the regex and the destructuring:

```tsx
  const inline = /`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\)|\*\*([^*]+)\*\*|\*([^*\n]+)\*/g;
```

```tsx
    const [, code, linkText, linkHref, bold, italic] = m;
```

- [x] **Step 3: Add the link branch**

Insert between the `code` branch and the `bold` branch:

```tsx
    } else if (linkText !== undefined && linkHref !== undefined) {
      out.push(
        <MarkdownLink key={key} href={linkHref} label={linkText} labelKey={`${key}-l`} />,
      );
```

- [x] **Step 4: Add the link component above `renderInline`**

```tsx
/** Resolve a markdown href to something the SPA can navigate.
 *
 * Three shapes occur in the docs the daemon serves:
 *   http(s)://…      → external, opens in a new tab
 *   #anchor          → same-page heading, handled by the browser + Docs.tsx
 *   OTHER.md#frag    → a sibling doc, which the docs pane addresses as
 *                      /docs/<slug> where slug is the lowercased basename
 *
 * Anything else is treated as an in-app route. */
function MarkdownLink({
  href,
  label,
  labelKey,
}: {
  href: string;
  label: string;
  labelKey: string;
}): JSX.Element {
  const cls = 'text-brand underline decoration-brand/40 underline-offset-2 hover:decoration-brand';
  const body = renderInline(label, labelKey);

  if (/^https?:\/\//.test(href)) {
    return (
      <a href={href} target="_blank" rel="noreferrer noopener" className={cls}>
        {body}
      </a>
    );
  }
  if (href.startsWith('#')) {
    return (
      <a href={href} className={cls}>
        {body}
      </a>
    );
  }
  const md = /^([^#]+)\.md(#.*)?$/i.exec(href);
  if (md !== null) {
    const slug = (md[1] ?? '').toLowerCase();
    return (
      <Link to={`/docs/${slug}${md[2] ?? ''}`} className={cls}>
        {body}
      </Link>
    );
  }
  return (
    <Link to={href} className={cls}>
      {body}
    </Link>
  );
}
```

Add `import { Link } from 'react-router-dom';` at the top. Every consumer of `markdown.tsx` already
renders inside the router, so this introduces no new constraint.

- [x] **Step 5: Verify against real docs**

Run: `cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit`

Then start the daemon and open `/docs/plugins`. Check:
1. `[Serena](https://oraios.github.io/serena/)` renders as a link opening in a new tab.
2. `[EXTENDING.md](EXTENDING.md)` renders as a link navigating to `/docs/extending`.
3. `[PLUGINS.md](PLUGINS.md#how-a-plugin-reaches-your-session)` navigates to `/docs/plugins` and
   scrolls to that heading (this depends on Task 1's heading ids and Task 2's hash effect).
4. A literal `[` in prose that is not a link is still rendered as `[`.

- [x] **Step 6: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/lib/markdown.tsx
git commit -m "feat(swarmery): render markdown links in the docs renderer"
```

---

### Task 2 — Scroll to the hash on the docs page

**Files:** Modify `web/src/pages/Docs.tsx`

- [x] **Step 1: Confirm the render site**

Run: `grep -n "<Markdown text={rendered.body} />" src/pages/Docs.tsx`
Expected: one line.

- [x] **Step 2: Add the hash effect**

Extend the existing `react-router-dom` import to include `useLocation`, then add this effect after
the one that fetches the doc:

```tsx
  const { hash } = useLocation();

  // Deep links from <Explain>'s "Read more →" carry a heading anchor. The doc
  // body arrives asynchronously, so scroll after `doc` lands, not on mount.
  useEffect(() => {
    if (doc === null || hash === '') return;
    const el = document.getElementById(decodeURIComponent(hash.slice(1)));
    if (el !== null) el.scrollIntoView({ block: 'start' });
  }, [doc, hash]);
```

- [x] **Step 3: Type-check and commit**

```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npx tsc --noEmit
cd /Volumes/Work/swarmery
git add tools/swarmery/web/src/pages/Docs.tsx
git commit -m "feat(swarmery): docs pane scrolls to the linked heading"
```

---

### Task 3 — Write `concepts.md`

**Files:** Create `tools/swarmery/docs/concepts.md`

Each `##` heading must equal the registry's `term` **exactly** — the drift test compares them
literally.

- [x] **Step 1: Write the file**

````markdown
# Concepts

What the dashboard's vocabulary means, and what to do about each thing. Short definitions of the
same terms appear in the UI itself behind the `?` and `!` buttons; this page is the long form.

`?` marks reference material. `!` marks a state that is asking you to do something.

## Handoff

When a live session's context footprint crosses **150k tokens**, the daemon spends one cheap model
run writing a continuation brief — what has been done, what is left, which files were touched — to
`~/.swarmery/handoffs/<uuid>.md`. The session's card then shows a violet `Handoff` chip.

This is a parachute, not an alarm. Nothing is broken; the daemon has simply made it cheap for you to
start over on a clean context whenever you want to.

**Why it exists.** At a near-full window every further turn re-reads almost the whole window. A long
session does not just get slower — it gets monotonically more expensive per unit of work, and the
model's attention is spread across a lot of history that stopped being relevant hours ago.

**Using it.** Open the session, expand the rail's `handoff` section, read the brief, press *copy
resume command*, then stop the session and paste the command into a fresh terminal. Commit or stash
first: the brief describes the state of your work, it does not save it.

**Mechanics.**

| | |
|---|---|
| Trigger | newest assistant turn's `tokens_in + cache_read + cache_write` ≥ 150k |
| Liveness | only sessions active within the last 2 hours are candidates |
| Regeneration | not until the context grows another 75k past the last brief |
| Per-tick cap | 3 briefs per 30-minute tick; overflow is logged, never silently dropped |
| Model | `SWARMERY_HANDOFF_MODEL`, default `claude-sonnet-5` |
| Off switch | `SWARMERY_HANDOFF=off` |

The regeneration gate matters: without it, a still-open fat session would pay for a new brief every
tick forever.

## Context footprint

The `Nk ctx` chip on a session row is how full the model's window was on the newest assistant turn —
input tokens plus cache reads plus cache writes. It is the single best predictor of what a session
is costing you.

The chip is deliberately absent below 150k: a healthy context is not news. It appears **amber at
150k** and turns **red at 300k**, the same danger line the advisor uses.

At amber, `/compact` or splitting the work is usually enough. At red, every further turn re-reads a
near-full window, and a restart is the cheap option rather than the drastic one — expect a
[Handoff](#handoff) brief to already be waiting. Structurally, the fix is to stop planning one
marathon session and start planning several short ones.

## Orphaned / dead

**orphaned** — the transcript is still being written but the daemon can no longer see a process that
matches it. **dead** — the process is gone.

Either way, nothing is advancing this session, and it will sit in the list looking almost alive
until you close it out.

**What to do.** If the terminal that started it is still open, reattach there. Otherwise use *Kill*,
which stays available for orphaned rows. If the work matters, resume from the session's
[Handoff](#handoff) brief rather than trying to revive the process.

## Stop vs Kill

Two different promises, and the difference is not cosmetic.

**Stop** is graceful: the server sends `SIGTERM` and escalates to `SIGKILL` only after a grace
period, and the row is recorded as **completed**. It needs no PID, which means it can also close out
a zombie row that Kill cannot touch.

**Kill** is immediate, requires a known PID, records the row as **killed**, and is offered only for
sessions that are running or orphaned.

Prefer Stop. The grace period is what lets an agent finish the file it is halfway through writing.

## Attach / Detach

**Attach** wires a project into swarmery: merged entries in the project's `.claude/settings.json`,
`project.json`, the statusline, and the hooks the control plane needs. **Detach** is its exact
mirror, restoring from the `.bak` that attach wrote.

Both run a **dry run first** and show you every file that would change before anything is written.
Lines beginning with `!` in that preview flag foreign values the merge refused to overwrite — the
tool will not clobber something you configured by hand, so those are yours to resolve.

## Session outcome

Your verdict on a finished session: **success**, **fail**, or **abandoned**. It is set by hand and
never inferred, which is exactly what makes it worth trusting in the analytics.

Use *abandoned* for work you walked away from. It is a different signal from *fail*: one says the
approach did not work, the other says you never found out. Sessions left unlabelled are invisible to
outcome analytics.

## Playbooks

A playbook is a selectable execution recipe: an ordered chain of stages, each run as its own
headless pass, all sharing the task's single [worktree](#task-worktree).

1. **Pick a recipe on the board.** Every board task can select a playbook in its drawer or at
   quick-entry. No selection means the standard recipe — a single implementation pass, identical to
   pre-playbook dispatch.
2. **Stages run sequentially.** `{task_prompt}` injects the task text and `{previous_stage_output}`
   hands one stage's full reply to the next. That is how `plan-first` feeds its plan into the
   implementation stage, and how `review-heavy` critiques the diff it just produced.
3. **The verify knob sets the bar.** See [Verify level](#verify-level).
4. **Make it your own.** Built-ins ship inside the daemon and are read-only. *Duplicate to project*
   copies the markdown into `<project>/.claude/playbooks/`, where the prompts become editable; a
   project file with the same name overrides the built-in. Frontmatter takes `name`, `description`,
   `verify`, and an optional model override.

## Verify level

How hard the trajectory verifier judges a stage's work. Declared per playbook.

- **strict** — keeps the verifier's default-FAIL wording. Use it where a false pass is the expensive
  error, such as a review stage. `review-heavy` uses it.
- **normal** — the usual bar.
- **off** — verification is skipped and **no verdict is stamped at all**. "off" does not mean "passed";
  it means nobody looked.

## Task worktree

Each board task gets one git worktree on its own `swarm/<task-id>` branch, and every stage of its
playbook runs in that same worktree — which is what lets a later stage see an earlier stage's edits.

Two refusals are deliberate:

- If the task branch is already checked out in another worktree, dispatch fails with a busy-branch
  error instead of silently renaming anything. Conflicts are yours to resolve.
- A worktree path that would sit inside the repo root is refused outright. A task never gets handed
  the repo root.

## Planning Mode

A headless planner interviews you one question at a time and writes a phased plan into the private
workspace.

1. **Describe the idea.** A headless planner session starts in this project's repo — it sees the
   code, `CLAUDE.md`, and the core-pack planning agents.
2. **Answer structured questions.** One question at a time; pick an option or write your own, while
   the running plan rebuilds beside it after every answer.
3. **Refine or proceed.** *Refine* steers the plan and the questions that follow; *proceed* ends the
   interview and the planner writes the full plan.
4. **The plan lands in the workspace.** Phase-N docs with acceptance checkboxes are written to the
   private workspace — never into the repo — and appear on the Plans page within seconds.
````

- [x] **Step 2: Verify every heading matches a registry term**

Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery
grep '^## ' docs/concepts.md
```
Expected, in order: `Handoff`, `Context footprint`, `Orphaned / dead`, `Stop vs Kill`,
`Attach / Detach`, `Session outcome`, `Playbooks`, `Verify level`, `Task worktree`, `Planning Mode`.

- [x] **Step 3: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/docs/concepts.md
git commit -m "docs(swarmery): concepts reference for the dashboard vocabulary"
```

---

### Task 4 — Serve it at `/docs/concepts`

**Files:**
- Modify `tools/swarmery/Makefile`
- Modify `tools/swarmery/internal/api/docs.go`

- [x] **Step 1: Add the file to the docs snapshot**

In `Makefile`, the `copy-docs` recipe currently ends with `docs/retro.md $(DOCS_DST)/`. Add
`docs/concepts.md` beside it:

```make
copy-docs:
	cp $(DOCS_SRC)/ONBOARDING.md $(DOCS_SRC)/WORKFLOW.md $(DOCS_SRC)/EXTENDING.md $(DOCS_SRC)/NEUTRALITY.md $(DOCS_SRC)/PLUGINS.md docs/concepts.md docs/retro.md $(DOCS_DST)/
```

- [x] **Step 2: Pin its nav position**

`internal/api/docs.go` ranks well-known slugs; anything unranked sorts alphabetically after them.
Concepts belong right after onboarding — it is the page you read second.

```go
// docOrder pins the dashboard nav order for the well-known docs (the
// onboarding → concepts → workflow → extending → neutrality reading order);
// anything else sorts alphabetically after them.
var docOrder = map[string]int{"onboarding": 0, "concepts": 1, "workflow": 2, "extending": 3, "neutrality": 4}
```

- [x] **Step 3: Verify it is served**

Run:
```bash
cd /Volumes/Work/swarmery/tools/swarmery
make copy-docs && ls internal/docsfs/content/concepts.md
go run ./cmd/swarmery serve &
sleep 3 && curl -s localhost:7777/api/docs | grep -o '"slug":"[a-z]*"'
kill %1
```
Expected: the file exists, and `"slug":"concepts"` appears second in the list.

- [x] **Step 4: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/Makefile tools/swarmery/internal/api/docs.go
git commit -m "feat(swarmery): serve the concepts doc in the dashboard docs pane"
```

---

### Task 5 — The drift guard

**Files:** Create `tools/swarmery/internal/docsfs/glossary_drift_test.go`

- [x] **Step 1: Write the failing test first**

Write the test **before** confirming the doc matches, so its first run proves it can actually fail.

```go
package docsfs

// Guards the contract between the UI's concept registry
// (web/src/lib/glossary.ts) and its long-form documentation (docs/concepts.md):
// every concept must have a doc section and every doc section must have a
// concept. This test lives here rather than in web/ because that package has no
// JavaScript test runner, and here because internal/docsfs is already excluded
// from the CI coverage gate — so a pure-text guard costs nothing in coverage.

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const (
	glossaryPath = "../../web/src/lib/glossary.ts"
	conceptsPath = "../../docs/concepts.md"
)

// `term: 'Handoff',` — the display name each concept declares.
var termRe = regexp.MustCompile(`(?m)^\s*term:\s*'([^']+)'`)

// `anchor: 'handoff' }` — the deep-link target each concept declares.
var anchorRe = regexp.MustCompile(`anchor:\s*'([^']+)'`)

// `## Handoff`
var headingRe = regexp.MustCompile(`(?m)^##\s+(.+?)\s*$`)

// slugify mirrors the heading-id function in web/src/lib/markdown.tsx.
func slugify(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash {
			b.WriteRune('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func readAll(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func matches(re *regexp.Regexp, src string) []string {
	out := []string{}
	for _, m := range re.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

// TestGlossaryAndConceptsAgree fails in BOTH directions: a concept with no doc
// section, and a doc section with no concept.
func TestGlossaryAndConceptsAgree(t *testing.T) {
	terms := matches(termRe, readAll(t, glossaryPath))
	headings := matches(headingRe, readAll(t, conceptsPath))

	if len(terms) == 0 {
		t.Fatalf("no concepts parsed from %s — the registry format changed", glossaryPath)
	}

	inHeadings := map[string]bool{}
	for _, h := range headings {
		inHeadings[h] = true
	}
	for _, term := range terms {
		if !inHeadings[term] {
			t.Errorf("concept %q has no `## %s` section in docs/concepts.md", term, term)
		}
	}

	inTerms := map[string]bool{}
	for _, term := range terms {
		inTerms[term] = true
	}
	for _, h := range headings {
		if !inTerms[h] {
			t.Errorf("docs/concepts.md documents %q, which is not a concept in glossary.ts", h)
		}
	}
}

// TestAnchorsMatchHeadingSlugs proves every "Read more →" link lands on a real
// heading id once markdown.tsx has slugified it.
func TestAnchorsMatchHeadingSlugs(t *testing.T) {
	anchors := matches(anchorRe, readAll(t, glossaryPath))
	headings := matches(headingRe, readAll(t, conceptsPath))

	slugs := map[string]bool{}
	for _, h := range headings {
		slugs[slugify(h)] = true
	}
	for _, a := range anchors {
		if !slugs[a] {
			t.Errorf("anchor %q matches no heading slug in docs/concepts.md", a)
		}
	}
}
```

- [x] **Step 2: Run it — it must pass**

Run: `cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/docsfs/ -run 'Glossary|Anchors' -v`
Expected: both tests PASS.

- [x] **Step 3: Prove it fails in direction one (concept without a doc)**

Temporarily rename `## Handoff` to `## Handoffs` in `docs/concepts.md` and re-run step 2.
Expected: `concept "Handoff" has no ## Handoff section`, plus
`docs/concepts.md documents "Handoffs", which is not a concept`, plus an anchor failure.
**Revert the edit.**

- [x] **Step 4: Prove it fails in direction two (doc without a concept)**

Temporarily append `\n## Ghost concept\n` to `docs/concepts.md` and re-run step 2.
Expected: `docs/concepts.md documents "Ghost concept", which is not a concept in glossary.ts`.
**Revert the edit.**

- [x] **Step 5: Full Go gate**

Run: `cd /Volumes/Work/swarmery/tools/swarmery && make test`
Expected: `go vet` clean, all tests pass.

- [x] **Step 6: Commit**

```bash
cd /Volumes/Work/swarmery
git add tools/swarmery/internal/docsfs/glossary_drift_test.go
git commit -m "test(swarmery): guard glossary/concepts.md against drift in both directions"
```

---

### Task 6 — End-to-end check

- [x] **Step 1: Build and run**

```bash
cd /Volumes/Work/swarmery/tools/swarmery && make build && ./swarmery serve
```

- [x] **Step 2: Walk the deep links**

Open `/docs/concepts` — the page appears second in the Documentation rail. Then, for each of the ten
concepts, click its `?` in the UI (phase 2) or navigate directly to
`/docs/concepts#<anchor>` and confirm the correct section is scrolled into view.

Direct URLs to check:
`#handoff`, `#context-footprint`, `#orphaned-dead`, `#stop-vs-kill`, `#attach-detach`,
`#session-outcome`, `#playbooks`, `#verify-level`, `#task-worktree`, `#planning-mode`.

- [x] **Step 3: Confirm no styling regression on other doc surfaces**

Open `/docs/onboarding`, a plan doc on the Plans page, and a session's Handoff card. Headings must
look exactly as before — only the underlying tag changed.

---

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   (control plane in tools/swarmery)
Branch: feat/ui-explainers-and-docs  (phase 1 must already be committed on it)

Read first:
  - <task-dir>/plan/README.md
  - tools/swarmery/web/src/lib/glossary.ts        (the ten terms and anchors)
  - tools/swarmery/web/src/lib/markdown.tsx       (the heading branch, ~line 164)
  - tools/swarmery/Makefile                       (the copy-docs recipe)
  - tools/swarmery/internal/api/docs.go           (docOrder, ~line 36)

Execute Tasks 1, 1b, 2, 3, 4, 5 and 6 of phase-3-concepts-doc-and-drift-guard.md
in order, committing after each.

Rules:
  - markdown.tsx is shared by /docs, the Handoff card, plan docs and memory
    views. Change the TAG and add an id. Do not touch the className expression —
    a diff on it is a four-surface regression.
  - Write the drift test BEFORE checking that the doc matches, and actually
    perform the two deliberate-break steps (Task 5 steps 3 and 4). A guard
    nobody has seen fail is not a guard.
  - Each `## ` heading must equal a registry `term` EXACTLY, including case,
    spaces and slashes.
  - Do not add a JS test runner.

Verify before reporting:
  cd tools/swarmery && make test
  cd tools/swarmery/web && npm run build
  grep '^## ' ../docs/concepts.md      # ten headings, matching the registry

Report back: commit SHAs, the exact failure output from BOTH deliberate breaks
in Task 5, and the result of the ten deep-link checks in Task 6 step 2.
```

## Acceptance criteria

- [x] `tools/swarmery/docs/concepts.md` exists with exactly ten `##` sections, each matching a registry `term` character for character.
- [x] Markdown headings render as `<h2>`–`<h5>` with `id={slugify(text)}`; a markdown `#` never produces a second `<h1>`.
- [x] Markdown links render as links: external ones open in a new tab, `#anchor` scrolls in place, and `OTHER.md` navigates to `/docs/other`. A stray `[` in prose is still plain text.
- [x] `git diff` on `markdown.tsx` shows no change to any `className` expression.
- [x] `/docs/concepts` is served and appears second in the docs rail.
- [x] All ten `#anchor` deep links scroll to the correct section.
- [x] `TestGlossaryAndConceptsAgree` fails when a concept loses its section **and** when the doc gains an extra section — both demonstrated, both reverted.
- [x] `TestAnchorsMatchHeadingSlugs` passes, and its Go `slugify` matches the TypeScript one.
- [x] `make test` passes; gated coverage stays ≥ 70%.
- [x] `npm run build` passes.
- [x] Onboarding docs, plan docs and the Handoff card render with unchanged heading styling.
