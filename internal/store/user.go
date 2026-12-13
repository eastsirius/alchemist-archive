package store

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

// CountLocalUsers 统计本地账号数量。
func (s *Store) CountLocalUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&model.User{}).
		Where("auth_source = ?", model.AuthSourceLocal).
		Count(&n).Error
	return n, err
}

// UserByID 按主键查询用户。
func (s *Store) UserByID(ctx context.Context, id int64) (*model.User, error) {
	var user model.User
	err := s.db.WithContext(ctx).First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &user, err
}

// UserByUsername 按认证来源与用户名查询用户。
func (s *Store) UserByUsername(ctx context.Context, source, username string) (*model.User, error) {
	var user model.User
	err := s.db.WithContext(ctx).
		Where("auth_source = ? AND username = ?", source, username).
		First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &user, err
}

// CreateUser 创建用户。
func (s *Store) CreateUser(ctx context.Context, user *model.User) error {
	if err := s.db.WithContext(ctx).Create(user).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrUsernameConflict
		}
		return err
	}
	return nil
}

// SaveUser 保存用户全部字段。
func (s *Store) SaveUser(ctx context.Context, user *model.User) error {
	if err := s.db.WithContext(ctx).Save(user).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrUsernameConflict
		}
		return err
	}
	return nil
}

// ListUsers 分页查询用户。
func (s *Store) ListUsers(ctx context.Context, query string, page, pageSize int) ([]model.User, int64, error) {
	base := func() *gorm.DB {
		q := s.db.WithContext(ctx).Model(&model.User{})
		if query != "" {
			like := "%" + query + "%"
			q = q.Where("username LIKE ? OR display_name LIKE ?", like, like)
		}
		return q
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []model.User
	offset := (page - 1) * pageSize
	if err := base().Order("id ASC").Offset(offset).Limit(pageSize).Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

// CountEnabledAdmins 统计可用的本地管理员数量。
func (s *Store) CountEnabledAdmins(ctx context.Context, excludeID int64) (int64, error) {
	q := s.db.WithContext(ctx).Model(&model.User{}).
		Where("auth_source = ? AND is_platform_admin = ? AND is_disabled = ?",
			model.AuthSourceLocal, true, false)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	err := q.Count(&n).Error
	return n, err
}

// UpsertFnOSUser 按飞牛 UID 创建或同步本地用户记录。
func (s *Store) UpsertFnOSUser(ctx context.Context, uid, username string, isAdmin bool) (*model.User, error) {
	var user model.User
	now := time.Now().UTC()

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		lookupErr := tx.Where("auth_source = ? AND external_uid = ?", model.AuthSourceFnOS, uid).
			First(&user).Error
		if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			return lookupErr
		}

		var conflict int64
		if err := tx.Model(&model.User{}).
			Where("auth_source = ? AND username = ? AND (external_uid IS NULL OR external_uid <> ?)",
				model.AuthSourceFnOS, username, uid).
			Count(&conflict).Error; err != nil {
			return err
		}
		if conflict > 0 {
			return ErrUsernameConflict
		}

		if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			user = model.User{
				AuthSource:      model.AuthSourceFnOS,
				ExternalUID:     &uid,
				Username:        username,
				DisplayName:     username,
				IsPlatformAdmin: isAdmin,
				LastLoginAt:     &now,
			}
			if err := tx.Create(&user).Error; err != nil {
				if isUniqueViolation(err) {
					return ErrUsernameConflict
				}
				return err
			}
			return nil
		}

		if user.DisplayName == "" || user.DisplayName == user.Username {
			user.DisplayName = username
		}
		user.Username = username
		user.IsPlatformAdmin = isAdmin
		user.LastLoginAt = &now
		if err := tx.Save(&user).Error; err != nil {
			if isUniqueViolation(err) {
				return ErrUsernameConflict
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}
