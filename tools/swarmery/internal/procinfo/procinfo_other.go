//go:build !darwin && !linux

package procinfo

func getOS(int) (Proc, error) { return Proc{}, ErrUnsupported }

func allOS() ([]Proc, error) { return nil, ErrUnsupported }

func commandOS(p Proc) string { return p.Comm }

func ttyName(uint64) string { return "" }
