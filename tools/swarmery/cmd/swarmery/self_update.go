package main

import (
	"os"
	"path/filepath"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/api"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/selfupdate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/version"
)

// attachSelfUpdate offers the update from source only when this process is the
// installed service binary, the one `make install` replaces and restarts. A
// daemon run from a checkout (`make dev`, a test port) is left alone.
func attachSelfUpdate() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	exe, err := os.Executable()
	if err != nil || !sameFile(exe, filepath.Join(home, ".swarmery", "bin", "swarmery")) {
		return
	}
	api.AttachSelfUpdate(selfupdate.New(home, version.String()))
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}
