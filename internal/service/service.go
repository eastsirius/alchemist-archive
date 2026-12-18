package service

import (
	"context"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// Service 聚合业务服务。
type Service struct {
	store   *store.Store
	cfg     config.Config
	backups *BackupManager
}

// New 创建业务服务，并执行档案库备份异常恢复。
func New(st *store.Store, cfg config.Config) *Service {
	s := &Service{store: st, cfg: cfg}
	s.backups = newBackupManager(st)
	s.backups.Recover(context.Background())
	return s
}

// Close 释放后台备份任务等资源。
func (s *Service) Close() {
	if s.backups != nil {
		s.backups.Close()
	}
}

// Mode 返回当前运行模式。
func (s *Service) Mode() string {
	return s.cfg.AppMode
}
