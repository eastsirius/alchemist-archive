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
	SettingRetentionDays = "retention_days"
)

// Settings 是可修改的全局配置。
type Settings struct {
	AppName       string `json:"app_name"`
	RetentionDays int    `json:"retention_days"`
}

// SettingsView 是全局配置接口视图，backup_root 为只读展示项。
type SettingsView struct {
	Settings
	BackupRoot string `json:"backup_root"`
}

// DefaultSettings 返回全局配置默认值。
func DefaultSettings() Settings {
	return Settings{
		AppName:       "炼金术师的档案室",
		RetentionDays: 90,
	}
}

// GetSettings 读取全局配置，未配置项使用默认值。
func (s *Service) GetSettings(ctx context.Context) (SettingsView, error) {
	rows, err := s.store.ListSettings(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	out := DefaultSettings()
	if value, ok := rows[SettingAppName]; ok && strings.TrimSpace(value) != "" {
		out.AppName = value
	}
	if value, ok := rows[SettingRetentionDays]; ok {
		if days, err := strconv.Atoi(value); err == nil && days > 0 {
			out.RetentionDays = days
		}
	}
	return SettingsView{Settings: out, BackupRoot: s.cfg.BackupRoot}, nil
}

// UpdateSettings 校验并保存全局配置。
func (s *Service) UpdateSettings(ctx context.Context, actorID int64, in Settings) (SettingsView, error) {
	in.AppName = strings.TrimSpace(in.AppName)

	if in.AppName == "" || utf8.RuneCountInString(in.AppName) > 64 {
		return SettingsView{}, apperr.InvalidSetting
	}
	if in.RetentionDays < 1 || in.RetentionDays > 3650 {
		return SettingsView{}, apperr.InvalidSetting
	}

	values := map[string]string{
		SettingAppName:       in.AppName,
		SettingRetentionDays: strconv.Itoa(in.RetentionDays),
	}
	if err := s.store.SetSettings(ctx, values, actorID); err != nil {
		return SettingsView{}, err
	}
	return SettingsView{Settings: in, BackupRoot: s.cfg.BackupRoot}, nil
}
