package api

import (
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// frictionTriageFixture serves the real routes over a DB holding two distinct
// recurring error groups; groups() returns them by key.
type frictionTriageFixture struct {
	t   *testing.T
	db  *sql.DB
	url string
}

func newFrictionTriageFixture(t *testing.T) *frictionTriageFixture {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "friction-triage.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	today := retroDay(t, 0)
	for _, q := range []string{
		`INSERT INTO projects (id, path, slug, name, first_seen) VALUES (1, '/work/alpha', '-work-alpha', 'Alpha', ?)`,
		`INSERT INTO sessions (id, project_id, session_uuid, status, started_at) VALUES (1, 1, 'uuid-one', 'completed', ?)`,
		`INSERT INTO events (session_id, ts, type, status, payload, dedup_key) VALUES
		  (1, ?, 'error', 'error', '{"error":{"message":"API Error 529 overloaded"}}', 'g1')`,
		`INSERT INTO events (session_id, ts, type, status, payload, dedup_key) VALUES
		  (1, ?, 'error', 'error', '{"error":{"message":"git push: permission denied, (publickey)!"}}', 'g2')`,
	} {
		if _, err := db.Exec(q, today); err != nil {
			t.Fatalf("seed: %v\n%s", err, q)
		}
	}
	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &frictionTriageFixture{t: t, db: db, url: srv.URL}
}

func (f *frictionTriageFixture) groups() map[string]frictionErrGroupDTO {
	f.t.Helper()
	var out frictionDTO
	getJSON(f.t, f.url+"/api/retro/friction?"+retroRange(7), &out)
	if len(out.ErrorGroups) != 2 {
		f.t.Fatalf("error_groups = %+v, want 2", out.ErrorGroups)
	}
	by := map[string]frictionErrGroupDTO{}
	for _, g := range out.ErrorGroups {
		if g.Triage.State == "" {
			f.t.Errorf("group %q has no triage.state", g.Key)
		}
		by[g.Key] = g
	}
	return by
}

// keys returns the two group keys, the overloaded one first.
func (f *frictionTriageFixture) keys() (string, string) {
	f.t.Helper()
	var a, b string
	for k, g := range f.groups() {
		if g.Example == "API Error 529 overloaded" {
			a = k
		} else {
			b = k
		}
	}
	return a, b
}

func (f *frictionTriageFixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(q, args...); err != nil {
		f.t.Fatalf("exec: %v\n%s", err, q)
	}
}

func (f *frictionTriageFixture) rec(id int64, key, status string) {
	f.t.Helper()
	f.exec(`INSERT INTO recommendations (id, rule, target_kind, target, title, detail, evidence, status, dedup_key, created_at, updated_at)
		VALUES (?, 'R3', 'error_group', ?, 't', 'd', '{}', ?, ?, '2026-10-06T00:00:00.000Z', '2026-10-06T00:00:00.000Z')`,
		id, key, status, "dk-"+key)
}

func TestFrictionTriageUntriagedByDefault(t *testing.T) {
	f := newFrictionTriageFixture(t)
	for k, g := range f.groups() {
		if g.Triage != (frictionTriageDTO{State: frictionUntriaged}) {
			t.Errorf("%q triage = %+v, want untriaged", k, g.Triage)
		}
	}
}

func TestFrictionTriageTrackedAndFixProposed(t *testing.T) {
	f := newFrictionTriageFixture(t)
	a, b := f.keys()
	f.rec(11, a, "proposed")
	f.rec(12, b, "proposed")
	gs := f.groups()
	if g := gs[a].Triage; g.State != frictionTracked || g.RecommendationID != 11 {
		t.Errorf("proposed rec triage = %+v, want tracked/11", g)
	}

	if g := gs[b].Triage; g.State != frictionTracked || g.RecommendationID != 12 {
		t.Errorf("proposed rec triage = %+v, want tracked/12", g)
	}

	f.exec(`UPDATE recommendations SET status='accepted' WHERE id=11`)
	if g := f.groups()[a].Triage; g.State != frictionFixProposed || g.RecommendationID != 11 {
		t.Errorf("accepted rec triage = %+v, want fix_proposed/11", g)
	}

	f.exec(`UPDATE recommendations SET status='dismissed' WHERE id=11`)
	if g := f.groups()[a].Triage; g.State != frictionUntriaged {
		t.Errorf("dismissed rec triage = %+v, want untriaged", g)
	}
}
