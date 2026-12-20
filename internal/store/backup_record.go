package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

// BackupRunStats 是执行记录的关联统计。
type BackupRunStats struct {
	ArchiveCount int64
	RecordCount  int64
}

// CreateBackupRun 创建任务执行记录。
func (s *Store) CreateBackupRun(ctx context.Context, run *model.BackupRun) error {
	return s.db.WithContext(ctx).Create(run).Error
}

// UpdateBackupRunCompletion 更新执行记录结束状态。
func (s *Store) UpdateBackupRunCompletion(ctx context.Context, id int64, status, errorMessage string, finishedAt time.Time) error {
	finished := finishedAt.UTC()
	return s.db.WithContext(ctx).Model(&model.BackupRun{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":        status,
			"error_message": errorMessage,
			"finished_at":   finished,
		}).Error
}

// BackupRunByID 按主键查询执行记录。
func (s *Store) BackupRunByID(ctx context.Context, id int64) (*model.BackupRun, error) {
	var run model.BackupRun
	err := s.db.WithContext(ctx).First(&run, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// ListBackupRuns 分页查询执行记录。
func (s *Store) ListBackupRuns(ctx context.Context, query, status string, page, pageSize int) ([]model.BackupRun, int64, error) {
	base := func() *gorm.DB {
		q := s.db.WithContext(ctx).Model(&model.BackupRun{})
		if query != "" {
			like := "%" + query + "%"
			q = q.Where("task_name LIKE ?", like)
		}
		if status != "" {
			q = q.Where("status = ?", status)
		}
		return q
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var runs []model.BackupRun
	offset := (page - 1) * pageSize
	if err := base().Order("started_at DESC, id DESC").Offset(offset).Limit(pageSize).Find(&runs).Error; err != nil {
		return nil, 0, err
	}
	return runs, total, nil
}

// BackupRunStatsByIDs 批量统计执行记录的关联档案库与备份记录数量。
func (s *Store) BackupRunStatsByIDs(ctx context.Context, runIDs []int64) (map[int64]BackupRunStats, error) {
	out := make(map[int64]BackupRunStats, len(runIDs))
	if len(runIDs) == 0 {
		return out, nil
	}
	type countRow struct {
		RunID int64
		Count int64
	}
	var archiveRows []countRow
	if err := s.db.WithContext(ctx).
		Model(&model.BackupRunArchive{}).
		Select("run_id, COUNT(*) AS count").
		Where("run_id IN ?", runIDs).
		Group("run_id").
		Scan(&archiveRows).Error; err != nil {
		return nil, err
	}
	var recordRows []countRow
	if err := s.db.WithContext(ctx).
		Model(&model.BackupRunArchiveRecord{}).
		Select("run_id, COUNT(*) AS count").
		Where("run_id IN ?", runIDs).
		Group("run_id").
		Scan(&recordRows).Error; err != nil {
		return nil, err
	}
	for _, row := range archiveRows {
		stats := out[row.RunID]
		stats.ArchiveCount = row.Count
		out[row.RunID] = stats
	}
	for _, row := range recordRows {
		stats := out[row.RunID]
		stats.RecordCount = row.Count
		out[row.RunID] = stats
	}
	return out, nil
}

// CreateBackupRunArchives 批量创建执行关联档案库记录。
func (s *Store) CreateBackupRunArchives(ctx context.Context, rows []model.BackupRunArchive) error {
	if len(rows) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Create(&rows).Error
}

// UpdateBackupRunArchiveResult 更新执行关联档案库结果。
func (s *Store) UpdateBackupRunArchiveResult(ctx context.Context, id int64, status, errorMessage string) error {
	return s.db.WithContext(ctx).Model(&model.BackupRunArchive{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":        status,
			"error_message": errorMessage,
		}).Error
}

// BackupRunArchivesByRunID 查询执行记录关联档案库。
func (s *Store) BackupRunArchivesByRunID(ctx context.Context, runID int64) ([]model.BackupRunArchive, error) {
	var rows []model.BackupRunArchive
	if err := s.db.WithContext(ctx).
		Where("run_id = ?", runID).
		Order("position ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// CreateBackupRunArchiveRecords 批量创建执行记录下的档案库备份记录快照。
func (s *Store) CreateBackupRunArchiveRecords(ctx context.Context, rows []model.BackupRunArchiveRecord) error {
	if len(rows) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Create(&rows).Error
}

// BackupRunArchiveRecordsByRunID 查询执行记录下的档案库备份记录快照。
func (s *Store) BackupRunArchiveRecordsByRunID(ctx context.Context, runID int64) ([]model.BackupRunArchiveRecord, error) {
	var rows []model.BackupRunArchiveRecord
	if err := s.db.WithContext(ctx).
		Where("run_id = ?", runID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// MarkRunningBackupRunsFailed 将异常中断遗留的执行记录标记为失败。
func (s *Store) MarkRunningBackupRunsFailed(ctx context.Context, now time.Time, message string) error {
	finished := now.UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.BackupRun{}).
			Where("status = ?", model.BackupRunStatusRunning).
			Updates(map[string]any{
				"status":        model.BackupRunStatusFailed,
				"finished_at":   finished,
				"error_message": message,
			}).Error; err != nil {
			return err
		}
		return tx.Model(&model.BackupRunArchive{}).
			Where("status = ?", model.BackupRunArchiveStatusPending).
			Updates(map[string]any{
				"status":        model.BackupRunArchiveStatusFailed,
				"error_message": message,
			}).Error
	})
}

// DeleteBackupRunsBefore 删除早于截止时间的执行记录及子表数据。
func (s *Store) DeleteBackupRunsBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	var deleted int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var runIDs []int64
		if err := tx.Model(&model.BackupRun{}).
			Where("started_at < ?", cutoff.UTC()).
			Pluck("id", &runIDs).Error; err != nil {
			return err
		}
		if len(runIDs) == 0 {
			return nil
		}
		if err := tx.Where("run_id IN ?", runIDs).Delete(&model.BackupRunArchiveRecord{}).Error; err != nil {
			return err
		}
		if err := tx.Where("run_id IN ?", runIDs).Delete(&model.BackupRunArchive{}).Error; err != nil {
			return err
		}
		res := tx.Where("id IN ?", runIDs).Delete(&model.BackupRun{})
		if res.Error != nil {
			return res.Error
		}
		deleted = res.RowsAffected
		return nil
	})
	return deleted, err
}
