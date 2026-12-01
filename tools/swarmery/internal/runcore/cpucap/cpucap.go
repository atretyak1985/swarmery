// Package cpucap ships the Node preload that caps the CPU count a test runner
// sees, and installs it where the daemon's spawned sessions can --require it.
//
// The preload is embedded so the daemon binary is the single artefact: Install
// writes the embedded bytes to ~/.swarmery/lib/cpu-cap.cjs at startup, and
// runcore points NODE_OPTIONS at that path only while the file exists — a
// --require of a missing file would make every node process in the session fail
// to start.
package cpucap

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileName is the installed preload's base name.
const FileName = "cpu-cap.cjs"

// Script is the preload's source, byte-identical to cpu-cap.cjs in this
// directory.
//
//go:embed cpu-cap.cjs
var Script []byte

// userHomeDir is a seam so a test can simulate a box with no home directory.
var userHomeDir = os.UserHomeDir

// Dir is where the preload is installed: ~/.swarmery/lib. "" without a home
// directory.
func Dir() string {
	home, err := userHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".swarmery", "lib")
}

// Path is the installed preload's path, or "" when Dir is unknown.
func Path() string {
	d := Dir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, FileName)
}

// InstalledPath returns Path only when a regular file is there, so a spawn never
// points NODE_OPTIONS at nothing.
func InstalledPath() string {
	p := Path()
	if p == "" {
		return ""
	}
	if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	return p
}

// Install writes the embedded preload into dir (Dir() when dir is ""), 0644,
// atomically: a session starting mid-install sees either the old complete file
// or the new one, never a truncated script. An identical file is left alone.
func Install(dir string) (string, error) {
	if dir == "" {
		dir = Dir()
	}
	if dir == "" {
		return "", errors.New("cpucap: no install directory (no home directory)")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("cpucap: %w", err)
	}
	path := filepath.Join(dir, FileName)
	if cur, err := os.ReadFile(path); err == nil && bytes.Equal(cur, Script) {
		if err := os.Chmod(path, 0o644); err != nil {
			return "", fmt.Errorf("cpucap: %w", err)
		}
		return path, nil
	}
	tmp, err := os.CreateTemp(dir, "."+FileName+".*")
	if err != nil {
		return "", fmt.Errorf("cpucap: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // a no-op once the rename has happened
	if _, err := tmp.Write(Script); err != nil {
		tmp.Close()
		return "", fmt.Errorf("cpucap: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("cpucap: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return "", fmt.Errorf("cpucap: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", fmt.Errorf("cpucap: %w", err)
	}
	return path, nil
}
