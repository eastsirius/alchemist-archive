package config

import (
	"path/filepath"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	t.Setenv("DATA_DIR", "")
	cfg := Defaults()

	if cfg.AppMode != ModeStandalone {
		t.Fatalf("默认模式 = %q, want %q", cfg.AppMode, ModeStandalone)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("默认监听地址 = %q", cfg.HTTPAddr)
	}
	if cfg.DBPath != filepath.Join("/data", "db", "archive.db") {
		t.Fatalf("默认数据库路径 = %q", cfg.DBPath)
	}
	if cfg.SessionTTL != 168*time.Hour {
		t.Fatalf("默认会话时长 = %v", cfg.SessionTTL)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		ok     bool
	}{
		{name: "默认配置合法", mutate: func(*Config) {}, ok: true},
		{name: "非法模式", mutate: func(c *Config) { c.AppMode = "bad" }, ok: false},
		{name: "飞牛模式缺少 Socket", mutate: func(c *Config) {
			c.AppMode = ModeFnOS
			c.AppSocket = ""
		}, ok: false},
		{name: "普通部署缺少监听地址", mutate: func(c *Config) { c.HTTPAddr = "" }, ok: false},
		{name: "缺少数据库路径", mutate: func(c *Config) { c.DBPath = "" }, ok: false},
		{name: "会话时长非法", mutate: func(c *Config) { c.SessionTTL = 0 }, ok: false},
		{name: "默认语言为空", mutate: func(c *Config) { c.I18nDefault = "" }, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Defaults()
			tt.mutate(&cfg)
			err := cfg.Validate()
			if tt.ok && err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if !tt.ok && err == nil {
				t.Fatal("Validate() 期望返回错误")
			}
		})
	}
}

func TestLoadEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	t.Setenv("APP_MODE", ModeFnOS)
	t.Setenv("APP_SOCKET", filepath.Join(dir, "app.sock"))
	t.Setenv("SESSION_TTL", "2h")

	cfg, err := Load("1.2.3")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Version != "1.2.3" {
		t.Fatalf("Version = %q", cfg.Version)
	}
	if cfg.AppMode != ModeFnOS {
		t.Fatalf("AppMode = %q", cfg.AppMode)
	}
	if cfg.DBPath != filepath.Join(dir, "db", "archive.db") {
		t.Fatalf("DBPath = %q", cfg.DBPath)
	}
	if cfg.SessionTTL != 2*time.Hour {
		t.Fatalf("SessionTTL = %v", cfg.SessionTTL)
	}
}
