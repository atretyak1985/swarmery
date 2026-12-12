//go:build darwin

package procinfo

import (
	"encoding/binary"
	"testing"
)

func procargs(argc int32, execPath string, pad int, strs ...string) []byte {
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

func TestArgv0(t *testing.T) {
	cases := []struct {
		name string
		buf  []byte
		want string
	}{
		{"argv0 differs from the exec path", procargs(2, "/bin/sleep", 3, "myname", "5", "HOME=/x"), "myname"},
		{"symlinked binary", procargs(1, "/v/2.1.0", 0, "/u/bin/claude"), "/u/bin/claude"},
		{"argc zero", procargs(0, "/bin/x", 0), ""},
		{"short buffer", []byte{1, 0}, ""},
		{"unterminated exec path", append([]byte{1, 0, 0, 0}, "/bin/x"...), ""},
		{"no argv after padding", procargs(1, "/bin/x", 2), ""},
	}
	for _, c := range cases {
		if got := argv0(c.buf); got != c.want {
			t.Errorf("%s: argv0 = %q, want %q", c.name, got, c.want)
		}
	}
}
