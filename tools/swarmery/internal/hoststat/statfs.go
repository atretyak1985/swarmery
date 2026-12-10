package hoststat

import "golang.org/x/sys/unix"

// statDisk reads free/total space of the filesystem holding path, in whole
// MB, with unix.Statfs — portable across darwin and linux without cgo.
func statDisk(path string) (freeMB, totalMB int, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	bsize := int64(st.Bsize)
	totalMB = int(int64(st.Blocks) * bsize >> 20)
	freeMB = int(int64(st.Bavail) * bsize >> 20)
	return freeMB, totalMB, nil
}
