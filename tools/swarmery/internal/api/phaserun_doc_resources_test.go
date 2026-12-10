package api

// The `**Resources:**` phase-doc header at the HTTP seam (shared-resource-pool
// plan, Phase 8): a request outside the daemon's bounds is a 409
// doc-resources-invalid naming the doc, the value and the range, with nothing
// reserved; a request inside them is granted, and the phase payload shows what
// was declared, what that asks for, and what the pool granted.

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// wireResourcePool gives svc the daemon's pool wiring over db on a 16 CPU /
// 48 GB machine with an empty env: live limits, a ledger, the Requests seam and
// the Pool snapshot.
func wireResourcePool(t *testing.T, svc *phaserun.Service, db *sql.DB) poolcfg.Snapshot {
	t.Helper()
	res, err := poolcfg.New(db, poolcfg.Machine{NumCPU: 16, RAMMB: 49152}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("poolcfg.New: %v", err)
	}
	slots := runcore.NewSlots(runcore.DefaultMaxRuns)
	slots.SetLimits(func() runcore.Limits { return res.Effective().Limits() })
	slots.SetLedger(runcore.NewLedger(db))
	svc.Slots = slots
	svc.Requests = func(kind string, override *runcore.Share) runcore.Request {
		return res.Effective().Request(kind, override)
	}
	svc.Pool = res.Effective
	return res.Effective()
}

// writePhaseResources puts a `**Resources:**` row into a phase doc's header.
func writePhaseResources(t *testing.T, db *sql.DB, phaseID int64, row string) string {
	t.Helper()
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, phaseID).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	body := "# Phase 1 — Schema\n**Effort:** high\n" + row + "\n\n## Acceptance criteria\n- [ ] a\n"
	if err := os.WriteFile(docPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return docPath
}

func TestPhaseRun_DocResourcesOutOfBounds_409(t *testing.T) {
	t.Setenv(phaserunModelEnv, "")
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	r := &phaseStubRunner{}
	svc := attachPhaseRun(t, db, r, true)
	snap := wireResourcePool(t, svc, db)
	maxW := min(snap.OverrideMaxWorkers, snap.PoolWorkers)
	docPath := writePhaseResources(t, db, p1, "**Resources:** workers=400 mem=16g")

	resp := postPhase(t, phaseRunURL(srv, taskID, p1))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want 409", resp.StatusCode)
	}
	var body struct {
		Error    string `json:"error"`
		Code     string `json:"code"`
		Doc      string `json:"doc"`
		Declared string `json:"declared"`
		Field    string `json:"field"`
		Value    int    `json:"value"`
		Min      int    `json:"min"`
		Max      int    `json:"max"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "doc-resources-invalid" || body.Doc != docPath || body.Declared != "workers=400 mem=16g" ||
		body.Field != "workers" || body.Value != 400 || body.Min != 1 || body.Max != maxW {
		t.Errorf("body = %+v, want doc-resources-invalid for %s workers=400 in 1..%d", body, docPath, maxW)
	}
	for _, want := range []string{docPath, `"workers=400 mem=16g"`, "between 1 and"} {
		if !strings.Contains(body.Error, want) {
			t.Errorf("error %q does not name %q", body.Error, want)
		}
	}
	if specs := r.dispatchedSpecs(); len(specs) != 0 {
		t.Errorf("dispatched %d runs, want 0", len(specs))
	}
	if u := svc.Slots.Usage(); u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 {
		t.Errorf("pool usage after the refusal = %+v, want empty", u)
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_reservations`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Errorf("%d ledger rows written by a refused start, want 0", rows)
	}

	// An unparseable row is the same code, with no field.
	writePhaseResources(t, db, p1, "**Resources:** gpus=2")
	resp = postPhase(t, phaseRunURL(srv, taskID, p1))
	body.Field, body.Code = "x", ""
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusConflict || body.Code != "doc-resources-invalid" || body.Field != "" ||
		!strings.Contains(body.Error, "does not parse") {
		t.Errorf("unparseable row: %d %+v", resp.StatusCode, body)
	}
}

// A valid request is granted exactly, and the phase payload shows the three
// facts side by side.
func TestListEpics_PhaseResources_DeclaredRequestedGranted(t *testing.T) {
	t.Setenv(phaserunModelEnv, "")
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	r := &phaseStubRunner{}
	svc := attachPhaseRun(t, db, r, true)
	wireResourcePool(t, svc, db)
	writePhaseResources(t, db, p1, "**Resources:** workers=6 mem=16g")

	// Before any run: declared and requested, nothing granted.
	e := firstEpic(t, srv)
	res := e.Phases[0].Resources
	if res.Declared == nil || *res.Declared != "workers=6 mem=16g" || res.Lint != nil || res.Granted != nil {
		t.Fatalf("before the run: %+v, want declared, no lint, no grant", res)
	}
	if res.Requested == nil || res.Requested.Workers == nil || *res.Requested.Workers != 6 ||
		res.Requested.MemMB == nil || *res.Requested.MemMB != 16384 {
		t.Errorf("requested = %+v, want 6 workers / 16384 MB", res.Requested)
	}

	resp := postPhase(t, phaseRunURL(srv, taskID, p1))
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	specs := r.dispatchedSpecs()
	// phase is a lease-managed kind: lease.enabled's default zeroes the pool's
	// admission Share.Workers (Phase 4, heavy-command-lease), while
	// BudgetWorkers — what the session is actually told to run with — still
	// carries the doc's override.
	if len(specs) != 1 || specs[0].Grant == nil ||
		specs[0].Grant.Share != (runcore.Share{Workers: 0, MemMB: 16384}) || specs[0].Grant.BudgetWorkers != 6 ||
		specs[0].Grant.Source != poolcfg.SourcePhaseDoc {
		t.Fatalf("spawned grant = %+v, want 0 reserved / 6 budget / 16384 from phase-doc", specs)
	}

	e = firstEpic(t, srv)
	g := e.Phases[0].Resources.Granted
	if g == nil || g.Workers != 0 || g.MemMB != 16384 || g.Source != poolcfg.SourcePhaseDoc || g.AdmittedAt == "" {
		t.Errorf("granted = %+v, want 0 reserved workers (lease-managed) / 16384 from phase-doc with an admission time", g)
	}
	// The sibling declares nothing: every field null.
	if s := e.Phases[1].Resources; s.Declared != nil || s.Requested != nil || s.Granted != nil || s.Lint != nil {
		t.Errorf("phase 2 resources = %+v, want all null", s)
	}
}

// A malformed row is linted on the payload, with no parsed request.
func TestListEpics_PhaseResources_Lint(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, _ := fixturePhaseIDs(t, db, taskID)
	writePhaseResources(t, db, p1, "| **Resources** | workers=6 mem=1t |")

	res := firstEpic(t, srv).Phases[0].Resources
	if res.Declared == nil || *res.Declared != "workers=6 mem=1t" {
		t.Fatalf("declared = %v, want the verbatim row", res.Declared)
	}
	if res.Lint == nil || !strings.Contains(*res.Lint, "mem=") || res.Requested != nil {
		t.Errorf("lint = %v requested = %+v, want a lint naming mem and no request", res.Lint, res.Requested)
	}
}
