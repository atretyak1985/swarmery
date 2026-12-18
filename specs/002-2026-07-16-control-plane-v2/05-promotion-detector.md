# Promotion & Drift Detector Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

## Goal

Surface the marketplace's **graduation rule** (docs/EXTENDING.md) in the control plane: a read-only `GET /api/system/insights` endpoint plus an **Insights** tab on the System screen that reports (a) **promotion candidates** — same-named project-local components living in ≥2 projects, with identical/diverged similarity and a real line-diff; (b) **stale local overrides** — a local item name-colliding with a plugin-shipped item, flagging identical copies as pointless overrides; (c) **dead components** — the linter's existing `agent_dead` findings folded into the same payload. Summary counters feed a count badge on the System tab and the sidebar nav item. **Display-only — no write actions** (YAGNI: promotion itself stays a manual flow).

## Architecture

**Verified ground truth (read from source, 2026-07-16):**

- `internal/sysscan` **does scan the plugin cache** (`~/.claude/plugins/cache/<mkt>/<plugin>/<version>/`, `sources.go:pluginRoots`), and plugin agent/skill **content IS versioned** into `agent_versions`/`skill_versions` exactly like local items (`registry.go:scanAgentFile` → `saveVersion`). So **plugin-vs-local diffs for agents and skills come straight from the DB** — no disk access needed.
- **Commands are NOT versioned** — `commands` rows carry only `content_hash` (`registry.go:scanCommandFile`, "No version history in Stage 1"). For command diffs, the insights layer **reads `commands.file_path` live from disk, tolerantly** (unreadable file → hash-only similarity, `diff:""`, `diffStat:null`, never an error). Precedent: the overlays endpoint already reads disk live (`system.go:listOverlays`).
- **Plugin items get composite names** `"<plugin>:<name>"` (`registry.go` line 51: `name = f.src.plugin + ":" + name`). Stale-override matching therefore joins on `g.name = g.plugin_name || ':' || l.name` — a plain `name = name` join would never match.
- The "dead" signal already exists: lint rule `agent_dead` (`sysscan/lint.go:lintDeadAgents`, info severity, 30-day `events.agent_id` window, advisory). Insights **reuse the active findings rows** (`config_lint_findings WHERE rule='agent_dead' AND resolved_at IS NULL`) — no second telemetry query, one source of truth. The rule covers agents only today, so `dead[]` is agents-only by design (`kind` field kept for forward-compat).
- Diffs: canonical Myers unified diff is `internal/textdiff.UnifiedDiff` (delegated by `internal/api/diff.go:UnifiedDiff`); the api layer **redacts BEFORE diffing** (`system.go:diffSystemItem`) — insights do the same. The frontend renderer is **`DiffBlock` in `web/src/pages/system/ItemDetail.tsx` (line 94)** — currently unexported; we export it and reuse it.
- **NO migration needed.** Everything is computable from existing tables (`agents`, `skills`, `commands`, `*_versions`, `config_lint_findings`, `projects`). Migration slot 0016 stays unused.
- Compute lives in a new `internal/api/system_insights.go` (same package as the other system SQL — the repo has no separate store-query layer; `store` is open/migrate only). The compute function `computeInsights(db)` is unit-testable without HTTP because Go tests share the `api` package.

**Frontend placement — new tab, justified:** the System page tab mechanism is a plain `SystemTab` union + `TABS` array + `TAB_LABELS` map + conditional panels (`System.tsx` lines 39–53, 501–575), already deep-linked via `?tab=`. Adding an `'insights'` member is a ~10-line, zero-layout-risk change and gets URL deep-linking for free. A banner above the tabs would push every tab's content down inside the carefully balanced sticky-header/independent-scroll layout and would need its own collapse state — strictly more invasive. **Decision: new "Insights" tab**, with the count badge rendered on the tab label (and on the sidebar nav item, Task 6).

**Summary counters** (`/api/system/summary → insights: {promotions, staleOverrides}`) use dedicated cheap COUNT queries (`insightCounts`) — no disk IO, no diffing — so the summary endpoint (hit on every WS refresh) stays fast. The GROUP BY / JOIN predicates are byte-identical to the full compute, so counts always match list lengths.

## Tech Stack

- **Backend:** Go 1.x, stdlib `net/http` mux (`internal/api/routes.go`), SQLite via `internal/store.Open` (migrations auto-applied), `internal/textdiff` for diffs, `redact()` response filter. Tests: stdlib `testing` + `httptest`, temp-DB seeding in raw SQL (pattern: `internal/api/system_test.go:systemServer`).
- **Frontend:** React 18 + TypeScript strict, react-router-dom, Tailwind v4 tokens (`ink`, `surface`, `line`, `brand`, `amber`, `green` …). **No test runner exists in `web/`** — verification is `npm run build` (`tsc --noEmit && vite build`) plus the `VITE_MOCK=1` fixture path, per repo convention.
- **Verification:** `make test` (`go vet ./... && go test ./...`) from `tools/swarmery/`; `cd web && npm run build`.

## File Structure

| File | Action | Responsibility |
|---|---|---|
| `tools/swarmery/internal/api/system_insights.go` | **Create** | DTOs, `computeInsights` (promotion candidates / stale overrides / dead), `insightCounts` (summary counters), diff-stat helpers, disk-read fallback for commands, `systemInsights` handler |
| `tools/swarmery/internal/api/system_insights_test.go` | **Create** | `insightsDB`/`insightsServer` fixtures + unit tests for compute layer, endpoint, redaction, counts |
| `tools/swarmery/internal/api/routes.go` | Modify (after line 83) | Register `GET /api/system/insights` in the phase-4 read section |
| `tools/swarmery/internal/api/system.go` | Modify (lines 70–77, ~228) | `systemSummaryDTO` gains `insights` counters; `systemSummary` handler calls `insightCounts` |
| `tools/swarmery/internal/api/system_test.go` | Modify (lines 174–184, 452–465) | `TestSystemSummary` asserts zero insights; redaction sweep covers `/api/system/insights` |
| `tools/swarmery/web/src/api/types.ts` | Modify (line ~529, after line 585) | `SystemSummary.insights`; new `SystemInsights*` DTO mirrors |
| `tools/swarmery/web/src/api/system.ts` | Modify (after line 107) | `fetchSystemInsights()` client with MOCK dispatch |
| `tools/swarmery/web/src/mock/system.ts` | Modify (line ~48, after overlays mock, in `mockSystemApi`) | `mockSystemInsights` fixture, summary counters, `insights()` mock method |
| `tools/swarmery/web/src/pages/system/ItemDetail.tsx` | Modify (line 94) | `export` the existing `DiffBlock` unified-diff renderer for reuse |
| `tools/swarmery/web/src/pages/system/InsightsTab.tsx` | **Create** | Insights tab: three sections with counts, expandable items, `DiffBlock` diffs, copyable next-step hints |
| `tools/swarmery/web/src/pages/System.tsx` | Modify (lines 39–53, 505–519, 570–575) | `'insights'` tab wiring + count badge on the tab label |
| `tools/swarmery/web/src/App.tsx` | Modify (lines 12–19, 46–67, 94–107) | System nav item count badge from `/api/system/summary` |

No migration. No changes to `internal/sysscan`, `internal/store`, or `internal/textdiff`.

---

### Task 1: Insights compute layer (`computeInsights` + `insightCounts`)

**Files:**
- Create: `tools/swarmery/internal/api/system_insights_test.go`
- Create: `tools/swarmery/internal/api/system_insights.go`

- [x] **Write the failing tests.** Create `tools/swarmery/internal/api/system_insights_test.go`:

```go
package api

// phase 4+: promotion & drift detector — compute layer + endpoint tests.
// The fixture seeds the sysscan registry tables directly in SQL (pattern:
// system_test.go/systemServer) with every detector case: an identical and a
// diverged promotion candidate, single-project and deleted negative controls,
// an identical and a diverged stale plugin override, on-disk command contents
// (commands are not versioned), and an active + a resolved agent_dead finding.

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

const insAgentHelper = `---
name: helper
---

shared body
`

const insAgentDrifterA = `---
name: drifter
---

line one
line two
`

// The beta copy carries a secret-shaped value: served diffs must redact it.
const insAgentDrifterB = `---
name: drifter
---

line one
line two changed
MY_TOKEN=abc123
`

const insAgentReviewer = `---
name: reviewer
---

review the diff
`

const insAgentFixer = `---
name: lint-fixer
---

fix lint
`

const insSkillDeployPlugin = `---
name: deploy
description: Deploys things safely with checks
---

pack steps
`

const insSkillDeployLocal = `---
name: deploy
description: Deploys things safely with checks
---

local steps
extra local line
`

const insCmdShipA = `---
description: ship it
---

deploy step one
`

const insCmdShipB = `---
description: ship it
---

deploy step one
deploy step two
`

// insightsDB seeds the full detector world into a temp store.
func insightsDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "insights.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}

	exec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
	      (1, '/work/alpha', 'alpha', 'Alpha', '2026-07-01T00:00:00Z'),
	      (2, '/work/beta',  'beta',  'Beta',  '2026-07-01T00:00:00Z')`)

	// Agents:
	//  - 'helper' in BOTH projects, same hash → identical promotion candidate;
	//    the global-local copy (id 19) must NOT join the group (scope filter).
	//  - 'drifter' in both projects, different hashes → diverged candidate.
	//  - 'lint-fixer' in ONE project → no candidate.
	//  - 'ghost' deleted in both → no candidate.
	//  - 'reviewer' local vs plugin 'core:reviewer' at the SAME hash →
	//    identical stale override.
	exec(`INSERT INTO agents (id, name, scope, project_id, file_path,
	                          current_version_id, origin, plugin_name, deleted) VALUES
	      (10, 'helper',        'project', 1,    '/work/alpha/.claude/agents/helper.md',     100,  'local',  NULL,   0),
	      (11, 'helper',        'project', 2,    '/work/beta/.claude/agents/helper.md',      101,  'local',  NULL,   0),
	      (12, 'drifter',       'project', 1,    '/work/alpha/.claude/agents/drifter.md',    102,  'local',  NULL,   0),
	      (13, 'drifter',       'project', 2,    '/work/beta/.claude/agents/drifter.md',     103,  'local',  NULL,   0),
	      (14, 'core:reviewer', 'global',  NULL, '/u/.claude/plugins/cache/swarmery/core/1.0.0/agents/reviewer.md', 104, 'plugin', 'core', 0),
	      (15, 'reviewer',      'project', 1,    '/work/alpha/.claude/agents/reviewer.md',   105,  'local',  NULL,   0),
	      (16, 'lint-fixer',    'project', 1,    '/work/alpha/.claude/agents/lint-fixer.md', 106,  'local',  NULL,   0),
	      (17, 'ghost',         'project', 1,    '/work/alpha/.claude/agents/ghost.md',      NULL, 'local',  NULL,   1),
	      (18, 'ghost',         'project', 2,    '/work/beta/.claude/agents/ghost.md',       NULL, 'local',  NULL,   1),
	      (19, 'helper',        'global',  NULL, '/u/.claude/agents/helper.md',              107,  'local',  NULL,   0)`)
	exec(`INSERT INTO agent_versions (id, agent_id, content_hash, content, created_at) VALUES
	      (100, 10, 'helper-hash',   ?, '2026-07-01T00:00:00Z'),
	      (101, 11, 'helper-hash',   ?, '2026-07-01T00:00:00Z'),
	      (102, 12, 'drifter-alpha', ?, '2026-07-01T00:00:00Z'),
	      (103, 13, 'drifter-beta',  ?, '2026-07-01T00:00:00Z'),
	      (104, 14, 'reviewer-hash', ?, '2026-07-01T00:00:00Z'),
	      (105, 15, 'reviewer-hash', ?, '2026-07-01T00:00:00Z'),
	      (106, 16, 'fixer-hash',    ?, '2026-07-01T00:00:00Z'),
	      (107, 19, 'helper-hash',   ?, '2026-07-01T00:00:00Z')`,
		insAgentHelper, insAgentHelper, insAgentDrifterA, insAgentDrifterB,
		insAgentReviewer, insAgentReviewer, insAgentFixer, insAgentHelper)

	// Skills: local 'deploy' (beta) diverges from plugin 'core:deploy'.
	exec(`INSERT INTO skills (id, name, scope, project_id, dir_path,
	                          current_version_id, origin, plugin_name, deleted) VALUES
	      (30, 'core:deploy', 'global',  NULL, '/u/.claude/plugins/cache/swarmery/core/1.0.0/skills/deploy', 300, 'plugin', 'core', 0),
	      (31, 'deploy',      'project', 2,    '/work/beta/.claude/skills/deploy',                           301, 'local',  NULL,   0)`)
	exec(`INSERT INTO skill_versions (id, skill_id, content_hash, content, created_at) VALUES
	      (300, 30, 'deploy-plugin', ?, '2026-07-01T00:00:00Z'),
	      (301, 31, 'deploy-local',  ?, '2026-07-01T00:00:00Z')`,
		insSkillDeployPlugin, insSkillDeployLocal)

	// Commands: 'ship' in both projects, hashes differ. Commands are NOT
	// versioned (registry.go: content_hash only), so contents live ON DISK —
	// the fixture writes real files and points file_path at them.
	cmdDir := t.TempDir()
	shipA := filepath.Join(cmdDir, "alpha-ship.md")
	shipB := filepath.Join(cmdDir, "beta-ship.md")
	writeFile(t, shipA, insCmdShipA)
	writeFile(t, shipB, insCmdShipB)
	exec(`INSERT INTO commands (id, name, scope, project_id, file_path,
	                            origin, plugin_name, content_hash, deleted) VALUES
	      (50, 'ship', 'project', 1, ?, 'local', NULL, 'ship-alpha', 0),
	      (51, 'ship', 'project', 2, ?, 'local', NULL, 'ship-beta',  0)`, shipA, shipB)

	// Dead: ACTIVE agent_dead on 'helper' (alpha); a RESOLVED one must not count.
	exec(`INSERT INTO config_lint_findings (target, rule, severity, message, detected_at, resolved_at) VALUES
	      ('agent:10', 'agent_dead', 'info', 'agent "helper": 0 event mentions in the last 30 days by available telemetry', '2026-07-10T00:00:00Z', NULL),
	      ('agent:12', 'agent_dead', 'info', 'was dead once',                                                               '2026-06-01T00:00:00Z', '2026-06-20T00:00:00Z')`)

	return db
}

func TestComputeInsightsPromotionCandidates(t *testing.T) {
	db := insightsDB(t)
	got, err := computeInsights(db)
	if err != nil {
		t.Fatalf("computeInsights: %v", err)
	}

	// Deterministic order: kinds agent→skill→command, names A→Z inside a kind.
	if len(got.PromotionCandidates) != 3 {
		t.Fatalf("promotion candidates = %d, want 3 (drifter, helper, ship)", len(got.PromotionCandidates))
	}

	drifter := got.PromotionCandidates[0]
	if drifter.Kind != "agent" || drifter.Name != "drifter" || drifter.Similarity != "diverged" {
		t.Errorf("candidate[0] = %+v, want diverged agent drifter", drifter)
	}
	if drifter.DiffStat == nil || drifter.DiffStat.Added != 2 || drifter.DiffStat.Removed != 1 {
		t.Errorf("drifter diffStat = %+v, want +2/-1", drifter.DiffStat)
	}
	if !strings.Contains(drifter.Diff, "-line two") || !strings.Contains(drifter.Diff, "+line two changed") {
		t.Errorf("drifter diff = %q, want a real unified diff between the copies", drifter.Diff)
	}
	if strings.Contains(drifter.Diff, "abc123") {
		t.Errorf("drifter diff leaked the seeded token: %q", drifter.Diff)
	}
	if !strings.Contains(drifter.Diff, "MY_TOKEN=•••") {
		t.Errorf("drifter diff = %q, want the value-side redaction marker", drifter.Diff)
	}
	if len(drifter.Copies) != 2 ||
		drifter.Copies[0].ProjectSlug == nil || *drifter.Copies[0].ProjectSlug != "alpha" ||
		drifter.Copies[1].ProjectSlug == nil || *drifter.Copies[1].ProjectSlug != "beta" {
		t.Errorf("drifter copies = %+v, want alpha+beta", drifter.Copies)
	}

	helper := got.PromotionCandidates[1]
	if helper.Kind != "agent" || helper.Name != "helper" || helper.Similarity != "identical" {
		t.Errorf("candidate[1] = %+v, want identical agent helper", helper)
	}
	if helper.Diff != "" || helper.DiffStat != nil {
		t.Errorf("helper diff = %q / %+v, want none for an identical candidate", helper.Diff, helper.DiffStat)
	}
	if len(helper.Copies) != 2 {
		t.Errorf("helper copies = %d, want 2 (the global-local copy must not join the group)", len(helper.Copies))
	}

	ship := got.PromotionCandidates[2]
	if ship.Kind != "command" || ship.Name != "ship" || ship.Similarity != "diverged" {
		t.Errorf("candidate[2] = %+v, want diverged command ship", ship)
	}
	if ship.DiffStat == nil || ship.DiffStat.Added != 1 || ship.DiffStat.Removed != 0 {
		t.Errorf("ship diffStat = %+v, want +1/-0 (contents read from disk)", ship.DiffStat)
	}
	if !strings.Contains(ship.Diff, "+deploy step two") {
		t.Errorf("ship diff = %q", ship.Diff)
	}
	for _, c := range got.PromotionCandidates {
		if !strings.Contains(c.Hint, "de-flavor") {
			t.Errorf("%s %q hint = %q, want the EXTENDING.md promotion recipe", c.Kind, c.Name, c.Hint)
		}
	}
}

func TestComputeInsightsStaleOverrides(t *testing.T) {
	db := insightsDB(t)
	got, err := computeInsights(db)
	if err != nil {
		t.Fatalf("computeInsights: %v", err)
	}

	if len(got.StaleOverrides) != 2 {
		t.Fatalf("stale overrides = %d, want 2 (agent reviewer, skill deploy)", len(got.StaleOverrides))
	}

	rev := got.StaleOverrides[0]
	if rev.Kind != "agent" || rev.Name != "reviewer" || rev.PluginName != "core" {
		t.Errorf("override[0] = %+v, want agent reviewer vs plugin core", rev)
	}
	if !rev.Identical || rev.Diff != "" || rev.DiffStat != nil {
		t.Errorf("reviewer override = identical=%v diff=%q stat=%+v, want identical/no-diff (pointless override)",
			rev.Identical, rev.Diff, rev.DiffStat)
	}
	if rev.Local.ItemID != 15 || rev.Plugin.ItemID != 14 {
		t.Errorf("reviewer ids = local %d / plugin %d, want 15/14", rev.Local.ItemID, rev.Plugin.ItemID)
	}
	if rev.Local.ProjectSlug == nil || *rev.Local.ProjectSlug != "alpha" || rev.Plugin.Scope != "global" {
		t.Errorf("reviewer sides = %+v / %+v", rev.Local, rev.Plugin)
	}
	if !strings.Contains(rev.Hint, "pointless") {
		t.Errorf("identical override hint = %q", rev.Hint)
	}

	dep := got.StaleOverrides[1]
	if dep.Kind != "skill" || dep.Name != "deploy" || dep.Identical {
		t.Errorf("override[1] = %+v, want diverged skill deploy", dep)
	}
	if dep.DiffStat == nil || dep.DiffStat.Added != 2 || dep.DiffStat.Removed != 1 {
		t.Errorf("deploy diffStat = %+v, want +2/-1 (both sides from *_versions — plugin content IS stored)", dep.DiffStat)
	}
	if !strings.Contains(dep.Diff, "+local steps") || !strings.Contains(dep.Diff, "-pack steps") {
		t.Errorf("deploy diff = %q", dep.Diff)
	}
	if !strings.Contains(dep.Hint, "intentional override or drift") {
		t.Errorf("diverged override hint = %q", dep.Hint)
	}
}

func TestComputeInsightsDead(t *testing.T) {
	db := insightsDB(t)
	got, err := computeInsights(db)
	if err != nil {
		t.Fatalf("computeInsights: %v", err)
	}

	if len(got.Dead) != 1 {
		t.Fatalf("dead = %d, want 1 (the resolved finding must not count)", len(got.Dead))
	}
	d := got.Dead[0]
	if d.Kind != "agent" || d.ID != 10 || d.Name != "helper" || d.Scope != "project" ||
		d.ProjectSlug == nil || *d.ProjectSlug != "alpha" {
		t.Errorf("dead[0] = %+v", d)
	}
	if !strings.Contains(d.Message, "0 event mentions") {
		t.Errorf("dead message = %q", d.Message)
	}
}

func TestInsightCounts(t *testing.T) {
	db := insightsDB(t)
	promos, stales, err := insightCounts(db)
	if err != nil {
		t.Fatalf("insightCounts: %v", err)
	}
	if promos != 3 || stales != 2 {
		t.Errorf("insightCounts = %d/%d, want 3/2 (must match len(computeInsights lists))", promos, stales)
	}
}
```

  (The `writeFile` helper already exists in `system_test.go` — same package. `insightsServer`, `TestSystemInsightsEndpoint` etc. come in Task 2; keep this file compiling by not referencing `httptest`/`http`/`io` yet — **remove those three imports for now**, they return in Task 2.)

- [x] **Run and watch it fail:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestComputeInsights|TestInsightCounts' -v
  ```

  Expected: compile error — `undefined: computeInsights`, `undefined: insightCounts`.

- [x] **Implement the compute layer.** Create `tools/swarmery/internal/api/system_insights.go`:

```go
package api

// phase 4+: promotion & drift detector — GET /api/system/insights, a
// read-only analysis over the sysscan registry tables (NO new tables, NO
// migration):
//
//   a. promotion candidates — one component name, scope=project origin=local,
//      not deleted, present in ≥2 different projects. Graduation rule
//      (docs/EXTENDING.md): when a second project needs a component, promote
//      it to a pack. similarity=identical when every copy shares one
//      content_hash; diverged otherwise, with a line-churn stat and the
//      redacted unified diff of the two most-diverged copies.
//   b. stale local overrides — a local item whose name collides with a
//      plugin-shipped item. Plugin rows carry composite names
//      ("<plugin>:<name>", sysscan/registry.go §7), so the join is
//      g.name = g.plugin_name || ':' || l.name. An identical local copy is a
//      pointless override (safe to delete); a diverged one is intentional or
//      drift — the diff is served so a human can judge.
//   c. dead components — the linter's ACTIVE agent_dead findings
//      (sysscan/lint.go, 30-day telemetry window, advisory), reframed into
//      the insights payload so the UI reads one endpoint. agent_dead is the
//      only dead rule today → the list is agents-only by design.
//
// Content sources: agents/skills diff from *_versions.content (plugin cache
// items ARE versioned by the scanner, so plugin-side content comes from the
// DB too). Commands store only content_hash — their contents are read live
// from file_path, tolerantly: an unreadable file degrades that item to
// hash-only similarity (diff "", diffStat null), never an error.
//
// Every served diff is computed over redact()ed contents — a secret can
// never leak through hunks (same discipline as diffSystemItem).

import (
	"database/sql"
	"net/http"
	"os"
)

// ---- DTOs (mirrored in web/src/api/types.ts, "phase 4+: insights") ---------

// insightCopyDTO is one concrete copy of a component inside an insight.
type insightCopyDTO struct {
	ItemID      int64   `json:"itemId"`
	ProjectSlug *string `json:"projectSlug"` // null for global-tier rows
	Scope       string  `json:"scope"`       // global | project
	Path        string  `json:"path"`        // file_path / dir_path
	ContentHash *string `json:"contentHash"` // null when no version is stored yet
}

// insightDiffStatDTO is the line churn between two copies.
type insightDiffStatDTO struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

type promotionCandidateDTO struct {
	Kind       string              `json:"kind"` // agent | skill | command
	Name       string              `json:"name"`
	Copies     []insightCopyDTO    `json:"copies"`     // slug-ordered, one per row
	Similarity string              `json:"similarity"` // identical | diverged
	DiffStat   *insightDiffStatDTO `json:"diffStat"`   // diverged only; null when contents unavailable
	Diff       string              `json:"diff"`       // redacted unified diff of the two most-diverged copies; "" when identical/unavailable
	Hint       string              `json:"hint"`       // copyable next-step recipe (display-only)
}

type staleOverrideDTO struct {
	Kind       string              `json:"kind"`
	Name       string              `json:"name"` // base name (the plugin row is "plugin:name")
	PluginName string              `json:"pluginName"`
	Local      insightCopyDTO      `json:"local"`
	Plugin     insightCopyDTO      `json:"plugin"`
	Identical  bool                `json:"identical"` // true → pointless override, safe to delete
	DiffStat   *insightDiffStatDTO `json:"diffStat"`
	Diff       string              `json:"diff"`
	Hint       string              `json:"hint"`
}

type deadComponentDTO struct {
	Kind        string  `json:"kind"` // always "agent" today — agent_dead is the only dead rule (lint.go)
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Scope       string  `json:"scope"`
	ProjectSlug *string `json:"projectSlug"`
	Message     string  `json:"message"` // the active finding's message
	Hint        string  `json:"hint"`
}

// systemInsightsDTO is GET /api/system/insights.
type systemInsightsDTO struct {
	PromotionCandidates []promotionCandidateDTO `json:"promotionCandidates"`
	StaleOverrides      []staleOverrideDTO      `json:"staleOverrides"`
	Dead                []deadComponentDTO      `json:"dead"`
}

// Next-step hints — display-only text the UI offers for copying. Promotion
// itself deliberately stays a manual flow (docs/EXTENDING.md).
const (
	promotionHint      = "promote: de-flavor → move to a domain pack (2 projects) or core (all projects) → bump that plugin's semver → delete the donor copies (docs/EXTENDING.md)"
	staleIdenticalHint = "identical to the plugin copy — the local override is pointless; delete the local file and rely on the plugin"
	staleDivergedHint  = "diverged from the plugin copy — intentional override or drift; review the diff, then re-sync or delete the local copy"
	deadHint           = "0 telemetry mentions in 30 days (advisory — events.agent_id is only partially attributed); consider deleting or archiving"
)

// insightKind parameterizes the per-kind queries. verTable=="" marks the
// unversioned kind (commands): contents are read from disk instead.
type insightKind struct {
	kind     string // agent | skill | command
	table    string
	verTable string
	pathCol  string
}

// Fixed order — makes the payload (and the tests) deterministic.
var insightKinds = []insightKind{
	{kind: "agent", table: "agents", verTable: "agent_versions", pathCol: "file_path"},
	{kind: "skill", table: "skills", verTable: "skill_versions", pathCol: "dir_path"},
	{kind: "command", table: "commands", verTable: "", pathCol: "file_path"},
}

// insightCopy pairs the wire DTO with the (not-served) raw content.
type insightCopy struct {
	dto        insightCopyDTO
	content    string
	hasContent bool
}

// ---- compute ----------------------------------------------------------------

func computeInsights(db *sql.DB) (systemInsightsDTO, error) {
	out := systemInsightsDTO{
		PromotionCandidates: []promotionCandidateDTO{},
		StaleOverrides:      []staleOverrideDTO{},
		Dead:                []deadComponentDTO{},
	}
	var err error
	if out.PromotionCandidates, err = promotionCandidates(db); err != nil {
		return out, err
	}
	if out.StaleOverrides, err = staleOverrideList(db); err != nil {
		return out, err
	}
	if out.Dead, err = deadComponents(db); err != nil {
		return out, err
	}
	return out, nil
}

// promotionCandidates groups project-local components by name and keeps the
// names present in ≥2 distinct projects.
func promotionCandidates(db *sql.DB) ([]promotionCandidateDTO, error) {
	out := []promotionCandidateDTO{}
	for _, k := range insightKinds {
		groups, names, err := projectLocalGroups(db, k)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			copies := groups[name]
			if distinctProjects(copies) < 2 {
				continue
			}
			cand := promotionCandidateDTO{Kind: k.kind, Name: name, Hint: promotionHint}
			for _, c := range copies {
				cand.Copies = append(cand.Copies, c.dto)
			}
			if identicalHashes(copies) {
				cand.Similarity = "identical"
			} else {
				cand.Similarity = "diverged"
				if k.verTable == "" {
					fillDiskContents(copies) // commands: content lives on disk only
				}
				cand.Diff, cand.DiffStat = mostDivergedDiff(copies)
			}
			out = append(out, cand)
		}
	}
	return out, nil
}

// projectLocalGroups loads every live scope=project origin=local row of one
// kind, grouped by name (names returned in first-seen = SQL name order).
func projectLocalGroups(db *sql.DB, k insightKind) (map[string][]insightCopy, []string, error) {
	var q string
	if k.verTable != "" {
		q = `SELECT t.id, t.name, p.slug, t.` + k.pathCol + `, v.content_hash, v.content
		     FROM ` + k.table + ` t
		     JOIN projects p ON p.id = t.project_id
		     LEFT JOIN ` + k.verTable + ` v ON v.id = t.current_version_id
		     WHERE t.deleted = 0 AND t.scope = 'project' AND t.origin = 'local'
		     ORDER BY t.name, p.slug, t.id`
	} else {
		q = `SELECT t.id, t.name, p.slug, t.file_path, t.content_hash, NULL
		     FROM commands t
		     JOIN projects p ON p.id = t.project_id
		     WHERE t.deleted = 0 AND t.scope = 'project' AND t.origin = 'local'
		     ORDER BY t.name, p.slug, t.id`
	}
	rows, err := db.Query(q)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	groups := map[string][]insightCopy{}
	var names []string
	for rows.Next() {
		var c insightCopy
		var name string
		var slug, hash, content sql.NullString
		if err := rows.Scan(&c.dto.ItemID, &name, &slug, &c.dto.Path, &hash, &content); err != nil {
			return nil, nil, err
		}
		c.dto.Scope = "project"
		if slug.Valid {
			s := slug.String
			c.dto.ProjectSlug = &s
		}
		if hash.Valid {
			hs := hash.String
			c.dto.ContentHash = &hs
		}
		if content.Valid {
			c.content, c.hasContent = content.String, true
		}
		if _, seen := groups[name]; !seen {
			names = append(names, name)
		}
		groups[name] = append(groups[name], c)
	}
	return groups, names, rows.Err()
}

// staleOverrideList pairs each local item with the plugin item it
// name-collides with (composite plugin names, registry.go §7).
func staleOverrideList(db *sql.DB) ([]staleOverrideDTO, error) {
	out := []staleOverrideDTO{}
	for _, k := range insightKinds {
		var q string
		if k.verTable != "" {
			q = `SELECT l.id, l.name, l.scope, lp.slug, l.` + k.pathCol + `, lv.content_hash, lv.content,
			            g.id, g.plugin_name, g.` + k.pathCol + `, gv.content_hash, gv.content
			     FROM ` + k.table + ` l
			     JOIN ` + k.table + ` g ON g.deleted = 0 AND g.origin = 'plugin'
			                            AND g.name = g.plugin_name || ':' || l.name
			     LEFT JOIN projects lp ON lp.id = l.project_id
			     LEFT JOIN ` + k.verTable + ` lv ON lv.id = l.current_version_id
			     LEFT JOIN ` + k.verTable + ` gv ON gv.id = g.current_version_id
			     WHERE l.deleted = 0 AND l.origin = 'local'
			     ORDER BY l.name, lp.slug, l.id`
		} else {
			q = `SELECT l.id, l.name, l.scope, lp.slug, l.file_path, l.content_hash, NULL,
			            g.id, g.plugin_name, g.file_path, g.content_hash, NULL
			     FROM commands l
			     JOIN commands g ON g.deleted = 0 AND g.origin = 'plugin'
			                     AND g.name = g.plugin_name || ':' || l.name
			     LEFT JOIN projects lp ON lp.id = l.project_id
			     WHERE l.deleted = 0 AND l.origin = 'local'
			     ORDER BY l.name, lp.slug, l.id`
		}
		rows, err := db.Query(q)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var name string
			var local, plugin insightCopy
			var lSlug, lHash, lContent, gPlugin, gHash, gContent sql.NullString
			if err := rows.Scan(&local.dto.ItemID, &name, &local.dto.Scope, &lSlug,
				&local.dto.Path, &lHash, &lContent,
				&plugin.dto.ItemID, &gPlugin, &plugin.dto.Path, &gHash, &gContent); err != nil {
				rows.Close()
				return nil, err
			}
			// Plugin cache rows are always global-tier (sysscan/sources.go).
			plugin.dto.Scope = "global"
			if lSlug.Valid {
				s := lSlug.String
				local.dto.ProjectSlug = &s
			}
			if lHash.Valid {
				h := lHash.String
				local.dto.ContentHash = &h
			}
			if gHash.Valid {
				h := gHash.String
				plugin.dto.ContentHash = &h
			}
			if lContent.Valid {
				local.content, local.hasContent = lContent.String, true
			}
			if gContent.Valid {
				plugin.content, plugin.hasContent = gContent.String, true
			}

			so := staleOverrideDTO{Kind: k.kind, Name: name, PluginName: gPlugin.String}
			pair := []insightCopy{local, plugin}
			if identicalHashes(pair) {
				so.Identical, so.Hint = true, staleIdenticalHint
			} else {
				so.Hint = staleDivergedHint
				if k.verTable == "" {
					fillDiskContents(pair)
				}
				so.Diff, so.DiffStat = mostDivergedDiff(pair)
			}
			so.Local, so.Plugin = pair[0].dto, pair[1].dto
			out = append(out, so)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// deadComponents reframes the linter's ACTIVE agent_dead findings — one
// source of truth, no second telemetry query.
func deadComponents(db *sql.DB) ([]deadComponentDTO, error) {
	rows, err := db.Query(`
		SELECT a.id, a.name, a.scope, p.slug, f.message
		FROM config_lint_findings f
		JOIN agents a ON f.target = 'agent:' || a.id
		LEFT JOIN projects p ON p.id = a.project_id
		WHERE f.rule = 'agent_dead' AND f.resolved_at IS NULL AND a.deleted = 0
		ORDER BY a.name, a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []deadComponentDTO{}
	for rows.Next() {
		d := deadComponentDTO{Kind: "agent", Hint: deadHint}
		if err := rows.Scan(&d.ID, &d.Name, &d.Scope, &d.ProjectSlug, &d.Message); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ---- helpers ------------------------------------------------------------------

// distinctProjects counts distinct project slugs among the copies.
func distinctProjects(copies []insightCopy) int {
	set := map[string]bool{}
	for _, c := range copies {
		if c.dto.ProjectSlug != nil {
			set[*c.dto.ProjectSlug] = true
		}
	}
	return len(set)
}

// identicalHashes reports whether every copy carries the SAME known hash —
// an unknown hash is never "identical" (conservative: unknowns read as drift).
func identicalHashes(copies []insightCopy) bool {
	first := copies[0].dto.ContentHash
	if first == nil {
		return false
	}
	for _, c := range copies[1:] {
		if c.dto.ContentHash == nil || *c.dto.ContentHash != *first {
			return false
		}
	}
	return true
}

// fillDiskContents loads missing contents from file_path — the commands path
// (no version table). Tolerant: an unreadable file just stays content-less.
func fillDiskContents(copies []insightCopy) {
	for i := range copies {
		if copies[i].hasContent {
			continue
		}
		if b, err := os.ReadFile(copies[i].dto.Path); err == nil {
			copies[i].content, copies[i].hasContent = string(b), true
		}
	}
}

// mostDivergedDiff picks the copy pair with the largest line churn and returns
// its REDACTED unified diff plus the added/removed stat. Copies without
// available content are skipped; fewer than two available → ("", nil).
func mostDivergedDiff(copies []insightCopy) (string, *insightDiffStatDTO) {
	var bestDiff string
	var best *insightDiffStatDTO
	for i := 0; i < len(copies); i++ {
		if !copies[i].hasContent {
			continue
		}
		for j := i + 1; j < len(copies); j++ {
			if !copies[j].hasContent {
				continue
			}
			// Redact BEFORE diffing — a secret can never leak through hunks
			// (same rule as diffSystemItem).
			d := UnifiedDiff(copies[i].dto.Path, copies[j].dto.Path,
				redact(copies[i].content), redact(copies[j].content))
			stat := statOf(d)
			if best == nil || stat.Added+stat.Removed > best.Added+best.Removed {
				bestDiff, best = d, &stat
			}
		}
	}
	return bestDiff, best
}

// statOf counts +/- lines of a unified diff (headers excluded).
func statOf(diff string) insightDiffStatDTO {
	var st insightDiffStatDTO
	for _, line := range splitLines(diff) {
		switch {
		case len(line) >= 3 && (line[:3] == "+++" || line[:3] == "---"):
		case len(line) >= 1 && line[0] == '+':
			st.Added++
		case len(line) >= 1 && line[0] == '-':
			st.Removed++
		}
	}
	return st
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// ---- summary counters ---------------------------------------------------------

// insightCounts serves the summary badge: cheap COUNT queries only — no disk
// IO, no diffing. Predicates are identical to the full compute, so the counts
// always equal len(promotionCandidates) / len(staleOverrides).
func insightCounts(db *sql.DB) (promotions, staleOverrides int64, err error) {
	for _, k := range insightKinds {
		var n int64
		if err = db.QueryRow(`SELECT COUNT(*) FROM (
			SELECT name FROM ` + k.table + `
			WHERE deleted = 0 AND scope = 'project' AND origin = 'local'
			GROUP BY name HAVING COUNT(DISTINCT project_id) >= 2)`).Scan(&n); err != nil {
			return
		}
		promotions += n
		if err = db.QueryRow(`SELECT COUNT(*) FROM ` + k.table + ` l
			JOIN ` + k.table + ` g ON g.deleted = 0 AND g.origin = 'plugin'
			                       AND g.name = g.plugin_name || ':' || l.name
			WHERE l.deleted = 0 AND l.origin = 'local'`).Scan(&n); err != nil {
			return
		}
		staleOverrides += n
	}
	return
}

// ---- handler (route registered in routes.go) -----------------------------------

// GET /api/system/insights
func (h *Handler) systemInsights(w http.ResponseWriter, r *http.Request) {
	out, err := computeInsights(h.DB)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, out, nil)
}
```

- [x] **Run and watch it pass:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestComputeInsights|TestInsightCounts' -v
  ```

  Expected: `PASS` for `TestComputeInsightsPromotionCandidates`, `TestComputeInsightsStaleOverrides`, `TestComputeInsightsDead`, `TestInsightCounts`. (If `statOf` counts the `+++`/`---` file headers, added/removed will be off by one each — the `line[:3]` guard above prevents that; the drifter `+2/-1` assertion is the canary.)

- [x] **Commit:**

  ```bash
  git add tools/swarmery/internal/api/system_insights.go tools/swarmery/internal/api/system_insights_test.go
  git commit -m "feat(swarmery): system insights compute layer — promotion candidates, stale overrides, dead components"
  ```

---

### Task 2: `GET /api/system/insights` endpoint

**Files:**
- Modify: `tools/swarmery/internal/api/routes.go` (insert after line 83, `GET /api/system/overlays`)
- Modify: `tools/swarmery/internal/api/system_insights_test.go` (append; restore `httptest`/`http`/`io` imports)
- Modify: `tools/swarmery/internal/api/system_test.go` (redaction sweep list, lines 452–465)

- [x] **Write the failing tests.** Append to `system_insights_test.go` (and add `"io"`, `"net/http"`, `"net/http/httptest"` to its imports):

```go
// insightsServer wraps the fixture DB in a real HTTP server.
func insightsServer(t *testing.T) *httptest.Server {
	t.Helper()
	db := insightsDB(t)
	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestSystemInsightsEndpoint(t *testing.T) {
	srv := insightsServer(t)

	var resp map[string]any
	getJSON(t, srv.URL+"/api/system/insights", &resp)
	if n := len(resp["promotionCandidates"].([]any)); n != 3 {
		t.Errorf("promotionCandidates = %d, want 3", n)
	}
	if n := len(resp["staleOverrides"].([]any)); n != 2 {
		t.Errorf("staleOverrides = %d, want 2", n)
	}
	if n := len(resp["dead"].([]any)); n != 1 {
		t.Errorf("dead = %d, want 1", n)
	}

	// Wire-shape spot check on the first candidate (camelCase JSON keys).
	first := resp["promotionCandidates"].([]any)[0].(map[string]any)
	if first["kind"] != "agent" || first["name"] != "drifter" || first["similarity"] != "diverged" {
		t.Errorf("candidate[0] = %v", first)
	}
	stat := first["diffStat"].(map[string]any)
	if stat["added"].(float64) != 2 || stat["removed"].(float64) != 1 {
		t.Errorf("candidate[0].diffStat = %v, want added=2 removed=1", stat)
	}
	if !strings.Contains(first["hint"].(string), "de-flavor") {
		t.Errorf("candidate[0].hint = %v", first["hint"])
	}

	// Full-body redaction sweep: the seeded token never leaves the daemon.
	raw, err := http.Get(srv.URL + "/api/system/insights")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(raw.Body)
	raw.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "abc123") {
		t.Errorf("insights response leaked the seeded token")
	}
}

// TestSystemInsightsQuietWorld: the step-05 fixture has no promotion pairs
// and no plugin-name collisions — lists must be EMPTY ARRAYS (never null),
// and its active agent_dead finding must surface as the one dead entry.
func TestSystemInsightsQuietWorld(t *testing.T) {
	srv := systemServer(t)

	var resp map[string]any
	getJSON(t, srv.URL+"/api/system/insights", &resp)
	for key, want := range map[string]int{"promotionCandidates": 0, "staleOverrides": 0, "dead": 1} {
		list, ok := resp[key].([]any)
		if !ok {
			t.Fatalf("%s = %v (%T), want a JSON array (never null)", key, resp[key], resp[key])
		}
		if len(list) != want {
			t.Errorf("%s = %d, want %d", key, len(list), want)
		}
	}
}
```

- [x] Also extend the sweep in `system_test.go` — add one line to the path list inside `TestSystemRedactionSweep` (after `"/api/system/overlays",`):

```go
		"/api/system/insights",
```

- [x] **Run and watch it fail:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestSystemInsights' -v
  ```

  Expected: `GET /api/system/insights: status 404` (route not registered).

- [x] **Register the route.** In `tools/swarmery/internal/api/routes.go`, after line 83 (`mux.HandleFunc("GET /api/system/overlays", h.listSystemOverlays)`), add:

```go
	// promotion & drift detector — read-only analysis over the registry
	// (system_insights.go). Display-only: promotion stays a manual flow.
	mux.HandleFunc("GET /api/system/insights", h.systemInsights)
```

- [x] **Run and watch it pass:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestSystemInsights|TestSystemRedactionSweep' -v
  ```

  Expected: all `PASS`.

- [x] **Commit:**

  ```bash
  git add tools/swarmery/internal/api/routes.go tools/swarmery/internal/api/system_insights_test.go tools/swarmery/internal/api/system_test.go
  git commit -m "feat(swarmery): GET /api/system/insights — promotion & drift detector endpoint"
  ```

---

### Task 3: Insights counters in `/api/system/summary`

**Files:**
- Modify: `tools/swarmery/internal/api/system.go` (DTO lines 70–77; handler lines 188–233)
- Modify: `tools/swarmery/internal/api/system_insights_test.go` (append)
- Modify: `tools/swarmery/internal/api/system_test.go` (`TestSystemSummary`, lines 169–185)

- [x] **Write the failing tests.** Append to `system_insights_test.go`:

```go
func TestSystemSummaryInsights(t *testing.T) {
	srv := insightsServer(t)

	var s map[string]any
	getJSON(t, srv.URL+"/api/system/summary", &s)
	ins, ok := s["insights"].(map[string]any)
	if !ok {
		t.Fatalf("summary.insights = %v, want an object", s["insights"])
	}
	if ins["promotions"].(float64) != 3 || ins["staleOverrides"].(float64) != 2 {
		t.Errorf("summary.insights = %v, want promotions=3 staleOverrides=2", ins)
	}
}
```

  And extend `TestSystemSummary` in `system_test.go` (after the lint assertion, line 184) with the zero case — the step-05 fixture has no candidates:

```go
	ins := s["insights"].(map[string]any)
	if ins["promotions"].(float64) != 0 || ins["staleOverrides"].(float64) != 0 {
		t.Errorf("summary.insights = %v, want 0/0 on the quiet fixture", ins)
	}
```

- [x] **Run and watch it fail:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestSystemSummary' -v
  ```

  Expected: panic/`interface conversion: interface {} is nil` — no `insights` key in the payload yet.

- [x] **Implement.** In `tools/swarmery/internal/api/system.go`:

  1. Add the counters DTO next to `systemLintCountsDTO` (after line 68) and the field on `systemSummaryDTO`:

```go
type systemInsightCountsDTO struct {
	Promotions     int64 `json:"promotions"`
	StaleOverrides int64 `json:"staleOverrides"`
}
```

```go
type systemSummaryDTO struct {
	Agents   int64                   `json:"agents"`
	Skills   int64                   `json:"skills"`
	Hooks    int64                   `json:"hooks"`
	Commands int64                   `json:"commands"`
	Overlays int64                   `json:"overlays"`
	Lint     systemLintCountsDTO     `json:"lint"`
	Insights systemInsightCountsDTO  `json:"insights"`
}
```

  2. In `systemSummary` (line 188), after the lint-severity loop finishes and **before** `overlays, _ := listOverlays(systemOverlaysDir)` (line 230), add:

```go
	// Insight badge counters — cheap COUNT queries (system_insights.go), no
	// disk IO: the summary is refetched on every WS system_item_updated.
	promos, stales, err := insightCounts(h.DB)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.Insights = systemInsightCountsDTO{Promotions: promos, StaleOverrides: stales}
```

  (Safe with the single-connection SQLite store: the lint `rows` loop above is fully exhausted, which releases the connection before these queries run.)

- [x] **Run and watch it pass:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/ -run 'TestSystemSummary' -v && make test
  ```

  Expected: `TestSystemSummary`, `TestSystemSummaryInsights` `PASS`; full `make test` green.

- [x] **Commit:**

  ```bash
  git add tools/swarmery/internal/api/system.go tools/swarmery/internal/api/system_insights_test.go tools/swarmery/internal/api/system_test.go
  git commit -m "feat(swarmery): insights counters in /api/system/summary"
  ```

---

### Task 4: Web contract — types, client, mocks

**Files:**
- Modify: `tools/swarmery/web/src/api/types.ts` (`SystemSummary` line ~522; new interfaces after `SystemDiff`, line ~585)
- Modify: `tools/swarmery/web/src/api/system.ts` (after `fetchSystemOverlays`, line ~107)
- Modify: `tools/swarmery/web/src/mock/system.ts` (`mockSystemSummary` line ~38; new fixture after the overlays block ~line 715; new method in `mockSystemApi` after `overlays()` ~line 812)

There is no web test runner — the "failing test" here is the TypeScript compiler: adding the required `insights` field to `SystemSummary` breaks `mockSystemSummary` until the mock is updated, and `InsightsTab` (Task 5) will not compile without these types.

- [x] **Extend `SystemSummary`** in `types.ts` (line 522):

```ts
/** Go: systemSummaryDTO — GET /api/system/summary (deleted=0 counters). */
export interface SystemSummary {
  agents: number;
  skills: number;
  hooks: number;
  commands: number;
  overlays: number;
  /** Active findings (resolved_at IS NULL) split by severity. */
  lint: { error: number; warn: number; info: number };
  /** Go: systemInsightCountsDTO — promotion/drift badge counters. */
  insights: { promotions: number; staleOverrides: number };
}
```

- [x] **Add the insight DTO mirrors** in `types.ts`, directly after the `SystemDiff` interface (line ~585):

```ts
// --- Phase 4+: insights — promotion & drift detector (GET /api/system/insights).
// --- Go DTOs live in internal/api/system_insights.go. Diffs are computed over
// --- redacted contents server-side; everything here is display-only.

/** Go: insightCopyDTO — one concrete copy of a component inside an insight. */
export interface SystemInsightCopy {
  itemId: number;
  projectSlug: string | null;
  scope: 'global' | 'project';
  path: string;
  /** null when no version is stored yet. */
  contentHash: string | null;
}

/** Go: insightDiffStatDTO — line churn between two copies. */
export interface SystemInsightDiffStat {
  added: number;
  removed: number;
}

/** Go: promotionCandidateDTO — one name, scope=project origin=local, ≥2 projects. */
export interface SystemPromotionCandidate {
  kind: 'agent' | 'skill' | 'command';
  name: string;
  copies: SystemInsightCopy[];
  similarity: 'identical' | 'diverged';
  /** Diverged only; null when contents are unavailable (unreadable command file). */
  diffStat: SystemInsightDiffStat | null;
  /** Redacted unified diff of the two most-diverged copies ("" when identical). */
  diff: string;
  /** Copyable next-step recipe (docs/EXTENDING.md graduation rule). */
  hint: string;
}

/** Go: staleOverrideDTO — a local name colliding with a plugin-shipped item. */
export interface SystemStaleOverride {
  kind: 'agent' | 'skill' | 'command';
  /** Base name — the plugin row is stored as "plugin:name". */
  name: string;
  pluginName: string;
  local: SystemInsightCopy;
  plugin: SystemInsightCopy;
  /** true → pointless override, safe to delete the local copy. */
  identical: boolean;
  diffStat: SystemInsightDiffStat | null;
  diff: string;
  hint: string;
}

/** Go: deadComponentDTO — an active agent_dead lint finding, insight framing. */
export interface SystemDeadComponent {
  /** Always 'agent' today — agent_dead is the only telemetry-dead rule. */
  kind: 'agent';
  id: number;
  name: string;
  scope: 'global' | 'project';
  projectSlug: string | null;
  message: string;
  hint: string;
}

/** Go: systemInsightsDTO — GET /api/system/insights. */
export interface SystemInsights {
  promotionCandidates: SystemPromotionCandidate[];
  staleOverrides: SystemStaleOverride[];
  dead: SystemDeadComponent[];
}
```

- [x] **Add the client** in `api/system.ts` after `fetchSystemOverlays` (line ~107), plus `SystemInsights` in its type-import list:

```ts
/** Promotion & drift detector — read-only insight lists (display-only UI). */
export function fetchSystemInsights(): Promise<SystemInsights> {
  if (MOCK) return mockSystemApi.insights();
  return get('/api/system/insights');
}
```

- [x] **Run the compiler and watch it fail:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
  ```

  Expected: TS errors — `mockSystemSummary` is missing `insights`, and `mockSystemApi.insights` does not exist.

- [x] **Update the mocks** in `mock/system.ts`:

  1. Add `SystemInsights` to the type-import list at the top.
  2. Add the counter field to `mockSystemSummary` (consistent with the fixture below):

```ts
  insights: { promotions: 1, staleOverrides: 1 },
```

  3. Add the fixture after the overlays block (~line 715):

```ts
// --- GET /api/system/insights ---------------------------------------------------

export const mockSystemInsights: SystemInsights = {
  promotionCandidates: [
    {
      kind: 'agent',
      name: 'release-notes',
      copies: [
        {
          itemId: 4,
          projectSlug: 'nova',
          scope: 'project',
          path: '/work/nova/.claude/agents/release-notes.md',
          contentHash: 'rn-nova',
        },
        {
          itemId: 9,
          projectSlug: 'atlas',
          scope: 'project',
          path: '/work/atlas/.claude/agents/release-notes.md',
          contentHash: 'rn-atlas',
        },
      ],
      similarity: 'diverged',
      diffStat: { added: 3, removed: 1 },
      diff: [
        '--- /work/nova/.claude/agents/release-notes.md',
        '+++ /work/atlas/.claude/agents/release-notes.md',
        '@@ -4,3 +4,5 @@',
        ' Collect merged PRs since the last tag.',
        '-Group by scope.',
        '+Group by conventional-commit scope.',
        '+Put breaking changes first.',
        '+Link every PR.',
      ].join('\n'),
      hint:
        "promote: de-flavor → move to a domain pack (2 projects) or core (all projects) → bump that plugin's semver → delete the donor copies (docs/EXTENDING.md)",
    },
  ],
  staleOverrides: [
    {
      kind: 'skill',
      name: 'code-quality',
      pluginName: 'core',
      local: {
        itemId: 12,
        projectSlug: 'nova',
        scope: 'project',
        path: '/work/nova/.claude/skills/code-quality',
        contentHash: 'cq-1',
      },
      plugin: {
        itemId: 3,
        projectSlug: null,
        scope: 'global',
        path: '/u/.claude/plugins/cache/swarmery/core/1.7.2/skills/code-quality',
        contentHash: 'cq-1',
      },
      identical: true,
      diffStat: null,
      diff: '',
      hint: 'identical to the plugin copy — the local override is pointless; delete the local file and rely on the plugin',
    },
  ],
  dead: [
    {
      kind: 'agent',
      id: 6,
      name: 'legacy-deploy-bot',
      scope: 'global',
      projectSlug: null,
      message: 'agent "legacy-deploy-bot": 0 event mentions in the last 30 days by available telemetry',
      hint: '0 telemetry mentions in 30 days (advisory — events.agent_id is only partially attributed); consider deleting or archiving',
    },
  ],
};
```

  4. Add the method to `mockSystemApi` after `overlays()` (~line 812):

```ts
  async insights(): Promise<SystemInsights> {
    await delay(110);
    return structuredClone(mockSystemInsights);
  },
```

- [x] **Run and watch it pass:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
  ```

  Expected: clean `tsc` + vite build.

- [x] **Commit:**

  ```bash
  git add tools/swarmery/web/src/api/types.ts tools/swarmery/web/src/api/system.ts tools/swarmery/web/src/mock/system.ts
  git commit -m "feat(swarmery): web contract for system insights — types, client, mock fixtures"
  ```

---

### Task 5: Insights tab on the System screen

**Files:**
- Modify: `tools/swarmery/web/src/pages/system/ItemDetail.tsx` (line 94 — export `DiffBlock`)
- Create: `tools/swarmery/web/src/pages/system/InsightsTab.tsx`
- Modify: `tools/swarmery/web/src/pages/System.tsx` (lines 39–53 tab defs; 505–519 tab strip; 570–575 panels)

- [x] **Export the diff renderer.** In `ItemDetail.tsx` line 94, change:

```ts
function DiffBlock({ diff }: { diff: string }): JSX.Element {
```

  to:

```ts
export function DiffBlock({ diff }: { diff: string }): JSX.Element {
```

- [x] **Create `tools/swarmery/web/src/pages/system/InsightsTab.tsx`:**

```tsx
// Insights tab (System screen): the promotion & drift detector — read-only
// advisory cards over GET /api/system/insights. Three sections: promotion
// candidates (graduation rule, docs/EXTENDING.md), stale local overrides
// (local name colliding with a plugin item), dead components (active
// agent_dead findings). Each item expands to copies + a redacted unified
// diff (DiffBlock, shared with the detail panel) + a copyable next-step
// hint. Display-only by design — promotion itself stays a manual flow.

import { useEffect, useState } from 'react';
import type {
  SystemDeadComponent,
  SystemInsights,
  SystemPromotionCandidate,
  SystemStaleOverride,
} from '../../api/types';
import { fetchSystemInsights } from '../../api/system';
import { Empty, ErrorBox, Loading } from '../../components/ui';
import { projectColor } from '../../lib/colors';
import { DiffBlock } from './ItemDetail';
import { ScopeBadge } from './shared';

/* ----- shared atoms ----- */

function KindBadge({ kind }: { kind: string }): JSX.Element {
  return (
    <span className="shrink-0 rounded-full border border-line-strong px-2 py-px font-mono text-[10px] whitespace-nowrap text-ink-dim">
      {kind}
    </span>
  );
}

function SimilarityChip({
  identical,
  stat,
}: {
  identical: boolean;
  stat: { added: number; removed: number } | null;
}): JSX.Element {
  if (identical) {
    return (
      <span className="shrink-0 rounded-full border border-green/40 px-2 py-px font-mono text-[10px] whitespace-nowrap text-green">
        identical
      </span>
    );
  }
  return (
    <span className="shrink-0 rounded-full border border-amber/40 px-2 py-px font-mono text-[10px] whitespace-nowrap text-amber">
      diverged{stat !== null ? ` +${String(stat.added)}/−${String(stat.removed)}` : ''}
    </span>
  );
}

function ProjectChip({ slug }: { slug: string | null }): JSX.Element {
  if (slug === null) {
    return <span className="font-mono text-[10.5px] text-ink-dim">global</span>;
  }
  return (
    <span className="font-mono text-[10.5px]" style={{ color: projectColor(slug) }}>
      {slug}
    </span>
  );
}

/** Copyable next-step hint — display-only, no write actions (YAGNI). */
function HintLine({ hint }: { hint: string }): JSX.Element {
  const [copied, setCopied] = useState(false);
  return (
    <div className="mt-2 flex items-start gap-2 rounded-lg border border-line bg-bg px-3 py-2">
      <code className="min-w-0 flex-1 font-mono text-[11px] whitespace-pre-wrap text-ink-dim">
        {hint}
      </code>
      <button
        type="button"
        aria-label="copy next-step hint"
        onClick={() => {
          void navigator.clipboard.writeText(hint).then(() => {
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
          });
        }}
        className="shrink-0 rounded border border-line-strong px-2 py-0.5 font-mono text-[10px] text-ink-dim transition-colors hover:text-ink"
      >
        {copied ? 'copied' : 'copy'}
      </button>
    </div>
  );
}

function ExpandableRow({
  header,
  children,
}: {
  header: JSX.Element;
  children: React.ReactNode;
}): JSX.Element {
  const [open, setOpen] = useState(false);
  return (
    <div className="border-b border-line-soft last:border-b-0">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className="flex w-full items-center gap-2 px-3.5 py-2.5 text-left transition-colors hover:bg-surface2/50"
      >
        <span aria-hidden="true" className="w-3 shrink-0 font-mono text-[10px] text-ink-faint">
          {open ? '▾' : '▸'}
        </span>
        {header}
      </button>
      {open && <div className="px-3.5 pb-3 pl-[34px]">{children}</div>}
    </div>
  );
}

function InsightSection({
  title,
  count,
  subtitle,
  children,
}: {
  title: string;
  count: number;
  subtitle: string;
  children: React.ReactNode;
}): JSX.Element {
  return (
    <section className="overflow-hidden rounded-xl border border-line bg-surface">
      <div className="flex items-baseline gap-2 border-b border-line px-3.5 py-2.5">
        <h2 className="text-[13.5px] font-semibold text-ink">{title}</h2>
        <span className="font-mono text-[11px] text-ink-dim">{String(count)}</span>
        <span className="ml-auto hidden font-mono text-[10px] text-ink-faint sm:inline">
          {subtitle}
        </span>
      </div>
      {children}
    </section>
  );
}

/* ----- per-category rows ----- */

function PromotionRow({ c }: { c: SystemPromotionCandidate }): JSX.Element {
  return (
    <ExpandableRow
      header={
        <>
          <KindBadge kind={c.kind} />
          <span className="min-w-0 truncate text-[13.5px] font-semibold text-ink">{c.name}</span>
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            {c.copies.map((copy) => (
              <ProjectChip key={copy.itemId} slug={copy.projectSlug} />
            ))}
          </span>
          <span className="ml-auto">
            <SimilarityChip identical={c.similarity === 'identical'} stat={c.diffStat} />
          </span>
        </>
      }
    >
      <div className="space-y-0.5">
        {c.copies.map((copy) => (
          <div key={copy.itemId} className="flex items-center gap-2 font-mono text-[10.5px] text-ink-faint">
            <ProjectChip slug={copy.projectSlug} />
            <span className="min-w-0 truncate">{copy.path}</span>
          </div>
        ))}
      </div>
      {c.diff !== '' && <DiffBlock diff={c.diff} />}
      {c.similarity === 'identical' && (
        <div className="mt-1 font-mono text-[11px] text-green">
          all copies share one content hash — a clean promotion, no reconciliation needed
        </div>
      )}
      <HintLine hint={c.hint} />
    </ExpandableRow>
  );
}

function OverrideRow({ o }: { o: SystemStaleOverride }): JSX.Element {
  return (
    <ExpandableRow
      header={
        <>
          <KindBadge kind={o.kind} />
          <span className="min-w-0 truncate text-[13.5px] font-semibold text-ink">{o.name}</span>
          <span className="shrink-0 rounded-full border border-brand/40 px-2 py-px font-mono text-[10px] whitespace-nowrap text-brand">
            plugin · {o.pluginName}
          </span>
          <ProjectChip slug={o.local.projectSlug} />
          <span className="ml-auto">
            <SimilarityChip identical={o.identical} stat={o.diffStat} />
          </span>
        </>
      }
    >
      <div className="space-y-0.5 font-mono text-[10.5px] text-ink-faint">
        <div className="flex items-center gap-2">
          <span className="w-[42px] shrink-0 text-ink-dim">local</span>
          <span className="min-w-0 truncate">{o.local.path}</span>
        </div>
        <div className="flex items-center gap-2">
          <span className="w-[42px] shrink-0 text-ink-dim">plugin</span>
          <span className="min-w-0 truncate">{o.plugin.path}</span>
        </div>
      </div>
      {o.diff !== '' && <DiffBlock diff={o.diff} />}
      <HintLine hint={o.hint} />
    </ExpandableRow>
  );
}

function DeadRow({ d }: { d: SystemDeadComponent }): JSX.Element {
  return (
    <ExpandableRow
      header={
        <>
          <KindBadge kind={d.kind} />
          <span className="min-w-0 truncate text-[13.5px] font-semibold text-ink">{d.name}</span>
          <span className="ml-auto">
            <ScopeBadge scope={d.scope} projectSlug={d.projectSlug} />
          </span>
        </>
      }
    >
      <div className="font-mono text-[11px] text-ink-dim">{d.message}</div>
      <HintLine hint={d.hint} />
    </ExpandableRow>
  );
}

/* ----- the tab ----- */

export function InsightsTab({ refreshKey }: { refreshKey: number }): JSX.Element {
  const [insights, setInsights] = useState<SystemInsights | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let cancelled = false;
    fetchSystemInsights()
      .then((data) => {
        if (cancelled) return;
        setInsights(data);
        setError(null);
      })
      .catch((e: unknown) => {
        if (!cancelled) setError(String(e));
      });
    return () => {
      cancelled = true;
    };
  }, [refreshKey, attempt]);

  if (error !== null) return <ErrorBox message={error} onRetry={() => setAttempt((a) => a + 1)} />;
  if (insights === null) return <Loading label="insights…" />;

  return (
    <div className="space-y-4">
      <InsightSection
        title="Promotion candidates"
        count={insights.promotionCandidates.length}
        subtitle="same-named local component in ≥2 projects — graduation rule (EXTENDING.md)"
      >
        {insights.promotionCandidates.length === 0 ? (
          <Empty>no component is duplicated across projects — nothing to promote</Empty>
        ) : (
          insights.promotionCandidates.map((c) => <PromotionRow key={`${c.kind}:${c.name}`} c={c} />)
        )}
      </InsightSection>

      <InsightSection
        title="Stale local overrides"
        count={insights.staleOverrides.length}
        subtitle="local name colliding with a plugin item — identical copies are safe to delete"
      >
        {insights.staleOverrides.length === 0 ? (
          <Empty>no local copy shadows a plugin component</Empty>
        ) : (
          insights.staleOverrides.map((o) => (
            <OverrideRow key={`${o.kind}:${o.local.itemId}:${o.plugin.itemId}`} o={o} />
          ))
        )}
      </InsightSection>

      <InsightSection
        title="Dead components"
        count={insights.dead.length}
        subtitle="0 telemetry mentions in 30 days (advisory)"
      >
        {insights.dead.length === 0 ? (
          <Empty>every agent has recent telemetry mentions</Empty>
        ) : (
          insights.dead.map((d) => <DeadRow key={d.id} d={d} />)
        )}
      </InsightSection>
    </div>
  );
}
```

- [x] **Wire the tab into `System.tsx`.** Changes:

  1. Lines 39–48 — extend the tab union, list, and labels:

```ts
type SystemTab = 'agents' | 'skills' | 'hooks' | 'commands' | 'templates' | 'insights';

const TABS: SystemTab[] = ['agents', 'skills', 'hooks', 'commands', 'templates', 'insights'];
const TAB_LABELS: Record<SystemTab, string> = {
  agents: 'Agents',
  skills: 'Skills',
  hooks: 'Hooks',
  commands: 'Commands',
  templates: 'Templates',
  insights: 'Insights',
};
```

  2. Import the tab next to `TemplatesTab` (line 37):

```ts
import { InsightsTab } from './system/InsightsTab';
```

  3. In `System()` (after the `sort` const, ~line 390) derive the badge count:

```ts
  const insightCount =
    summary === null ? 0 : summary.insights.promotions + summary.insights.staleOverrides;
```

  4. In the tab strip (lines 505–518), render the badge after the label — replace the button body `{TAB_LABELS[t]}` with:

```tsx
              {TAB_LABELS[t]}
              {t === 'insights' && insightCount > 0 && (
                <span className="ml-1.5 inline-flex h-[16px] min-w-[16px] items-center justify-center rounded-full bg-line-strong px-1 align-middle font-mono text-[9.5px] font-bold text-ink-dim">
                  {String(insightCount)}
                </span>
              )}
```

  5. Add the panel after the templates branch (line 570–574), same scroll shell:

```tsx
        {tab === 'insights' && (
          <div className="h-full overflow-y-auto pt-3 pb-4 [-webkit-overflow-scrolling:touch]">
            <InsightsTab refreshKey={refreshKey} />
          </div>
        )}
```

  (Live updates come for free: `refreshKey` already bumps on every WS `system_item_updated` and the summary refetch carries the new badge counts.)

- [x] **Verify (type-check + build + mock walkthrough):**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
  ```

  Expected: clean build. Then eyeball with mocks: `VITE_MOCK=1 npm run dev` → `/system?tab=insights` shows three sections (1 promotion candidate with a colored diff, 1 identical override, 1 dead agent), rows expand, the copy button flips to "copied", and the Insights tab shows a `2` badge.

- [x] **Commit:**

  ```bash
  git add tools/swarmery/web/src/pages/system/InsightsTab.tsx tools/swarmery/web/src/pages/system/ItemDetail.tsx tools/swarmery/web/src/pages/System.tsx
  git commit -m "feat(swarmery): Insights tab — promotion & drift detector on the System screen"
  ```

---

### Task 6: Sidebar nav badge + final verification

**Files:**
- Modify: `tools/swarmery/web/src/App.tsx` (imports lines 12–19; state/effects lines 46–67; nav items line 105)

- [x] **Add the badge.** In `App.tsx`:

  1. Import the summary client (after the existing `./api` import, line 15):

```ts
import { fetchSystemSummary } from './api/system';
```

  2. Add state + one-shot fetch next to the sessions badge effect (after line 67) — same "hidden when unavailable" contract:

```ts
  // System nav badge: promotion + stale-override insight count, one-shot on
  // mount (hidden when the summary is unavailable) — pattern: sessions badge.
  const [insightCount, setInsightCount] = useState<number | null>(null);
  useEffect(() => {
    fetchSystemSummary()
      .then((s) => setInsightCount(s.insights.promotions + s.insights.staleOverrides))
      .catch(() => setInsightCount(null));
  }, []);
```

  3. Change the System nav item (line 105) to:

```ts
    { to: '/system', glyph: '⚙', label: 'System', ...badgeFor(insightCount) },
```

  (`badgeFor` already renders nothing for `null`/`0` — neutral gray badge, not the amber alert style, since insights are advisory.)

- [x] **Run the full verification suite:**

  ```bash
  cd /Volumes/Work/swarmery/tools/swarmery && make test
  cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
  ```

  Expected: `go vet` + all Go tests pass (including the new `TestComputeInsights*`, `TestInsightCounts`, `TestSystemInsights*`, `TestSystemSummaryInsights`, and the extended redaction sweep); web build clean. Optional live check: `VITE_MOCK=1 npm run dev` → the sidebar System item shows a `2` badge.

- [x] **Commit:**

  ```bash
  git add tools/swarmery/web/src/App.tsx
  git commit -m "feat(swarmery): insight count badge on the System nav item"
  ```

---

## Out of scope (explicitly)

- **No write actions** — no "promote" / "delete override" buttons; the hint text is the entire call to action (YAGNI; promotion is a semver-bumping, multi-file manual flow per docs/EXTENDING.md).
- **No migration** — slot 0016 stays unused; everything derives from `agents`/`skills`/`commands`, `*_versions`, `config_lint_findings`, `projects`.
- **No command versioning** — reading `file_path` live is the deliberate stop-gap; if command version history ever ships, `insightKinds` gains a `verTable` and the disk path disappears.
- **No dead-detection for skills/commands** — the linter has no such rule yet; the `kind` field in `deadComponentDTO` keeps the payload forward-compatible.
- **No WS push for the nav badge** — one-shot on mount, matching the sessions badge; the System page itself refreshes live.
