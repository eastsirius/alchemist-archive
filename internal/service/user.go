package service

import (
	"context"
	"errors"
	"strings"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/auth"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// ListUsers 分页查询用户。
func (s *Service) ListUsers(ctx context.Context, query string, page, pageSize int) ([]model.User, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return s.store.ListUsers(ctx, strings.TrimSpace(query), page, pageSize)
}

// CreateLocalUser 创建本地账号。
func (s *Service) CreateLocalUser(ctx context.Context, username, displayName, password string, isAdmin bool) (*model.User, error) {
	if s.cfg.AppMode != config.ModeStandalone {
		return nil, apperr.StandaloneOnly
	}
	username = strings.TrimSpace(username)
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	displayName, err := normalizeDisplayName(displayName, username)
	if err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	user := &model.User{
		AuthSource:      model.AuthSourceLocal,
		Username:        username,
		DisplayName:     displayName,
		PasswordHash:    hash,
		IsPlatformAdmin: isAdmin,
	}
	if err := s.store.CreateUser(ctx, user); err != nil {
		if errors.Is(err, store.ErrUsernameConflict) {
			return nil, apperr.UsernameExists
		}
		return nil, err
	}
	return user, nil
}

// UpdateUser 修改用户显示名、角色或禁用状态。
func (s *Service) UpdateUser(ctx context.Context, actor *model.User, id int64, displayName *string, isAdmin, isDisabled *bool) (*model.User, error) {
	target, err := s.store.UserByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, apperr.UserNotFound
	}
	if err != nil {
		return nil, err
	}

	if target.AuthSource == model.AuthSourceFnOS {
		if displayName != nil || isAdmin != nil {
			return nil, apperr.UserNotEditable
		}
		if isDisabled != nil {
			if target.IsPlatformAdmin && *isDisabled {
				return nil, apperr.UserNotEditable
			}
			target.IsDisabled = *isDisabled
		}
		if err := s.store.SaveUser(ctx, target); err != nil {
			return nil, err
		}
		return target, nil
	}

	if isDisabled != nil && *isDisabled && target.ID == actor.ID {
		return nil, apperr.CannotDisableSelf
	}

	losesAdmin := target.IsPlatformAdmin &&
		((isAdmin != nil && !*isAdmin) || (isDisabled != nil && *isDisabled))
	if losesAdmin {
		remaining, err := s.store.CountEnabledAdmins(ctx, target.ID)
		if err != nil {
			return nil, err
		}
		if remaining == 0 {
			return nil, apperr.LastAdmin
		}
	}

	if displayName != nil {
		name, err := normalizeDisplayName(*displayName, target.Username)
		if err != nil {
			return nil, err
		}
		target.DisplayName = name
	}
	if isAdmin != nil {
		target.IsPlatformAdmin = *isAdmin
	}
	if isDisabled != nil {
		target.IsDisabled = *isDisabled
	}

	if err := s.store.SaveUser(ctx, target); err != nil {
		return nil, err
	}
	return target, nil
}

// ResetPassword 管理员重置本地账号密码，并注销该用户全部会话。
func (s *Service) ResetPassword(ctx context.Context, id int64, password string) error {
	if s.cfg.AppMode != config.ModeStandalone {
		return apperr.StandaloneOnly
	}
	target, err := s.store.UserByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return apperr.UserNotFound
	}
	if err != nil {
		return err
	}
	if target.AuthSource != model.AuthSourceLocal {
		return apperr.UserNotEditable
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	target.PasswordHash = hash
	if err := s.store.SaveUser(ctx, target); err != nil {
		return err
	}
	return s.store.DeleteSessionsByUser(ctx, target.ID)
}
