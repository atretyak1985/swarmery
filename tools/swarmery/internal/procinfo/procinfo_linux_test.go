//go:build linux

package procinfo

import "testing"

func TestParseStat(t *testing.T) {
	boot, ok := bootTime()
	if !ok {
		t.Fatal("no btime in /proc/stat")
	}
	// comm with spaces and a ')' inside, as the kernel allows; tty_nr 34816 =
	// pts/0; starttime 12345 ticks.
	line := "4242 (we ird) name) T 77 4242 4242 34816 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 12345 1000 10"
	p, ok := parseStat(4242, line)
	if !ok {
		t.Fatal("parseStat rejected a valid line")
	}
	if p.PPID != 77 || !p.Stopped || p.Zombie || p.Comm != "we ird) name" || !p.HasTTY || p.TTY != 34816 {
		t.Errorf("parseStat = %+v", p)
	}
	if want := boot + 123; p.Start.Unix() != want {
		t.Errorf("Start = %d, want btime+123 = %d", p.Start.Unix(), want)
	}
	if z, _ := parseStat(1, "1 (z) Z 0 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 5 0 0"); !z.Zombie || z.HasTTY {
		t.Errorf("zombie line = %+v", z)
	}
	for _, bad := range []string{"no paren", "1 (x) S", "1 (x) S notanumber 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 5 0"} {
		if _, ok := parseStat(1, bad); ok {
			t.Errorf("parseStat(%q) accepted", bad)
		}
	}
}
