package loadsim

import (
	"testing"
	"time"
)

func TestPollsPlanIsThePhaseContract(t *testing.T) {
	for _, client := range []string{"", ClientPlan} {
		got := Polls(client)
		want := map[string]bool{"/api/sessions": true, "/api/epics": true, "/api/system/resources": true}
		if len(got) != len(want) {
			t.Fatalf("Polls(%q) = %d reads, want %d", client, len(got), len(want))
		}
		for _, p := range got {
			if !want[p.Path] || p.Every != 5*time.Second {
				t.Errorf("Polls(%q) has %s every %s, want the contract's three reads every 5s", client, p.Path, p.Every)
			}
		}
	}
}

func TestPollsDashboardNeverCallsTheProvider(t *testing.T) {
	got := Polls(ClientDashboard)
	if len(got) == 0 {
		t.Fatal("Polls(dashboard) is empty")
	}
	for _, p := range got {
		if p.Path == "/api/usage" {
			t.Errorf("the dashboard client reads /api/usage — a miss there is a real provider request")
		}
		if p.Every < time.Second {
			t.Errorf("%s every %s: a dashboard read faster than 1 s is not what the web app does", p.Path, p.Every)
		}
	}
}

func TestPollsUnknownClient(t *testing.T) {
	if got := Polls("browser"); got != nil {
		t.Errorf("Polls(browser) = %v, want nil", got)
	}
}
