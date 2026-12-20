package phaserun

import (
	"strings"
	"testing"
)

// Two lines the CLI prints on every spawn whose settings name a plugin the
// account has not installed. They say nothing about why a run ended.
const pluginWarnings = "Plugin \"lsp-pack@swarmery\" is enabled in /p/.claude/settings.json but isn't installed — run `claude plugin install lsp-pack@swarmery`\n" +
	"Plugin \"graft-pack@swarmery\" is enabled in /p/.claude/settings.json but isn't installed — run `claude plugin install graft-pack@swarmery`\n"

// SC-2: a non-zero run end is stored with its real cause.
func TestRunEndError(t *testing.T) {
	cases := []struct {
		name       string
		res        Run
		daemonStop string
		want       string   // exact, when set
		contains   []string // substrings, when want is empty
		absent     []string
	}{
		{
			name: "exit 143 with plugin warnings is a SIGTERM",
			res:  Run{ExitCode: 143, Stderr: pluginWarnings},
			want: "stopped by signal SIGTERM (exit 143)",
		},
		{
			name:       "daemon shutdown names the daemon",
			res:        Run{ExitCode: 143, Stderr: pluginWarnings},
			daemonStop: "daemon shutdown",
			want:       "stopped by the daemon: daemon shutdown",
		},
		{
			name:     "own error survives, warnings do not",
			res:      Run{ExitCode: 1, Stderr: pluginWarnings + "Error: boom\n"},
			contains: []string{"Error: boom"},
			absent:   []string{"isn't installed"},
		},
		{
			name: "empty stderr falls back to the exit code",
			res:  Run{ExitCode: 2},
			want: "exit 2",
		},
		{
			name: "only warnings falls back to the exit code",
			res:  Run{ExitCode: 3, Stderr: pluginWarnings},
			want: "exit 3",
		},
		{
			name: "a signalled child reports its signal",
			res:  Run{ExitCode: -1, Signal: "SIGKILL"},
			want: "stopped by signal SIGKILL (exit 137)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := tc.res
			got := runEndError(&res, tc.daemonStop)
			if tc.want != "" && got != tc.want {
				t.Errorf("runEndError = %q, want %q", got, tc.want)
			}
			for _, s := range tc.contains {
				if !strings.Contains(got, s) {
					t.Errorf("runEndError = %q, want it to contain %q", got, s)
				}
			}
			for _, s := range tc.absent {
				if strings.Contains(got, s) {
					t.Errorf("runEndError = %q, must not contain %q", got, s)
				}
			}
		})
	}
}

// SC-2: the filter drops only the plugin warning lines, whole.
func TestRunEndErrorFilterCLIWarnings(t *testing.T) {
	got := filterCLIWarnings(pluginWarnings + "real line\nPlugin talk that is not the warning\n")
	want := "real line\nPlugin talk that is not the warning\n"
	if got != want {
		t.Errorf("filterCLIWarnings = %q, want %q", got, want)
	}
	if got := filterCLIWarnings(pluginWarnings); strings.TrimSpace(got) != "" {
		t.Errorf("filterCLIWarnings(warnings only) = %q, want empty", got)
	}
}
