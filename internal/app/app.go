package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/database"
	"gitee.com/eastsirius/alchemist-archive/internal/httpapi"
	bizI18n "gitee.com/eastsirius/alchemist-archive/internal/i18n"
	"gitee.com/eastsirius/alchemist-archive/internal/migrations"
	"gitee.com/eastsirius/alchemist-archive/internal/service"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// App 聚合应用运行时依赖。
type App struct {
	Config  config.Config
	DB      *gorm.DB
	Router  *gin.Engine
	Service *service.Service
}

// New 构建应用（数据库、迁移、服务、路由）。
func New(cfg config.Config, log *slog.Logger) (*App, error) {
	db, err := database.Open(cfg)
	if err != nil {
		return nil, err
	}
	if err := migrations.Run(cfg); err != nil {
		_ = database.Close(db)
		return nil, err
	}
	i18nSvc, err := bizI18n.New(cfg.I18nDefault)
	if err != nil {
		_ = database.Close(db)
		return nil, err
	}

	st := store.New(db)
	_ = st.DeleteExpiredSessions(context.Background(), time.Now().UTC())

	svc, err := service.New(st, cfg, log)
	if err != nil {
		_ = database.Close(db)
		return nil, err
	}
	router := httpapi.New(cfg, svc, i18nSvc, log)
	return &App{Config: cfg, DB: db, Router: router, Service: svc}, nil
}

// Close 释放资源。
func (a *App) Close() error {
	if a.Service != nil {
		a.Service.Close()
	}
	if a.DB == nil {
		return nil
	}
	return database.Close(a.DB)
}
