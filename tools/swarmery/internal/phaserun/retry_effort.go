package phaserun

import (
	"slices"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
)

// isRetry reports whether a start follows work that a check or the operator sent
// back, or that ran out of continuations: the runs more thinking can help. A
// previous run that ended `failed` (a cancel, a daemon restart, a timeout, a
// crash) or `blocked` (an answer, not depth, is what it lacked) is not one.
func isRetry(previousState string, opts StartOptions) bool {
	return opts.ReviewFix || opts.TDDFix || opts.Returned || previousState == "partial"
}

// retryEffort is effort raised to the retry floor (SWARMERY_PHASERUN_RETRY_EFFORT,
// DefaultRetryEffort); never lowered. An effort of "" is the operator's "off" and
// stays off, as does a floor set to "off".
func retryEffort(effort string) string {
	floor := claudeflags.Effort(retryEffortEnv, DefaultRetryEffort)
	order := claudeflags.ValidEfforts()
	if effort != "" && slices.Index(order, floor) > slices.Index(order, effort) {
		return floor
	}
	return effort
}
