package storage

import "syscall"

// blockSize is the unit of the block counts. Some filesystems, network and virtual ones among
// them, have a preferred size of transfer in Bsize that is far larger.
func blockSize(st *syscall.Statfs_t) int64 {
	if st.Frsize > 0 {
		return int64(st.Frsize)
	}
	return int64(st.Bsize)
}
