package service

import (
	"context"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/backup"
)

type backupRecordCleaner struct {
	svc    *Service
	wakeCh chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	doneCh chan struct{}
}

func newBackupRecordCleaner(svc *Service) *backupRecordCleaner {
	return &backupRecordCleaner{
		svc:    svc,
		wakeCh: make(chan struct{}, 1),
		doneCh: make(chan struct{}),
	}
}

func (c *backupRecordCleaner) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	c.ctx = ctx
	c.cancel = cancel
	go c.loop(ctx)
}

func (c *backupRecordCleaner) Wake() {
	select {
	case c.wakeCh <- struct{}{}:
	default:
	}
}

func (c *backupRecordCleaner) Close() {
	if c.cancel != nil {
		c.cancel()
	}
	<-c.doneCh
}

func (c *backupRecordCleaner) loop(ctx context.Context) {
	defer close(c.doneCh)
	c.runOnce(ctx)

	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.runOnce(ctx)
		case <-c.wakeCh:
			c.runOnce(ctx)
		}
	}
}

func (c *backupRecordCleaner) runOnce(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	settings, err := c.svc.GetSettings(ctx)
	if err != nil {
		if ctx.Err() == nil {
			c.svc.log.Warn("读取备份记录保存天数失败", "error", err)
		}
		return
	}
	cutoff := time.Now().UTC().Add(-time.Duration(settings.RetentionDays) * 24 * time.Hour)
	if err := c.svc.cleanupBackupRecordsAt(ctx, cutoff); err != nil && ctx.Err() == nil {
		c.svc.log.Warn("清理过期备份记录失败", "error", err)
	}
}

func (s *Service) cleanupBackupRecordsAt(ctx context.Context, cutoff time.Time) error {
	deletedRuns, err := s.store.DeleteBackupRunsBefore(ctx, cutoff)
	if err != nil {
		return err
	}
	if deletedRuns > 0 {
		s.log.Info("已清理过期独立备份记录", "deleted_runs", deletedRuns)
	}

	archives, err := s.store.AllArchives(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for _, archive := range archives {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if s.backups.IsRunning(archive.ID) || s.backups.IsDeleting(archive.ID) {
			continue
		}
		dir := s.archiveBackupDir(archive.ID)
		if !backup.RepoExists(dir) {
			continue
		}
		repo, err := backup.OpenRepo(dir)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := repo.EnsureUpgraded(); err != nil {
			_ = repo.Close()
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if _, err := repo.DeleteBackupOperationLogsBefore(cutoff); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			s.log.Warn("清理档案库过期备份记录失败", "archive_id", archive.ID, "error", err)
		}
		_ = repo.Close()
	}
	return firstErr
}
