//go:build !linux && !windows

package backup

import "os"

// fileBirthTimeNS 在不支持的平台上返回 0。
func fileBirthTimeNS(_ string, _ os.FileInfo) int64 {
	return 0
}
