package spawnpath

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestResolveNode(t *testing.T) {
	execs := func(bins ...string) func(string) bool {
		set := map[string]bool{}
		for _, b := range bins {
			set[b] = true
		}
		return func(p string) bool { return set[p] }
	}
	const path = "/home/u/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin"
	cases := []struct {
		name                      string
		path, override            string
		isExec                    func(string) bool
		wantDir, wantBin, wantSrc string
	}{
		{
			name: "override wins over an earlier PATH node", path: path, override: "/opt/homebrew/bin",
			isExec:  execs("/home/u/.local/bin/node", "/opt/homebrew/bin/node"),
			wantDir: "/opt/homebrew/bin", wantBin: "/opt/homebrew/bin/node", wantSrc: NodeSourceOverride,
		},
		{
			name: "override is cleaned and trimmed", path: path, override: " /opt/node/bin/ ",
			isExec:  execs("/opt/node/bin/node"),
			wantDir: "/opt/node/bin", wantBin: "/opt/node/bin/node", wantSrc: NodeSourceOverride,
		},
		{
			name: "override without a node falls through to PATH", path: path, override: "/nowhere",
			isExec:  execs("/opt/homebrew/bin/node"),
			wantDir: "/opt/homebrew/bin", wantBin: "/opt/homebrew/bin/node", wantSrc: NodeSourceSpawnpath,
		},
		{
			name: "first node on PATH wins", path: path,
			isExec:  execs("/home/u/.local/bin/node", "/opt/homebrew/bin/node", "/usr/bin/node"),
			wantDir: "/home/u/.local/bin", wantBin: "/home/u/.local/bin/node", wantSrc: NodeSourceSpawnpath,
		},
		{
			name: "PATH order, not alphabet", path: "/z/bin:/a/bin",
			isExec:  execs("/a/bin/node", "/z/bin/node"),
			wantDir: "/z/bin", wantBin: "/z/bin/node", wantSrc: NodeSourceSpawnpath,
		},
		{
			name: "empty and relative entries are skipped", path: ":./bin:bin:/usr/bin",
			isExec:  execs("bin/node", "./bin/node", "node", "/usr/bin/node"),
			wantDir: "/usr/bin", wantBin: "/usr/bin/node", wantSrc: NodeSourceSpawnpath,
		},
		{
			name: "none found", path: path, override: "",
			isExec:  execs(),
			wantDir: "", wantBin: "", wantSrc: NodeSourceSpawnpath,
		},
		{
			name: "empty PATH", path: "",
			isExec:  execs("/usr/bin/node"),
			wantDir: "", wantBin: "", wantSrc: NodeSourceSpawnpath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, bin, src := ResolveNode(tc.path, tc.override, tc.isExec)
			if dir != tc.wantDir || bin != tc.wantBin || src != tc.wantSrc {
				t.Errorf("ResolveNode = (%q, %q, %q), want (%q, %q, %q)", dir, bin, src, tc.wantDir, tc.wantBin, tc.wantSrc)
			}
		})
	}
}

func TestIsExecutable(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, "node")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(d, "plain")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(d, "link")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{exe: true, link: true, plain: false, d: false, filepath.Join(d, "missing"): false} {
		if got := IsExecutable(p); got != want {
			t.Errorf("IsExecutable(%s) = %v, want %v", p, got, want)
		}
	}
}

func TestNodeVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	d := t.TempDir()
	fake := filepath.Join(d, "node")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\necho ' v24.1.0 '\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := NodeVersion(fake, NodeVersionTimeout)
	if err != nil || v != "v24.1.0" {
		t.Fatalf("NodeVersion = %q, %v", v, err)
	}

	slow := filepath.Join(d, "slow")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nexec sleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if v, err := NodeVersion(slow, 100*time.Millisecond); err == nil || v != "" {
		t.Errorf("slow node: %q, %v — want a timeout error", v, err)
	}
	if time.Since(start) > 3*time.Second {
		t.Error("NodeVersion did not honour its timeout")
	}

	if _, err := NodeVersion(filepath.Join(d, "missing"), NodeVersionTimeout); err == nil {
		t.Error("missing binary: want an error")
	}
}
