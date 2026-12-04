// Package cpucap ships the Node preload that caps the CPU count a test runner
// sees, and installs it where the daemon's spawned sessions can --require it.
//
// The preload is embedded so the daemon binary is the single artefact: Install
// writes the embedded bytes to ~/.swarmery/lib/cpu-cap.cjs at startup, Capped
// writes the same bytes as cpu-cap-<n>.cjs beside it at spawn time (the cap
// rides in the name, past turbo's env filter), and runcore points NODE_OPTIONS
// at that path only while the file exists — a --require of a missing file would
// make every node process in the session fail to start.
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

// CappedName is the preload's name when it carries cap n: cpu-cap-<n>.cjs.
func CappedName(n int) string { return fmt.Sprintf("cpu-cap-%d.cjs", n) }

// Capped returns the preload that carries cap n in its own file name — the
// embedded bytes written as CappedName(n) beside base, an installed preload —
// so the cap reaches node through NODE_OPTIONS alone. turbo's strict env mode
// (and nx's) pass NODE_OPTIONS on but strip SWARMERY_CPU_CAP, which left every
// jest pool under `turbo run test` uncapped.
//
// It falls back to base (the env-only preload) when base is not an installed
// regular file, n is not positive, or the write fails: a --require of a missing
// file would make every node process in the session fail to start.
func Capped(base string, n int) string {
	if base == "" || n <= 0 {
		return base
	}
	if fi, err := os.Stat(base); err != nil || !fi.Mode().IsRegular() {
		return base
	}
	p, err := writeScript(filepath.Dir(base), CappedName(n))
	if err != nil {
		return base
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
	return writeScript(dir, FileName)
}

// writeScript writes Script to dir/name, 0644, atomically; an identical file is
// left alone.
func writeScript(dir, name string) (string, error) {
	path := filepath.Join(dir, name)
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
