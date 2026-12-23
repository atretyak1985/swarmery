package main

import (
	"flag"
	"log"
)

// Functions the daemon no longer has (plan 100). A service definition or a
// routine written for an older version may still name them: that never stops
// the daemon, and one line says what was ignored.

// retiredCommands maps a removed subcommand to what its caller should know.
var retiredCommands = map[string]string{
	"evals-import": "eval results are read from promptfoo itself (npx promptfoo view)",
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
