package backup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RecoverDir 在应用启动时恢复上次异常中断留下的状态：
// 存在回滚副本时恢复备份数据库，并清理残留的暂存目录与临时文件。
func RecoverDir(backupDir string) error {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	rollbackPath := filepath.Join(backupDir, RollbackDBName)
	if _, statErr := os.Stat(rollbackPath); statErr == nil {
		if err := restoreFile(rollbackPath, BackupDBPath(backupDir)); err != nil {
			return fmt.Errorf("恢复备份数据库失败 %s: %w", backupDir, err)
		}
		_ = os.Remove(rollbackPath)
	}

	for _, entry := range entries {
		name := entry.Name()
		full := filepath.Join(backupDir, name)
		if entry.IsDir() && strings.HasSuffix(name, ".tmp") {
			if err := os.RemoveAll(full); err != nil {
				return fmt.Errorf("清理暂存目录失败 %s: %w", full, err)
			}
			continue
		}
		if strings.HasSuffix(name, ".copying") || strings.HasSuffix(name, ".restoring") {
			_ = os.Remove(full)
		}
	}
	return nil
}
