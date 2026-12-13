package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/auth"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,64}$`)

const maxDisplayNameLength = 128

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < auth.MinPasswordLength {
		return apperr.PasswordTooShort
	}
	return nil
}

func validateUsername(username string) error {
	if strings.TrimSpace(username) == "" {
		return apperr.UsernameRequired
	}
	if !usernamePattern.MatchString(username) {
		return apperr.UsernameInvalid
	}
	return nil
}

func normalizeDisplayName(name, fallback string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = fallback
	}
	if utf8.RuneCountInString(name) > maxDisplayNameLength {
		return "", apperr.NameTooLong
	}
	return name, nil
}

// SetupRequired 判断普通部署模式是否尚未初始化。
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	if s.cfg.AppMode != config.ModeStandalone {
		return false, nil
	}
	n, err := s.store.CountLocalUsers(ctx)
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

// SetupAdmin 创建初始 admin 账号。
func (s *Service) SetupAdmin(ctx context.Context, password, displayName string) (*model.User, error) {
	if s.cfg.AppMode != config.ModeStandalone {
		return nil, apperr.StandaloneOnly
	}
	required, err := s.SetupRequired(ctx)
	if err != nil {
		return nil, err
	}
	if !required {
		return nil, apperr.SetupCompleted
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	displayName, err = normalizeDisplayName(displayName, "admin")
	if err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	user := &model.User{
		AuthSource:      model.AuthSourceLocal,
		Username:        "admin",
		DisplayName:     displayName,
		PasswordHash:    hash,
		IsPlatformAdmin: true,
		LastLoginAt:     &now,
	}
	if err := s.store.CreateUser(ctx, user); err != nil {
		if errors.Is(err, store.ErrUsernameConflict) {
			return nil, apperr.UsernameExists
		}
		return nil, err
	}
	return user, nil
}

// Login 校验本地账号密码。
func (s *Service) Login(ctx context.Context, username, password string) (*model.User, error) {
	if s.cfg.AppMode != config.ModeStandalone {
		return nil, apperr.StandaloneOnly
	}
	user, err := s.store.UserByUsername(ctx, model.AuthSourceLocal, strings.TrimSpace(username))
	if errors.Is(err, store.ErrNotFound) {
		return nil, apperr.InvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if user.IsDisabled {
		return nil, apperr.Disabled
	}
	if !auth.VerifyPassword(user.PasswordHash, password) {
		return nil, apperr.InvalidCredentials
	}
	now := time.Now().UTC()
	user.LastLoginAt = &now
	if err := s.store.SaveUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// NewSession 创建会话并返回原始令牌与 CSRF 令牌。
func (s *Service) NewSession(ctx context.Context, user *model.User, ip, userAgent string) (token, csrf string, err error) {
	raw, hash, err := auth.NewToken()
	if err != nil {
		return "", "", err
	}
	csrf, err = auth.RandomCSRFToken()
	if err != nil {
		return "", "", err
	}
	now := time.Now().UTC()
	sess := &model.Session{
		UserID:     user.ID,
		TokenHash:  hash,
		ExpiresAt:  now.Add(s.cfg.SessionTTL),
		LastSeenAt: now,
		IP:         ip,
		UserAgent:  userAgent,
		CreatedAt:  now,
	}
	if err := s.store.CreateSession(ctx, sess); err != nil {
		return "", "", err
	}
	return raw, csrf, nil
}

// SessionUser 根据令牌解析当前用户。
func (s *Service) SessionUser(ctx context.Context, rawToken string) (*model.User, *model.Session, error) {
	if rawToken == "" {
		return nil, nil, apperr.Unauthorized
	}
	sess, err := s.store.ValidSession(ctx, auth.HashToken(rawToken))
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, apperr.Unauthorized
	}
	if err != nil {
		return nil, nil, err
	}
	user, err := s.store.UserByID(ctx, sess.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, apperr.Unauthorized
	}
	if err != nil {
		return nil, nil, err
	}
	if user.IsDisabled {
		return nil, nil, apperr.Unauthorized
	}
	now := time.Now().UTC()
	if now.Sub(sess.LastSeenAt) > time.Minute {
		_ = s.store.TouchSession(ctx, sess.ID, now)
		sess.LastSeenAt = now
	}
	return user, sess, nil
}

// Logout 删除当前会话。
func (s *Service) Logout(ctx context.Context, tokenHash string) error {
	if s.cfg.AppMode != config.ModeStandalone {
		return apperr.StandaloneOnly
	}
	if tokenHash == "" {
		return nil
	}
	return s.store.DeleteSessionByHash(ctx, tokenHash)
}

// ChangePassword 修改本地账号密码，并注销其它会话。
func (s *Service) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword, keepTokenHash string) error {
	if s.cfg.AppMode != config.ModeStandalone {
		return apperr.StandaloneOnly
	}
	user, err := s.store.UserByID(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return apperr.UserNotFound
	}
	if err != nil {
		return err
	}
	if user.AuthSource != model.AuthSourceLocal {
		return apperr.UserNotEditable
	}
	if !auth.VerifyPassword(user.PasswordHash, oldPassword) {
		return apperr.OldPasswordWrong
	}
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	user.PasswordHash = hash
	if err := s.store.SaveUser(ctx, user); err != nil {
		return err
	}
	return s.store.DeleteSessionsByUserExcept(ctx, userID, keepTokenHash)
}

// FnOSUser 根据网关身份创建或同步飞牛用户。
func (s *Service) FnOSUser(ctx context.Context, uid, username string, isAdmin bool) (*model.User, error) {
	if s.cfg.AppMode != config.ModeFnOS {
		return nil, apperr.FnOSOnly
	}
	uid = strings.TrimSpace(uid)
	username = strings.TrimSpace(username)
	if uid == "" || username == "" {
		return nil, apperr.Unauthorized
	}
	if utf8.RuneCountInString(username) > 64 {
		return nil, apperr.UsernameInvalid
	}
	user, err := s.store.UpsertFnOSUser(ctx, uid, username, isAdmin)
	if errors.Is(err, store.ErrUsernameConflict) {
		return nil, apperr.UsernameExists
	}
	return user, err
}
