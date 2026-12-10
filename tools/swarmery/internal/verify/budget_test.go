package verify

import (
	"testing"
	"time"
)

// TestBudget pins the per-run verify budget: clamp(floor, 1.5×measured + 10m, max),
// and after a timed-out run at least twice that run's budget (still under the ceiling).
func TestBudget(t *testing.T) {
	const (
		floor = 15 * time.Minute
		max   = 90 * time.Minute
	)
	for _, tc := range []struct {
		name               string
		floor, max         time.Duration
		measured, prevTime time.Duration
		want               time.Duration
	}{
		{"floor: nothing measured", floor, max, 0, 0, floor},
		{"floor: a short suite stays at the floor", floor, max, time.Minute, 0, floor},
		{"scale: 1.5x measured plus 10m", floor, max, 28 * time.Minute, 0, 52 * time.Minute},
		{"scale: just above the floor", floor, max, 4 * time.Minute, 0, 16 * time.Minute},
		{"ceiling: a long suite is capped", floor, max, 60 * time.Minute, 0, max},
		{"ceiling below the floor: the floor wins", 120 * time.Minute, max, 0, 0, 120 * time.Minute},
		{"timeout: doubles the previous budget", floor, max, 0, 15 * time.Minute, 30 * time.Minute},
		{"timeout: never below the computed budget", floor, max, 28 * time.Minute, 15 * time.Minute, 52 * time.Minute},
		{"timeout: doubling beats a smaller computed budget", floor, max, 28 * time.Minute, 30 * time.Minute, 60 * time.Minute},
		{"timeout: doubling is capped by the ceiling", floor, max, 0, 60 * time.Minute, max},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Budget(tc.floor, tc.max, tc.measured, tc.prevTime); got != tc.want {
				t.Errorf("Budget(%s, %s, %s, %s) = %s, want %s",
					tc.floor, tc.max, tc.measured, tc.prevTime, got, tc.want)
			}
		})
	}
}

// phase12Report is the shape of the Completion Report of proportional-quality-gates
// phase 12 (run 93980): the suites it ran, one of them twice (a flaky first pass
// of internal/api, then the passing re-run), and a cached package. The phase plan
// gives its measured suites as ≈ 1168 + 494 + 41 + 5 s ≈ 28 min.
const phase12Report = `**Shipped.** Attempt history for a phase run: every run of a phase is kept, the
latest is the one the Plans page shows, and the earlier ones are listed under it.

**Files / commits.** 37358118 (tests only), then the implementation commits on
swarm/phase-93980.

**Verification** (SWARMERY_ROUTE_PHASERUN and SWARMERY_ROUTE_POLICY unset):

` + "```" + `
$ go test ./internal/api/... ./internal/phaserun/... ./internal/store/... ./internal/settings/... -count=1 -timeout 30m
--- FAIL: TestPhaseRun_OptionalBody_Start (12.30s)
FAIL
FAIL	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	1101.402s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun	494.120s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/store	41.208s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/settings	5.031s
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore	(cached)
` + "```" + `

The api failure was the route env leaking from the daemon plist; re-run alone:

` + "```" + `
$ go test ./internal/api/... -count=1 -timeout 30m
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	1080.990s
$ go test ./internal/api/... -count=1 -timeout 30m
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	1168.337s
` + "```" + `

- ` + "`go vet ./...`" + ` clean.
- The review looks ok with 5s of slack left on the budget; nothing else to note.

**Deviations.** none.`

func TestMeasuredFromReport_Phase12(t *testing.T) {
	got := MeasuredFromReport(phase12Report)
	if got < 27*time.Minute || got > 29*time.Minute {
		t.Fatalf("MeasuredFromReport(phase 12) = %s, want between 27m and 29m", got)
	}
	// 1168.337 (newest/max api) + 494.120 + 41.208 + 5.031 seconds.
	want := time.Duration((1168.337 + 494.120 + 41.208 + 5.031) * float64(time.Second))
	if d := got - want; d < -time.Millisecond || d > time.Millisecond {
		t.Errorf("MeasuredFromReport = %s, want %s", got, want)
	}
	// And the budget the plan promises for it: 1.5 × 28.5m + 10m ≈ 52m.
	if b := Budget(DefaultRunTimeout, DefaultMaxRunTimeout, got, 0); b < 52*time.Minute || b > 53*time.Minute {
		t.Errorf("Budget for phase 12 = %s, want ≈ 52m", b)
	}
}

func TestMeasuredFromReport_Edges(t *testing.T) {
	for _, tc := range []struct {
		name   string
		report string
		want   time.Duration
	}{
		{"empty", "", 0},
		{"no suites", "Shipped the thing. Everything looks ok.\n", 0},
		{"cached only", "ok  \tgithub.com/x/y/internal/a\t(cached)\n", 0},
		{"one suite", "ok  \tgithub.com/x/y/internal/a\t12.5s\n", 12500 * time.Millisecond},
		{"spaces instead of tabs", "ok   github.com/x/y/internal/a   3s\n", 3 * time.Second},
		{"inside a list item", "- ok  github.com/x/y/internal/a 4.0s\n", 4 * time.Second},
		{"inside inline code", "`ok  github.com/x/y/internal/a 4.0s`\n", 4 * time.Second},
		{"coverage suffix", "ok  \tgithub.com/x/y/internal/a\t7.000s\tcoverage: 71.2% of statements\n", 7 * time.Second},
		{"re-run counts once (the max)", "ok  \tp/a\t10s\nok  \tp/a\t30s\nok  \tp/a\t20s\n", 30 * time.Second},
		{"two packages sum", "ok  \tp/a\t10s\nok  \tp/b\t5s\n", 15 * time.Second},
		{"FAIL lines are not counted", "FAIL\tp/a\t100s\nok  \tp/b\t5s\n", 5 * time.Second},
		{"prose ok is not a suite", "the review looks ok with 5s of slack\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := MeasuredFromReport(tc.report); got != tc.want {
				t.Errorf("MeasuredFromReport(%q) = %s, want %s", tc.report, got, tc.want)
			}
		})
	}
}
