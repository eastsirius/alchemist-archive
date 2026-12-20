package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// Service 聚合业务服务。
type Service struct {
	store   *store.Store
	cfg     config.Config
	backups *BackupManager
	tasks   *TaskScheduler
	cleaner *backupRecordCleaner
	log     *slog.Logger
}

// New 创建业务服务，初始化全局备份目录、调度器并执行档案库备份异常恢复。
func New(st *store.Store, cfg config.Config, log *slog.Logger) (*Service, error) {
	if log == nil {
		log = slog.Default()
	}
	if err := ensureBackupRoot(cfg.BackupRoot); err != nil {
		return nil, err
	}
	s := &Service{store: st, cfg: cfg, log: log}
	if err := st.MarkRunningBackupRunsFailed(context.Background(), time.Now().UTC(), "服务异常中断"); err != nil {
		log.Warn("恢复中断的备份执行记录失败", "error", err)
	}
	s.backups = newBackupManager(st, cfg.BackupRoot)
	s.backups.Recover(context.Background())
	s.tasks = newTaskScheduler(s)
	s.tasks.Start()
	s.cleaner = newBackupRecordCleaner(s)
	s.cleaner.Start()
	return s, nil
}

func ensureBackupRoot(root string) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("创建全局备份目录失败: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("全局备份目录不可用: %s", root)
	}
	probe, err := os.CreateTemp(root, ".archive-write-check-*")
	if err != nil {
		return fmt.Errorf("全局备份目录不可写: %w", err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

func (s *Service) archiveBackupDir(id int64) string {
	return filepath.Join(s.cfg.BackupRoot, strconv.FormatInt(id, 10))
}

func (s *Service) wakeTaskScheduler() {
	if s.tasks != nil {
		s.tasks.Wake()
	}
}

func (s *Service) wakeRecordCleaner() {
	if s.cleaner != nil {
		s.cleaner.Wake()
	}
}

// Close 停止调度器、释放后台备份任务等资源。
func (s *Service) Close() {
	if s.tasks != nil {
		s.tasks.Close()
	}
	if s.cleaner != nil {
		s.cleaner.Close()
	}
	if s.backups != nil {
		s.backups.Close()
	}
}

// Mode 返回当前运行模式。
func (s *Service) Mode() string {
	return s.cfg.AppMode
}
