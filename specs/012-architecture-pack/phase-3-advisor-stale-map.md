# Phase 3 — Advisor rule R7: stale architecture map

**Repo:** `/Volumes/Work/swarmery` (`tools/swarmery`) | **Branch:** `feat/architecture-dashboard-v2` (same PR as Phase 2) | **Depends on:** Phase 2 (githead package) | **Estimate:** 0.25 d

**Objective:** Deterministic advisor rule flagging projects whose `architecture-out/architecture-map.json` has `analyzedAtCommit != HEAD` **and** the artifact is older than `R7StaleDays` — an aged-mismatch signal, not same-day churn noise.

**Read first:** `internal/advisor/rules.go` (R5 at lines ~656-720 is the structural pattern: threshold const, query/scan or FS walk, `finding` emission, `sortFindings`), `internal/advisor/advisor.go` (`Run()` — where rules are registered), the corresponding advisor tests file (mirror its harness).

## Task 1: R7 rule

**Files:**
- Modify: `internal/advisor/rules.go` (or a sibling `rules_r7.go` if rules.go is >800 lines — follow the file's own organization)
- Modify: `internal/advisor/advisor.go` (register r7 in the rule list)
- Test: mirror the existing advisor test harness

- [ ] **Step 1: Failing test.** Fixture: temp project dir with fake `.git` (loose ref, HEAD=shaA), `architecture-out/architecture-map.json` containing `{"analyzedAtCommit":"<shaB>"}` with file mtime forced older than `R7StaleDays` via `os.Chtimes`; project row in the test DB (non-archived). Expect exactly one finding `rule=R7`, target = project slug, detail mentioning both short shas. Counter-cases: (a) analyzed == HEAD → no finding; (b) mismatch but mtime fresh (< R7StaleDays) → no finding; (c) no map file → no finding; (d) unreadable `.git` → no finding (never guess); (e) archived project → no finding.
- [ ] **Step 2: Implement**

```go
// R7StaleDays: a map whose analyzedAtCommit differs from the repo HEAD is
// only flagged once the artifact is at least this old — same-day churn
// between regenerations is not actionable.
const R7StaleDays = 7

// r7StaleArchitectureMap flags non-archived projects whose architecture map
// no longer matches the repo HEAD and has aged past R7StaleDays. Filesystem-
// grounded (map JSON + githead), no git exec.
func r7StaleArchitectureMap(db *sql.DB, win window, now time.Time) ([]finding, error) {
	rows, err := db.Query(`SELECT path, slug FROM projects WHERE archived = 0 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cutoff := now.AddDate(0, 0, -R7StaleDays)
	var out []finding
	for rows.Next() {
		var path, slug string
		if err := rows.Scan(&path, &slug); err != nil {
			return nil, err
		}
		mapPath := filepath.Join(path, "architecture-out", "architecture-map.json")
		fi, err := os.Stat(mapPath)
		if err != nil || fi.IsDir() || !fi.ModTime().Before(cutoff) {
			continue
		}
		raw, err := os.ReadFile(mapPath)
		if err != nil {
			continue
		}
		var m struct {
			AnalyzedAtCommit string `json:"analyzedAtCommit"`
		}
		if json.Unmarshal(raw, &m) != nil || len(m.AnalyzedAtCommit) < 7 {
			continue
		}
		head, ok := githead.Resolve(path)
		if !ok || head == m.AnalyzedAtCommit {
			continue
		}
		ageDays := int(now.Sub(fi.ModTime()).Hours() / 24)
		out = append(out, finding{
			rule:       "R7",
			targetKind: "project",
			target:     slug,
			title:      "Architecture map is stale: " + slug,
			detail: fmt.Sprintf(
				"architecture-map.json was analyzed at %s but HEAD is %s (map is %d days old). Re-run /architecture-map — the freshness gate makes it an incremental refresh.",
				m.AnalyzedAtCommit[:7], head[:7], ageDays),
			evidence: map[string]any{
				"window":           win,
				"counts":           map[string]int{"age_days": ageDays},
				"analyzedAtCommit": m.AnalyzedAtCommit,
				"headCommit":       head,
			},
		})
	}
	sortFindings(out)
	return out, rows.Err()
}
```

  Register r7 wherever R1–R6 are enumerated in `advisor.go` (imports: `encoding/json`, `os`, `path/filepath`, `…/internal/githead` — adapt to the file's existing import set).
- [ ] **Step 3:** advisor package tests green; `make test` green. Commit: `feat(swarmery): advisor R7 — stale architecture map (analyzed commit vs HEAD, aged)`

## Task 2: PR

- [ ] Push `feat/architecture-dashboard-v2`, open PR `feat(swarmery): pack-gated architecture dashboard with staleness + advisor R7` (summary covers Phases 2+3; test plan lists the new suites). Watch `swarmery-ci` (70% coverage floor).

## Copy-paste agent prompt

```text
Repo /Volumes/Work/swarmery, branch feat/architecture-dashboard-v2 (Phase 2 commits present). Work in tools/swarmery/.
Read first: internal/advisor/rules.go (R5 as pattern), internal/advisor/advisor.go, the advisor test file(s), internal/githead/githead.go (from Phase 2).
Execute Task 1 of swarmery-workspace/swarmery/workspace/working/2026/07/23/architecture-pack/plan/phase-3-advisor-stale-map.md (TDD; rule code given, adapt registration/harness mechanically). Do NOT open the PR (controller does).
Report: status, adaptations, commit SHA, advisor test + make test outputs.
```

## Acceptance criteria

- [ ] R7 emits exactly for aged-mismatch; all five counter-cases covered; registered alongside R1–R6; `make test` + coverage green; PR open with CI green.
