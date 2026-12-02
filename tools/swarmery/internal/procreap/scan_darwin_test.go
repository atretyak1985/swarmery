//go:build darwin

package procreap

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

func procargs2(argc int32, execPath string, pad int, strs ...string) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(argc))
	b = append(b, execPath...)
	b = append(b, make([]byte, 1+pad)...)
	for _, s := range strs {
		b = append(b, s...)
		b = append(b, 0)
	}
	return b
}

func TestParseProcArgs2_SeparatesArgvFromEnv(t *testing.T) {
	buf := procargs2(3, "/bin/sh", 5,
		"/bin/sh", "-c", Tag+"=argv-not-env", // argv: the tag-looking word is argv
		"HOME=/h", Tag+"=real", "", // env, then the terminator
		"executable_path=/bin/sh") // apple strings
	env, err := parseProcArgs2(buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(env, "|"); got != "HOME=/h|"+Tag+"=real" {
		t.Errorf("env = %q", got)
	}
}

func TestParseProcArgs2_Malformed(t *testing.T) {
	cases := map[string][]byte{
		"short":         {1, 0},
		"negative argc": procargs2(-1, "/x", 0),
		"no exec nul":   append([]byte{1, 0, 0, 0}, "/bin/sh"...),
		"truncated":     append(procargs2(2, "/x", 0), "argv0"...),
	}
	for name, buf := range cases {
		if _, err := parseProcArgs2(buf); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestEnvOfOS_ReadsOwnEnvironment(t *testing.T) {
	env, err := envOfOS(os.Getpid())
	if err != nil {
		t.Fatalf("envOfOS(self): %v", err)
	}
	if len(env) == 0 {
		t.Fatal("own environment read as empty")
	}
	if os.Geteuid() == 0 {
		return
	}
	if _, err := envOfOS(1); err == nil {
		t.Error("launchd's environment should not be readable by an unprivileged test")
	}
}
