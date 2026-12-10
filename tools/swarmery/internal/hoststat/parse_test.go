package hoststat

import (
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return b
}

func TestParseLoadavgDarwin(t *testing.T) {
	l1, l5, l15, err := ParseLoadavgDarwin(fixture(t, "loadavg_darwin.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if l1 != 6.36 || l5 != 5.40 || l15 != 5.38 {
		t.Errorf("loadavg = %v %v %v", l1, l5, l15)
	}
	if _, _, _, err := ParseLoadavgDarwin([]byte("{ junk }")); err == nil {
		t.Error("want error on junk")
	}
}

func TestParseLoadavgLinux(t *testing.T) {
	l1, l5, l15, err := ParseLoadavgLinux(fixture(t, "loadavg_linux.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if l1 != 0.52 || l5 != 0.58 || l15 != 0.59 {
		t.Errorf("loadavg = %v %v %v", l1, l5, l15)
	}
	if _, _, _, err := ParseLoadavgLinux([]byte("")); err == nil {
		t.Error("want error on empty")
	}
}

func TestParseMemsizeDarwin(t *testing.T) {
	mb, err := ParseMemsizeDarwin(fixture(t, "memsize_darwin.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := 51539607552 >> 20; mb != want {
		t.Errorf("memsize = %d, want %d", mb, want)
	}
	if _, err := ParseMemsizeDarwin([]byte("not-a-number")); err == nil {
		t.Error("want error on junk")
	}
}

func TestParseSwapusageDarwin(t *testing.T) {
	used, total, err := ParseSwapusageDarwin(fixture(t, "swapusage_darwin.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if used != 256 || total != 1024 {
		t.Errorf("swap = used=%d total=%d", used, total)
	}
	if _, _, err := ParseSwapusageDarwin([]byte("garbage")); err == nil {
		t.Error("want error on junk")
	}
}

func TestParseVMStatDarwin(t *testing.T) {
	v, err := ParseVMStatDarwin(fixture(t, "vm_stat_darwin.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if v.PageSize != 16384 {
		t.Errorf("page size = %d", v.PageSize)
	}
	if v.Free != 5213 || v.Inactive != 688086 || v.Speculative != 5187 || v.Active != 696160 {
		t.Errorf("pages = %+v", v)
	}
	if _, err := ParseVMStatDarwin([]byte("nothing here")); err == nil {
		t.Error("want error with no page-size line")
	}
}

func TestParseMeminfoLinux(t *testing.T) {
	m, err := ParseMeminfoLinux(fixture(t, "meminfo_linux.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if m.TotalMB != 16384000>>10 || m.AvailMB != 8192000>>10 {
		t.Errorf("mem = %+v", m)
	}
	if m.SwapTotalMB != 2097152>>10 || m.SwapFreeMB != 1572864>>10 {
		t.Errorf("swap = %+v", m)
	}
	if _, err := ParseMeminfoLinux([]byte("MemFree: 100 kB\n")); err == nil {
		t.Error("want error when MemTotal/MemAvailable are missing")
	}
}
