//go:build !darwin && !linux

package procwatch

// cwdsOf has no reader on this platform: nothing is matched by directory.
func cwdsOf([]int) map[int]string { return map[int]string{} }
