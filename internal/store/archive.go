package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

var (
	// ErrArchiveNameConflict 表示档案库名称重复。
	ErrArchiveNameConflict = errors.New("archive name conflict")
	// ErrArchiveBackupDirConflict 表示备份目录已被占用。
	ErrArchiveBackupDirConflict = errors.New("archive backup dir conflict")
)

// CreateArchive 创建档案库。
func (s *Store) CreateArchive(ctx context.Context, archive *model.Archive) error {
	if err := s.db.WithContext(ctx).Create(archive).Error; err != nil {
		if isUniqueViolation(err) {
			if s.archiveBackupDirExists(ctx, archive.BackupDir, 0) {
				return ErrArchiveBackupDirConflict
			}
			return ErrArchiveNameConflict
		}
		return err
	}
	return nil
}

// SaveArchive 保存档案库全部字段。
func (s *Store) SaveArchive(ctx context.Context, archive *model.Archive) error {
	if err := s.db.WithContext(ctx).Save(archive).Error; err != nil {
		if isUniqueViolation(err) {
			if s.archiveBackupDirExists(ctx, archive.BackupDir, archive.ID) {
				return ErrArchiveBackupDirConflict
			}
			return ErrArchiveNameConflict
		}
		return err
	}
	return nil
}

func (s *Store) archiveBackupDirExists(ctx context.Context, backupDir string, excludeID int64) bool {
	q := s.db.WithContext(ctx).Model(&model.Archive{}).Where("backup_dir = ?", backupDir)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false
	}
	return n > 0
}

// ArchiveByID 按主键查询档案库。
func (s *Store) ArchiveByID(ctx context.Context, id int64) (*model.Archive, error) {
	var archive model.Archive
	err := s.db.WithContext(ctx).First(&archive, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &archive, err
}

// AllArchives 返回全部档案库。
func (s *Store) AllArchives(ctx context.Context) ([]model.Archive, error) {
	var archives []model.Archive
	if err := s.db.WithContext(ctx).Order("id ASC").Find(&archives).Error; err != nil {
		return nil, err
	}
	return archives, nil
}

// ArchiveNameExists 判断名称是否已被其他档案库占用。
func (s *Store) ArchiveNameExists(ctx context.Context, name string, excludeID int64) (bool, error) {
	q := s.db.WithContext(ctx).Model(&model.Archive{}).Where("name = ?", name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n > 0, nil
}

// ListArchives 分页查询档案库。
func (s *Store) ListArchives(ctx context.Context, query string, page, pageSize int) ([]model.Archive, int64, error) {
	base := func() *gorm.DB {
		q := s.db.WithContext(ctx).Model(&model.Archive{})
		if query != "" {
			like := "%" + query + "%"
			q = q.Where("name LIKE ? OR description LIKE ? OR data_dir LIKE ?", like, like, like)
		}
		return q
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var archives []model.Archive
	offset := (page - 1) * pageSize
	if err := base().Order("id ASC").Offset(offset).Limit(pageSize).Find(&archives).Error; err != nil {
		return nil, 0, err
	}
	return archives, total, nil
}

// DeleteArchive 删除档案库记录。
func (s *Store) DeleteArchive(ctx context.Context, id int64) error {
	res := s.db.WithContext(ctx).Delete(&model.Archive{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateArchiveBackupResult 更新最近一次备份结果。
func (s *Store) UpdateArchiveBackupResult(ctx context.Context, id int64, version int64, status, errMsg string, at time.Time) error {
	return s.db.WithContext(ctx).Model(&model.Archive{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"last_version":       version,
			"last_backup_at":     at.UTC(),
			"last_backup_status": status,
			"last_backup_error":  errMsg,
			"updated_at":         at.UTC(),
		}).Error
}

// ResetArchiveBackupState 重置档案库最近备份状态（用于删除全部版本）。
func (s *Store) ResetArchiveBackupState(ctx context.Context, id int64) error {
	now := time.Now().UTC()
	return s.db.WithContext(ctx).Model(&model.Archive{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"last_version":       0,
			"last_backup_at":     nil,
			"last_backup_status": "",
			"last_backup_error":  "",
			"updated_at":         now,
		}).Error
}

// SyncArchiveLatestVersion 同步档案库最新版本信息（用于删除最新版本后回退）。
func (s *Store) SyncArchiveLatestVersion(ctx context.Context, id, version int64, at time.Time) error {
	now := time.Now().UTC()
	return s.db.WithContext(ctx).Model(&model.Archive{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"last_version":       version,
			"last_backup_at":     at.UTC(),
			"last_backup_status": model.BackupStatusSuccess,
			"last_backup_error":  "",
			"updated_at":         now,
		}).Error
}
