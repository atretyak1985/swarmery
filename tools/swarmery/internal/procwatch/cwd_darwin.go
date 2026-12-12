//go:build darwin

package procwatch

import (
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/spawncount"
)

// cwdsOf resolves the working directories of pids with ONE lsof for all of
// them (darwin has no CGO-free cwd read: proc_pidinfo is libproc). A pid lsof
// cannot answer for (gone, another user's) is simply absent.
func cwdsOf(pids []int) map[int]string {
	out := map[int]string{}
	if len(pids) == 0 {
		return out
	}
	list := make([]string, len(pids))
	for i, p := range pids {
		list[i] = strconv.Itoa(p)
	}
	// lsof exits non-zero when any one pid has no match but still prints the
	// rest, so the output is parsed whatever the exit status.
	raw, _ := spawncount.Command("procwatch.lsof-cwd", "lsof", "-a", "-p", strings.Join(list, ","), "-d", "cwd", "-F", "pn").Output()
	return parseLsofCwds(string(raw))
}

// parseLsofCwds reads `lsof -F pn` output: a "p<pid>" line opens a process, the
// "n<path>" line after it is that process's cwd.
func parseLsofCwds(raw string) map[int]string {
	out := map[int]string{}
	pid := 0
	for _, line := range strings.Split(raw, "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			n, err := strconv.Atoi(line[1:])
			if err != nil {
				pid = 0
				continue
			}
			pid = n
		case 'n':
			if pid > 0 {
				if _, seen := out[pid]; !seen {
					out[pid] = line[1:]
				}
			}
		}
	}
	return out
}
