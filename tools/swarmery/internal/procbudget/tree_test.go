package procbudget

import (
	"reflect"
	"testing"
)

func pids(procs []Proc) []int {
	out := make([]int, len(procs))
	for i, p := range procs {
		out[i] = p.PID
	}
	return out
}

func proc(pid, ppid, pgid int, cmd string) Proc {
	return Proc{PID: pid, PPID: ppid, PGID: pgid, RSSKB: 1000, Start: "s", Command: cmd}
}

// A session as the process table shows it: claude 100 with two Bash-tool shells
// (one running turbo → jest → workers, one a dev server), an MCP server, a
// tagged escapee reparented to init, and unrelated processes around it.
func sessionTable() []Proc {
	return []Proc{
		proc(1, 0, 1, "/sbin/launchd"),
		proc(50, 1, 50, "/usr/local/bin/swarmery serve"),
		proc(100, 50, 100, "/Users/x/.local/bin/claude -p --session-id u"),
		proc(200, 100, 200, "/bin/bash -c eval 'pnpm turbo run test' < /dev/null"),
		proc(210, 200, 200, "node /r/node_modules/.bin/turbo run test"),
		proc(220, 210, 220, "/r/node_modules/turbo-darwin-arm64/bin/turbo run test"),
		proc(230, 220, 220, "sh -c jest"),
		proc(240, 230, 220, "node /r/node_modules/.bin/jest"),
		proc(241, 240, 220, "node /r/node_modules/jest-worker/build/workers/processChild.js"),
		proc(242, 240, 220, "/opt/homebrew/bin/node --max-old-space-size=6144 /r/node_modules/jest-worker/build/workers/processChild.js"),
		proc(300, 100, 300, "/bin/bash -c eval 'pnpm dev' < /dev/null"),
		proc(310, 300, 300, "node /r/node_modules/.bin/vite"),
		proc(400, 100, 100, "node /Users/x/mcp/server.js"),
		proc(500, 1, 500, "node /r/node_modules/jest-worker/build/workers/processChild.js"), // escaped, tagged
		proc(510, 500, 500, "node /r/child-of-escapee.js"),
		proc(600, 1, 600, "node /r/node_modules/jest-worker/build/workers/processChild.js"), // someone else's worker
		proc(700, 50, 700, "/Users/x/.local/bin/claude -p --session-id other"),
		proc(710, 700, 710, "/bin/bash -c eval 'go test ./...' < /dev/null"),
	}
}

func TestTree_WalkAndTagged(t *testing.T) {
	table := sessionTable()
	got := pids(Tree(table, 100, []int{500, 100, 9999}))
	want := []int{100, 200, 300, 400, 210, 310, 220, 230, 240, 241, 242, 500, 510}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Tree = %v\nwant   %v", got, want)
	}
	// Nothing by name: 600 looks exactly like a worker and is not ours.
	for _, p := range got {
		if p == 600 || p == 700 || p == 710 || p == 50 || p == 1 {
			t.Errorf("Tree took in pid %d", p)
		}
	}
}

func TestTree_RootGoneLeavesTaggedOnly(t *testing.T) {
	got := pids(Tree(sessionTable(), 12345, []int{500}))
	if !reflect.DeepEqual(got, []int{500, 510}) {
		t.Errorf("Tree with a dead root = %v, want the tagged subtree only", got)
	}
	if got := Tree(sessionTable(), 12345, nil); len(got) != 0 {
		t.Errorf("Tree with a dead root and no tags = %v, want empty", pids(got))
	}
	if got := Tree(sessionTable(), 1, []int{1}); len(got) != 0 {
		t.Errorf("init is never a root: %v", pids(got))
	}
}

func TestCommands_SplitPerClaudeChild(t *testing.T) {
	tree := Tree(sessionTable(), 100, []int{500})
	cmds := Commands(tree, 100)
	type row struct {
		shell   int
		procs   []int
		escaped bool
		runners []string
		workers int
	}
	var got []row
	for _, c := range cmds {
		got = append(got, row{c.Shell.PID, pids(c.Procs), c.Escaped, c.Runners, c.Workers})
	}
	want := []row{
		{200, []int{200, 210, 220, 230, 240, 241, 242}, false, []string{"jest", "jest-worker", "turbo"}, 2},
		{300, []int{300, 310}, false, nil, 0},
		{400, []int{400}, false, nil, 0},
		{500, []int{500, 510}, true, []string{"jest-worker"}, 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Commands =\n%+v\nwant\n%+v", got, want)
	}
	if cmds[0].RSSKB != 7000 {
		t.Errorf("RSS of the turbo command = %d KB, want 7000", cmds[0].RSSKB)
	}
	for _, c := range cmds {
		for _, p := range c.Procs {
			if p.PID == 100 {
				t.Fatal("claude is part of a command")
			}
		}
	}
	if cmds[1].HasRunner() || !cmds[0].HasRunner() {
		t.Error("HasRunner wrong")
	}
}

// A test runner with no pool workers beneath it runs its tests in-band and
// counts as one worker; with workers beneath it, only the workers count.
func TestCommands_InBandRunnersCount(t *testing.T) {
	table := []Proc{
		proc(100, 1, 100, "claude"),
		proc(200, 100, 200, "bash -c turbo"),
		proc(210, 200, 200, "turbo run test --concurrency=3"),
		proc(221, 210, 221, "node /r/node_modules/.bin/jest --runInBand"),
		proc(222, 210, 222, "node /r/node_modules/jest/bin/jest.js -i"),
		proc(223, 210, 223, "node /r/node_modules/.bin/vitest run"),
		proc(230, 210, 230, "node /r/node_modules/.bin/jest"),
		proc(231, 230, 230, "node /r/node_modules/jest-worker/build/workers/processChild.js"),
		proc(240, 210, 240, "go test ./..."),
		proc(241, 240, 240, "/tmp/go-build1/b001/p1.test -test.paniconexit0"),
		proc(242, 240, 240, "/tmp/go-build1/b002/p2.test -test.paniconexit0"),
		proc(250, 210, 250, "tsc --noEmit"),
		proc(260, 210, 260, "node /r/node_modules/.bin/eslint ."),
	}
	cmds := Commands(Tree(table, 100, nil), 100)
	if len(cmds) != 1 {
		t.Fatalf("commands = %d", len(cmds))
	}
	// 221, 222, 223 in-band (3) + 231 (1) + 241, 242 (2); 230, 240, 250, 260 count 0.
	if cmds[0].Workers != 6 {
		t.Errorf("workers = %d, want 6", cmds[0].Workers)
	}
	want := []string{"eslint", "go test", "go-test-binary", "jest", "jest-worker", "tsc", "turbo", "vitest"}
	if !reflect.DeepEqual(cmds[0].Runners, want) {
		t.Errorf("runners = %v, want %v", cmds[0].Runners, want)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		cmd  string
		want Class
	}{
		{"node /r/node_modules/jest-worker/build/workers/processChild.js", Class{Kind: "jest-worker", Worker: true}},
		{"/opt/homebrew/bin/node --require /cap.cjs --max-old-space-size=4096 /r/node_modules/jest-worker/build/workers/processChild.js", Class{Kind: "jest-worker", Worker: true}},
		{"jest-worker 60", Class{Kind: "jest-worker", Worker: true}},
		{"node /r/node_modules/vitest/dist/workers/forks.js", Class{Kind: "vitest-worker", Worker: true}},
		{"node /r/node_modules/tinypool/dist/entry/process.js", Class{Kind: "vitest-worker", Worker: true}},
		{"node /r/node_modules/playwright/lib/common/process.js", Class{Kind: "playwright-worker", Worker: true}},
		{"/var/folders/x/go-build9/b001/store.test -test.paniconexit0 -test.timeout=10m0s", Class{Kind: "go-test-binary", Worker: true}},
		{"node /r/node_modules/.bin/jest --ci", Class{Kind: "jest", Tester: true}},
		{"node /r/node_modules/jest-cli/bin/jest.js", Class{Kind: "jest", Tester: true}},
		{"jest", Class{Kind: "jest", Tester: true}},
		{"node /r/node_modules/vitest/vitest.mjs run", Class{Kind: "vitest", Tester: true}},
		{"node /r/node_modules/.bin/playwright test", Class{Kind: "playwright", Tester: true}},
		{"node /r/node_modules/@playwright/test/cli.js test --workers=2", Class{Kind: "playwright", Tester: true}},
		{"node /r/node_modules/turbo/bin/turbo run test", Class{Kind: "turbo"}},
		{"/r/node_modules/turbo-darwin-arm64/bin/turbo run build", Class{Kind: "turbo"}},
		{"node /r/node_modules/nx/bin/nx.js run-many -t test", Class{Kind: "nx"}},
		{"nx run-many -t test", Class{Kind: "nx"}},
		{"node /r/node_modules/typescript/lib/tsc.js --noEmit", Class{Kind: "tsc"}},
		{"node /r/node_modules/.bin/tsc -b", Class{Kind: "tsc"}},
		{"node /r/node_modules/eslint/bin/eslint.js .", Class{Kind: "eslint"}},
		{"/usr/local/go/bin/go test -count=1 ./...", Class{Kind: "go test"}},

		// not runners
		{"", Class{}},
		{"node", Class{}},
		{"node -e setTimeout(()=>{},1000)", Class{}},
		{"node /r/node_modules/typescript/lib/tsserver.js", Class{}},
		{"node /r/node_modules/.bin/playwright install", Class{}},
		{"go build ./...", Class{}},
		{"go vet ./...", Class{}},
		{"/bin/bash -c eval 'grep processChild node_modules/jest-worker' < /dev/null", Class{}},
		{"/Users/x/.local/bin/claude -p -- run jest-worker/processChild and vitest", Class{}},
		{"node /r/src/my.test.js", Class{}},
		{"node --title nx /r/server.js", Class{}},
		{"node -r /r/hook.js /r/node_modules/.bin/jest", Class{Kind: "jest", Tester: true}},
	}
	for _, c := range cases {
		if got := Classify(c.cmd); got != c.want {
			t.Errorf("Classify(%q) = %+v, want %+v", c.cmd, got, c.want)
		}
	}
}
