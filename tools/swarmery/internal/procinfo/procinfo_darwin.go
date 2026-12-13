//go:build darwin

package procinfo

import (
	"bytes"
	"encoding/binary"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// darwin p_stat values (sys/proc.h).
const (
	sStop = 4 // SSTOP — ps STAT "T"
	sZomb = 5 // SZOMB — ps STAT "Z"
)

// noDev is NODEV, the kinfo e_tdev of a process with no controlling terminal.
const noDev = -1

var ttyDirs = []string{"/dev"}

func getOS(pid int) (Proc, error) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || kp == nil || int(kp.Proc.P_pid) != pid {
		// A free pid answers a short (empty) buffer, which x/sys reports as
		// EIO: there is no other way the call fails for a positive pid.
		return Proc{}, ErrNotFound
	}
	return fromKinfo(kp), nil
}

func allOS() ([]Proc, error) {
	kps, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	out := make([]Proc, 0, len(kps))
	for i := range kps {
		if kps[i].Proc.P_pid <= 0 {
			continue
		}
		out = append(out, fromKinfo(&kps[i]))
	}
	return out, nil
}

func fromKinfo(kp *unix.KinfoProc) Proc {
	p := Proc{
		PID:     int(kp.Proc.P_pid),
		PPID:    int(kp.Eproc.Ppid),
		Start:   time.Unix(kp.Proc.P_starttime.Sec, 0),
		Stopped: kp.Proc.P_stat == sStop,
		Zombie:  kp.Proc.P_stat == sZomb,
		Comm:    cstr(kp.Proc.P_comm[:]),
	}
	if kp.Eproc.Tdev != noDev {
		p.TTY, p.HasTTY = uint64(uint32(kp.Eproc.Tdev)), true
	}
	return p
}

// commandOS is argv[0] from kern.procargs2 — what darwin's `ps -o comm=` prints
// (a process exec'd as `exec -a name` shows name, a symlinked binary shows the
// link's path). Unreadable arguments (another user's process, a zombie) fall
// back to the kernel's p_comm, as ps does.
func commandOS(p Proc) string {
	buf, err := unix.SysctlRaw("kern.procargs2", p.PID)
	if err != nil {
		return p.Comm
	}
	if a := argv0(buf); a != "" {
		return a
	}
	return p.Comm
}

// argv0 decodes kern.procargs2's first argument:
//
//	int32 argc | exec_path \0 | \0 padding | argv[0] \0 | …
func argv0(buf []byte) string {
	if len(buf) < 4 || int32(binary.LittleEndian.Uint32(buf[:4])) < 1 {
		return ""
	}
	rest := buf[4:]
	i := bytes.IndexByte(rest, 0)
	if i < 0 {
		return ""
	}
	rest = rest[i:]
	for len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	j := bytes.IndexByte(rest, 0)
	if j <= 0 {
		return ""
	}
	return string(rest[:j])
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func rdev(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(uint32(st.Rdev)), true
}
