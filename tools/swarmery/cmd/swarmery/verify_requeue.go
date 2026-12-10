package main

import (
	"errors"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// requeueAdmitter is phaserun.Service.AdmitReverifyRequeued: the same admission
// as POST /api/phases/{id}/verify, with the interrupted run's id carried along.
type requeueAdmitter func(phaseID, requeuedFrom int64) (start func(), err error)

// requeueInterruptedVerifies re-verifies, once, each phase whose verification a
// daemon restart interrupted (verify.Service.HealStale's healed targets). Every
// target goes through the full re-verify admission (ReverifyEligible + live
// gates); a refusal — branch gone, landed, criteria open, already passed — is
// logged and leaves the inconclusive stamp the heal wrote. A healed run that was
// itself a re-queue (Requeued=false) is never offered again, which bounds a
// crash loop to one retry. Each admitted body runs synchronously here; the
// caller runs this in its own goroutine, and the verify semaphore bounds how
// many grade at once. Returns the number of targets re-queued.
func requeueInterruptedVerifies(healed []verify.Healed, admit requeueAdmitter, logf func(string, ...any)) int {
	n := 0
	for _, h := range healed {
		phaseID, ok := h.PhaseID()
		if !ok {
			continue
		}
		if !h.Requeued {
			logf("verify requeue: phase=%d run=%d was itself a re-queue; not re-queued again — the inconclusive verdict stands", phaseID, h.RunID)
			continue
		}
		start, err := admit(phaseID, h.RunID)
		if err != nil {
			var ref *phaserun.ReverifyRefusal
			if errors.As(err, &ref) {
				logf("verify requeue: phase=%d run=%d refused (%s): %s", phaseID, h.RunID, ref.Code, ref.Msg)
			} else {
				logf("warning: verify requeue: phase=%d run=%d: %v", phaseID, h.RunID, err)
			}
			continue
		}
		logf("verify requeue: phase=%d re-verifying after the restart interrupted run %d", phaseID, h.RunID)
		n++
		start()
	}
	return n
}
