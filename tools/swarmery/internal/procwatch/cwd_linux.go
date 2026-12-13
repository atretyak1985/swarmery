//go:build linux

package procwatch

import (
	"os"
	"strconv"
)

// cwdsOf reads each pid's working directory from /proc/<pid>/cwd — no child
// process. A pid that is gone or another user's is simply absent.
func cwdsOf(pids []int) map[int]string {
	out := map[int]string{}
	for _, p := range pids {
		if cwd, err := os.Readlink("/proc/" + strconv.Itoa(p) + "/cwd"); err == nil {
			out[p] = cwd
		}
	}
	return out
}
