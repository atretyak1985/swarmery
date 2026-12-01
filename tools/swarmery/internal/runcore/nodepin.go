package runcore

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// NodePin is the `node` the daemon resolved ONCE at boot (spawnpath.ResolveNode)
// and pins first on every session's PATH for its lifetime. A zero NodePin (not
// set, or no node found) pins nothing.
type NodePin struct {
	Dir     string // dir prepended to PATH; "" = nothing pinned
	Bin     string // Dir/node; "" when no node was found
	Version string // `node --version` at boot; "" when it did not answer
	Source  string // spawnpath.NodeSource*: "override" | "spawnpath"
}

// SessionRuntime is what a spawn records about the toolchain its session got:
// the pinned node and the head of the PATH the child actually received.
type SessionRuntime struct {
	SessionUUID string
	NodePath    string // "" when no node was found
	NodeVersion string
	PathSource  string
	PathHead    string // first PathHeadEntries entries of the child's PATH
}

// PathHeadEntries is how many leading PATH entries a SessionRuntime keeps —
// enough to see which bin dirs decide a lookup without storing the whole PATH.
const PathHeadEntries = 4

var (
	pinMu    sync.RWMutex
	nodePin  NodePin
	recordRT func(SessionRuntime)
)

// SetNodePin installs the boot-time pin. Called once from `swarmery serve`.
func SetNodePin(p NodePin) {
	pinMu.Lock()
	defer pinMu.Unlock()
	nodePin = p
}

// CurrentNodePin is the pin a spawn starting now gets.
func CurrentNodePin() NodePin {
	pinMu.RLock()
	defer pinMu.RUnlock()
	return nodePin
}

// SetRuntimeRecorder installs the sink every started spawn reports its
// SessionRuntime to (the daemon writes a session_runtime row). nil disables
// recording. The recorder runs synchronously after the child started and owns
// its own error handling — a failed write must never fail a spawn.
func SetRuntimeRecorder(fn func(SessionRuntime)) {
	pinMu.Lock()
	defer pinMu.Unlock()
	recordRT = fn
}

func runtimeRecorder() func(SessionRuntime) {
	pinMu.RLock()
	defer pinMu.RUnlock()
	return recordRT
}

// withNodeDir makes dir the FIRST PATH entry, exactly once: every other
// occurrence is dropped, the remaining entries keep their order. The PATH entry
// keeps its position in env. Already first and unique → env is returned as is;
// dir "" → identity; no PATH at all → PATH=dir is appended. It never writes to
// the caller's backing array.
//
// Prepending a node dir also moves that dir's npm/npx (and anything else in it)
// ahead — intended: one toolchain per session, MCP servers included.
func withNodeDir(env []string, dir string) []string {
	if dir == "" {
		return env
	}
	dir = filepath.Clean(dir)
	sep := string(os.PathListSeparator)
	idx := -1
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			idx = i // the last one wins, as in os/exec's dedupEnv
		}
	}
	if idx < 0 {
		out := make([]string, len(env), len(env)+1)
		copy(out, env)
		return append(out, "PATH="+dir)
	}
	entries := strings.Split(strings.TrimPrefix(env[idx], "PATH="), sep)
	kept := []string{dir}
	for _, e := range entries {
		if e != "" && filepath.Clean(e) == dir {
			continue
		}
		kept = append(kept, e)
	}
	// Strip a trailing empty entry the old PATH did not have ("" PATH → [""]).
	if len(kept) == 2 && kept[1] == "" {
		kept = kept[:1]
	}
	newPath := "PATH=" + strings.Join(kept, sep)
	if newPath == env[idx] {
		return env
	}
	out := make([]string, len(env))
	copy(out, env)
	out[idx] = newPath
	return out
}

// sessionRuntime builds the record of what a spawn handed its child.
func sessionRuntime(uuid string, pin NodePin, env []string) SessionRuntime {
	return SessionRuntime{
		SessionUUID: uuid,
		NodePath:    pin.Bin,
		NodeVersion: pin.Version,
		PathSource:  pin.Source,
		PathHead:    pathHead(env, PathHeadEntries),
	}
}

// pathHead is the first n entries of env's PATH, joined.
func pathHead(env []string, n int) string {
	path := lookupEnv(env, "PATH")
	if path == "" {
		return ""
	}
	parts := strings.Split(path, string(os.PathListSeparator))
	if len(parts) > n {
		parts = parts[:n]
	}
	return strings.Join(parts, string(os.PathListSeparator))
}
