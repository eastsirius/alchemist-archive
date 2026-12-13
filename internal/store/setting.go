package store

import (
	"context"
	"time"

	"gorm.io/gorm"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

// ListSettings 返回全部全局配置。
func (s *Store) ListSettings(ctx context.Context) (map[string]string, error) {
	var rows []model.AppSetting
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Key] = row.Value
	}
	return out, nil
}

// SetSettings 批量保存全局配置。
func (s *Store) SetSettings(ctx context.Context, values map[string]string, userID int64) error {
	now := time.Now().UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			row := model.AppSetting{
				Key:       key,
				Value:     value,
				UpdatedBy: userID,
				UpdatedAt: now,
			}
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
