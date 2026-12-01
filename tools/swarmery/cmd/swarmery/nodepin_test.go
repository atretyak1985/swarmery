package main

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawnpath"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(prevOut); log.SetFlags(prevFlags) })
	return &buf
}

func fakeNode(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "node"), []byte("#!/bin/sh\necho "+version+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestPinSessionNode_LogLine: the startup line names the node binary, its
// version and the source, and the pin reaches runcore.
func TestPinSessionNode_LogLine(t *testing.T) {
	prev := runcore.CurrentNodePin()
	t.Cleanup(func() { runcore.SetNodePin(prev) })
	onPath, override := fakeNode(t, "v22.1.0"), fakeNode(t, "v24.2.0")

	t.Run("spawnpath", func(t *testing.T) {
		buf := captureLog(t)
		t.Setenv("PATH", onPath+":/usr/bin:/bin")
		t.Setenv(spawnpath.EnvNodeDir, "")
		pin := pinSessionNode()
		want := "node: " + filepath.Join(onPath, "node")
		line := buf.String()
		if !strings.HasPrefix(line, want) || !strings.Contains(line, "v22.1.0") || !strings.Contains(line, "source=spawnpath") {
			t.Errorf("log = %q", line)
		}
		if pin.Dir != onPath || pin.Version != "v22.1.0" || runcore.CurrentNodePin() != pin {
			t.Errorf("pin = %+v, runcore has %+v", pin, runcore.CurrentNodePin())
		}
	})

	t.Run("override", func(t *testing.T) {
		buf := captureLog(t)
		t.Setenv("PATH", onPath+":/usr/bin:/bin")
		t.Setenv(spawnpath.EnvNodeDir, override)
		pin := pinSessionNode()
		line := buf.String()
		if !strings.Contains(line, filepath.Join(override, "node")) || !strings.Contains(line, "v24.2.0") || !strings.Contains(line, "source=override") {
			t.Errorf("log = %q", line)
		}
		if pin.Source != spawnpath.NodeSourceOverride || pin.Dir != override {
			t.Errorf("pin = %+v", pin)
		}
	})

	t.Run("bad override warns and falls back", func(t *testing.T) {
		buf := captureLog(t)
		t.Setenv("PATH", onPath)
		t.Setenv(spawnpath.EnvNodeDir, t.TempDir())
		pin := pinSessionNode()
		if !strings.Contains(buf.String(), "warning: "+spawnpath.EnvNodeDir) || pin.Source != spawnpath.NodeSourceSpawnpath {
			t.Errorf("log = %q pin = %+v", buf.String(), pin)
		}
	})

	t.Run("none", func(t *testing.T) {
		buf := captureLog(t)
		t.Setenv("PATH", t.TempDir())
		t.Setenv(spawnpath.EnvNodeDir, "")
		pin := pinSessionNode()
		if !strings.Contains(buf.String(), "node: none found") || pin.Dir != "" || pin.Bin != "" {
			t.Errorf("log = %q pin = %+v", buf.String(), pin)
		}
	})
}

func TestNodePinLogLine(t *testing.T) {
	pin := runcore.NodePin{Bin: "/u/.local/bin/node", Version: "v22.23.0", Source: "spawnpath"}
	got := nodePinLogLine(pin, "/u/.hermes/node/bin/node")
	if !strings.HasPrefix(got, "node: /u/.local/bin/node -> /u/.hermes/node/bin/node v22.23.0 (source=spawnpath;") {
		t.Errorf("line = %q", got)
	}
	pin.Version = ""
	if got := nodePinLogLine(pin, pin.Bin); !strings.HasPrefix(got, "node: /u/.local/bin/node (version unknown) (source=spawnpath;") {
		t.Errorf("line = %q", got)
	}
}
