package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// TestRequeueInterruptedVerifies: at startup every healed phase target the heal
// marked re-queueable is re-verified once through the phase-run admission; an
// ineligible one is skipped and logged, and a run that was itself a re-queue is
// never offered to admission at all.
func TestRequeueInterruptedVerifies(t *testing.T) {
	healed := []verify.Healed{
		{RunID: 10, Key: verify.PhaseKey(1), Requeued: true},  // eligible
		{RunID: 11, Key: verify.PhaseKey(2), Requeued: true},  // refused: landed/passed
		{RunID: 12, Key: verify.PhaseKey(3), Requeued: false}, // already a re-queue
	}
	type call struct{ phase, from int64 }
	var calls []call
	started := 0
	admit := func(phaseID, from int64) (func(), error) {
		calls = append(calls, call{phaseID, from})
		if phaseID == 2 {
			return nil, &phaserun.ReverifyRefusal{Code: phaserun.ReverifyCodeAlreadyPassed, Msg: "the phase already passed verification"}
		}
		return func() { started++ }, nil
	}
	var logs []string
	logf := func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }

	n := requeueInterruptedVerifies(healed, admit, logf)

	if n != 1 {
		t.Errorf("re-queued = %d, want 1", n)
	}
	if started != 1 {
		t.Errorf("started = %d, want the eligible target started once", started)
	}
	want := []call{{1, 10}, {2, 11}}
	if len(calls) != len(want) || calls[0] != want[0] || calls[1] != want[1] {
		t.Errorf("admission calls = %+v, want %+v (phase 3 never offered)", calls, want)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "phase=2") || !strings.Contains(joined, phaserun.ReverifyCodeAlreadyPassed) {
		t.Errorf("logs = %q, want the refusal of phase 2 logged with its code", joined)
	}
	if !strings.Contains(joined, "phase=3") {
		t.Errorf("logs = %q, want the single-requeue skip of phase 3 logged", joined)
	}
}

// TestRequeueInterruptedVerifies_AdmitError: a non-refusal admission error (a full
// pool, a missing phase) is logged and does not stop the next target.
func TestRequeueInterruptedVerifies_AdmitError(t *testing.T) {
	healed := []verify.Healed{
		{RunID: 20, Key: verify.PhaseKey(5), Requeued: true},
		{RunID: 21, Key: verify.PhaseKey(6), Requeued: true},
	}
	started := 0
	admit := func(phaseID, _ int64) (func(), error) {
		if phaseID == 5 {
			return nil, errors.New("boom")
		}
		return func() { started++ }, nil
	}
	var logs []string
	n := requeueInterruptedVerifies(healed, admit, func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	if n != 1 || started != 1 {
		t.Errorf("re-queued = %d started = %d, want 1/1", n, started)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "boom") {
		t.Errorf("logs = %q, want the admission error", logs)
	}
}
