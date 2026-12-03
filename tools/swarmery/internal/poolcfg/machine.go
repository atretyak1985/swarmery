package poolcfg

import "runtime"

// Machine is the hardware the defaults and the bounds are computed from.
// RAMMB <= 0 means total RAM is unknown: the derived memory rule is off (with
// a warning) and the memory bounds use unknownRAMMaxMB as their maximum.
type Machine struct {
	NumCPU int
	RAMMB  int
}

// unknownRAMMaxMB stands in for RAMMB in the memory bounds when RAM could not
// be read: 4 TB, so an operator can still store an explicit value.
const unknownRAMMaxMB = 4 << 20

// DetectMachine reads the CPU count and total RAM. readRAM is the reader
// test-worker-budget landed (runcore.TotalRAMMB, evidence/twb-interfaces.md):
// it is passed in rather than imported, because runcore will import this
// package. A read error leaves RAMMB at 0 (unknown).
func DetectMachine(readRAM func() (int, error)) Machine {
	m := Machine{NumCPU: runtime.NumCPU()}
	if readRAM != nil {
		if mb, err := readRAM(); err == nil && mb > 0 {
			m.RAMMB = mb
		}
	}
	return m
}

func (m Machine) cpus() int { return max(1, m.NumCPU) }

func (m Machine) ramKnown() bool { return m.RAMMB > 0 }

// maxMemMB is the upper memory bound: total RAM, or the stand-in when unknown.
func (m Machine) maxMemMB() int {
	if m.ramKnown() {
		return m.RAMMB
	}
	return unknownRAMMaxMB
}

// baseWorkers is the built-in worker pool: max(1, NumCPU − 2).
func (m Machine) baseWorkers() int { return max(1, m.NumCPU-reservedCPUs) }

// baseMemMB is the built-in memory pool: floor(RAMMB × 0.75); 0 when unknown.
func (m Machine) baseMemMB() int {
	if !m.ramKnown() {
		return 0
	}
	return m.RAMMB * 3 / 4
}

// reservedCPUs stay out of the worker pool (runcore/testbudget.go reservedCPUs).
const reservedCPUs = 2
