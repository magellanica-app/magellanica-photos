package storage

import "syscall"

// Statfs returns the bytes an unprivileged user may still write on the filesystem of dir, and
// its size.
func Statfs(dir string) (free, total int64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0, err
	}
	unit := blockSize(&st)
	return int64(st.Bavail) * unit, int64(st.Blocks) * unit, nil
}

// FreeSpace returns the bytes an unprivileged user may still write on the filesystem of dir.
func FreeSpace(dir string) (int64, error) {
	free, _, err := Statfs(dir)
	return free, err
}
