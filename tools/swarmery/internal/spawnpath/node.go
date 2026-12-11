package spawnpath

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// EnvNodeDir names the dir whose `node` every daemon-spawned session gets first
// on its PATH. Unset, the daemon pins whatever `node` its own (spawnpath-widened)
// PATH resolves first.
const EnvNodeDir = "SWARMERY_NODE_DIR"

// Node sources: where ResolveNode found the binary.
const (
	NodeSourceOverride  = "override"  // SWARMERY_NODE_DIR
	NodeSourceSpawnpath = "spawnpath" // first `node` on the daemon's widened PATH
)

// NodeVersionTimeout bounds the one `node --version` the daemon runs at boot.
const NodeVersionTimeout = 3 * time.Second

// ResolveNode picks the ONE `node` every session this daemon spawns runs on.
//
// Why a pin at all: on 2026-12-01 one session's test workers ran on
// ~/.local/bin/node — a symlink another tool (~/.hermes/node, v22) planted in a
// user dir — while the operator's terminal and another session that day ran
// Homebrew's node@24. userDirs puts ~/.local/bin ahead of /opt/homebrew/bin, so
// whichever dir a tool drops a `node` into decides the version, silently and
// differently from the login shell. Determinism here means "the same node for
// every session this daemon spawns, for its lifetime", NOT "the same as the
// login shell": this package deliberately never runs the login shell (see the
// package comment), and that stays true.
//
// Policy: a non-empty nodeDirOverride wins when it holds an executable `node`
// (source "override"); otherwise the first PATH entry holding an executable
// `node` wins (source "spawnpath"). Nothing found → dir and bin are "" with
// source "spawnpath" — a session is spawned unaffected and records an empty node_path.
// A set override without a node falls through to PATH; the caller notices
// source != "override" and warns. Pure: existence comes in as isExec.
func ResolveNode(path, nodeDirOverride string, isExec func(string) bool) (dir, bin, source string) {
	if o := strings.TrimSpace(nodeDirOverride); o != "" {
		o = filepath.Clean(o)
		if b := filepath.Join(o, "node"); isExec(b) {
			return o, b, NodeSourceOverride
		}
	}
	for _, entry := range strings.Split(path, string(os.PathListSeparator)) {
		// An empty entry means "." to a shell; a relative one depends on the
		// spawn's cwd. Neither is a pin.
		if entry == "" || !filepath.IsAbs(entry) {
			continue
		}
		entry = filepath.Clean(entry)
		if b := filepath.Join(entry, "node"); isExec(b) {
			return entry, b, NodeSourceSpawnpath
		}
	}
	return "", "", NodeSourceSpawnpath
}

// IsExecutable reports whether path (symlinks followed) is a regular file with
// an execute bit — the production isExec for ResolveNode.
func IsExecutable(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// NodeVersion runs `<bin> --version` once, bounded by timeout, and returns the
// trimmed output ("v24.22.2"). "" with the error when it did not answer.
func NodeVersion(bin string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := spawncount.CommandContext(ctx, "spawnpath.node-version", bin, "--version").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
