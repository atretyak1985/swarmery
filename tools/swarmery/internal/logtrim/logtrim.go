// Package logtrim keeps the daemon's own service logs from growing without end.
//
// launchd and systemd open swarmery.out.log and swarmery.err.log once and hand
// the daemon the descriptors, so renaming a log away would leave the daemon
// writing to the renamed file. Trim copies the newest part aside and empties the
// file in place instead.
package logtrim

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// MaxBytes is the size above which a log is trimmed.
	MaxBytes = 100 << 20
	// KeepBytes is how much of its newest text survives, in <log>.1.
	KeepBytes = 20 << 20

	every = time.Hour
)

// Run trims the service logs in dir now and every hour until ctx ends. Only a
// log this process itself writes to is touched, so a daemon started from a
// terminal leaves the installed service's logs alone.
func Run(ctx context.Context, dir string) {
	pass := func() {
		for name, f := range map[string]*os.File{"swarmery.out.log": os.Stdout, "swarmery.err.log": os.Stderr} {
			before, err := Trim(f, filepath.Join(dir, name), MaxBytes, KeepBytes)
			if err != nil {
				log.Printf("warning: log trim: %v", err)
			} else if before > 0 {
				log.Printf("log trim: %s was %d MB, its newest %d MB are in %s.1", name, before>>20, KeepBytes>>20, name)
			}
		}
	}
	pass()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pass()
		}
	}
}

// Trim empties the log at path once it exceeds max bytes, after saving its last
// keep bytes, cut to whole lines, as path+".1". It returns the size it found, or
// 0 when nothing was done: the log is small, missing, or not the file that out
// writes to.
func Trim(out *os.File, path string, max, keep int64) (int64, error) {
	st, err := os.Stat(path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	own, err := out.Stat()
	if err != nil || !os.SameFile(st, own) || st.Size() <= max {
		return 0, nil
	}

	// Without O_APPEND the next write would land at the old offset and leave a
	// hole as large as the log that was just emptied.
	flags, err := unix.FcntlInt(out.Fd(), unix.F_GETFL, 0)
	if err != nil {
		return 0, fmt.Errorf("%s: read flags: %w", path, err)
	}
	if flags&unix.O_APPEND == 0 {
		if _, err := unix.FcntlInt(out.Fd(), unix.F_SETFL, flags|unix.O_APPEND); err != nil {
			return 0, fmt.Errorf("%s: set append: %w", path, err)
		}
	}

	if err := saveTail(path, st.Size(), keep); err != nil {
		return 0, err
	}
	if err := os.Truncate(path, 0); err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// saveTail writes the last keep bytes of path to path+".1", replacing it whole.
func saveTail(path string, size, keep int64) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	buf := make([]byte, min(keep, size))
	n, err := src.ReadAt(buf, size-int64(len(buf)))
	if err != nil && err != io.EOF {
		return err
	}
	buf = buf[:n]
	if int64(n) < size {
		for i, c := range buf {
			if c == '\n' {
				buf = buf[i+1:]
				break
			}
		}
	}
	tmp := path + ".1.tmp"
	if err := os.WriteFile(tmp, buf, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path+".1")
}
