//go:build linux

package backup

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// fileBirthTimeNS 返回文件创建时间（纳秒），获取不到时返回 0。
func fileBirthTimeNS(path string, _ os.FileInfo) int64 {
	var stx unix.Statx_t
	err := unix.Statx(unix.AT_FDCWD, path, unix.AT_STATX_SYNC_AS_STAT, unix.STATX_BTIME, &stx)
	if err != nil || stx.Mask&unix.STATX_BTIME == 0 {
		return 0
	}
	return time.Unix(stx.Btime.Sec, int64(stx.Btime.Nsec)).UnixNano()
}
