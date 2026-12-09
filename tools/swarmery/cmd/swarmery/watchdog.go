package main

import (
	"database/sql"
	"log"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// newWatchdog builds the daemon's one process-tree watchdog (procbudget) and
// installs it as runcore's tracker, so every ClaudeRunner.Start and every
// adopted run is held to its session budget. budget is the one the startup
// log line printed; interactive sessions get it too when
// SWARMERY_WATCHDOG_INTERACTIVE=1 opts them in — otherwise they are sampled
// for stats only and never signalled. Run is started by the caller under the
// serve context.
func newWatchdog(db *sql.DB, budget runcore.SessionBudget) *procbudget.Watchdog {
	w := procbudget.New(procbudget.Config{
		Interactive: watchdogInteractive(settings.Getenv(procbudget.InteractiveEnv)),
		Defaults:    budget.Budgets(),
		Sessions:    func() []procbudget.Live { return liveSessions(db) },
	})
	runcore.SetProcTracker(w)
	return w
}

// watchdogInteractive reads SWARMERY_WATCHDOG_INTERACTIVE: only "1" (or
// "true"/"on") opts in; anything else, unset included, keeps it off.
func watchdogInteractive(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on":
		return true
	}
	return false
}

// liveSessions is procwatch's view of the live sessions: a bound pid that its
// last check found running, with the lstart it recorded as the PID-reuse
// guard. Runs the daemon spawned are in this list too; the watchdog keeps
// their Track entry, which always wins over an observation.
func liveSessions(db *sql.DB) []procbudget.Live {
	rows, err := db.Query(`
		SELECT session_uuid, pid, COALESCE(proc_started_at, '')
		FROM sessions
		WHERE status IN ('active','idle','awaiting_reply')
		  AND pid IS NOT NULL AND proc_state = 'running'`)
	if err != nil {
		log.Printf("warning: watchdog: live sessions: %v", err)
		return nil
	}
	defer rows.Close()
	var out []procbudget.Live
	for rows.Next() {
		var l procbudget.Live
		if err := rows.Scan(&l.UUID, &l.PID, &l.Start); err != nil {
			log.Printf("warning: watchdog: live sessions: %v", err)
			return out
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		log.Printf("warning: watchdog: live sessions: %v", err)
	}
	return out
}
