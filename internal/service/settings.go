package service

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
)

const (
	SettingAppName       = "app_name"
	SettingArchiveRoot   = "archive_root"
	SettingRetentionDays = "retention_days"
)

// Settings 是全局配置。
type Settings struct {
	AppName       string `json:"app_name"`
	ArchiveRoot   string `json:"archive_root"`
	RetentionDays int    `json:"retention_days"`
}

// DefaultSettings 返回全局配置默认值。
func DefaultSettings() Settings {
	return Settings{
		AppName:       "炼金术师的档案室",
		ArchiveRoot:   "/data/archives",
		RetentionDays: 90,
	}
}

// GetSettings 读取全局配置，未配置项使用默认值。
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	rows, err := s.store.ListSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	out := DefaultSettings()
	if value, ok := rows[SettingAppName]; ok && strings.TrimSpace(value) != "" {
		out.AppName = value
	}
	if value, ok := rows[SettingArchiveRoot]; ok && strings.TrimSpace(value) != "" {
		out.ArchiveRoot = value
	}
	if value, ok := rows[SettingRetentionDays]; ok {
		if days, err := strconv.Atoi(value); err == nil && days > 0 {
			out.RetentionDays = days
		}
	}
	return out, nil
}

// UpdateSettings 校验并保存全局配置。
func (s *Service) UpdateSettings(ctx context.Context, actorID int64, in Settings) (Settings, error) {
	in.AppName = strings.TrimSpace(in.AppName)
	in.ArchiveRoot = strings.TrimSpace(in.ArchiveRoot)

	if in.AppName == "" || utf8.RuneCountInString(in.AppName) > 64 {
		return Settings{}, apperr.InvalidSetting
	}
	if in.ArchiveRoot == "" || utf8.RuneCountInString(in.ArchiveRoot) > 512 ||
		!strings.HasPrefix(in.ArchiveRoot, "/") {
		return Settings{}, apperr.InvalidSetting
	}
	if in.RetentionDays < 1 || in.RetentionDays > 3650 {
		return Settings{}, apperr.InvalidSetting
	}

	values := map[string]string{
		SettingAppName:       in.AppName,
		SettingArchiveRoot:   in.ArchiveRoot,
		SettingRetentionDays: strconv.Itoa(in.RetentionDays),
	}
	if err := s.store.SetSettings(ctx, values, actorID); err != nil {
		return Settings{}, err
	}
	return in, nil
}
