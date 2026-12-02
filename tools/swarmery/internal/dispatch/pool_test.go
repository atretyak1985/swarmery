package dispatch

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// The resource pool, wired the way the daemon wires it (shared-resource-pool
// plan, Phase 7): a board run reserves the default profile before its uuid
// exists, binds each stage's uuid, and every stage spawns with the grant.

// poolMachine is the Dec 1 machine: 16 CPUs, 48 GB.
var poolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 48 << 10}

// pooled gives s a ledgered pool sized by a resolver on poolMachine with an
// empty environment and returns the resolver.
func pooled(t *testing.T, db *sql.DB, s *Service) *poolcfg.Resolver {
	t.Helper()
	res, err := poolcfg.New(db, poolMachine, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	slots := runcore.NewSlots(1)
	slots.SetLedger(runcore.NewLedger(db))
	s.Slots = slots
	s.Requests = res.Attach(slots)
	return res
}

// ledgerRow is key's newest ledger row: its uuid and whether it is closed.
func ledgerRow(t *testing.T, db *sql.DB, key string) (uuid string, closed bool, rows int) {
	t.Helper()
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_reservations WHERE slot_key=?`, key).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows == 0 {
		return "", false, 0
	}
	var released sql.NullString
	if err := db.QueryRow(`SELECT session_uuid, released_at FROM session_reservations WHERE slot_key=? ORDER BY id DESC LIMIT 1`,
		key).Scan(&uuid, &released); err != nil {
		t.Fatal(err)
	}
	return uuid, released.Valid, rows
}

// assertReleased: nothing is reserved any more and key's ledger row was
// written and closed.
func assertReleased(t *testing.T, s *Service, db *sql.DB, key string) {
	t.Helper()
	u := s.Slots.Usage()
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("pool still reserved after the exit: %+v", u)
	}
	if _, closed, rows := ledgerRow(t, db, key); rows == 0 || !closed {
		t.Errorf("ledger for %s: %d rows, newest closed %v — want the admission written and closed", key, rows, closed)
	}
}

// A board run reserves the default profile; every stage of its playbook spawns
// with exactly the grant held under the task's key, and that grant (and its
// ledger row) names the stage's own session uuid.
func TestPool_BoardRunReservesDefaultKindAndBindsEachStage(t *testing.T) {
	db := testDB(t)
	root := t.TempDir()
	writeProjectPlaybook(t, db, root, "twostage.md", `---
name: twostage
verify: off
---
## Stage: plan
{task_prompt}

## Stage: implement
{previous_stage_output}
`)
	var (
		s    *Service
		key  string
		held []runcore.Grant
		rows []string
	)
	r := &stubRunner{run: func(spec RunSpec) (*Run, error) {
		g, _ := s.Slots.GrantOf(key)
		held = append(held, g)
		u, _, _ := ledgerRow(t, db, key)
		rows = append(rows, u)
		ingestSession(t, db, spec.SessionUUID, "stage done")
		return &Run{SessionUUID: spec.SessionUUID}, nil
	}}
	s = newTestService(t, db, r, &stubWt{})
	s.Playbooks = newRegistry(t)
	pooled(t, db, s)
	id := insertTask(t, db, "T-pool", taskOpts{})
	setTaskPlaybook(t, db, id, "twostage")
	key = s.slotKey(id)

	s.Schedule()

	if r.count() != 2 {
		t.Fatalf("stages spawned = %d, want 2", r.count())
	}
	for i := range 2 {
		spec := r.spec(i)
		if spec.Grant == nil || !reflect.DeepEqual(*spec.Grant, held[i]) {
			t.Fatalf("stage %d: spec grant %+v, want GrantOf %+v", i+1, spec.Grant, held[i])
		}
		g := held[i]
		if g.Kind != runcore.KindDefault || g.Source != "profile:default" || g.BudgetWorkers != 3 || g.BudgetMemMB != 9216 ||
			g.CmdTimeout != 30*time.Minute || g.Share != (runcore.Share{Workers: 3, MemMB: 9216}) {
			t.Errorf("stage %d grant %+v, want the default profile with the landed budget", i+1, g)
		}
		if g.UUID != spec.SessionUUID || rows[i] != spec.SessionUUID {
			t.Errorf("stage %d: grant uuid %q, ledger uuid %q, want the stage's session %q", i+1, g.UUID, rows[i], spec.SessionUUID)
		}
	}
	if held[0].LedgerID == 0 || held[0].LedgerID != held[1].LedgerID {
		t.Errorf("ledger ids %d/%d, want one recorded admission for the whole playbook", held[0].LedgerID, held[1].LedgerID)
	}
	assertReleased(t, s, db, key)
}

// The five exit paths each give the reservation back and close its row. A
// board run has no Stop of its own: it ends when the dispatcher's stage deadline
// cancels its context, which is the case named "stop" here.
func TestPool_BoardRunReleasesOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name     string
		run      func(t *testing.T, db *sql.DB) func(ctx context.Context, spec RunSpec) (*Run, error)
		wt       *stubWt
		admitted bool
	}{
		{"clean exit", func(t *testing.T, db *sql.DB) func(context.Context, RunSpec) (*Run, error) {
			return func(_ context.Context, spec RunSpec) (*Run, error) {
				ingestSession(t, db, spec.SessionUUID, "done")
				return &Run{SessionUUID: spec.SessionUUID}, nil
			}
		}, &stubWt{}, true},
		{"runner error", func(*testing.T, *sql.DB) func(context.Context, RunSpec) (*Run, error) {
			return func(_ context.Context, spec RunSpec) (*Run, error) {
				return &Run{SessionUUID: spec.SessionUUID, ExitCode: -1}, errors.New("claude not found")
			}
		}, &stubWt{}, true},
		{"died on its own", func(*testing.T, *sql.DB) func(context.Context, RunSpec) (*Run, error) {
			return func(_ context.Context, spec RunSpec) (*Run, error) {
				return &Run{SessionUUID: spec.SessionUUID, ExitCode: 137, Stderr: "killed"}, nil
			}
		}, &stubWt{}, true},
		{"admission fails after the reserve", nil, &stubWt{acquireErr: errors.New("disk full")}, false},
		{"stop", func(*testing.T, *sql.DB) func(context.Context, RunSpec) (*Run, error) {
			return func(ctx context.Context, spec RunSpec) (*Run, error) {
				<-ctx.Done()
				return &Run{SessionUUID: spec.SessionUUID, ExitCode: -1, TimedOut: true}, nil
			}
		}, &stubWt{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := testDB(t)
			r := &ctxRunner{}
			if c.run != nil {
				r.fn = c.run(t, db)
			}
			s := newTestService(t, db, r, c.wt)
			s.Cfg.RunTimeout = 50 * time.Millisecond
			pooled(t, db, s)
			id := insertTask(t, db, "T-exit", taskOpts{})
			key := s.slotKey(id)
			s.Schedule()
			if got := r.calls() > 0; got != c.admitted {
				t.Fatalf("spawned %v, want %v", got, c.admitted)
			}
			assertReleased(t, s, db, key)
		})
	}
}

// ctxRunner is a Runner that hands the stage context to fn (the stubRunner in
// service_test.go drops it).
type ctxRunner struct {
	fn func(ctx context.Context, spec RunSpec) (*Run, error)
	n  int
}

func (c *ctxRunner) Start(ctx context.Context, spec RunSpec) (*Run, error) {
	c.n++
	if c.fn == nil {
		return &Run{SessionUUID: spec.SessionUUID}, nil
	}
	return c.fn(ctx, spec)
}

func (c *ctxRunner) calls() int { return c.n }

// The advisory gate asks whether a board run's share fits, not only whether a
// session is free: with sessions to spare but the worker pool reserved by other
// engines, the pass admits nothing and spawns nothing.
func TestPool_BoardGateRefusesWhenTheWorkerPoolIsFull(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{})
	res := pooled(t, db, s)
	if err := res.Set(poolcfg.KeySessionsMax, "8", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	// Eight sessions, a 14-worker pool and a share of max(1, 14/8) = 1: fourteen
	// one-worker holders would fill it, two phase runs with 7 each do the same.
	for i := range 2 {
		req := s.Slots.RequestFor(s.Requests, runcore.KindPhase, runcore.SlotKey("phaserun", int64(100+i)), "", nil)
		req.Share.Workers = 7
		if _, _, err := s.Slots.Reserve(req); err != nil {
			t.Fatalf("holder %d: %v", i, err)
		}
	}
	id := insertTask(t, db, "T-full", taskOpts{})
	s.Schedule()
	if r.count() != 0 || column(t, db, id) != "todo" {
		t.Fatalf("spawned %d, column %q — want nothing admitted while the worker pool is full", r.count(), column(t, db, id))
	}
	if refusals := s.Slots.Usage().Refusals; len(refusals) != 0 {
		t.Errorf("the advisory gate recorded refusals %+v; it must record nothing", refusals)
	}
}
