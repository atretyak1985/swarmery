//go:build darwin || linux

package procinfo

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Terminal device numbers are mapped to names by scanning /dev, the pure-Go
// stand-in for libc's devname(3). Names are cached; an unknown device triggers
// one rescan (a terminal opened since the last one), and a device still unknown
// after it is remembered as such for unknownTTL, so a process on an odd device
// cannot turn every lookup into a directory scan.
const unknownTTL = 30 * time.Second

var ttys = struct {
	sync.Mutex
	names   map[uint64]string
	unknown map[uint64]time.Time
}{names: map[uint64]string{}, unknown: map[uint64]time.Time{}}

func ttyName(dev uint64) string {
	ttys.Lock()
	defer ttys.Unlock()
	if n, ok := ttys.names[dev]; ok {
		return n
	}
	if at, ok := ttys.unknown[dev]; ok && time.Since(at) < unknownTTL {
		return ""
	}
	ttys.names = scanTTYs()
	if n, ok := ttys.names[dev]; ok {
		delete(ttys.unknown, dev)
		return n
	}
	ttys.unknown[dev] = time.Now()
	return ""
}

// scanTTYs maps every terminal device under ttyDirs to its name relative to
// /dev.
func scanTTYs() map[uint64]string {
	out := map[uint64]string{}
	for _, dir := range ttyDirs {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range ents {
			name := de.Name()
			if dir == "/dev" && !strings.HasPrefix(name, "tty") && name != "console" {
				continue
			}
			path := filepath.Join(dir, name)
			fi, err := os.Stat(path)
			if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
				continue
			}
			dev, ok := rdev(fi)
			if !ok {
				continue
			}
			rel := strings.TrimPrefix(path, "/dev/")
			// The first name wins, except that /dev/tty (the "my own terminal"
			// alias) never names a real one.
			if _, seen := out[dev]; !seen && rel != "tty" {
				out[dev] = rel
			}
		}
	}
	return out
}
