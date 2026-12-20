package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

var (
	// ErrBackupTaskNameConflict 表示备份任务名称重复。
	ErrBackupTaskNameConflict = errors.New("backup task name conflict")
	// ErrBackupTaskArchiveConflict 表示档案库已被其他启用任务占用。
	ErrBackupTaskArchiveConflict = errors.New("backup task archive conflict")
)

// CreateBackupTask 创建备份任务及其关联档案库与阶段。
func (s *Store) CreateBackupTask(ctx context.Context, task *model.BackupTask, archiveIDs []int64, stages []model.BackupTaskStage) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if task.Enabled {
			conflict, err := backupTaskArchiveConflict(ctx, tx, archiveIDs, 0)
			if err != nil {
				return err
			}
			if conflict {
				return ErrBackupTaskArchiveConflict
			}
		}
		if err := tx.Create(task).Error; err != nil {
			if isUniqueViolation(err) {
				return ErrBackupTaskNameConflict
			}
			return err
		}
		if err := createBackupTaskRelations(tx, task.ID, archiveIDs, stages); err != nil {
			return err
		}
		return nil
	})
}

// SaveBackupTask 更新备份任务及其关联档案库与阶段。
func (s *Store) SaveBackupTask(ctx context.Context, task *model.BackupTask, archiveIDs []int64, stages []model.BackupTaskStage) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if task.Enabled {
			conflict, err := backupTaskArchiveConflict(ctx, tx, archiveIDs, task.ID)
			if err != nil {
				return err
			}
			if conflict {
				return ErrBackupTaskArchiveConflict
			}
		}
		if err := tx.Save(task).Error; err != nil {
			if isUniqueViolation(err) {
				return ErrBackupTaskNameConflict
			}
			return err
		}
		if err := tx.Where("task_id = ?", task.ID).Delete(&model.BackupTaskArchive{}).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", task.ID).Delete(&model.BackupTaskStage{}).Error; err != nil {
			return err
		}
		return createBackupTaskRelations(tx, task.ID, archiveIDs, stages)
	})
}

func createBackupTaskRelations(tx *gorm.DB, taskID int64, archiveIDs []int64, stages []model.BackupTaskStage) error {
	if len(archiveIDs) > 0 {
		rows := make([]model.BackupTaskArchive, 0, len(archiveIDs))
		for _, id := range archiveIDs {
			rows = append(rows, model.BackupTaskArchive{TaskID: taskID, ArchiveID: id})
		}
		if err := tx.Create(&rows).Error; err != nil {
			return err
		}
	}
	if len(stages) > 0 {
		for i := range stages {
			stages[i].ID = 0
			stages[i].TaskID = taskID
		}
		if err := tx.Create(&stages).Error; err != nil {
			return err
		}
	}
	return nil
}

func backupTaskArchiveConflict(ctx context.Context, tx *gorm.DB, archiveIDs []int64, excludeTaskID int64) (bool, error) {
	if len(archiveIDs) == 0 {
		return false, nil
	}
	q := tx.WithContext(ctx).Model(&model.BackupTaskArchive{}).
		Joins("JOIN backup_tasks ON backup_tasks.id = backup_task_archives.task_id").
		Where("backup_tasks.enabled = ?", true).
		Where("backup_task_archives.archive_id IN ?", archiveIDs)
	if excludeTaskID > 0 {
		q = q.Where("backup_task_archives.task_id <> ?", excludeTaskID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// DeleteBackupTask 删除备份任务及其关联与阶段。
func (s *Store) DeleteBackupTask(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Delete(&model.BackupTask{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		if err := tx.Where("task_id = ?", id).Delete(&model.BackupTaskArchive{}).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", id).Delete(&model.BackupTaskStage{}).Error; err != nil {
			return err
		}
		return nil
	})
}

// BackupTaskByID 按主键查询备份任务。
func (s *Store) BackupTaskByID(ctx context.Context, id int64) (*model.BackupTask, error) {
	var task model.BackupTask
	err := s.db.WithContext(ctx).First(&task, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// BackupTaskNameExists 判断任务名称是否已被其他任务占用。
func (s *Store) BackupTaskNameExists(ctx context.Context, name string, excludeID int64) (bool, error) {
	q := s.db.WithContext(ctx).Model(&model.BackupTask{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListBackupTasks 分页查询备份任务。
func (s *Store) ListBackupTasks(ctx context.Context, query string, page, pageSize int) ([]model.BackupTask, int64, error) {
	base := func() *gorm.DB {
		q := s.db.WithContext(ctx).Model(&model.BackupTask{})
		if query != "" {
			like := "%" + query + "%"
			q = q.Where("name LIKE ? OR description LIKE ?", like, like)
		}
		return q
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var tasks []model.BackupTask
	offset := (page - 1) * pageSize
	if err := base().Order("id ASC").Offset(offset).Limit(pageSize).Find(&tasks).Error; err != nil {
		return nil, 0, err
	}
	return tasks, total, nil
}

// EnabledBackupTasks 返回全部启用中的备份任务。
func (s *Store) EnabledBackupTasks(ctx context.Context) ([]model.BackupTask, error) {
	var tasks []model.BackupTask
	if err := s.db.WithContext(ctx).Where("enabled = ?", true).Order("id ASC").Find(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, nil
}

// DueBackupTasks 返回已到执行时间的启用任务。
func (s *Store) DueBackupTasks(ctx context.Context, now time.Time) ([]model.BackupTask, error) {
	var tasks []model.BackupTask
	err := s.db.WithContext(ctx).
		Where("enabled = ? AND next_run_at IS NOT NULL AND next_run_at <= ?", true, now.UTC()).
		Order("next_run_at ASC, id ASC").
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// SetBackupTaskNextRun 更新任务下次执行时间，nil 表示清空。
func (s *Store) SetBackupTaskNextRun(ctx context.Context, id int64, nextRun *time.Time) error {
	var value any
	if nextRun != nil {
		utc := nextRun.UTC()
		value = utc
	}
	return s.db.WithContext(ctx).Model(&model.BackupTask{}).
		Where("id = ?", id).
		UpdateColumn("next_run_at", value).Error
}

// SetBackupTaskLastRun 更新任务最近一次触发时间。
func (s *Store) SetBackupTaskLastRun(ctx context.Context, id int64, lastRun time.Time) error {
	return s.db.WithContext(ctx).Model(&model.BackupTask{}).
		Where("id = ?", id).
		UpdateColumn("last_run_at", lastRun.UTC()).Error
}

// BackupTaskArchiveMap 批量查询任务关联的档案库 ID。
func (s *Store) BackupTaskArchiveMap(ctx context.Context, taskIDs []int64) (map[int64][]int64, error) {
	out := make(map[int64][]int64, len(taskIDs))
	if len(taskIDs) == 0 {
		return out, nil
	}
	var rows []model.BackupTaskArchive
	if err := s.db.WithContext(ctx).
		Where("task_id IN ?", taskIDs).
		Order("task_id ASC, archive_id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.TaskID] = append(out[row.TaskID], row.ArchiveID)
	}
	return out, nil
}

// BackupTaskStagesMap 批量查询任务阶段。
func (s *Store) BackupTaskStagesMap(ctx context.Context, taskIDs []int64) (map[int64][]model.BackupTaskStage, error) {
	out := make(map[int64][]model.BackupTaskStage, len(taskIDs))
	if len(taskIDs) == 0 {
		return out, nil
	}
	var rows []model.BackupTaskStage
	if err := s.db.WithContext(ctx).
		Where("task_id IN ?", taskIDs).
		Order("task_id ASC, position ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.TaskID] = append(out[row.TaskID], row)
	}
	return out, nil
}

// ArchivesByIDs 批量查询档案库。
func (s *Store) ArchivesByIDs(ctx context.Context, ids []int64) (map[int64]model.Archive, error) {
	out := make(map[int64]model.Archive, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []model.Archive
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}
