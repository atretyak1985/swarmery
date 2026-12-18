# Phase 2 — Dashboard v2: pack-gating ∪ artifact + staleness badge

**Repo:** `/Volumes/Work/swarmery` (`tools/swarmery`) | **Branch:** `feat/architecture-dashboard-v2` (fresh main after Phase 1 merges) | **Depends on:** Phase 1 (pack name) | **Estimate:** 0.5 d

**Objective:** Architecture section of `GET /api/tools` lists projects with **architecture-pack enabled OR an existing artifact** (union). DTO gains `analyzedAtCommit` (from the map JSON) and `headCommit` (pure-Go `.git/HEAD` reader, no exec) so the UI can render "map @ \<sha\> — current/stale" and unbuilt-but-enabled projects appear with an honest hint. This answers the "бачу тільки swarmery і не знаю як вибрати інші" problem.

**Read first:** `internal/api/tools_dash.go` (whole file), `tools_dash_test.go` (fixtures incl. the telemetry-only `/tmp` project), `web/src/pages/Architecture.tsx`, `web/src/api/types.ts`, `web/src/mock/data.ts`.

## Task 1: Go — githead reader

**Files:**
- Create: `tools/swarmery/internal/githead/githead.go`
- Test: `tools/swarmery/internal/githead/githead_test.go`

- [ ] **Step 1: Failing tests.** Table-driven over temp dirs: (a) loose ref: `.git/HEAD`="ref: refs/heads/main\n" + `.git/refs/heads/main`=sha → sha; (b) packed ref: HEAD symbolic, no loose file, `.git/packed-refs` containing `<sha> refs/heads/main` → sha; (c) detached: HEAD=raw 40-hex sha → that sha; (d) worktree pointer: `.git` is a FILE `gitdir: <abs path>` → resolve there (loose ref case); (e) no `.git` → `("", false)`; (f) malformed HEAD → `("", false)`.
- [ ] **Step 2: Implement**

```go
// Package githead resolves a repository's current HEAD commit without
// executing git: symbolic ref → loose ref file → packed-refs, plus the
// worktree case where .git is a "gitdir:" pointer file. Any parse failure
// degrades to ok=false — callers omit staleness info rather than guess.
package githead

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var shaRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`) // sha1 or sha256

// Resolve returns the commit hash HEAD points at for the repo rooted at dir.
func Resolve(dir string) (string, bool) {
	gitDir := filepath.Join(dir, ".git")
	if fi, err := os.Stat(gitDir); err != nil {
		return "", false
	} else if !fi.IsDir() {
		b, err := os.ReadFile(gitDir) // worktree/submodule: "gitdir: <path>"
		if err != nil {
			return "", false
		}
		p := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "gitdir:"))
		if p == "" {
			return "", false
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		gitDir = p
	}
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return "", false
	}
	h := strings.TrimSpace(string(head))
	if shaRe.MatchString(h) {
		return h, true // detached
	}
	ref, ok := strings.CutPrefix(h, "ref: ")
	if !ok {
		return "", false
	}
	ref = strings.TrimSpace(ref)
	if b, err := os.ReadFile(filepath.Join(gitDir, filepath.FromSlash(ref))); err == nil {
		s := strings.TrimSpace(string(b))
		if shaRe.MatchString(s) {
			return s, true
		}
		return "", false
	}
	packed, err := os.ReadFile(filepath.Join(gitDir, "packed-refs"))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(packed), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
			continue
		}
		if sha, name, ok := strings.Cut(line, " "); ok && name == ref && shaRe.MatchString(sha) {
			return sha, true
		}
	}
	return "", false
}
```

- [ ] **Step 3:** `go test ./internal/githead -v` → all 6 cases PASS. Commit: `feat(swarmery): pure-Go .git HEAD resolver for artifact staleness`

## Task 2: Go — union gating + staleness fields

**Files:**
- Modify: `internal/api/tools_dash.go`
- Test: `internal/api/tools_dash_test.go`

- [ ] **Step 1: Failing tests.** Extend `TestToolsDashArchitecture`: (a) project with pack enabled (`enabledPlugins["architecture-pack@swarmery"]`) but NO artifact → appears with `hasMap:false`, `builtAt:null`, `mapPath` still set; (b) artifact-only telemetry project → still appears (regression guard, exists); (c) artifact project → `analyzedAtCommit` equals the value written into a fixture `architecture-map.json` (`{"analyzedAtCommit":"<40 hex>"}` is enough — parser reads just that key) and `headCommit` equals a seeded fake `.git` (loose-ref layout from Task 1's test helpers); (d) unparseable map JSON → `analyzedAtCommit:null`, project still listed.
- [ ] **Step 2: Implement.**
  - `const architecturePack = "architecture-pack"` next to the other pack consts.
  - DTO gains `AnalyzedAtCommit *string \`json:"analyzedAtCommit"\`` and `HeadCommit *string \`json:"headCommit"\``.
  - `architectureDTO(id, slug, name, projectPath string, packEnabled bool) (architectureProjectDTO, bool)`: `ok = packEnabled || artifact exists`; always set `MapPath`; when the artifact exists fill `HasMap/BuiltAt` and parse `analyzedAtCommit` via a tiny `struct{ AnalyzedAtCommit string \`json:"analyzedAtCommit"\` }` + `json.Unmarshal` of `architecture-map.json` (read capped: `os.ReadFile` is fine, file is ~50KB); `githead.Resolve(projectPath)` fills `HeadCommit` (both nil-able on failure).
  - Loop wiring: keep the pre-`continue` placement, but pack-enabled detection needs `st` — restructure: read `st` FIRST (it already is read right after), compute `packEnabled := st != nil && slices.Contains(st.Packs, architecturePack)`, call `architectureDTO` before the `st == nil → continue` line using `st` guardedly:

```go
		st, serr := projectscan.ReadPluginState(path, nil)
		packEnabled := serr == nil && st != nil && slices.Contains(st.Packs, architecturePack)
		if d, ok := architectureDTO(id, slug, namePtr, path, packEnabled); ok {
			resp.Architecture.Projects = append(resp.Architecture.Projects, d)
		}
		// nil state = telemetry-only / unreadable settings → off the serena/graphify lists.
		if serr != nil || st == nil {
			continue
		}
```

  (namePtr materialization moves above this block; delete the now-duplicate one below.)
- [ ] **Step 3:** `go test ./internal/api -run TestToolsDash -v` green; full `make test` green. Commit: `feat(swarmery): pack-gated architecture feed with analyzed/head commit staleness`

## Task 3: React — dropdown for enabled projects + badge

**Files:**
- Modify: `web/src/api/types.ts` (`analyzedAtCommit: string | null; headCommit: string | null;` on `ArchitectureProject`), `web/src/mock/data.ts` (fill new fields; add one enabled-unbuilt mock project), `web/src/pages/Architecture.tsx`

- [ ] **Step 1: Architecture.tsx.** Selection prefers `find(p => p.hasMap)` fallback like Graphify's `hasViz`. Info row becomes:

```tsx
{project.builtAt !== null && (
  <span className="font-mono text-[10.5px] text-ink-faint">
    map built {fmtAgo(project.builtAt)}
    {project.analyzedAtCommit !== null && <> · @ {project.analyzedAtCommit.slice(0, 7)}</>}
    {project.analyzedAtCommit !== null && project.headCommit !== null && (
      project.headCommit === project.analyzedAtCommit
        ? <span className="ml-1 text-ok"> · current</span>
        : <span className="ml-1 text-warn"> · stale (HEAD {project.headCommit.slice(0, 7)})</span>
    )}
  </span>
)}
```

  (Use the repo's actual token names for ok/warn text colors — check `tailwind` theme / existing usages like the Serena state pill; adapt classes, not the logic.) Body: `project.hasMap ? <iframe…> : <Empty>no map yet — run /architecture-map in this repo</Empty>` (iframe block identical to current).
- [ ] **Step 2:** `cd web && npm run build` green. Commit: `feat(swarmery): architecture page lists pack-enabled projects with staleness badge`

## Copy-paste agent prompt

```text
Repo /Volumes/Work/swarmery, branch feat/architecture-dashboard-v2 (already checked out). All work in tools/swarmery/.
Read first: internal/api/tools_dash.go + tools_dash_test.go, web/src/pages/Architecture.tsx, web/src/api/types.ts, web/src/mock/data.ts, and the color-token usage in web/src/pages/Serena.tsx (state pill) for badge classes.
Execute Tasks 1–3 of swarmery-workspace/swarmery/workspace/working/2026/07/23/architecture-pack/plan/phase-2-dashboard-staleness.md (TDD; code given, adapt harness/idiom drift mechanically — intent is binding).
Constraints: no `git` exec anywhere; both nil-able commit fields must degrade silently; the telemetry-only-artifact regression test must stay green; stage explicit paths only.
Report: status, adaptations, 3 commit SHAs, go test + make test + npm run build outputs.
```

## Acceptance criteria

- [ ] githead: 6 unit cases green (loose/packed/detached/worktree/none/malformed).
- [ ] `/api/tools`: pack∪artifact union; enabled-unbuilt project listed `hasMap:false`; staleness fields populated, nil on failure; regression cases green; `make test` + coverage floor green.
- [ ] UI: dropdown shows every pack-enabled project; badge "@ sha · current/stale (HEAD sha)"; empty state for unbuilt; `npm run build` green.
