//go:build !linux

package storage

import "syscall"

// blockSize is the unit of the block counts.
func blockSize(st *syscall.Statfs_t) int64 { return int64(st.Bsize) }
