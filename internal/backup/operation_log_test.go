package backup

import (
	"testing"
	"time"
)

func TestBackupOperationLogQueriesAndCleanup(t *testing.T) {
	dir := t.TempDir()
	if err := InitRepo(dir); err != nil {
		t.Fatalf("InitRepo error = %v", err)
	}
	repo, err := OpenRepo(dir)
	if err != nil {
		t.Fatalf("OpenRepo error = %v", err)
	}
	defer repo.Close()

	now := time.Now().UTC()
	old := now.Add(-400 * 24 * time.Hour)
	logs := []LogInput{
		{OpType: OpArchiveCreate, Status: StatusSuccess, OperatorName: "admin", CreatedAt: old},
		{OpType: OpBackupCreate, Status: StatusSuccess, OperatorName: "admin", CreatedAt: old},
		{OpType: OpBackupDelete, Status: StatusFailed, OperatorName: "task", CreatedAt: old, ErrorMessage: "failed"},
		{OpType: OpArchiveUpdate, Status: StatusSuccess, OperatorName: "admin", CreatedAt: now},
		{OpType: OpBackupCreate, Status: StatusSuccess, OperatorName: "task", CreatedAt: now},
	}
	for _, log := range logs {
		if err := repo.AppendOperationLog(log); err != nil {
			t.Fatalf("AppendOperationLog error = %v", err)
		}
	}

	beforeMax, err := repo.MaxOperationLogID()
	if err != nil {
		t.Fatalf("MaxOperationLogID error = %v", err)
	}
	if beforeMax != int64(len(logs)) {
		t.Fatalf("MaxOperationLogID = %d, want %d", beforeMax, len(logs))
	}
	if err := repo.AppendOperationLog(LogInput{OpType: OpBackupDelete, Status: StatusSuccess, OperatorName: "task", CreatedAt: now}); err != nil {
		t.Fatalf("AppendOperationLog error = %v", err)
	}
	after, err := repo.OperationLogsAfterID(beforeMax, OpBackupDelete)
	if err != nil {
		t.Fatalf("OperationLogsAfterID error = %v", err)
	}
	if len(after) != 1 || after[0].OpType != OpBackupDelete {
		t.Fatalf("OperationLogsAfterID = %+v", after)
	}

	backupLogs, total, err := repo.ListBackupOperations(1, 10)
	if err != nil {
		t.Fatalf("ListBackupOperations error = %v", err)
	}
	if total != 4 || len(backupLogs) != 4 {
		t.Fatalf("ListBackupOperations total=%d len=%d", total, len(backupLogs))
	}
	for _, log := range backupLogs {
		if log.OpType != OpBackupCreate && log.OpType != OpBackupDelete {
			t.Fatalf("ListBackupOperations 返回了非备份记录: %s", log.OpType)
		}
	}
	// 分页
	page2, total, err := repo.ListBackupOperations(2, 2)
	if err != nil || total != 4 || len(page2) != 2 {
		t.Fatalf("ListBackupOperations 分页错误: total=%d len=%d err=%v", total, len(page2), err)
	}

	cutoff := now.Add(-365 * 24 * time.Hour)
	deleted, err := repo.DeleteBackupOperationLogsBefore(cutoff)
	if err != nil {
		t.Fatalf("DeleteBackupOperationLogsBefore error = %v", err)
	}
	if deleted != 2 {
		t.Fatalf("应删除 2 条过期备份记录，实际 %d", deleted)
	}
	remaining, total, err := repo.ListOperations(1, 20)
	if err != nil {
		t.Fatalf("ListOperations error = %v", err)
	}
	if total != 4 {
		t.Fatalf("清理后操作日志总数 = %d, want 4", total)
	}
	var hasOldArchiveCreate bool
	var backupCreateCount int
	for _, log := range remaining {
		if log.OpType == OpArchiveCreate && log.CreatedAt.Equal(old) {
			hasOldArchiveCreate = true
		}
		if log.OpType == OpBackupCreate {
			backupCreateCount++
		}
	}
	if !hasOldArchiveCreate || backupCreateCount != 1 {
		t.Fatalf("清理应保留非备份操作和未过期备份记录: %+v", remaining)
	}
}
