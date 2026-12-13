package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

// CreateSession 创建会话。
func (s *Store) CreateSession(ctx context.Context, sess *model.Session) error {
	return s.db.WithContext(ctx).Create(sess).Error
}

// ValidSession 查询未过期的会话。
func (s *Store) ValidSession(ctx context.Context, tokenHash string) (*model.Session, error) {
	var sess model.Session
	err := s.db.WithContext(ctx).
		Where("token_hash = ? AND expires_at > ?", tokenHash, time.Now().UTC()).
		First(&sess).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &sess, err
}

// TouchSession 更新会话最近活跃时间。
func (s *Store) TouchSession(ctx context.Context, id int64, at time.Time) error {
	return s.db.WithContext(ctx).Model(&model.Session{}).
		Where("id = ?", id).
		Update("last_seen_at", at).Error
}

// DeleteSessionByHash 删除指定会话。
func (s *Store) DeleteSessionByHash(ctx context.Context, tokenHash string) error {
	return s.db.WithContext(ctx).
		Where("token_hash = ?", tokenHash).
		Delete(&model.Session{}).Error
}

// DeleteSessionsByUser 删除用户的全部会话。
func (s *Store) DeleteSessionsByUser(ctx context.Context, userID int64) error {
	return s.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Delete(&model.Session{}).Error
}

// DeleteSessionsByUserExcept 删除用户除指定令牌外的全部会话。
func (s *Store) DeleteSessionsByUserExcept(ctx context.Context, userID int64, keepTokenHash string) error {
	return s.db.WithContext(ctx).
		Where("user_id = ? AND token_hash <> ?", userID, keepTokenHash).
		Delete(&model.Session{}).Error
}

// DeleteExpiredSessions 删除已过期会话。
func (s *Store) DeleteExpiredSessions(ctx context.Context, before time.Time) error {
	return s.db.WithContext(ctx).
		Where("expires_at <= ?", before).
		Delete(&model.Session{}).Error
}
