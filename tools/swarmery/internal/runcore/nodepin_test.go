package runcore

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeacct"
)

func TestWithNodeDir(t *testing.T) {
	cases := []struct {
		name string
		env  []string
		dir  string
		want []string
	}{
		{"empty dir is identity", []string{"PATH=/a:/b"}, "", []string{"PATH=/a:/b"}},
		{"prepended", []string{"HOME=/h", "PATH=/a:/b", "X=1"}, "/n", []string{"HOME=/h", "PATH=/n:/a:/b", "X=1"}},
		{"moved to the head, once", []string{"PATH=/a:/n:/b:/n/"}, "/n", []string{"PATH=/n:/a:/b"}},
		{"already first and unique", []string{"PATH=/n:/a"}, "/n/", []string{"PATH=/n:/a"}},
		{"first but duplicated later", []string{"PATH=/n:/a:/n"}, "/n", []string{"PATH=/n:/a"}},
		{"no PATH appends one", []string{"HOME=/h"}, "/n", []string{"HOME=/h", "PATH=/n"}},
		{"empty PATH", []string{"PATH="}, "/n", []string{"PATH=/n"}},
		{"last PATH wins", []string{"PATH=/x", "PATH=/a"}, "/n", []string{"PATH=/x", "PATH=/n:/a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := append([]string(nil), tc.env...)
			got := withNodeDir(in, tc.dir)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("withNodeDir = %v, want %v", got, tc.want)
			}
			if !reflect.DeepEqual(in, tc.env) {
				t.Errorf("caller's slice was written to: %v", in)
			}
		})
	}
}

func TestPathHead(t *testing.T) {
	if got := pathHead([]string{"PATH=/a:/b:/c:/d:/e:/f"}, 4); got != "/a:/b:/c:/d" {
		t.Errorf("pathHead = %q", got)
	}
	if got := pathHead([]string{"PATH=/a"}, 4); got != "/a" {
		t.Errorf("pathHead short = %q", got)
	}
	if got := pathHead([]string{"HOME=/h"}, 4); got != "" {
		t.Errorf("pathHead no PATH = %q", got)
	}
}

// TestSpawnEnv_NodeDirIsFirstOnce: the pin is applied after every other step,
// so it is the first PATH entry and appears exactly once, and it is the only
// thing the pin changes.
func TestSpawnEnv_NodeDirIsFirstOnce(t *testing.T) {
	t.Setenv(ScrubVCSTokensEnv, "")
	b := ResolveSessionBudget(func(string) string { return "" }, 16, 4, 48*1024)
	base := []string{"HOME=/h", "PATH=/usr/bin:/pin/bin:/bin", "LANG=C"}
	without := spawnEnv(base, claudeacct.Resolution{}, b, "/lib/cpu-cap.cjs", "")
	with := spawnEnv(base, claudeacct.Resolution{}, b, "/lib/cpu-cap.cjs", "/pin/bin")
	if got := lookupEnv(with, "PATH"); got != "/pin/bin:/usr/bin:/bin" {
		t.Fatalf("PATH = %q", got)
	}
	wm, om := envMap(with), envMap(without)
	delete(wm, "PATH")
	delete(om, "PATH")
	if !reflect.DeepEqual(wm, om) {
		t.Errorf("the pin changed more than PATH:\n %v\n %v", wm, om)
	}
}

// TestStart_PinsNodeDirFirstOnSessionPath is the spawn-level proof: with a pin
// installed, the child sees the pinned dir as its first PATH entry exactly once,
// `node` resolves to the pinned binary, and the recorder gets the runtime row.
func TestStart_PinsNodeDirFirstOnSessionPath(t *testing.T) {
	pinDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(pinDir, "node"), []byte("#!/bin/sh\necho v99.0.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The pinned dir is ALSO further down the daemon's PATH: it must move, not
	// be duplicated.
	t.Setenv("PATH", "/usr/bin:/bin:"+pinDir)
	prevPin, prevRec := CurrentNodePin(), runtimeRecorder()
	t.Cleanup(func() { SetNodePin(prevPin); SetRuntimeRecorder(prevRec) })
	pin := NodePin{Dir: pinDir, Bin: filepath.Join(pinDir, "node"), Version: "v99.0.0", Source: "override"}
	SetNodePin(pin)
	var got []SessionRuntime
	SetRuntimeRecorder(func(rt SessionRuntime) { got = append(got, rt) })

	res, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: "u-node", Cwd: t.TempDir(),
		Bin:           fakeBin(t, `printf '%s\n' "$PATH"; command -v node; node`+"\n"),
		Timeout:       30 * time.Second,
		CaptureStdout: true,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(res.Output), "\n")
	if len(lines) != 3 {
		t.Fatalf("child output = %q", res.Output)
	}
	entries := strings.Split(lines[0], string(os.PathListSeparator))
	if entries[0] != pinDir {
		t.Errorf("PATH head = %q, want %q (PATH=%s)", entries[0], pinDir, lines[0])
	}
	n := 0
	for _, e := range entries {
		if e == pinDir {
			n++
		}
	}
	if n != 1 {
		t.Errorf("pinned dir appears %d times on PATH=%s, want 1", n, lines[0])
	}
	if lines[1] != filepath.Join(pinDir, "node") || lines[2] != "v99.0.0" {
		t.Errorf("node resolved to %q (%q), want the pinned one", lines[1], lines[2])
	}

	want := SessionRuntime{
		SessionUUID: "u-node", NodePath: pin.Bin, NodeVersion: "v99.0.0", PathSource: "override",
		PathHead: pinDir + ":/usr/bin:/bin",
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("recorded %+v, want [%+v]", got, want)
	}
}

// TestStart_NoNodeRecordsEmptyPath: no pin (node missing at boot) leaves PATH
// as the daemon's and still records the run, with an empty node_path.
func TestStart_NoNodeRecordsEmptyPath(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/bin")
	prevPin, prevRec := CurrentNodePin(), runtimeRecorder()
	t.Cleanup(func() { SetNodePin(prevPin); SetRuntimeRecorder(prevRec) })
	SetNodePin(NodePin{Source: "spawnpath"})
	var got []SessionRuntime
	SetRuntimeRecorder(func(rt SessionRuntime) { got = append(got, rt) })

	res, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: "u-nonode", Cwd: t.TempDir(),
		Bin: fakeBin(t, `printf '%s\n' "$PATH"`+"\n"), Timeout: 30 * time.Second, CaptureStdout: true,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if strings.TrimSpace(res.Output) != "/usr/bin:/bin" {
		t.Errorf("PATH = %q, want the daemon's untouched", res.Output)
	}
	want := SessionRuntime{SessionUUID: "u-nonode", PathSource: "spawnpath", PathHead: "/usr/bin:/bin"}
	if len(got) != 1 || got[0] != want {
		t.Errorf("recorded %+v, want [%+v]", got, want)
	}
}

// TestStart_UnstartedRunRecordsNothing: a process that never started has no
// runtime to record.
func TestStart_UnstartedRunRecordsNothing(t *testing.T) {
	prevRec := runtimeRecorder()
	t.Cleanup(func() { SetRuntimeRecorder(prevRec) })
	called := false
	SetRuntimeRecorder(func(SessionRuntime) { called = true })
	_, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: "u-x", Cwd: t.TempDir(),
		Bin: func() (string, error) { return filepath.Join(t.TempDir(), "missing"), nil },
	})
	if err == nil {
		t.Fatal("want a start error")
	}
	if called {
		t.Error("recorder called for a run that never started")
	}
}
