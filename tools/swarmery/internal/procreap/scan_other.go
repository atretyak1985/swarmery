//go:build !darwin && !linux

package procreap

// Elsewhere there is no supported process-table reader, so nothing is ever
// proven ours and nothing is reaped.
func listProcsOS() (map[int]entry, error) { return nil, errUnsupported }

func envOfOS(int) ([]string, error) { return nil, errUnsupported }
