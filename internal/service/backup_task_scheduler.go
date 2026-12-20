package service

import (
	"context"
	"sync"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

// TaskScheduler 负责备份任务的定时触发与版本保留清理。
type TaskScheduler struct {
	svc     *Service
	mu      sync.Mutex
	running map[int64]bool
	wakeCh  chan struct{}
	ctx     context.Context
	cancel  context.CancelFunc
	doneCh  chan struct{}
	wg      sync.WaitGroup
}

func newTaskScheduler(svc *Service) *TaskScheduler {
	return &TaskScheduler{
		svc:     svc,
		running: make(map[int64]bool),
		wakeCh:  make(chan struct{}, 1),
		doneCh:  make(chan struct{}),
	}
}

// Start 启动调度循环。
func (t *TaskScheduler) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	t.ctx = ctx
	t.cancel = cancel
	go t.loop(ctx)
}

// Wake 唤醒调度器立即检查到期任务。
func (t *TaskScheduler) Wake() {
	select {
	case t.wakeCh <- struct{}{}:
	default:
	}
}

// Close 停止调度循环并等待正在执行的任务退出。
func (t *TaskScheduler) Close() {
	if t.cancel != nil {
		t.cancel()
	}
	<-t.doneCh
	t.wg.Wait()
}

func (t *TaskScheduler) loop(ctx context.Context) {
	defer close(t.doneCh)
	t.normalizeOnStartup(ctx)

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.dispatchDue(ctx)
		case <-t.wakeCh:
			t.dispatchDue(ctx)
		}
	}
}

func (t *TaskScheduler) normalizeOnStartup(ctx context.Context) {
	tasks, err := t.svc.store.EnabledBackupTasks(ctx)
	if err != nil {
		t.svc.log.Error("加载启用中的备份任务失败", "error", err)
		return
	}
	now := time.Now()
	for i := range tasks {
		task := &tasks[i]
		if task.NextRunAt != nil && task.NextRunAt.After(now) {
			continue
		}
		next, err := computeNextRunStrictlyAfter(task, now, time.Local)
		if err != nil {
			t.svc.log.Warn("计算备份任务下次执行时间失败", "task_id", task.ID, "error", err)
			continue
		}
		if err := t.svc.store.SetBackupTaskNextRun(ctx, task.ID, &next); err != nil {
			t.svc.log.Warn("更新备份任务下次执行时间失败", "task_id", task.ID, "error", err)
		}
	}
}

func (t *TaskScheduler) dispatchDue(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	now := time.Now()
	tasks, err := t.svc.store.DueBackupTasks(ctx, now.UTC())
	if err != nil {
		if ctx.Err() == nil {
			t.svc.log.Error("查询到期备份任务失败", "error", err)
		}
		return
	}
	for i := range tasks {
		task := tasks[i]
		t.mu.Lock()
		busy := t.running[task.ID]
		if !busy {
			t.running[task.ID] = true
			t.wg.Add(1)
		}
		t.mu.Unlock()

		next, nextErr := computeNextRunStrictlyAfter(&task, now, time.Local)
		if nextErr == nil {
			if err := t.svc.store.SetBackupTaskNextRun(ctx, task.ID, &next); err != nil && ctx.Err() == nil {
				t.svc.log.Warn("更新备份任务下次执行时间失败", "task_id", task.ID, "error", err)
			}
		}

		if busy {
			if nextErr != nil {
				t.svc.log.Warn("计算备份任务下次执行时间失败", "task_id", task.ID, "error", nextErr)
			}
			t.svc.log.Warn("备份任务上一次执行尚未结束，跳过本次触发", "task_id", task.ID, "task_name", task.Name)
			continue
		}
		if nextErr != nil {
			t.mu.Lock()
			delete(t.running, task.ID)
			t.mu.Unlock()
			t.wg.Done()
			t.svc.log.Warn("计算备份任务下次执行时间失败", "task_id", task.ID, "error", nextErr)
			continue
		}

		taskID := task.ID
		taskName := task.Name
		go func() {
			defer func() {
				t.mu.Lock()
				delete(t.running, taskID)
				t.mu.Unlock()
				t.wg.Done()
			}()
			t.executeTask(ctx, taskID, taskName)
		}()
	}
}

func (t *TaskScheduler) executeTask(ctx context.Context, taskID int64, taskName string) {
	task, err := t.svc.store.BackupTaskByID(ctx, taskID)
	if err != nil {
		if ctx.Err() == nil {
			t.svc.log.Warn("读取备份任务失败", "task_id", taskID, "error", err)
		}
		return
	}
	if !task.Enabled {
		return
	}
	startedAt := time.Now().UTC()
	if err := t.svc.store.SetBackupTaskLastRun(ctx, task.ID, startedAt); err != nil && ctx.Err() == nil {
		t.svc.log.Warn("更新备份任务最近执行时间失败", "task_id", taskID, "error", err)
	}
	archiveMap, err := t.svc.store.BackupTaskArchiveMap(ctx, []int64{task.ID})
	if err != nil {
		if ctx.Err() == nil {
			t.svc.log.Warn("读取备份任务关联档案库失败", "task_id", taskID, "error", err)
		}
		return
	}
	stageMap, err := t.svc.store.BackupTaskStagesMap(ctx, []int64{task.ID})
	if err != nil {
		if ctx.Err() == nil {
			t.svc.log.Warn("读取备份任务阶段失败", "task_id", taskID, "error", err)
		}
		return
	}
	archiveIDs := archiveMap[task.ID]
	stages := stageMap[task.ID]
	if len(archiveIDs) == 0 {
		return
	}

	for _, archiveID := range archiveIDs {
		if ctx.Err() != nil {
			return
		}
		archive, err := t.svc.store.ArchiveByID(ctx, archiveID)
		if err != nil {
			t.svc.log.Warn("备份任务关联的档案库不存在，跳过", "task_id", taskID, "archive_id", archiveID, "error", err)
			continue
		}
		if err := t.svc.backups.RunScheduled(ctx, archive, task.Name); err != nil {
			t.svc.log.Warn("备份任务执行档案库备份失败",
				"task_id", taskID, "task_name", task.Name, "archive_id", archiveID, "error", err)
		}
		if ctx.Err() != nil {
			return
		}
		latestArchive, err := t.svc.store.ArchiveByID(ctx, archiveID)
		if err != nil {
			continue
		}
		if err := t.svc.cleanupScheduledVersions(ctx, latestArchive, stages, task.Name); err != nil {
			t.svc.log.Warn("备份任务执行版本保留清理失败",
				"task_id", taskID, "task_name", task.Name, "archive_id", archiveID, "error", err)
		}
	}
}

func (s *Service) cleanupScheduledVersions(ctx context.Context, archive *model.Archive, stages []model.BackupTaskStage, operatorName string) error {
	if len(stages) == 0 {
		return nil
	}
	backupDir := s.archiveBackupDir(archive.ID)
	if !backup.RepoExists(backupDir) {
		return nil
	}
	repo, err := backup.OpenRepo(backupDir)
	if err != nil {
		return err
	}
	if err := repo.EnsureUpgraded(); err != nil {
		_ = repo.Close()
		return err
	}
	versions, err := repo.AllVersions()
	_ = repo.Close()
	if err != nil {
		return err
	}
	candidates := retentionVersionsToDelete(versions, stages, time.Now().UTC())
	if len(candidates) == 0 {
		return nil
	}
	validate := func() error {
		if !backup.RepoExists(backupDir) {
			return apperr.ArchiveBackupUnavailable
		}
		r, err := backup.OpenRepo(backupDir)
		if err != nil {
			return mapBackupError(err)
		}
		defer r.Close()
		if err := r.EnsureUpgraded(); err != nil {
			return err
		}
		latest, err := r.LatestVersion()
		if err != nil {
			return err
		}
		if latest == nil {
			return apperr.ArchiveBackupUnavailable
		}
		for _, versionNo := range candidates {
			if _, err := r.VersionByNo(versionNo); err != nil {
				return mapBackupError(err)
			}
		}
		return nil
	}
	return s.backups.DeleteScheduled(ctx, archive, candidates, operatorName, validate)
}
