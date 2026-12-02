package procbudget

import (
	"path"
	"sort"
	"strings"
)

// Tree returns a session's processes from one snapshot: rootPID (the session's
// claude) and its descendants by ppid walk, plus every tagged pid — a process
// carrying the session's env tag that escaped the tree — with its own
// descendants. Nothing else: membership is proven by ancestry or by the tag,
// never by name or path. A rootPID or tagged pid absent from procs contributes
// nothing. Order is breadth-first from the root, then from each tagged pid in
// ascending order, so a parent always precedes its children.
func Tree(procs []Proc, rootPID int, tagged []int) []Proc {
	byPID := make(map[int]Proc, len(procs))
	children := map[int][]int{}
	for _, p := range procs {
		byPID[p.PID] = p
		if p.PPID != p.PID {
			children[p.PPID] = append(children[p.PPID], p.PID)
		}
	}
	for _, c := range children {
		sort.Ints(c)
	}
	seen := map[int]bool{}
	var out []Proc
	walk := func(start int) {
		if start <= 1 || seen[start] {
			return
		}
		p, ok := byPID[start]
		if !ok {
			return
		}
		seen[start] = true
		out = append(out, p)
		for i := len(out) - 1; i < len(out); i++ {
			for _, c := range children[out[i].PID] {
				if seen[c] || c <= 1 {
					continue
				}
				seen[c] = true
				out = append(out, byPID[c])
			}
		}
	}
	walk(rootPID)
	sorted := append([]int(nil), tagged...)
	sort.Ints(sorted)
	for _, t := range sorted {
		walk(t)
	}
	return out
}

// Command is one unit the watchdog can stop: a direct child of the session's
// claude (a Bash-tool shell, an MCP server, a hook) with all its descendants,
// or — Escaped — a tagged process whose parent is outside the tree (it left the
// claude tree, typically reparented to init) with its descendants.
type Command struct {
	// Shell is the subtree's root.
	Shell Proc
	// Procs is Shell and its descendants, breadth-first (Shell first): a parent
	// always precedes its children, so walking it backwards is leaf-first.
	Procs   []Proc
	Escaped bool
	// Runners lists the distinct runner kinds in the subtree, sorted. Empty
	// means the command runs no test or build runner (a dev server, an MCP
	// server): the watchdog may log its breach but never acts on it.
	Runners []string
	// Workers counts the subtree's test workers: pool workers (jest-worker,
	// vitest and playwright workers, go *.test binaries) plus each test runner
	// that runs its tests in-band (no worker beneath it).
	Workers int
	RSSKB   int64
}

// HasRunner reports whether the command runs a detected test or build runner.
func (c Command) HasRunner() bool { return len(c.Runners) > 0 }

// Commands splits a session tree (Tree's output) into the commands the
// watchdog can act on, ordered by Shell pid. claudePID itself belongs to no
// command and is never part of one.
func Commands(tree []Proc, claudePID int) []Command {
	inTree := make(map[int]Proc, len(tree))
	children := map[int][]int{}
	for _, p := range tree {
		inTree[p.PID] = p
	}
	for _, p := range tree {
		if _, ok := inTree[p.PPID]; ok && p.PPID != p.PID {
			children[p.PPID] = append(children[p.PPID], p.PID)
		}
	}
	for _, c := range children {
		sort.Ints(c)
	}

	var roots []Command
	for _, p := range tree {
		switch {
		case p.PID == claudePID:
			continue
		case p.PPID == claudePID:
			roots = append(roots, Command{Shell: p})
		default:
			if _, ok := inTree[p.PPID]; !ok {
				roots = append(roots, Command{Shell: p, Escaped: true})
			}
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].Shell.PID < roots[j].Shell.PID })

	for i := range roots {
		c := &roots[i]
		c.Procs = []Proc{c.Shell}
		for k := 0; k < len(c.Procs); k++ {
			for _, ch := range children[c.Procs[k].PID] {
				if ch == claudePID {
					continue
				}
				c.Procs = append(c.Procs, inTree[ch])
			}
		}
		summarise(c, children)
	}
	return roots
}

// summarise fills Runners, Workers and RSSKB from the command's processes.
func summarise(c *Command, children map[int][]int) {
	classes := make(map[int]Class, len(c.Procs))
	kinds := map[string]bool{}
	for _, p := range c.Procs {
		cl := Classify(p.Command)
		classes[p.PID] = cl
		if cl.Kind != "" {
			kinds[cl.Kind] = true
		}
		c.RSSKB += p.RSSKB
	}
	// hasWorker[pid]: a pool worker somewhere beneath pid. Procs is breadth-
	// first, so walking it backwards visits every child before its parent.
	hasWorker := map[int]bool{}
	for i := len(c.Procs) - 1; i >= 0; i-- {
		p := c.Procs[i]
		for _, ch := range children[p.PID] {
			if classes[ch].Worker || hasWorker[ch] {
				hasWorker[p.PID] = true
				break
			}
		}
	}
	for _, p := range c.Procs {
		cl := classes[p.PID]
		switch {
		case cl.Worker:
			c.Workers++
		case cl.Tester && !hasWorker[p.PID]:
			c.Workers++ // runs its tests in its own process
		}
	}
	for k := range kinds {
		c.Runners = append(c.Runners, k)
	}
	sort.Strings(c.Runners)
}

// Class is what the runner table says about one process.
type Class struct {
	// Kind is the runner kind ("jest", "jest-worker", "vitest", "go test", …);
	// "" for a process that is no runner at all.
	Kind string
	// Worker marks a pool worker: it always counts toward the worker budget.
	Worker bool
	// Tester marks a test runner's main process: it counts as one worker when
	// it has no pool worker beneath it (jest --runInBand and friends).
	Tester bool
}

// runnerRule is one row of the runner table. match sees the invocation already
// split: prog is the basename of the program actually running (argv[0], or the
// script a node/bun launcher runs), script the full script path ("" when the
// process is no script launcher), args the words after it.
type runnerRule struct {
	class Class
	match func(prog, script string, args []string) bool
}

// runners is the runner table, checked in order: worker rules first, so a
// worker script under a runner's package is never read as the runner itself.
var runners = []runnerRule{
	{Class{Kind: "jest-worker", Worker: true}, func(prog, script string, _ []string) bool {
		return prog == "jest-worker" || (strings.Contains(script, "jest-worker") && strings.Contains(script, "processChild"))
	}},
	{Class{Kind: "vitest-worker", Worker: true}, func(_, script string, _ []string) bool {
		return strings.Contains(script, "vitest/dist/worker") || strings.Contains(script, "tinypool/dist/entry/process") ||
			strings.Contains(script, "tinypool/dist/esm/entry/process")
	}},
	{Class{Kind: "playwright-worker", Worker: true}, func(_, script string, _ []string) bool {
		return strings.Contains(script, "playwright") &&
			(strings.HasSuffix(script, "/process.js") || strings.Contains(script, "workerMain") || strings.Contains(script, "workerProcessEntry"))
	}},
	{Class{Kind: "go-test-binary", Worker: true}, func(prog, script string, _ []string) bool {
		return script == "" && strings.HasSuffix(prog, ".test") && prog != ".test"
	}},
	{Class{Kind: "jest", Tester: true}, func(prog, _ string, _ []string) bool {
		return prog == "jest" || prog == "jest.js"
	}},
	{Class{Kind: "vitest", Tester: true}, func(prog, _ string, _ []string) bool {
		return prog == "vitest" || prog == "vitest.mjs" || prog == "vitest.js"
	}},
	{Class{Kind: "playwright", Tester: true}, func(prog, script string, args []string) bool {
		isPW := prog == "playwright" || (prog == "cli.js" && strings.Contains(script, "playwright"))
		return isPW && firstArg(args) == "test"
	}},
	{Class{Kind: "turbo"}, func(prog, _ string, _ []string) bool { return prog == "turbo" }},
	{Class{Kind: "nx"}, func(prog, script string, _ []string) bool {
		return prog == "nx" || (prog == "nx.js" && strings.Contains(script, "/nx/"))
	}},
	{Class{Kind: "tsc"}, func(prog, script string, _ []string) bool {
		return prog == "tsc" || (prog == "tsc.js" && strings.Contains(script, "typescript/"))
	}},
	{Class{Kind: "eslint"}, func(prog, _ string, _ []string) bool { return prog == "eslint" || prog == "eslint.js" }},
	{Class{Kind: "go test"}, func(prog, script string, args []string) bool {
		return script == "" && prog == "go" && firstArg(args) == "test"
	}},
}

// launchers run a script named by their first non-flag argument.
var launchers = map[string]bool{"node": true, "nodejs": true, "bun": true}

// launcherValueFlags take the next word as their value.
var launcherValueFlags = map[string]bool{
	"-r": true, "--require": true, "--import": true, "--loader": true, "--experimental-loader": true,
	"-C": true, "--conditions": true, "--title": true, "--inspect-port": true, "--env-file": true,
}

// Classify reads one process's command line against the runner table.
func Classify(command string) Class {
	words := strings.Fields(command)
	if len(words) == 0 {
		return Class{}
	}
	prog := path.Base(words[0])
	script := ""
	args := words[1:]
	if launchers[prog] {
		script, args = launcherScript(words[1:])
		if script == "" {
			return Class{} // node -e, a REPL: no script to classify
		}
		prog = path.Base(script)
	}
	for _, r := range runners {
		if r.match(prog, script, args) {
			return r.class
		}
	}
	return Class{}
}

// launcherScript finds the script a launcher runs and the words after it.
func launcherScript(words []string) (string, []string) {
	for i := 0; i < len(words); i++ {
		w := words[i]
		switch {
		case w == "-e" || w == "--eval" || w == "-p" || w == "--print":
			return "", nil
		case launcherValueFlags[w]:
			i++
		case strings.HasPrefix(w, "-"):
		default:
			return w, words[i+1:]
		}
	}
	return "", nil
}

func firstArg(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}
