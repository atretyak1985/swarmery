package verify

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// budgetScale and budgetPad shape a phase verifier's budget from the suites its
// executor measured: the verifier re-runs those suites once (plus reading), so it
// gets half again their time plus a fixed allowance for everything else.
const (
	budgetScale = 1.5
	budgetPad   = 10 * time.Minute
)

// Budget is the hard timeout of one phase verification:
//
//	clamp(floor, 1.5×measured + 10m, ceiling)
//
// and, when the previous verification of the same target was killed by its own
// budget (prevTimedOut > 0), at least twice that budget — still capped by the ceiling. A
// ceiling below the floor is raised to the floor: the operator's floor
// (SWARMERY_VERIFY_TIMEOUT_MIN) is never cut by the ceiling.
func Budget(floor, ceiling, measured, prevTimedOut time.Duration) time.Duration {
	if ceiling < floor {
		ceiling = floor
	}
	clamp := func(d time.Duration) time.Duration {
		if d < floor {
			return floor
		}
		if d > ceiling {
			return ceiling
		}
		return d
	}
	b := clamp(time.Duration(budgetScale*float64(measured)) + budgetPad)
	if prevTimedOut > 0 {
		if doubled := clamp(2 * prevTimedOut); doubled > b {
			b = doubled
		}
	}
	return b
}

// suiteLineRe matches one passing `go test` package line — `ok  <pkg>  <secs>s` —
// at the start of a report line, after any markdown list/quote/code markers. A
// `(cached)` line carries no duration and does not match: it cost nothing, and a
// fresh verifier run with -count=1 is what the budget has to cover anyway.
var suiteLineRe = regexp.MustCompile("^[\\s>*`-]*ok\\s+(\\S+)\\s+([0-9]+(?:\\.[0-9]+)?)s(?:[\\s`]|$)")

// MeasuredFromReport is the test time a phase's Completion Report shows: the sum,
// over packages, of the duration of their `ok <pkg> <secs>s` lines. A package
// reported more than once (a re-run after a flaky pass) counts once, at its
// largest duration. 0 when the report shows no timed suite.
func MeasuredFromReport(report string) time.Duration {
	perPkg := map[string]float64{}
	for _, line := range strings.Split(report, "\n") {
		m := suiteLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		secs, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		if secs > perPkg[m[1]] {
			perPkg[m[1]] = secs
		}
	}
	var total float64
	for _, secs := range perPkg {
		total += secs
	}
	return time.Duration(total * float64(time.Second))
}
