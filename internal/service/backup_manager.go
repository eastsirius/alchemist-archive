package service

import (
	"context"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// BackupManager 管理档案库的后台备份与版本删除任务。
type BackupManager struct {
	store      *store.Store
	backupRoot string
	mu         sync.Mutex
	running    map[int64]context.CancelFunc
	deleting   map[int64]context.CancelFunc
	wg         sync.WaitGroup
}

func newBackupManager(st *store.Store, backupRoot string) *BackupManager {
	return &BackupManager{
		store:      st,
		backupRoot: backupRoot,
		running:    make(map[int64]context.CancelFunc),
		deleting:   make(map[int64]context.CancelFunc),
	}
}

// Recover 启动时清理残留暂存目录、恢复未完成删除并升级备份数据库结构。
func (m *BackupManager) Recover(ctx context.Context) {
	archives, err := m.store.AllArchives(ctx)
	if err != nil {
		return
	}
	for _, archive := range archives {
		dir := m.archiveBackupDir(archive.ID)
		_ = backup.RecoverDir(dir)
		_ = backup.RecoverDeleteStaging(dir)
		_ = backup.UpgradeRepo(dir)
	}
}

func (m *BackupManager) archiveBackupDir(id int64) string {
	return filepath.Join(m.backupRoot, strconv.FormatInt(id, 10))
}

// IsRunning 判断档案库是否有备份任务正在执行。
func (m *BackupManager) IsRunning(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.running[id]
	return ok
}

// IsDeleting 判断档案库是否有版本删除任务正在执行。
func (m *BackupManager) IsDeleting(id int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.deleting[id]
	return ok
}

// Start 启动一次后台备份。
func (m *BackupManager) Start(archive *model.Archive, actor *model.User) error {
	m.mu.Lock()
	if _, ok := m.running[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.BackupInProgress
	}
	if _, ok := m.deleting[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.ArchiveBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.running[archive.ID] = cancel
	m.wg.Add(1)
	m.mu.Unlock()

	archiveID := archive.ID
	archiveLastVersion := archive.LastVersion
	archiveName := archive.Name
	dataDir := archive.DataDir
	backupDir := m.archiveBackupDir(archive.ID)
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

// scheduledOpMeta 是计划任务执行备份/删除时写入审计信息的元数据。
type scheduledOpMeta struct {
	TaskID    int64
	TaskName  string
	TaskRunID int64
}

// RunScheduled 同步执行一次计划备份，并在结束后更新档案库最近备份状态。
func (m *BackupManager) RunScheduled(ctx context.Context, archive *model.Archive, meta scheduledOpMeta) error {
	m.mu.Lock()
	if _, ok := m.running[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.BackupInProgress
	}
	if _, ok := m.deleting[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.ArchiveBusy
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.running[archive.ID] = cancel
	m.wg.Add(1)
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.running, archive.ID)
		m.mu.Unlock()
		cancel()
		m.wg.Done()
	}()

	archiveID := archive.ID
	result, err := backup.Run(runCtx, backup.RunInput{
		ArchiveID:    archiveID,
		ArchiveName:  archive.Name,
		DataDir:      archive.DataDir,
		BackupDir:    m.archiveBackupDir(archiveID),
		OperatorID:   0,
		OperatorName: meta.TaskName,
		TriggerType:  backup.TriggerScheduled,
		TaskID:       meta.TaskID,
		TaskName:     meta.TaskName,
		TaskRunID:    meta.TaskRunID,
	})
	now := time.Now().UTC()
	if err != nil {
		msg := err.Error()
		if len(msg) > 1000 {
			msg = msg[:1000]
		}
		_ = m.store.UpdateArchiveBackupResult(context.Background(), archiveID, archive.LastVersion, model.BackupStatusFailed, msg, now)
		return err
	}
	_ = m.store.UpdateArchiveBackupResult(context.Background(), archiveID, result.VersionNo, model.BackupStatusSuccess, "", now)
	return nil
}

// DeleteScheduled 同步执行计划版本保留清理，validate 在校验并加锁后同步执行。
func (m *BackupManager) DeleteScheduled(ctx context.Context, archive *model.Archive, versions []int64, meta scheduledOpMeta, validate func() error) error {
	m.mu.Lock()
	if _, ok := m.running[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.ArchiveBusy
	}
	if _, ok := m.deleting[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.ArchiveBusy
	}
	delCtx, cancel := context.WithCancel(ctx)
	m.deleting[archive.ID] = cancel
	m.wg.Add(1)
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.deleting, archive.ID)
		m.mu.Unlock()
		cancel()
		m.wg.Done()
	}()

	if err := validate(); err != nil {
		return err
	}

	archiveID := archive.ID
	archiveLastVersion := archive.LastVersion
	backupDir := m.archiveBackupDir(archiveID)
	versionList := append([]int64(nil), versions...)
	result, err := backup.DeleteVersions(delCtx, backup.DeleteInput{
		BackupDir:    backupDir,
		Versions:     versionList,
		OperatorID:   0,
		OperatorName: meta.TaskName,
		TriggerType:  backup.TriggerScheduled,
		TaskID:       meta.TaskID,
		TaskName:     meta.TaskName,
		TaskRunID:    meta.TaskRunID,
	})
	if err != nil {
		return err
	}
	if result.AllDeleted {
		_ = m.store.ResetArchiveBackupState(context.Background(), archiveID)
		return nil
	}
	if result.LatestRemaining != nil && result.LatestRemaining.VersionNo != archiveLastVersion {
		_ = m.store.SyncArchiveLatestVersion(context.Background(), archiveID, result.LatestRemaining.VersionNo, result.LatestRemaining.FinishedAt)
	}
	return nil
}

// StartDelete 启动一次后台版本删除任务。validate 在加锁并标记删除中之后同步执行。
func (m *BackupManager) StartDelete(archive *model.Archive, versions []int64, actor *model.User, validate func() error) error {
	m.mu.Lock()
	if _, ok := m.running[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.ArchiveBusy
	}
	if _, ok := m.deleting[archive.ID]; ok {
		m.mu.Unlock()
		return apperr.ArchiveBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.deleting[archive.ID] = cancel
	m.wg.Add(1)
	m.mu.Unlock()

	if err := validate(); err != nil {
		m.mu.Lock()
		delete(m.deleting, archive.ID)
		m.mu.Unlock()
		cancel()
		m.wg.Done()
		return err
	}

	archiveID := archive.ID
	archiveLastVersion := archive.LastVersion
	backupDir := m.archiveBackupDir(archive.ID)
	operatorID := actor.ID
	operatorName := displayNameOf(actor)
	versionList := append([]int64(nil), versions...)

	go func() {
		defer m.wg.Done()
		defer func() {
			m.mu.Lock()
			delete(m.deleting, archiveID)
			m.mu.Unlock()
			cancel()
		}()

		result, err := backup.DeleteVersions(ctx, backup.DeleteInput{
			BackupDir:    backupDir,
			Versions:     versionList,
			OperatorID:   operatorID,
			OperatorName: operatorName,
			TriggerType:  backup.TriggerManual,
		})
		if err != nil {
			return
		}
		if result.AllDeleted {
			_ = m.store.ResetArchiveBackupState(context.Background(), archiveID)
			return
		}
		if result.LatestRemaining != nil && result.LatestRemaining.VersionNo != archiveLastVersion {
			_ = m.store.SyncArchiveLatestVersion(context.Background(), archiveID, result.LatestRemaining.VersionNo, result.LatestRemaining.FinishedAt)
		}
	}()
	return nil
}

// Close 取消全部后台任务并等待退出。
func (m *BackupManager) Close() {
	m.mu.Lock()
	for _, cancel := range m.running {
		cancel()
	}
	for _, cancel := range m.deleting {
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
