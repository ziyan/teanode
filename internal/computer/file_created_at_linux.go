//go:build linux

package computer

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func fileCreationTime(path string, expected os.FileInfo) *time.Time {
	var information unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, unix.AT_STATX_SYNC_AS_STAT, unix.STATX_BTIME, &information); err != nil || information.Mask&unix.STATX_BTIME == 0 {
		return nil
	}
	stat, ok := expected.Sys().(*syscall.Stat_t)
	if !ok || information.Ino != stat.Ino || information.Dev_major != uint32(unix.Major(uint64(stat.Dev))) || information.Dev_minor != uint32(unix.Minor(uint64(stat.Dev))) {
		return nil
	}
	createdAt := time.Unix(information.Btime.Sec, int64(information.Btime.Nsec)).UTC()
	return &createdAt
}
