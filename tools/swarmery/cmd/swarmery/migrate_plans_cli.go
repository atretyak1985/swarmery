package main

// `swarmery migrate-plans --dry-run|--apply` — moves the plans, cards and
// service data of the old private workspace into each project
// (internal/planmigrate).
//
//   --dry-run  lists every move — what goes where, what is skipped and why —
//              and changes nothing: the database is opened read-only. It runs
//              whether or not the daemon does.
//   --apply    moves them. It refuses while another process writes the
//              database (the daemon), because a scan pass racing the move
//              could index a half-moved plan: stop the daemon first.
//
// A plan with a phase run, a plan run or a planning session open on it stays
// where it is (active-run), and so does one whose phase doc says
// `Status: In progress` — unless --include-in-progress says those rows are
// stale. Either way the same command moves it later.
//
// Exit codes: 0 done (nothing to move included), 1 a move or a read failed,
// 2 usage error, or the daemon is running / the database is held by another
// writer (--apply only).

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planmigrate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

const migratePlansUsage = "usage: swarmery migrate-plans --dry-run|--apply [--project <slug>] [--include-in-progress] [--workspace-root <dir>] [--db <path>] [--port <n>]"

func cmdMigratePlans(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("migrate-plans", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprintln(errOut, migratePlansUsage) }
	dryRun := fs.Bool("dry-run", false, "list every move and change nothing")
	apply := fs.Bool("apply", false, "move them (stop the daemon first)")
	dbPath := dbFlag(fs)
	root := fs.String("workspace-root", wsingest.Root(),
		"the old private workspace (env: AGENT_WORKSPACE_ROOT, SWARMERY_WORKSPACE_ROOT)")
	project := fs.String("project", "", "only this namespace of the workspace (its dir name)")
	includeInProgress := fs.Bool("include-in-progress", false,
		"also move plans whose phase doc says Status: In progress (rows left stale by work that ended)")
	port := fs.Int("port", envPort(), "daemon port --apply checks is free (env: SWARMERY_PORT)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 || *dryRun == *apply {
		fmt.Fprintln(errOut, migratePlansUsage)
		return 2
	}
	opts := planmigrate.Options{WorkspaceRoot: *root, Project: *project, HoldInProgress: !*includeInProgress}

	if *dryRun {
		db, cleanup, err := openForDryRun(*dbPath)
		if err != nil {
			fmt.Fprintf(errOut, "migrate-plans: %v\n", err)
			return 1
		}
		defer cleanup()
		moves, err := planmigrate.Plan(db, opts)
		if err != nil {
			fmt.Fprintf(errOut, "migrate-plans: %v\n", err)
			return 1
		}
		fmt.Fprintf(out, "migrate-plans --dry-run: %s — nothing is changed\n", *root)
		writeMoves(out, moves, false)
		return 0
	}

	if daemonRunning(*port) {
		fmt.Fprintf(errOut, "migrate-plans: the daemon answers on port %d — stop it first "+
			"(launchctl/systemctl, or quit `swarmery serve`), then run --apply again\n", *port)
		return 2
	}
	db, err := store.Open(*dbPath)
	if err != nil {
		if isSQLiteBusy(err) {
			fmt.Fprintf(errOut, "migrate-plans: %s is held by another writer (a running daemon?) — stop it first\n", *dbPath)
			return 2
		}
		fmt.Fprintf(errOut, "migrate-plans: open %s: %v\n", *dbPath, err)
		return 1
	}
	defer db.Close()
	if err := probeWriteLock(db); err != nil {
		if isSQLiteBusy(err) {
			fmt.Fprintf(errOut, "migrate-plans: %s is held by another writer (a running daemon?) — stop it first\n", *dbPath)
			return 2
		}
		fmt.Fprintf(errOut, "migrate-plans: %s: %v\n", *dbPath, err)
		return 1
	}

	rep, err := planmigrate.Apply(db, opts)
	fmt.Fprintf(out, "migrate-plans --apply: %s\n", *root)
	writeMoves(out, rep.Moves, true)
	for _, p := range rep.Gitignored {
		fmt.Fprintf(out, "added .swarmery/ to the .gitignore of %s\n", p)
	}
	for _, w := range rep.Warnings {
		fmt.Fprintf(errOut, "migrate-plans: warning: %s\n", w)
	}
	if rep.Conflicts > 0 {
		fmt.Fprintf(out, "%d service file(s) already existed in the project and were kept; the old copies stay in the workspace\n", rep.Conflicts)
	}
	if err != nil {
		fmt.Fprintf(errOut, "migrate-plans: %v\n", err)
		return 1
	}
	if rep.Moved > 0 {
		fmt.Fprintln(out, "the moved plans sit uncommitted under each project's specs/; the old workspace is left as it was, each moved dir marked .migrated")
	}
	return 0
}

// openForDryRun opens the database read-only, so a dry run cannot write even a
// schema migration. With no database yet (nothing indexed), a throwaway one
// stands in: every plan then reads as never run.
func openForDryRun(path string) (*sql.DB, func(), error) {
	if _, err := os.Stat(path); err == nil {
		db, err := store.OpenReader(path)
		if err != nil {
			return nil, nil, err
		}
		return db, func() { db.Close() }, nil
	}
	tmp, err := os.MkdirTemp("", "swarmery-migrate-plans-")
	if err != nil {
		return nil, nil, err
	}
	db, err := store.Open(filepath.Join(tmp, "empty.db"))
	if err != nil {
		os.RemoveAll(tmp)
		return nil, nil, err
	}
	return db, func() { db.Close(); os.RemoveAll(tmp) }, nil
}

// probeWriteLock takes and releases the database's write lock, waiting at most
// a moment: a lock another process holds is a busy error, not a 5 s stall.
func probeWriteLock(db *sql.DB) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA busy_timeout = 250`); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, `PRAGMA busy_timeout = 5000`) //nolint:errcheck // restores the DSN default
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `ROLLBACK`)
	return err
}

func isSQLiteBusy(err error) bool {
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() & 0xff {
		case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED:
			return true
		}
	}
	return strings.Contains(err.Error(), "database is locked")
}

// writeMoves prints one line per move, then the totals.
func writeMoves(w io.Writer, moves []planmigrate.Move, applied bool) {
	counts := map[string]int{}
	skipped, failed := 0, 0
	for _, m := range moves {
		verb := "move"
		switch {
		case m.Skip != "":
			verb = "skip"
			skipped++
		case applied && !m.Done:
			verb = "not moved"
			failed++
		case applied:
			verb = "moved"
			counts[m.Kind]++
		default:
			counts[m.Kind]++
		}
		fmt.Fprintf(w, "%-9s %-7s %s/%s", verb, m.Kind, m.Project, m.OldID)
		switch {
		case m.Skip != "":
			fmt.Fprintf(w, "  — %s", m.Skip)
			if m.Reason != "" {
				fmt.Fprintf(w, ": %s", m.Reason)
			}
			if m.InProgressDoc != "" {
				fmt.Fprint(w, " (no one on it? --include-in-progress moves it)")
			}
		case m.Kind == planmigrate.KindPlan:
			fmt.Fprintf(w, "  → %s  (%s, %s, %d files", m.NewID, m.NewDir, m.Status, m.Files)
			if m.AtticDir != "" {
				fmt.Fprintf(w, "; the rest of the task dir → %s", m.AtticDir)
			}
			fmt.Fprint(w, ")")
		default:
			fmt.Fprintf(w, "  → %s  (%d files)", m.NewDir, m.Files)
		}
		fmt.Fprintln(w)
	}
	verb := "to move"
	if applied {
		verb = "moved"
	}
	fmt.Fprintf(w, "%d plans, %d cards, %d service entries %s; %d skipped",
		counts[planmigrate.KindPlan], counts[planmigrate.KindCard], counts[planmigrate.KindService], verb, skipped)
	if failed > 0 {
		fmt.Fprintf(w, "; %d not moved (the run stopped at a failure — run --apply again once it is fixed)", failed)
	}
	fmt.Fprintln(w)
}
