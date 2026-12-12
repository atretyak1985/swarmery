//go:build linux

package procreap

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// listProcsOS walks /proc. A pid that vanishes between the directory read and
// its stat read is simply skipped.
func listProcsOS() (map[int]entry, error) {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("procreap: read /proc: %w", err)
	}
	out := make(map[int]entry, len(ents))
	for _, de := range ents {
		pid, convErr := strconv.Atoi(de.Name())
		if convErr != nil || pid <= 0 {
			continue
		}
		raw, readErr := os.ReadFile("/proc/" + de.Name() + "/stat")
		if readErr != nil {
			continue
		}
		e, ok := parseStat(pid, string(raw))
		if ok {
			out[pid] = e
		}
	}
	return out, nil
}

// parseStat reads state, ppid and starttime from /proc/<pid>/stat. comm (field
// 2) is parenthesised and may itself contain spaces and parentheses, so fields
// are counted from the LAST ')'.
func parseStat(pid int, s string) (entry, bool) {
	l, r := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if l < 0 || r < l {
		return entry{}, false
	}
	f := strings.Fields(s[r+1:])
	// f[0]=state(3) f[1]=ppid(4) … f[19]=starttime(22)
	if len(f) < 20 {
		return entry{}, false
	}
	ppid, err := strconv.Atoi(f[1])
	if err != nil {
		return entry{}, false
	}
	return entry{
		Proc:   Proc{PID: pid, PPID: ppid, Start: f[19]},
		zombie: f[0] == "Z" || f[0] == "X",
		comm:   s[l+1 : r],
	}, true
}

// envOfOS reads /proc/<pid>/environ (NUL-separated). It is readable only for the
// caller's own processes; anything else fails and is never reaped.
func envOfOS(pid int) ([]string, error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("procreap: empty environ")
	}
	var env []string
	for _, kv := range bytes.Split(raw, []byte{0}) {
		if len(kv) > 0 {
			env = append(env, string(kv))
		}
	}
	return env, nil
}
