package metrics

import "syscall"

// diskSpace is the space used and the total of the filesystem holding path.
func diskSpace(path string) (used, total uint64, err error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, 0, err
	}
	size := uint64(s.Bsize)
	return (s.Blocks - s.Bfree) * size, s.Blocks * size, nil
}
