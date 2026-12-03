package cpucap

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScriptIsTheFileOnDisk(t *testing.T) {
	disk, err := os.ReadFile(FileName)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(disk, Script) || len(Script) == 0 {
		t.Fatalf("embedded Script (%d bytes) differs from %s (%d bytes)", len(Script), FileName, len(disk))
	}
}

// TestScriptMatchesHookCopy: the interactive-session hook ships its own copy of
// the preload; the two must never drift in code. Full-line comments may differ —
// each copy says who loads it. Skipped while that copy does not exist in the
// checkout.
func TestScriptMatchesHookCopy(t *testing.T) {
	hookCopy := filepath.Join("..", "..", "..", "..", "..", "plugins", "core", "hooks", "lib", FileName)
	b, err := os.ReadFile(hookCopy)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("%s not in this checkout", hookCopy)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(codeLines(b), codeLines(Script)) {
		t.Fatalf("%s differs from the embedded preload outside its comments", hookCopy)
	}
}

// codeLines drops blank lines and full-line // comments, keeping everything
// that runs.
func codeLines(src []byte) []byte {
	var out [][]byte
	for _, line := range bytes.Split(src, []byte("\n")) {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 || bytes.HasPrefix(trimmed, []byte("//")) {
			continue
		}
		out = append(out, line)
	}
	return bytes.Join(out, []byte("\n"))
}

func TestInstallWritesAtomicallyAndIdempotently(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lib")
	path, err := Install(dir)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if path != filepath.Join(dir, FileName) {
		t.Fatalf("path = %q", path)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, Script) {
		t.Fatalf("installed bytes differ (err %v)", err)
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", fi.Mode().Perm())
	}

	// A stale copy is replaced; no temp file is left behind.
	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(dir); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, Script) {
		t.Fatal("stale copy not replaced")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o644 {
		t.Errorf("reinstalled mode = %v, want 0644", fi.Mode().Perm())
	}
	// An identical copy is a no-op.
	if _, err := Install(dir); err != nil {
		t.Fatalf("idempotent install: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("dir holds %v, want only %s", names, FileName)
	}
}

func TestCapped(t *testing.T) {
	dir := t.TempDir()
	base, err := Install(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := Capped(base, 3)
	if got != filepath.Join(dir, "cpu-cap-3.cjs") {
		t.Fatalf("Capped = %q", got)
	}
	if b, err := os.ReadFile(got); err != nil || !bytes.Equal(b, Script) {
		t.Fatalf("capped copy differs from Script (err %v)", err)
	}
	if fi, _ := os.Stat(got); fi.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", fi.Mode().Perm())
	}
	if again := Capped(base, 3); again != got {
		t.Errorf("second Capped = %q", again)
	}

	// Every fallback is the base path itself, never a missing file.
	missing := filepath.Join(t.TempDir(), FileName)
	for name, c := range map[string]struct {
		base string
		n    int
	}{
		"empty base":       {"", 3},
		"zero cap":         {base, 0},
		"negative cap":     {base, -1},
		"base not on disk": {missing, 3},
		"base is a dir":    {dir, 3},
	} {
		if got := Capped(c.base, c.n); got != c.base {
			t.Errorf("%s: Capped = %q, want the base %q", name, got, c.base)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(missing), "cpu-cap-3.cjs")); err == nil {
		t.Error("a copy was written beside a base that is not installed")
	}
}

func TestInstallErrors(t *testing.T) {
	// A file where the directory should be.
	blocker := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(filepath.Join(blocker, "lib")); err == nil {
		t.Error("Install under a regular file: want an error")
	}

	prev := userHomeDir
	t.Cleanup(func() { userHomeDir = prev })
	userHomeDir = func() (string, error) { return "", errors.New("no home") }
	if _, err := Install(""); err == nil {
		t.Error("Install with no home: want an error")
	}
	if Path() != "" || InstalledPath() != "" {
		t.Error("no home: Path/InstalledPath must be empty")
	}
}

func TestDefaultDirAndInstalledPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	want := filepath.Join(home, ".swarmery", "lib", FileName)
	if Path() != want {
		t.Fatalf("Path = %q, want %q", Path(), want)
	}
	if InstalledPath() != "" {
		t.Fatal("InstalledPath before Install must be empty")
	}
	got, err := Install("")
	if err != nil || got != want {
		t.Fatalf("Install(\"\") = %q, %v", got, err)
	}
	if InstalledPath() != want {
		t.Fatalf("InstalledPath = %q after Install", InstalledPath())
	}
}

// TestScriptCapsNode runs the preload under the real node, when one is on PATH:
// CJS, ESM named imports and child processes all see the capped count, and a
// junk cap changes nothing.
func TestScriptCapsNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	if runtime.NumCPU() < 3 {
		t.Skip("needs ≥ 3 CPUs to observe a cap of 2")
	}
	dir := t.TempDir()
	path, err := Install(dir)
	if err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(dir, "probe.mjs")
	src := `import { cpus, availableParallelism } from 'node:os';
import { execFileSync } from 'node:child_process';
const child = execFileSync(process.execPath, ['-e', 'process.stdout.write(String(require("os").cpus().length))']).toString();
process.stdout.write([cpus().length, availableParallelism(), child].join(' '));
`
	if err := os.WriteFile(probe, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(cap string) string {
		cmd := exec.Command(node, probe)
		cmd.Env = append(os.Environ(), "NODE_OPTIONS=--require="+path, "SWARMERY_CPU_CAP="+cap)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("node: %v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if got := run("2"); got != "2 2 2" {
		t.Errorf("capped at 2: got %q, want \"2 2 2\"", got)
	}
	if got := run("junk"); got == "2 2 2" || strings.HasPrefix(got, "2 ") {
		t.Errorf("junk cap must not cap: got %q", got)
	}

	// The cap in the file name alone, with a child that gets NODE_OPTIONS and
	// nothing else (turbo's strict env mode), and a second, higher entry that
	// must not raise it.
	capped := Capped(path, 2)
	higher := Capped(path, 5)
	strict := filepath.Join(dir, "strict.cjs")
	src = `const { execFileSync } = require('node:child_process');
const os = require('node:os');
const child = execFileSync(process.execPath, ['-e', 'process.stdout.write(String(require("os").availableParallelism()))'],
  { env: { NODE_OPTIONS: process.env.NODE_OPTIONS } }).toString();
process.stdout.write([os.cpus().length, os.availableParallelism(), child].join(' '));
`
	if err := os.WriteFile(strict, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, opts := range []string{
		"--require=" + capped,
		"--require=" + higher + " --require=" + capped,
		"--require=" + capped + " --require=" + higher,
	} {
		cmd := exec.Command(node, strict)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "NODE_OPTIONS=" + opts}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("node: %v: %s", err, out)
		}
		if got := strings.TrimSpace(string(out)); got != "2 2 2" {
			t.Errorf("NODE_OPTIONS=%q: got %q, want \"2 2 2\"", opts, got)
		}
	}
}
