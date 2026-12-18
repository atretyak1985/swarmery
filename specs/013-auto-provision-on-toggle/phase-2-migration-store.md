# Phase 2 — Migration + startup self-heal wiring

**Repo:** `/Volumes/Work/swarmery/tools/swarmery` | **Branch:** `feat/auto-provision-on-toggle` | **Depends on:** Phase 1 (Service API) | **Estimate:** 0.25 d

**Objective:** Create the `provision_jobs` table and call `Service.HealStale()` once at daemon startup so jobs interrupted by a restart become `failed` instead of dangling.

**Read first:** `internal/store/migrations/0021_agent_proposals.sql` (schema style), the migration list (`ls internal/store/migrations` — confirm the next free number), and the daemon service-wiring site where `h.Improve` is constructed and attached (grep `Improve:` / `NewService` under `cmd/swarmery` and `internal/api` — that's where `Provision` is attached and `HealStale` is called).

## Task 1: Migration

**Files:** Create `internal/store/migrations/0022_provision_jobs.sql`

> Use `0022` unless `ls internal/store/migrations` shows it is already taken (a parallel branch may have claimed it) — then use the next free number and keep the filename in lockstep with any embed/list the loader uses.

- [ ] **Step 1: Write the migration:**

```sql
-- provision_jobs: one row per "enable pack → provision" attempt. Durable so a
-- daemon restart can heal in-flight rows to 'failed' (see provision.HealStale).
CREATE TABLE provision_jobs (
  id          INTEGER PRIMARY KEY,
  project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  pack        TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'pending'
              CHECK (status IN ('pending','installing','generating','installed','done','skipped','failed')),
  last_line   TEXT,
  error       TEXT,
  started_at  TEXT NOT NULL,
  finished_at TEXT
);
CREATE INDEX idx_provision_jobs_project ON provision_jobs(project_id);
```

- [ ] **Step 2: Verify it loads** — run any store migration test (e.g. `go test ./internal/store`) or open a temp DB via the shared helper; the table must exist. This also unblocks Phase 1's `newSvc` helper.
- [ ] **Step 3: Commit** — `feat(swarmery): provision_jobs migration`

## Task 2: Wire Provision service + startup heal

**Files:** Modify the daemon wiring site (where `h.Improve` is built) and `internal/api/handlers.go` (Handler struct)

- [ ] **Step 1: Add the field** to the `Handler` struct (next to `Improve`):

```go
	Provision *provision.Service
```

(import `github.com/atretyak1985/swarmery/tools/swarmery/internal/provision`)

- [ ] **Step 2: Construct + attach + heal** at the same place `Improve` is wired (production Runner is `provision.ClaudeRunner{}`). Immediately after attaching, heal:

```go
	h.Provision = provision.NewService(db, provision.ClaudeRunner{})
	if err := h.Provision.HealStale(); err != nil {
		log.Printf("warning: provision heal on startup: %v", err)
	}
```

(Match the surrounding code's variable names — `db`/`h` may differ; follow the `Improve` wiring exactly.)

- [ ] **Step 3: Build** — `go build ./...` green.
- [ ] **Step 4: Commit** — `feat(swarmery): attach provision service + heal interrupted jobs at startup`

## Acceptance criteria

- [ ] `provision_jobs` table created by migration; store tests still green.
- [ ] `h.Provision` attached in production with `ClaudeRunner`; `HealStale()` runs at startup.
- [ ] `go build ./...` and `make test` green.
