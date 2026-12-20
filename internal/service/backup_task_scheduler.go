package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

	recordCtx := context.Background()
	run := &model.BackupRun{
		TaskID:    task.ID,
		TaskName:  task.Name,
		Status:    model.BackupRunStatusRunning,
		StartedAt: startedAt,
		CreatedAt: startedAt,
	}
	runID := int64(0)
	if err := t.svc.store.CreateBackupRun(recordCtx, run); err != nil {
		t.svc.log.Warn("创建备份任务执行记录失败", "task_id", taskID, "error", err)
	} else {
		runID = run.ID
	}

	archiveMap, err := t.svc.store.BackupTaskArchiveMap(recordCtx, []int64{task.ID})
	if err != nil {
		t.svc.log.Warn("读取备份任务关联档案库失败", "task_id", taskID, "error", err)
		if runID > 0 {
			_ = t.svc.store.UpdateBackupRunCompletion(recordCtx, runID, model.BackupRunStatusFailed, "读取关联档案库失败", time.Now().UTC())
		}
		return
	}
	stageMap, err := t.svc.store.BackupTaskStagesMap(recordCtx, []int64{task.ID})
	if err != nil {
		t.svc.log.Warn("读取备份任务阶段失败", "task_id", taskID, "error", err)
		if runID > 0 {
			_ = t.svc.store.UpdateBackupRunCompletion(recordCtx, runID, model.BackupRunStatusFailed, "读取保留阶段失败", time.Now().UTC())
		}
		return
	}
	archiveIDs := archiveMap[task.ID]
	stages := stageMap[task.ID]
	if len(archiveIDs) == 0 {
		if runID > 0 {
			_ = t.svc.store.UpdateBackupRunCompletion(recordCtx, runID, model.BackupRunStatusFailed, "未关联档案库", time.Now().UTC())
		}
		return
	}

	archivesMap, err := t.svc.store.ArchivesByIDs(recordCtx, archiveIDs)
	if err != nil {
		t.svc.log.Warn("读取备份任务关联档案库详情失败", "task_id", taskID, "error", err)
		archivesMap = map[int64]model.Archive{}
	}
	rows := make([]model.BackupRunArchive, 0, len(archiveIDs))
	for i, archiveID := range archiveIDs {
		name := fmt.Sprintf("#%d", archiveID)
		if archive, ok := archivesMap[archiveID]; ok {
			name = archive.Name
		}
		rows = append(rows, model.BackupRunArchive{
			RunID:       runID,
			ArchiveID:   archiveID,
			ArchiveName: name,
			Position:    i + 1,
			Status:      model.BackupRunArchiveStatusPending,
		})
	}
	if runID > 0 {
		if err := t.svc.store.CreateBackupRunArchives(recordCtx, rows); err != nil {
			t.svc.log.Warn("创建执行记录关联档案库失败", "run_id", runID, "error", err)
		}
	}

	successCount := 0
	for i := range rows {
		row := &rows[i]
		status := model.BackupRunArchiveStatusSuccess
		messages := make([]string, 0)

		if ctx.Err() != nil {
			status = model.BackupRunArchiveStatusFailed
			messages = append(messages, "服务已停止")
		} else {
			archive, ok := archivesMap[row.ArchiveID]
			if !ok {
				status = model.BackupRunArchiveStatusSkipped
				messages = append(messages, "档案库不存在")
			} else {
				meta := scheduledOpMeta{
					TaskID:    task.ID,
					TaskName:  task.Name,
					TaskRunID: runID,
				}
				baseline := t.svc.maxOperationLogID(archive.ID)
				backupErr := t.svc.backups.RunScheduled(ctx, &archive, meta)
				if runID > 0 {
					if records, err := t.svc.captureArchiveOperationRecords(runID, archive.ID, baseline, backup.OpBackupCreate); err != nil {
						t.svc.log.Warn("捕获档案库备份记录失败", "run_id", runID, "archive_id", archive.ID, "error", err)
					} else if len(records) > 0 {
						if err := t.svc.store.CreateBackupRunArchiveRecords(recordCtx, records); err != nil {
							t.svc.log.Warn("保存档案库备份记录快照失败", "run_id", runID, "archive_id", archive.ID, "error", err)
						}
					}
				}
				if backupErr != nil {
					t.svc.log.Warn("备份任务执行档案库备份失败",
						"task_id", taskID, "task_name", task.Name, "archive_id", archive.ID, "error", backupErr)
					if errors.Is(backupErr, apperr.BackupInProgress) || errors.Is(backupErr, apperr.ArchiveBusy) {
						status = model.BackupRunArchiveStatusSkipped
						messages = append(messages, "档案库忙碌: "+backupErr.Error())
					} else {
						status = model.BackupRunArchiveStatusFailed
						messages = append(messages, "备份失败: "+backupErr.Error())
					}
				}

				if status != model.BackupRunArchiveStatusSkipped {
					if ctx.Err() != nil {
						status = model.BackupRunArchiveStatusFailed
						messages = append(messages, "服务已停止")
					} else if latestArchive, err := t.svc.store.ArchiveByID(ctx, archive.ID); err != nil {
						status = model.BackupRunArchiveStatusFailed
						messages = append(messages, "读取档案库失败: "+err.Error())
					} else {
						cleanupBaseline := t.svc.maxOperationLogID(archive.ID)
						cleanupErr := t.svc.cleanupScheduledVersions(ctx, latestArchive, stages, meta)
						if runID > 0 {
							if records, err := t.svc.captureArchiveOperationRecords(runID, archive.ID, cleanupBaseline, backup.OpBackupDelete); err != nil {
								t.svc.log.Warn("捕获档案库删除记录失败", "run_id", runID, "archive_id", archive.ID, "error", err)
							} else if len(records) > 0 {
								if err := t.svc.store.CreateBackupRunArchiveRecords(recordCtx, records); err != nil {
									t.svc.log.Warn("保存档案库删除记录快照失败", "run_id", runID, "archive_id", archive.ID, "error", err)
								}
							}
						}
						if cleanupErr != nil {
							t.svc.log.Warn("备份任务执行版本保留清理失败",
								"task_id", taskID, "task_name", task.Name, "archive_id", archive.ID, "error", cleanupErr)
							status = model.BackupRunArchiveStatusFailed
							messages = append(messages, "版本清理失败: "+cleanupErr.Error())
						}
					}
				}
			}
		}

		if status == model.BackupRunArchiveStatusSuccess {
			successCount++
		}
		if row.ID > 0 {
			if err := t.svc.store.UpdateBackupRunArchiveResult(recordCtx, row.ID, status, truncateMessage(strings.Join(messages, "；"), 1000)); err != nil {
				t.svc.log.Warn("更新执行记录关联档案库失败", "run_id", runID, "archive_row_id", row.ID, "error", err)
			}
		}
	}

	if runID > 0 {
		runStatus := model.BackupRunStatusFailed
		if successCount == len(rows) {
			runStatus = model.BackupRunStatusSuccess
		} else if successCount > 0 {
			runStatus = model.BackupRunStatusPartialFailed
		}
		if err := t.svc.store.UpdateBackupRunCompletion(recordCtx, runID, runStatus, "", time.Now().UTC()); err != nil {
			t.svc.log.Warn("更新备份任务执行记录完成状态失败", "run_id", runID, "error", err)
		}
	}
}

func truncateMessage(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func (s *Service) cleanupScheduledVersions(ctx context.Context, archive *model.Archive, stages []model.BackupTaskStage, meta scheduledOpMeta) error {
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
	return s.backups.DeleteScheduled(ctx, archive, candidates, meta, validate)
}
