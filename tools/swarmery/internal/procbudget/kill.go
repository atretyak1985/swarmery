package procbudget

import (
	"os"
	"strings"
	"syscall"
	"time"
)

// KillPlan is exactly what stopping one command may signal.
type KillPlan struct {
	// Group > 0 is a process group the command's shell leads on its own: it is
	// signalled whole (kill(-Group)), which also reaches a worker the pool
	// respawned after the snapshot. 0 = no group signal.
	Group int
	// Procs are signalled one by one, leaf-first (children before parents).
	Procs []Proc
}

// PlanKill decides what stopping cmd may signal. It only ever names cmd's own
// processes, and never the session's claude, init, the daemon or the daemon's
// parent. The group is used only when the shell leads a group of its own —
// distinct from claude's and from the daemon's — which is how Claude Code
// starts a Bash-tool shell (observed: shell pgid == shell pid != claude pgid);
// otherwise the plan is the subtree alone, leaf-first.
func PlanKill(cmd Command, claude Proc) KillPlan {
	self, parent, selfPG := os.Getpid(), os.Getppid(), syscall.Getpgrp()
	protected := func(pid int) bool {
		return pid <= 1 || pid == claude.PID || pid == self || pid == parent
	}
	var plan KillPlan
	sh := cmd.Shell
	if sh.PGID == sh.PID && !protected(sh.PID) && sh.PGID != claude.PGID && sh.PGID != selfPG {
		plan.Group = sh.PGID
	}
	for i := len(cmd.Procs) - 1; i >= 0; i-- {
		if p := cmd.Procs[i]; !protected(p.PID) {
			plan.Procs = append(plan.Procs, p)
		}
	}
	return plan
}

// Signaller carries out a KillPlan: SIGTERM, up to grace for the processes to
// leave, then SIGKILL for the survivors. It returns how many processes it
// signalled.
type Signaller interface {
	Stop(plan KillPlan, grace time.Duration) (int, error)
}

// osSignaller is the real Signaller. Every pid's start time is re-read right
// before it is signalled (the PID-reuse guard, internal/procwatch's pattern):
// a process whose start changed since the snapshot is a different process and
// is skipped. A failed re-read signals nothing.
type osSignaller struct {
	// poll is the interval of the post-SIGTERM liveness check.
	poll time.Duration
}

func (s osSignaller) Stop(plan KillPlan, grace time.Duration) (int, error) {
	if len(plan.Procs) == 0 {
		return 0, nil
	}
	poll := s.poll
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	verified, ids, err := verifyAlive(plan.Procs)
	if err != nil {
		return 0, err
	}
	group := 0
	if plan.Group > 0 {
		for _, p := range verified {
			if p.PID == plan.Group && ids[p.PID].PGID == plan.Group {
				group = plan.Group // the leader is still the same process, still leading
			}
		}
	}
	if group > 0 {
		_ = syscall.Kill(-group, syscall.SIGTERM)
	}
	signalled := 0
	for _, p := range verified {
		if group > 0 && ids[p.PID].PGID == group {
			signalled++ // reached by the group signal
			continue
		}
		if syscall.Kill(p.PID, syscall.SIGTERM) == nil {
			signalled++
		}
	}

	deadline := time.Now().Add(grace)
	alive := verified
	for len(alive) > 0 && time.Now().Before(deadline) {
		time.Sleep(poll)
		if alive, ids, err = verifyAlive(alive); err != nil {
			return signalled, nil // cannot verify identity: nothing is safe to escalate on
		}
	}
	if len(alive) == 0 {
		return signalled, nil
	}
	// One last identity check right before SIGKILL.
	if alive, ids, err = verifyAlive(alive); err != nil {
		return signalled, nil
	}
	groupAlive := false
	for _, p := range alive {
		if group > 0 && ids[p.PID].PGID == group {
			groupAlive = true
		}
		_ = syscall.Kill(p.PID, syscall.SIGKILL)
	}
	if groupAlive {
		_ = syscall.Kill(-group, syscall.SIGKILL)
	}
	return signalled, nil
}

// verifyAlive returns the procs that are still the same live process (same pid,
// same start time, not a zombie), with their current identities.
func verifyAlive(procs []Proc) ([]Proc, map[int]identity, error) {
	pids := make([]int, len(procs))
	for i, p := range procs {
		pids[i] = p.PID
	}
	ids, err := readIdentities(pids)
	if err != nil {
		return nil, nil, err
	}
	var out []Proc
	for _, p := range procs {
		if id, ok := ids[p.PID]; ok && id.Start == p.Start && !strings.HasPrefix(id.Stat, "Z") {
			out = append(out, p)
		}
	}
	return out, ids, nil
}
