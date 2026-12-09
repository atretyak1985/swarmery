package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawnpath"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// pinSessionNode resolves the ONE `node` every session this daemon spawns gets
// first on its PATH (spawnpath.ResolveNode over the PATH spawnpath.Apply just
// widened, or SWARMERY_NODE_DIR), asks it its version once, logs the result and
// installs it as the runcore pin. Never fatal: no node means nothing is pinned
// and every spawn records an empty node_path.
func pinSessionNode() runcore.NodePin {
	override := settings.Getenv(spawnpath.EnvNodeDir)
	dir, bin, source := spawnpath.ResolveNode(os.Getenv("PATH"), override, spawnpath.IsExecutable)
	pin := runcore.NodePin{Dir: dir, Bin: bin, Source: source}
	if override != "" && source != spawnpath.NodeSourceOverride {
		log.Printf("warning: %s=%q holds no executable node; falling back to the daemon PATH", spawnpath.EnvNodeDir, override)
	}
	if bin == "" {
		log.Printf("node: none found on the daemon PATH (source=%s); sessions spawn unpinned and record node_path ''", source)
		runcore.SetNodePin(pin)
		return pin
	}
	version, err := spawnpath.NodeVersion(bin, spawnpath.NodeVersionTimeout)
	if err != nil {
		log.Printf("warning: node: %s --version: %v", bin, err)
	}
	pin.Version = version
	log.Print(nodePinLogLine(pin, realPath(bin)))
	runcore.SetNodePin(pin)
	return pin
}

// nodePinLogLine is the one startup line naming the pinned node.
func nodePinLogLine(pin runcore.NodePin, real string) string {
	version := pin.Version
	if version == "" {
		version = "(version unknown)"
	}
	target := ""
	if real != "" && real != pin.Bin {
		target = " -> " + real
	}
	return fmt.Sprintf("node: %s%s %s (source=%s; first on every session PATH; login shell differs: see %s in tools/swarmery/README.md)",
		pin.Bin, target, version, pin.Source, spawnpath.EnvNodeDir)
}

func realPath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

// recordSessionRuntime installs the spawn → session_runtime writer. A failed
// write is logged and never fails the spawn.
func recordSessionRuntime(db store.DB) {
	runcore.SetRuntimeRecorder(func(rt runcore.SessionRuntime) {
		if err := store.UpsertSessionRuntime(db, store.SessionRuntime{
			SessionUUID: rt.SessionUUID, NodePath: rt.NodePath, NodeVersion: rt.NodeVersion,
			PathSource: rt.PathSource, PathHead: rt.PathHead,
		}); err != nil {
			log.Printf("warning: session_runtime %s: %v", rt.SessionUUID, err)
		}
	})
}
