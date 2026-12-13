package service

import (
	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// Service 聚合业务服务。
type Service struct {
	store *store.Store
	cfg   config.Config
}

// New 创建业务服务。
func New(st *store.Store, cfg config.Config) *Service {
	return &Service{store: st, cfg: cfg}
}

// Mode 返回当前运行模式。
func (s *Service) Mode() string {
	return s.cfg.AppMode
}
