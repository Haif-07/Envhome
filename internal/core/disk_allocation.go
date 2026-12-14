//go:build darwin || linux

package core

import (
	"io/fs"
	"syscall"
)

type diskFileID struct{ Device, Inode uint64 }

func diskAllocation(info fs.FileInfo) (diskFileID, uint64) {
	stat := info.Sys().(*syscall.Stat_t)
	return diskFileID{uint64(stat.Dev), uint64(stat.Ino)}, uint64(max(0, stat.Blocks)) * 512
}
