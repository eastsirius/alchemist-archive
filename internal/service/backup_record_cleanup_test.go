package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/config"
	"gitee.com/eastsirius/alchemist-archive/internal/database"
	"gitee.com/eastsirius/alchemist-archive/internal/migrations"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

func newBackupRecordTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.DataDir = dir
	cfg.DBPath = filepath.Join(dir, "db", "archive.db")
	cfg.BackupRoot = filepath.Join(dir, "backups")
	cfg.SessionTTL = time.Hour
	cfg.Version = "test"

	db, err := database.Open(cfg)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	if err := migrations.Run(cfg); err != nil {
		t.Fatalf("执行迁移失败: %v", err)
	}
	st := store.New(db)
	svc := &Service{
		store: st,
		cfg:   cfg,
		log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	svc.backups = newBackupManager(st, cfg.BackupRoot)
	t.Cleanup(func() { _ = database.Close(db) })
	return svc, st
}

func TestCleanupBackupRecordsAt(t *testing.T) {
	svc, st := newBackupRecordTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	old := now.Add(-400 * 24 * time.Hour)
	recent := now.Add(-10 * 24 * time.Hour)

	archive := &model.Archive{Name: "清理测试", DataDir: t.TempDir(), CreatedAt: now, UpdatedAt: now}
	if err := st.CreateArchive(ctx, archive); err != nil {
		t.Fatalf("创建档案库失败: %v", err)
	}
	backupDir := svc.archiveBackupDir(archive.ID)
	if err := backup.InitRepo(backupDir); err != nil {
		t.Fatalf("初始化备份库失败: %v", err)
	}
	repo, err := backup.OpenRepo(backupDir)
	if err != nil {
		t.Fatalf("打开备份库失败: %v", err)
	}
	for _, log := range []backup.LogInput{
		{OpType: backup.OpArchiveCreate, Status: backup.StatusSuccess, CreatedAt: old},
		{OpType: backup.OpBackupCreate, Status: backup.StatusSuccess, CreatedAt: old},
		{OpType: backup.OpBackupDelete, Status: backup.StatusSuccess, CreatedAt: old},
		{OpType: backup.OpBackupCreate, Status: backup.StatusSuccess, CreatedAt: recent},
	} {
		if err := repo.AppendOperationLog(log); err != nil {
			t.Fatalf("写入操作日志失败: %v", err)
		}
	}
	_ = repo.Close()

	oldRun := &model.BackupRun{TaskID: 1, TaskName: "旧任务", Status: model.BackupRunStatusSuccess, StartedAt: old, CreatedAt: old}
	if err := st.CreateBackupRun(ctx, oldRun); err != nil {
		t.Fatalf("创建旧执行记录失败: %v", err)
	}
	oldArchive := []model.BackupRunArchive{{RunID: oldRun.ID, ArchiveID: archive.ID, ArchiveName: archive.Name, Position: 1, Status: model.BackupRunArchiveStatusSuccess}}
	if err := st.CreateBackupRunArchives(ctx, oldArchive); err != nil {
		t.Fatalf("创建旧关联档案库失败: %v", err)
	}
	if err := st.CreateBackupRunArchiveRecords(ctx, []model.BackupRunArchiveRecord{{
		RunID: oldRun.ID, ArchiveID: archive.ID, Action: model.BackupRecordActionCreate, Status: backup.StatusSuccess,
		TriggerType: backup.TriggerScheduled, VersionsJSON: "[]", DetailJSON: "{}", CreatedAt: old,
	}}); err != nil {
		t.Fatalf("创建旧快照失败: %v", err)
	}

	newRun := &model.BackupRun{TaskID: 2, TaskName: "新任务", Status: model.BackupRunStatusSuccess, StartedAt: recent, CreatedAt: recent}
	if err := st.CreateBackupRun(ctx, newRun); err != nil {
		t.Fatalf("创建新执行记录失败: %v", err)
	}
	newArchive := []model.BackupRunArchive{{RunID: newRun.ID, ArchiveID: archive.ID, ArchiveName: archive.Name, Position: 1, Status: model.BackupRunArchiveStatusSuccess}}
	if err := st.CreateBackupRunArchives(ctx, newArchive); err != nil {
		t.Fatalf("创建新关联档案库失败: %v", err)
	}
	if err := st.CreateBackupRunArchiveRecords(ctx, []model.BackupRunArchiveRecord{{
		RunID: newRun.ID, ArchiveID: archive.ID, Action: model.BackupRecordActionCreate, Status: backup.StatusSuccess,
		TriggerType: backup.TriggerScheduled, VersionsJSON: "[]", DetailJSON: "{}", CreatedAt: recent,
	}}); err != nil {
		t.Fatalf("创建新快照失败: %v", err)
	}

	cutoff := now.Add(-365 * 24 * time.Hour)
	if err := svc.cleanupBackupRecordsAt(ctx, cutoff); err != nil {
		t.Fatalf("cleanupBackupRecordsAt error = %v", err)
	}

	if _, err := st.BackupRunByID(ctx, oldRun.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("旧执行记录应被删除，err = %v", err)
	}
	if _, err := st.BackupRunByID(ctx, newRun.ID); err != nil {
		t.Fatalf("新执行记录应保留，err = %v", err)
	}
	if rows, _ := st.BackupRunArchivesByRunID(ctx, oldRun.ID); len(rows) != 0 {
		t.Fatalf("旧执行记录关联档案库应被删除: %+v", rows)
	}
	if rows, _ := st.BackupRunArchiveRecordsByRunID(ctx, oldRun.ID); len(rows) != 0 {
		t.Fatalf("旧执行记录快照应被删除: %+v", rows)
	}
	if rows, _ := st.BackupRunArchivesByRunID(ctx, newRun.ID); len(rows) != 1 {
		t.Fatalf("新执行记录关联档案库应保留: %+v", rows)
	}

	repo, err = backup.OpenRepo(backupDir)
	if err != nil {
		t.Fatalf("打开备份库失败: %v", err)
	}
	logs, total, err := repo.ListOperations(1, 20)
	_ = repo.Close()
	if err != nil {
		t.Fatalf("读取操作日志失败: %v", err)
	}
	if total != 2 {
		t.Fatalf("清理后操作日志总数 = %d, want 2: %+v", total, logs)
	}
	var hasArchiveCreate, hasRecentBackup bool
	for _, log := range logs {
		if log.OpType == backup.OpArchiveCreate {
			hasArchiveCreate = true
		}
		if log.OpType == backup.OpBackupCreate && log.CreatedAt.Equal(recent) {
			hasRecentBackup = true
		}
	}
	if !hasArchiveCreate || !hasRecentBackup {
		t.Fatalf("应保留归档库创建日志与未过期备份日志: %+v", logs)
	}
}

func TestMarkRunningBackupRunsFailed(t *testing.T) {
	_, st := newBackupRecordTestService(t)
	ctx := context.Background()
	now := time.Now().UTC()
	run := &model.BackupRun{TaskID: 1, TaskName: "中断任务", Status: model.BackupRunStatusRunning, StartedAt: now, CreatedAt: now}
	if err := st.CreateBackupRun(ctx, run); err != nil {
		t.Fatalf("创建执行记录失败: %v", err)
	}
	rows := []model.BackupRunArchive{{RunID: run.ID, ArchiveID: 1, ArchiveName: "档案", Position: 1, Status: model.BackupRunArchiveStatusPending}}
	if err := st.CreateBackupRunArchives(ctx, rows); err != nil {
		t.Fatalf("创建关联档案库失败: %v", err)
	}
	if err := st.MarkRunningBackupRunsFailed(ctx, now.Add(time.Minute), "服务异常中断"); err != nil {
		t.Fatalf("MarkRunningBackupRunsFailed error = %v", err)
	}
	updated, err := st.BackupRunByID(ctx, run.ID)
	if err != nil {
		t.Fatalf("读取执行记录失败: %v", err)
	}
	if updated.Status != model.BackupRunStatusFailed || updated.ErrorMessage != "服务异常中断" || updated.FinishedAt == nil {
		t.Fatalf("中断后执行记录 = %+v", updated)
	}
	archives, err := st.BackupRunArchivesByRunID(ctx, run.ID)
	if err != nil || len(archives) != 1 {
		t.Fatalf("读取关联档案库失败: %+v %v", archives, err)
	}
	if archives[0].Status != model.BackupRunArchiveStatusFailed || archives[0].ErrorMessage != "服务异常中断" {
		t.Fatalf("中断后关联档案库 = %+v", archives[0])
	}
}
