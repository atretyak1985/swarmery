package hoststat

import (
	"errors"
	"testing"
)

func fixtureReaders(t *testing.T) Readers {
	return Readers{
		Sysctl: func(args ...string) ([]byte, error) {
			switch args[len(args)-1] {
			case "vm.loadavg":
				return fixture(t, "loadavg_darwin.txt"), nil
			case "hw.memsize":
				return fixture(t, "memsize_darwin.txt"), nil
			case "vm.swapusage":
				return fixture(t, "swapusage_darwin.txt"), nil
			}
			return nil, errors.New("unexpected sysctl args")
		},
		VMStat: func() ([]byte, error) { return fixture(t, "vm_stat_darwin.txt"), nil },
		ReadFile: func(path string) ([]byte, error) {
			switch path {
			case "/proc/loadavg":
				return fixture(t, "loadavg_linux.txt"), nil
			case "/proc/meminfo":
				return fixture(t, "meminfo_linux.txt"), nil
			}
			return nil, errors.New("unexpected path")
		},
		Statfs: func(string) (int, int, error) { return 100_000, 500_000, nil },
	}
}

func TestHostSnapshot_Darwin(t *testing.T) {
	s, err := hostSnapshot("darwin", fixtureReaders(t), "/var/db")
	if err != nil {
		t.Fatal(err)
	}
	if s.Load1 != 6.36 {
		t.Errorf("load1 = %v", s.Load1)
	}
	if s.RAMTotalMB != 51539607552>>20 {
		t.Errorf("ram total = %d", s.RAMTotalMB)
	}
	if s.RAMAvailMB <= 0 || s.RAMAvailMB >= s.RAMTotalMB {
		t.Errorf("ram avail = %d (total %d)", s.RAMAvailMB, s.RAMTotalMB)
	}
	if s.RAMUsedMB != s.RAMTotalMB-s.RAMAvailMB {
		t.Errorf("ram used = %d", s.RAMUsedMB)
	}
	if s.SwapUsedMB != 256 || s.SwapTotalMB != 1024 {
		t.Errorf("swap = used=%d total=%d", s.SwapUsedMB, s.SwapTotalMB)
	}
	if s.DiskFreeMB != 100_000 || s.DiskTotalMB != 500_000 {
		t.Errorf("disk = %+v", s)
	}
}

func TestHostSnapshot_Linux(t *testing.T) {
	s, err := hostSnapshot("linux", fixtureReaders(t), "/var/db")
	if err != nil {
		t.Fatal(err)
	}
	if s.Load1 != 0.52 {
		t.Errorf("load1 = %v", s.Load1)
	}
	if s.RAMTotalMB != 16384000>>10 || s.RAMAvailMB != 8192000>>10 {
		t.Errorf("ram = %+v", s)
	}
	if s.SwapTotalMB != 2097152>>10 {
		t.Errorf("swap total = %d", s.SwapTotalMB)
	}
	if s.SwapUsedMB != (2097152-1572864)>>10 {
		t.Errorf("swap used = %d", s.SwapUsedMB)
	}
}

func TestHostSnapshot_UnsupportedOS(t *testing.T) {
	if _, err := hostSnapshot("windows", fixtureReaders(t), "/"); err == nil {
		t.Error("want error on an unsupported OS")
	}
}

func TestHostSnapshot_StatfsError(t *testing.T) {
	r := fixtureReaders(t)
	r.Statfs = func(string) (int, int, error) { return 0, 0, errors.New("boom") }
	if _, err := hostSnapshot("darwin", r, "/"); err == nil {
		t.Error("want error when Statfs fails")
	}
}
