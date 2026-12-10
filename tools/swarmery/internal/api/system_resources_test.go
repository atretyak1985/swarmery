package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/hoststat"
)

// fakeHostSampler is a fixed, test-controlled stand-in for hoststat.Sampler.
type fakeHostSampler struct {
	latest  hoststat.Snapshot
	hasLast bool
	grouped hoststat.Grouped
	hasGrp  bool
	history []hoststat.Snapshot
}

func (f fakeHostSampler) Latest() (hoststat.Snapshot, bool) { return f.latest, f.hasLast }
func (f fakeHostSampler) History() []hoststat.Snapshot      { return f.history }
func (f fakeHostSampler) Grouped() (hoststat.Grouped, time.Time, bool) {
	return f.grouped, time.Time{}, f.hasGrp
}

type fakeHostStorage struct{ st hoststat.Storage }

func (f fakeHostStorage) Storage() hoststat.Storage { return f.st }

func systemResourcesServer(t *testing.T) (srv *httptest.Server, key, session string) {
	t.Helper()
	srv, _ = testServerWithDB(t)
	key, session = mintTestSession(t)
	return srv, key, session
}

func getSystemResources(t *testing.T, srv *httptest.Server, session string) (int, string) {
	t.Helper()
	return originDo(t, srv, http.MethodGet, "/api/system/resources", "", "", session, "")
}

func TestSystemResources_NotAttached(t *testing.T) {
	AttachHostSampler(nil)
	srv, _, session := systemResourcesServer(t)
	status, body := getSystemResources(t, srv, session)
	if status != http.StatusServiceUnavailable {
		t.Errorf("status = %d %s, want 503", status, body)
	}
}

func TestSystemResources_Payload(t *testing.T) {
	sampled := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	fake := fakeHostSampler{
		latest: hoststat.Snapshot{
			NumCPU: 16, Load1: 42.8, Load5: 34.5, Load15: 29.7, CPUBusyPct: 87.1,
			RAMTotalMB: 49152, RAMAvailMB: 26000, RAMUsedMB: 23152,
			SwapUsedMB: 10, SwapTotalMB: 2048, DiskFreeMB: 100_000, DiskTotalMB: 500_000,
		},
		hasLast: true,
		grouped: hoststat.Grouped{
			Daemon: hoststat.DaemonUsage{CPUPct: 14.0, RSSMB: 228},
			Sessions: []hoststat.SessionUsage{
				{UUID: "u-phase", CPUPct: 3.1, RSSMB: 310, Procs: 4, Workers: 0},
			},
			Other:       []hoststat.OtherGroup{{Name: "mdworker_shared", Count: 6, CPUPct: 40.2, RSSMB: 160}},
			TotalCPUPct: 17.1,
			TotalRSSMB:  538,
		},
		hasGrp: true,
		history: []hoststat.Snapshot{
			{At: sampled, Load1: 42.8, CPUBusyPct: 87.1, RAMAvailMB: 26000, SwarmeryCPUPct: 17.1, SwarmeryRSSMB: 538},
		},
	}
	AttachHostSampler(fake)
	t.Cleanup(func() { AttachHostSampler(nil) })
	AttachHostStorage(fakeHostStorage{hoststat.Storage{DBMB: 3492, WALMB: 27, WorktreesMB: 18234, WorktreesSampledAt: sampled}})
	t.Cleanup(func() { AttachHostStorage(nil) })

	srv, _, session := systemResourcesServer(t)
	status, body := getSystemResources(t, srv, session)
	if status != http.StatusOK {
		t.Fatalf("status = %d %s", status, body)
	}
	t.Logf("GET /api/system/resources → %s", body)

	for _, want := range []string{
		`"numCpu":16`, `"load":[42.8,34.5,29.7]`, `"cpuBusyPct":87.1`,
		`"ram":{"totalMb":49152,"availMb":26000,"usedMb":23152}`,
		`"daemon":{"cpuPct":14,"rssMb":228}`,
		`"uuid":"u-phase"`, `"procs":4`,
		`"name":"mdworker_shared"`, `"count":6`,
		`"dbMb":3492`, `"walMb":27`, `"worktreesMb":18234`,
		`"swarmeryCpuPct":17.1`, `"swarmeryRssMb":538`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s\nbody=%s", want, body)
		}
	}
}

func TestSystemResources_NoCommandLines(t *testing.T) {
	const secret = "sk-ultrasecrettoken1234567890"
	fake := fakeHostSampler{
		latest:  hoststat.Snapshot{NumCPU: 4},
		hasLast: true,
		grouped: hoststat.Grouped{
			Other: []hoststat.OtherGroup{{Name: "node", Count: 1, CPUPct: 1}},
		},
		hasGrp: true,
	}
	AttachHostSampler(fake)
	t.Cleanup(func() { AttachHostSampler(nil) })
	srv, _, session := systemResourcesServer(t)
	_, body := getSystemResources(t, srv, session)
	if strings.Contains(body, secret) || strings.Contains(body, "--token=") {
		t.Fatalf("response leaked a command line: %s", body)
	}
}

// Behind requireDashboardSession like every /api/resource-pool route: a
// link-signed request (an agent session's `swarmery api`) is refused, and so
// is one carrying no dashboard session.
func TestSystemResources_Fenced(t *testing.T) {
	AttachHostSampler(fakeHostSampler{latest: hoststat.Snapshot{}, hasLast: true})
	t.Cleanup(func() { AttachHostSampler(nil) })
	srv, key, _ := systemResourcesServer(t)
	const path = "/api/system/resources"
	auth := signedAuth(t, key, http.MethodGet, path, "")
	if status, body := originDo(t, srv, http.MethodGet, path, "", "", "", auth); status != http.StatusForbidden || errorCode(body) != codeOperatorOnly {
		t.Errorf("link-signed (agent token) = %d %s, want 403 %s", status, body, codeOperatorOnly)
	}
	if status, body := originDo(t, srv, http.MethodGet, path, "", "", "", ""); status != http.StatusUnauthorized || errorCode(body) != "dashboard_locked" {
		t.Errorf("no session = %d %s, want 401 dashboard_locked", status, body)
	}
}
