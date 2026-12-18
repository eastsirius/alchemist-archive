//go:build windows

package backup

import (
	"os"
	"syscall"
)

// fileBirthTimeNS 返回文件创建时间（纳秒），获取不到时返回 0。
func fileBirthTimeNS(_ string, info os.FileInfo) int64 {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data == nil {
		return 0
	}
	return data.CreationTime.Nanoseconds()
}
