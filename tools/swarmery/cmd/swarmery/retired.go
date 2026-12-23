package main

import (
	"flag"
	"log"
	"slices"
	"strings"
)

// Functions the daemon no longer has (plan 100). A service definition or a
// routine written for an older version may still name them: that never stops
// the daemon, and one line says what was ignored.

// retiredCommands maps a removed subcommand to what its caller should know.
var retiredCommands = map[string]string{
	"decide":       "the classifier it replayed is gone",
	"evals-import": "eval results are read from promptfoo itself (npx promptfoo view)",
	"triage":       "nothing replaces it; delete the routine that calls it",
}

// retiredServeFlags accepts the removed `serve` flags and ignores them.
func retiredServeFlags(fs *flag.FlagSet) {
	const usage = "removed; accepted and ignored"
	ignored := func(name string) func(string) error {
		return func(string) error {
			log.Printf("swarmery: --%s belongs to a removed function and is ignored; delete it from the service definition", name)
			return nil
		}
	}
	fs.BoolFunc("reply-extract", usage, ignored("reply-extract"))
	fs.Func("reply-extract-daily-cap", usage, ignored("reply-extract-daily-cap"))
}

// retiredEnvPrefixes are the environment names, or the starts of
// them, that nothing reads any more.
var retiredEnvPrefixes = []string{
	"SWARMERY_DECIDE_",
	"SWARMERY_IMPROVE_",
	"SWARMERY_PROBE_BENCH_",
	"SWARMERY_PROBE_JUDGE_",
	"SWARMERY_PROBE_MAX_USD",
	"SWARMERY_PROBE_PROMPTFOO_BIN",
	"SWARMERY_RETROANALYSIS_",
	"SWARMERY_TRIAGE_",
}

// logRetiredEnv names the leftover variables in one line. Only the names: a
// value may be private.
func logRetiredEnv(environ []string) {
	var names []string
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if slices.ContainsFunc(retiredEnvPrefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return
	}
	slices.Sort(names)
	log.Printf("swarmery: %s belong to removed functions and are ignored; delete them from the service definition", strings.Join(names, ", "))
}
