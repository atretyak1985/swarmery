package hoststat

import (
	"fmt"
	"time"
)

// Snapshot is one instant's host-wide and Swarmery-wide usage.
type Snapshot struct {
	At     time.Time
	NumCPU int

	Load1, Load5, Load15 float64
	// CPUBusyPct is the whole host: sum of every process's %cpu / NumCPU.
	CPUBusyPct float64

	RAMTotalMB, RAMAvailMB, RAMUsedMB int
	SwapUsedMB, SwapTotalMB           int
	DiskFreeMB, DiskTotalMB           int

	// SwarmeryCPUPct and SwarmeryRSSMB are the daemon's own process tree plus
	// every tracked session's tree (Group's TotalCPUPct/TotalRSSMB) — carried
	// on Snapshot so the history trend shows Swarmery's own share over time,
	// not just the host total.
	SwarmeryCPUPct float64
	SwarmeryRSSMB  int
}

// Readers are the OS calls Snapshot building needs, injected so tests run the
// real parsers against fixtures instead of the live machine (like
// runcore.readTotalRAMMB's sysctl/meminfo seam).
type Readers struct {
	// Sysctl runs `sysctl <args...>` (darwin only).
	Sysctl func(args ...string) ([]byte, error)
	// VMStat runs `vm_stat` (darwin only).
	VMStat func() ([]byte, error)
	// ReadFile reads a /proc file (linux only).
	ReadFile func(path string) ([]byte, error)
	// Statfs reads free/total space of the filesystem holding path, in MB.
	Statfs func(path string) (freeMB, totalMB int, err error)
}

// hostSnapshot fills every field but At, NumCPU, CPUBusyPct, SwarmeryCPUPct
// and SwarmeryRSSMB — the caller's job, since they need the ps snapshot and
// the machine's CPU count, not just these OS reads.
func hostSnapshot(goos string, r Readers, diskDir string) (Snapshot, error) {
	var s Snapshot
	switch goos {
	case "darwin":
		if err := darwinSnapshot(&s, r); err != nil {
			return Snapshot{}, err
		}
	case "linux":
		if err := linuxSnapshot(&s, r); err != nil {
			return Snapshot{}, err
		}
	default:
		return Snapshot{}, fmt.Errorf("hoststat: unsupported OS %s", goos)
	}
	if r.Statfs != nil {
		free, total, err := r.Statfs(diskDir)
		if err != nil {
			return Snapshot{}, fmt.Errorf("hoststat: statfs %s: %w", diskDir, err)
		}
		s.DiskFreeMB, s.DiskTotalMB = free, total
	}
	return s, nil
}

func darwinSnapshot(s *Snapshot, r Readers) error {
	loadOut, err := r.Sysctl("-n", "vm.loadavg")
	if err != nil {
		return fmt.Errorf("hoststat: sysctl vm.loadavg: %w", err)
	}
	if s.Load1, s.Load5, s.Load15, err = ParseLoadavgDarwin(loadOut); err != nil {
		return err
	}
	memOut, err := r.Sysctl("-n", "hw.memsize")
	if err != nil {
		return fmt.Errorf("hoststat: sysctl hw.memsize: %w", err)
	}
	if s.RAMTotalMB, err = ParseMemsizeDarwin(memOut); err != nil {
		return err
	}
	swapOut, err := r.Sysctl("vm.swapusage")
	if err != nil {
		return fmt.Errorf("hoststat: sysctl vm.swapusage: %w", err)
	}
	if s.SwapUsedMB, s.SwapTotalMB, err = ParseSwapusageDarwin(swapOut); err != nil {
		return err
	}
	vmOut, err := r.VMStat()
	if err != nil {
		return fmt.Errorf("hoststat: vm_stat: %w", err)
	}
	v, err := ParseVMStatDarwin(vmOut)
	if err != nil {
		return err
	}
	s.RAMAvailMB = int((v.Free + v.Inactive + v.Speculative) * v.PageSize >> 20)
	s.RAMUsedMB = max(0, s.RAMTotalMB-s.RAMAvailMB)
	return nil
}

func linuxSnapshot(s *Snapshot, r Readers) error {
	loadOut, err := r.ReadFile("/proc/loadavg")
	if err != nil {
		return fmt.Errorf("hoststat: /proc/loadavg: %w", err)
	}
	if s.Load1, s.Load5, s.Load15, err = ParseLoadavgLinux(loadOut); err != nil {
		return err
	}
	memOut, err := r.ReadFile("/proc/meminfo")
	if err != nil {
		return fmt.Errorf("hoststat: /proc/meminfo: %w", err)
	}
	m, err := ParseMeminfoLinux(memOut)
	if err != nil {
		return err
	}
	s.RAMTotalMB, s.RAMAvailMB = m.TotalMB, m.AvailMB
	s.RAMUsedMB = max(0, s.RAMTotalMB-s.RAMAvailMB)
	s.SwapTotalMB = m.SwapTotalMB
	s.SwapUsedMB = max(0, m.SwapTotalMB-m.SwapFreeMB)
	return nil
}
