package srctree

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// gitTimeout bounds one local git call (status, diff, rev-parse).
const gitTimeout = 15 * time.Second

// fetchTimeout bounds RefreshBase's network call.
const fetchTimeout = 60 * time.Second

// gitRunner runs git with args in dir, writing stdout to w. Tests swap
// runGit to observe which git commands the package runs.
type gitRunner func(ctx context.Context, dir string, w io.Writer, args ...string) error

var runGit gitRunner = execGit

// execGit is the real gitRunner. Optional locks are off (a read must never
// take index.lock in the operator's checkout), pathspecs are literal (a
// client path is never a glob or magic pathspec), and git never prompts.
func execGit(ctx context.Context, dir string, w io.Writer, args ...string) error {
	cmd := spawncount.CommandContext(ctx, "srctree.git", "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_LITERAL_PATHSPECS=1", "GIT_TERMINAL_PROMPT=0")
	cmd.Stdout = w
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		return fmt.Errorf("git %s: %w: %s", firstArg(args), err, msg)
	}
	return nil
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// gitOutput runs one local git call under gitTimeout and returns its stdout.
func gitOutput(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	var out bytes.Buffer
	err := runGit(ctx, dir, &out, args...)
	return out.Bytes(), err
}

// baseCandidates are the refs LocalBase tries, in order, with the short name
// it answers for each.
var baseCandidates = []struct{ ref, short string }{
	{"refs/remotes/origin/HEAD", "origin/HEAD"},
	{"refs/remotes/origin/main", "origin/main"},
	{"refs/heads/main", "main"},
	{"refs/heads/master", "master"},
}

// LocalBase names the integration base a worktree's work is measured
// against: the first of origin/HEAD, origin/main, main, master that exists
// in repo, or "" when none does. It reads local refs only — never the network
// — so the answer is as fresh as the last fetch (see RefreshBase).
func LocalBase(repo string) string {
	args := []string{"for-each-ref", "--format=%(refname)"}
	for _, c := range baseCandidates {
		args = append(args, c.ref)
	}
	out, err := gitOutput(repo, args...)
	if err != nil {
		return ""
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		have[strings.TrimSpace(line)] = true
	}
	for _, c := range baseCandidates {
		if have[c.ref] {
			return c.short
		}
	}
	return ""
}

// RefreshBase fetches the remote's default branch (the one origin/HEAD
// names, else main) so LocalBase's remote-tracking ref catches up. It is the
// only network call in the package, run on an explicit operator refresh and
// never on a poll.
func RefreshBase(repo string) error {
	branch := "main"
	if out, err := gitOutput(repo, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if b := strings.TrimPrefix(strings.TrimSpace(string(out)), "origin/"); b != "" && b != "HEAD" {
			branch = b
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	return runGit(ctx, repo, io.Discard, "fetch", "--quiet", "origin", branch)
}

// mergeBase is the commit HEAD forked from base, or "" when there is none
// (unrelated histories, an unborn HEAD).
func mergeBase(repo, base string) string {
	out, err := gitOutput(repo, "merge-base", "HEAD", base)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
