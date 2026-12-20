package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	ModeStandalone = "standalone"
	ModeFnOS       = "fnos"
)

// Config 是应用运行配置。环境变量优先于配置文件，配置文件优先于默认值。
type Config struct {
	Version      string        `yaml:"-"`
	AppMode      string        `yaml:"app_mode"`
	HTTPAddr     string        `yaml:"http_addr"`
	AppSocket    string        `yaml:"app_socket"`
	DataDir      string        `yaml:"data_dir"`
	DBPath       string        `yaml:"db_path"`
	BackupRoot   string        `yaml:"backup_root"`
	SessionTTL   time.Duration `yaml:"session_ttl"`
	CookieSecure bool          `yaml:"cookie_secure"`
	LogLevel     string        `yaml:"log_level"`
	LogFormat    string        `yaml:"log_format"`
	I18nDefault  string        `yaml:"i18n_default"`
	DevFnOSHTTP  string        `yaml:"dev_fnos_http_addr"`
}

// Defaults 返回默认配置。
func Defaults() Config {
	dataDir := env("DATA_DIR", "/data")
	return Config{
		AppMode:     ModeStandalone,
		HTTPAddr:    ":8080",
		AppSocket:   "/run/archive/app.sock",
		DataDir:     dataDir,
		DBPath:      filepath.Join(dataDir, "db", "archive.db"),
		BackupRoot:  filepath.Join(dataDir, "backups"),
		SessionTTL:  168 * time.Hour,
		LogLevel:    "info",
		LogFormat:   "json",
		I18nDefault: "zh-CN",
	}
}

// Load 加载配置。version 由构建注入。
func Load(version string) (Config, error) {
	cfg := Defaults()
	cfg.Version = version

	if path := os.Getenv("ARCHIVE_CONFIG"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return cfg, fmt.Errorf("读取配置文件失败: %w", err)
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return cfg, fmt.Errorf("解析配置文件失败: %w", err)
		}
	}

	applyEnv(&cfg)
	if cfg.DBPath == "" {
		cfg.DBPath = filepath.Join(cfg.DataDir, "db", "archive.db")
	}
	cfg.BackupRoot = strings.TrimSpace(cfg.BackupRoot)
	if cfg.AppMode == ModeFnOS {
		// 飞牛应用模式下备份目录固定放在应用数据目录内。
		cfg.BackupRoot = filepath.Join(cfg.DataDir, "backups")
	} else if cfg.BackupRoot == "" {
		cfg.BackupRoot = filepath.Join(cfg.DataDir, "backups")
	}
	cfg.BackupRoot = filepath.Clean(cfg.BackupRoot)
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Validate 校验配置。
func (c Config) Validate() error {
	switch c.AppMode {
	case ModeStandalone, ModeFnOS:
	default:
		return fmt.Errorf("APP_MODE 无效: %q，只能是 %s 或 %s", c.AppMode, ModeStandalone, ModeFnOS)
	}
	if c.DBPath == "" {
		return fmt.Errorf("必须配置 DB_PATH")
	}
	if c.BackupRoot == "" || !filepath.IsAbs(c.BackupRoot) || filepath.Dir(c.BackupRoot) == c.BackupRoot {
		return fmt.Errorf("BACKUP_ROOT 必须是有效的绝对目录路径")
	}
	if c.SessionTTL <= 0 {
		return fmt.Errorf("SESSION_TTL 必须大于 0")
	}
	if c.I18nDefault == "" {
		return fmt.Errorf("I18N_DEFAULT 不能为空")
	}
	if c.AppMode == ModeStandalone && c.HTTPAddr == "" {
		return fmt.Errorf("普通部署模式必须配置 HTTP_ADDR")
	}
	if c.AppMode == ModeFnOS && c.AppSocket == "" {
		return fmt.Errorf("飞牛模式必须配置 APP_SOCKET")
	}
	return nil
}

func applyEnv(c *Config) {
	setString(&c.AppMode, "APP_MODE")
	setString(&c.HTTPAddr, "HTTP_ADDR")
	setString(&c.AppSocket, "APP_SOCKET")
	setString(&c.DataDir, "DATA_DIR")
	setString(&c.DBPath, "DB_PATH")
	setString(&c.BackupRoot, "BACKUP_ROOT")
	setString(&c.LogLevel, "LOG_LEVEL")
	setString(&c.LogFormat, "LOG_FORMAT")
	setString(&c.I18nDefault, "I18N_DEFAULT")
	setString(&c.DevFnOSHTTP, "DEV_FNOS_HTTP_ADDR")
	setBool(&c.CookieSecure, "COOKIE_SECURE")
	if v := os.Getenv("SESSION_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.SessionTTL = d
		}
	}
}

func setString(dst *string, key string) {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		*dst = v
	}
}

func setBool(dst *bool, key string) {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			*dst = b
		}
	}
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
