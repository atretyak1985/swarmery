package poolcfg

import "runtime"

// Machine is what the pool is sized from. RAMMB <= 0 means total RAM is
// unknown (the read failed): the derived memory rule is then off, as
// runcore.SessionMemBudgetMB has it.
type Machine struct {
	NumCPU int
	RAMMB  int
}

// unknownRAMCeilingMB bounds the memory keys when total RAM is unknown, so an
// explicit value can still be written: 4 TiB in MB.
const unknownRAMCeilingMB = 4 << 20

// Detect reads the machine: runtime.NumCPU and readRAM, which is the daemon's
// RAM reader (runcore.TotalRAMMB — passed in, so this package never imports
// runcore). A read error comes back with RAMMB = 0; the caller logs it, and
// the resolver turns the derived memory rule off with a warning.
func Detect(readRAM func() (int, error)) (Machine, error) {
	m := Machine{NumCPU: runtime.NumCPU()}
	if readRAM == nil {
		return m, nil
	}
	ram, err := readRAM()
	if err != nil || ram <= 0 {
		return m, err
	}
	m.RAMMB = ram
	return m, nil
}

// baseWorkers is max(1, NumCPU − ReservedCPUs): the built-in worker pool before
// the compatibility floor.
func (m Machine) baseWorkers() int { return max(1, m.NumCPU-ReservedCPUs) }

// baseMemMB is floor(RAMMB × 0.75); 0 when RAM is unknown.
func (m Machine) baseMemMB() int {
	if m.RAMMB <= 0 {
		return 0
	}
	return m.RAMMB * poolMemNum / poolMemDen
}

// memCeilingMB is the upper bound of every memory key.
func (m Machine) memCeilingMB() int64 {
	if m.RAMMB <= 0 {
		return unknownRAMCeilingMB
	}
	return int64(m.RAMMB)
}
