package phaserun

// The live check of a finished plan.
//
// Tests, the reviewer and the verifier read code and run commands; none of them
// opens the app. Bugs a user meets on the first click (a panel zero pixels high,
// a button that does nothing) pass all three. So once a plan is complete and its
// branches have been reviewed together, one agent starts the app with every
// phase in it, walks the plan's main scenarios in a browser and keeps
// screenshots.
//
// Once per set of branch tips, never per phase, and only for a project that says
// how to start its app (`liveCheck` in .claude/project.json) and a plan that
// changed its UI. Advisory like the plan review: the result is a phase_reviews
// row with scope='live' in the Inbox; nothing is blocked or re-run.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runsettings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

const (
	// LiveCheckTimeout bounds one live check: installing dependencies, starting
	// the app and walking a handful of scenarios.
	LiveCheckTimeout = 30 * time.Minute
	// liveCheckTaskPrefix names the throwaway worktree: swarm/livecheck-<task>-<key>.
	liveCheckTaskPrefix = "livecheck-"
	// liveShotsMaxAge is how long a check's screenshots are kept.
	liveShotsMaxAge = 30 * 24 * time.Hour
	// liveShotsWorkDir is where the agent works on its screenshots, inside the
	// throwaway worktree. It used to be the folder that is kept, under
	// ~/.swarmery, where a plugin that guards the home directory stopped the
	// agent from deleting its failed attempts.
	liveShotsWorkDir = ".live-check"
	// liveShotMaxBytes and liveShotsMax bound what one check may leave behind.
	liveShotMaxBytes = 20 << 20
	liveShotsMax     = 50
	// classLiveUnmergeable: the phases' branches do not merge into one tree, so
	// there is no app to start.
	classLiveUnmergeable = "phases-do-not-merge"
)

// liveCheckConfig is the `liveCheck` block of .claude/project.json.
type liveCheckConfig struct {
	// Start is the shell command that installs what is needed and serves the app.
	Start string `json:"start"`
	// URL is where the app answers once started.
	URL string `json:"url"`
	// Paths are the UI's globs; a plan that changed none of them is not checked.
	// Empty means every plan is.
	Paths []string `json:"paths"`
	// Notes is anything the agent needs to know: a test login, seed data.
	Notes string `json:"notes"`
}

// liveCheckConfigOf reads the block from the first project.json that has one; ok
// is false for a project without a usable one.
func liveCheckConfigOf(paths []string) (cfg liveCheckConfig, ok bool) {
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var doc struct {
			LiveCheck *liveCheckConfig `json:"liveCheck"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil || doc.LiveCheck == nil {
			continue
		}
		cfg = *doc.LiveCheck
		return cfg, strings.TrimSpace(cfg.Start) != "" && strings.TrimSpace(cfg.URL) != ""
	}
	return liveCheckConfig{}, false
}

// touches reports whether one of files is under the config's paths.
func (c liveCheckConfig) touches(files []string) bool {
	if len(c.Paths) == 0 {
		return true
	}
	return slices.ContainsFunc(files, func(f string) bool {
		return slices.ContainsFunc(c.Paths, func(g string) bool { return mdfence.GuardGlobMatch(g, f) })
	})
}

// planLiveCheck runs the live check for the branch set just reviewed and records
// it. It does nothing for a daemon without a wired runner, a project that did
// not opt in, a plan that changed no UI, or a set already checked. The caller
// holds the plan's review slot.
func (s *Service) planLiveCheck(taskID, phaseID int64, key string, branches []planBranch) {
	if s.LiveCheck == nil || s.LiveShotsDir == "" {
		return
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return
	}
	if info.RepoRoot, err = s.runRoot(info); err != nil {
		return
	}
	cfg, ok := liveCheckConfigOf(projectJSONPaths(info))
	if !ok || !cfg.touches(s.planFiles(branches)) || s.liveCheckRecorded(taskID, key) {
		return
	}
	started := s.ts()
	out, settled := s.liveCheck(taskID, info, cfg, key, branches)
	if !settled {
		key = ""
	}
	if _, err := s.DB.Exec(`
		INSERT INTO phase_reviews (scope, workspace_task_id, session_uuid, run_session_uuid, verdict, detail, findings, started_at, finished_at)
		VALUES ('live', ?, ?, ?, ?, ?, ?, ?, ?)`,
		strconv.FormatInt(taskID, 10), out.sessionUUID, key, out.verdict, out.detail, out.findings, started, s.ts()); err != nil {
		log.Printf("error: phaserun: task=%d record live check: %v", taskID, err)
	}
	log.Printf("phaserun: task=%d live check %s %s", taskID, out.verdict, out.detail)
	s.notify(taskID)
}

func (s *Service) liveCheckRecorded(taskID int64, key string) bool {
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM phase_reviews WHERE scope = 'live' AND workspace_task_id = ? AND run_session_uuid = ?`,
		strconv.FormatInt(taskID, 10), key).Scan(&n); err != nil {
		log.Printf("warning: phaserun: live check task=%d: dedupe read failed, not starting: %v", taskID, err)
		return true
	}
	return n > 0
}

// planFiles are the files the plan's phases changed, as far as git can say.
func (s *Service) planFiles(branches []planBranch) []string {
	var out []string
	for _, br := range branches {
		if br.RepoRoot == "" || br.Tip == "" || br.StartPoint == "" || strings.HasPrefix(br.StartPoint, "-") {
			continue
		}
		names, err := s.reviewGit().Run(br.RepoRoot, "diff", "--name-only", br.StartPoint+"..."+br.Tip)
		if err != nil {
			continue
		}
		out = append(out, strings.Split(strings.TrimSpace(names), "\n")...)
	}
	return out
}

// liveCheck builds one tree with every phase in it, starts the agent there and
// reads its verdict. settled mirrors planReview's: false for a failure a later
// trigger over the same tips should retry.
func (s *Service) liveCheck(taskID int64, info phaseInfo, cfg liveCheckConfig, key string, branches []planBranch) (o reviewOutcome, settled bool) {
	inconclusive := func(class, detail string) reviewOutcome {
		o.verdict, o.detail = string(verify.VerdictInconclusive), class+": "+detail
		return o
	}
	name := liveCheckTaskPrefix + strings.TrimPrefix(planReviewName(taskID, key), planReviewTaskPrefix)
	base := s.integrationBase(info.RepoRoot)
	acq, err := s.acquire(info.RepoRoot, info.ProjectSlug, name, base)
	if err != nil {
		return inconclusive(classReviewerNotStarted, "could not acquire a worktree: "+err.Error()), false
	}
	defer func() {
		if s.Wt == nil {
			return
		}
		if err := s.Wt.Remove(info.RepoRoot, acq, false /* throwaway: drop the branch too */); err != nil {
			log.Printf("warning: phaserun: live check task=%d: remove worktree %s: %v", taskID, acq.Path, err)
		}
	}()
	if detail := s.mergePhases(acq, info.RepoRoot, branches); detail != "" {
		return inconclusive(classLiveUnmergeable, detail), true
	}

	o.sessionUUID = s.UUID()
	pruneLiveShots(s.LiveShotsDir, time.Now())
	shots := filepath.Join(acq.Path, liveShotsWorkDir)
	if err := os.MkdirAll(shots, 0o755); err != nil {
		return inconclusive(classReviewerNotStarted, "could not create the screenshots folder: "+err.Error()), false
	}
	var title string
	_ = s.DB.QueryRow(`SELECT COALESCE(title, '') FROM tasks WHERE id = ?`, taskID).Scan(&title)
	resolution := claudeacct.Resolve(info.ProjectPath)
	spec := verify.RunSpec{
		Prompt:       liveCheckPrompt(title, planReadme(info.DocPath), s.planDecisionTable(taskID), cfg, shots, s.DaemonPort),
		SessionUUID:  o.sessionUUID,
		Cwd:          acq.Path,
		Model:        verify.DefaultModel,
		Resolution:   resolution,
		SettingsFile: runsettings.Compose("livecheck", resolution, runsettings.Inputs{}),
		Timeout:      LiveCheckTimeout,
	}
	// Outside the pool for the plan review's reason: every phase slot is released.
	var untrack func()
	spec.Grant, untrack = s.unpooledGrant(poolcfg.KindVerify, liveCheckTaskPrefix+strconv.FormatInt(taskID, 10), o.sessionUUID)
	log.Printf("phaserun: task=%d live check in worktree=%q", taskID, acq.Path)
	run, rerr := s.LiveCheck.Run(context.Background(), spec)
	untrack()
	if err := collectLiveShots(shots, filepath.Join(s.LiveShotsDir, o.sessionUUID)); err != nil {
		log.Printf("warning: phaserun: live check task=%d: keep screenshots: %v", taskID, err)
	}
	if run != nil {
		o.findings = capFindings(run.Output)
	}
	o = concludeReview(o, run, rerr)
	// A pass nobody can look at is only a claim.
	if o.verdict == string(verify.VerdictPass) && len(LiveShots(s.LiveShotsDir, o.sessionUUID)) == 0 {
		return inconclusive(classReviewCouldNot, "the check passed but left no screenshot"), true
	}
	return o, !strings.HasPrefix(o.detail, classReviewerNotStarted+":")
}

// mergePhases merges into the worktree every phase of this repository that its
// base does not hold yet; "" on success, else what went wrong. A phase that
// landed is in the base already, maybe squashed, and merging its old branch
// again could only invent a conflict.
func (s *Service) mergePhases(acq worktree.Acquired, repoRoot string, branches []planBranch) string {
	g := s.reviewGit()
	for _, br := range branches {
		if br.RepoRoot != repoRoot || br.Tip == "" {
			continue
		}
		if info, err := s.loadPhase(br.PhaseID); err == nil && info.LandingState == landingMerged {
			continue
		}
		if _, err := g.Run(acq.Path, "merge-base", "--is-ancestor", br.Tip, "HEAD"); err == nil {
			continue
		}
		if _, err := g.Run(acq.Path, "-c", "user.name=swarmery", "-c", "user.email=swarmery@localhost",
			"merge", "--quiet", "--no-edit", "--no-verify", br.Tip); err != nil {
			return fmt.Sprintf("phase %d (%s) does not merge with the phases before it: %s", br.Seq, br.Branch, flatten(err.Error()))
		}
	}
	return ""
}

// liveShotName is the only shape of a screenshot's file name the daemon lists
// and serves.
var liveShotName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}\.png$`)

// ValidLiveShot reports whether name may be a screenshot of a live check.
func ValidLiveShot(name string) bool { return liveShotName.MatchString(name) }

// LiveShots lists the screenshots the check of session left, in name order.
func LiveShots(dir, session string) []string {
	if dir == "" || session == "" || session != filepath.Base(session) {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(dir, session))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.Type().IsRegular() && ValidLiveShot(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// collectLiveShots copies the PNGs the agent left in from to the folder that is
// kept. Only regular files: a link would let the page serve any file of the user.
func collectLiveShots(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	kept := 0
	for _, e := range entries {
		if !e.Type().IsRegular() || !ValidLiveShot(e.Name()) || kept == liveShotsMax {
			continue
		}
		if fi, err := e.Info(); err != nil || fi.Size() > liveShotMaxBytes {
			continue
		}
		body, err := os.ReadFile(filepath.Join(from, e.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(to, e.Name()), body, 0o644); err != nil {
			return err
		}
		kept++
	}
	return nil
}

// pruneLiveShots removes the screenshot folders older than liveShotsMaxAge.
func pruneLiveShots(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && e.IsDir() && now.Sub(fi.ModTime()) > liveShotsMaxAge {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// liveCheckPrompt is the agent's whole instruction.
func liveCheckPrompt(title, readme, decisions string, cfg liveCheckConfig, shots string, daemonPort int) string {
	var b strings.Builder
	b.WriteString(`You check a finished plan the way its user will meet it: in a browser. Tests and code review already passed; you look for what they cannot see. Your working directory is a throwaway checkout holding every phase of the plan. Do not edit its files.

1. Start the app with the command below, in the background, and wait until the address answers. If the port is taken, start it on another one; never stop a process you did not start.
2. From the plan, pick the three to seven things a user would now do differently, main paths first. Do each one in the browser as a user does: click, type, reload. After each, look at the page and at the browser console.
3. Take a screenshot at each step worth seeing and look at it yourself. Save them as PNG files in the screenshots folder below, named in order: 01-<what>.png, 02-<what>.png. Put helper scripts there too, not elsewhere in the checkout. Before you reply, delete the shots you will not mention.
4. Stop everything you started.

Drive the browser with what is at hand: a browser tool in your session, else Playwright from the project or from npx, else an installed Chrome run headless. If none works, say so and end INCONCLUSIVE.

A finding is something you saw: a scenario that does not work, an error in the console, a broken or empty screen. Say what you did, what you expected, what happened, and which screenshot shows it. Do not report style preferences or guesses from the code.

`)
	b.WriteString(verify.DaemonAPINotice(daemonPort))
	fmt.Fprintf(&b, "\n\nTIME BUDGET: %d minutes. If it runs short, report what you covered.\n", int(LiveCheckTimeout.Minutes()))
	b.WriteString(`
Your reply, in this order: one line per scenario (what you did, worked or not, its screenshot), then the findings, each starting with P0 (a main scenario does not work) or P1 (it works, with a visible defect), then the last line, exactly one of:
VERDICT: PASS
VERDICT: FAIL — <the finding in a few words>
VERDICT: INCONCLUSIVE — <why the app could not be checked>
FAIL when there is a P0. PASS otherwise.
`)
	fmt.Fprintf(&b, "\nSTART COMMAND: %s\nADDRESS: %s\nSCREENSHOTS FOLDER: %s\n", cfg.Start, cfg.URL, shots)
	if n := strings.TrimSpace(cfg.Notes); n != "" {
		fmt.Fprintf(&b, "PROJECT NOTES: %s\n", n)
	}
	fmt.Fprintf(&b, "\nPLAN: %s\n", title)
	if r := strings.TrimSpace(readme); r != "" {
		fmt.Fprintf(&b, "\nPLAN README:\n----------------------------------------\n%s\n----------------------------------------\n", r)
	}
	if d := strings.TrimSpace(decisions); d != "" {
		fmt.Fprintf(&b, "\nDECISIONS AND CRITERIA:\n%s\n", d)
	}
	return b.String()
}
