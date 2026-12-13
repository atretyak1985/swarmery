//go:build darwin

package procreap

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// sZomb is darwin's p_stat for a zombie (sys/proc.h SZOMB).
const sZomb = 5

// listProcsOS reads the whole process table in one kern.proc.all sysctl — pid,
// ppid and start time per process, no ps text to parse.
func listProcsOS() (map[int]entry, error) {
	kps, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, fmt.Errorf("procreap: kern.proc.all: %w", err)
	}
	out := make(map[int]entry, len(kps))
	for i := range kps {
		kp := &kps[i]
		pid := int(kp.Proc.P_pid)
		if pid <= 0 {
			continue
		}
		st := kp.Proc.P_starttime
		out[pid] = entry{
			Proc: Proc{
				PID:   pid,
				PPID:  int(kp.Eproc.Ppid),
				Start: fmt.Sprintf("%d.%06d", st.Sec, st.Usec),
			},
			zombie: kp.Proc.P_stat == sZomb,
			comm:   commOf(kp.Proc.P_comm[:]),
		}
	}
	return out, nil
}

// envOfOS reads pid's initial environment through kern.procargs2. Unlike
// `ps -E`, whose text output appends the environment to the command line with
// nothing separating the two, procargs2 keeps argv and env as distinct
// NUL-terminated strings — so an argv word that happens to look like the tag can
// never be mistaken for it. Only the caller's own processes are readable; any
// other pid fails, and is therefore never reaped.
func envOfOS(pid int) ([]string, error) {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, err
	}
	return parseProcArgs2(buf)
}

// parseProcArgs2 decodes the kern.procargs2 layout:
//
//	int32 argc | exec_path \0 | \0 padding | argv[0..argc) \0-terminated |
//	env strings \0-terminated | \0 | apple strings…
//
// The environment is every string after the argc-th argv string up to the first
// empty one. Skipping the NUL padding can only ever push the env window LATER (an
// empty argv[0] is read as padding), which loses env entries — the safe
// direction; it can never make an argv word read as env.
func parseProcArgs2(buf []byte) ([]string, error) {
	if len(buf) < 4 {
		return nil, errors.New("procreap: procargs2: short buffer")
	}
	argc := int(int32(binary.LittleEndian.Uint32(buf[:4])))
	if argc < 0 {
		return nil, errors.New("procreap: procargs2: negative argc")
	}
	rest := buf[4:]
	// exec_path
	i := bytes.IndexByte(rest, 0)
	if i < 0 {
		return nil, errors.New("procreap: procargs2: unterminated exec path")
	}
	rest = rest[i:]
	for len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	for n := 0; n < argc; n++ {
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			return nil, errors.New("procreap: procargs2: truncated argv")
		}
		rest = rest[j+1:]
	}
	var env []string
	for len(rest) > 0 {
		j := bytes.IndexByte(rest, 0)
		if j <= 0 {
			break // end of env (empty string) or an unterminated tail
		}
		env = append(env, string(rest[:j]))
		rest = rest[j+1:]
	}
	return env, nil
}

// commOf is p_comm up to its NUL.
func commOf(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
