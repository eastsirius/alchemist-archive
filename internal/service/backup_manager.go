package service

import (
	"context"
	"sync"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// BackupManager 管理档案库的后台备份任务。
type BackupManager struct {
	store   *store.Store
	mu      sync.Mutex
	running map[int64]context.CancelFunc
	wg      sync.WaitGroup
}

func newBackupManager(st *store.Store) *BackupManager {
	return &BackupManager{
		store:   st,
		running: make(map[int64]context.CancelFunc),
	}
}

// Recover 启动时清理残留暂存目录并恢复异常中断的备份数据库。
func (m *BackupManager) Recover(ctx context.Context) {
	archives, err := m.store.AllArchives(ctx)
	if err != nil {
		return
	}
	for _, archive := range archives {
		_ = backup.RecoverDir(archive.BackupDir)
		_ = backup.UpgradeRepo(archive.BackupDir)
	}
}

// IsRunning 判断档案库是否有备份任务正在执行。
func (m *BackupManager) IsRunning(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.running[id]
	return ok
}

// Start 启动一次后台备份。
func (m *BackupManager) Start(archive *model.Archive, actor *model.User) error {
	m.mu.Lock()
	if _, ok := m.running[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.BackupInProgress
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.running[archive.ID] = cancel
	m.wg.Add(1)
	m.mu.Unlock()

	archiveID := archive.ID
	archiveLastVersion := archive.LastVersion
	archiveName := archive.Name
	dataDir := archive.DataDir
	backupDir := archive.BackupDir
	operatorID := actor.ID
	operatorName := displayNameOf(actor)

	go func() {
		defer m.wg.Done()
		defer func() {
			m.mu.Lock()
			delete(m.running, archiveID)
			m.mu.Unlock()
			cancel()
		}()

		result, err := backup.Run(ctx, backup.RunInput{
			ArchiveID:    archiveID,
			ArchiveName:  archiveName,
			DataDir:      dataDir,
			BackupDir:    backupDir,
			OperatorID:   operatorID,
			OperatorName: operatorName,
			TriggerType:  backup.TriggerManual,
		})
		now := time.Now().UTC()
		if err != nil {
			msg := err.Error()
			if len(msg) > 1000 {
				msg = msg[:1000]
			}
			_ = m.store.UpdateArchiveBackupResult(context.Background(), archiveID, archiveLastVersion, model.BackupStatusFailed, msg, now)
			return
		}
		_ = m.store.UpdateArchiveBackupResult(context.Background(), archiveID, result.VersionNo, model.BackupStatusSuccess, "", now)
	}()
	return nil
}

// Close 取消全部后台备份任务并等待退出。
func (m *BackupManager) Close() {
	m.mu.Lock()
	for _, cancel := range m.running {
		cancel()
	}
	m.mu.Unlock()
	m.wg.Wait()
}

func displayNameOf(user *model.User) string {
	if user == nil {
		return ""
	}
	if user.DisplayName != "" {
		return user.DisplayName
	}
	return user.Username
}
