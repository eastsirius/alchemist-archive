package httpapi_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

type backupRunItem struct {
	ID           int64   `json:"id"`
	TaskID       int64   `json:"task_id"`
	TaskName     string  `json:"task_name"`
	Status       string  `json:"status"`
	StartedAt    string  `json:"started_at"`
	FinishedAt   *string `json:"finished_at"`
	ArchiveCount int64   `json:"archive_count"`
	RecordCount  int64   `json:"record_count"`
	ErrorMessage string  `json:"error_message"`
}

type backupRunListResponse struct {
	Items []backupRunItem `json:"items"`
	Total int64           `json:"total"`
}

type backupRunRecordItem struct {
	ID             int64          `json:"id"`
	OperationLogID int64          `json:"operation_log_id"`
	ArchiveID      int64          `json:"archive_id"`
	Action         string         `json:"action"`
	Status         string         `json:"status"`
	TriggerType    string         `json:"trigger_type"`
	VersionNo      *int64         `json:"version_no"`
	Versions       []int64        `json:"versions"`
	OperatorID     int64          `json:"operator_id"`
	OperatorName   string         `json:"operator_name"`
	Detail         map[string]any `json:"detail"`
	ErrorMessage   string         `json:"error_message"`
	CreatedAt      string         `json:"created_at"`
}

type backupRunArchiveItem struct {
	ID           int64                 `json:"id"`
	ArchiveID    int64                 `json:"archive_id"`
	ArchiveName  string                `json:"archive_name"`
	Status       string                `json:"status"`
	ErrorMessage string                `json:"error_message"`
	Records      []backupRunRecordItem `json:"records"`
}

type backupRunDetailResponse struct {
	backupRunItem
	Archives []backupRunArchiveItem `json:"archives"`
}

type archiveBackupRecordItem struct {
	ID           int64          `json:"id"`
	Action       string         `json:"action"`
	Status       string         `json:"status"`
	TriggerType  string         `json:"trigger_type"`
	VersionNo    *int64         `json:"version_no"`
	Versions     []int64        `json:"versions"`
	TaskID       int64          `json:"task_id"`
	TaskName     string         `json:"task_name"`
	TaskRunID    int64          `json:"task_run_id"`
	OperatorID   int64          `json:"operator_id"`
	OperatorName string         `json:"operator_name"`
	Detail       map[string]any `json:"detail"`
	ErrorMessage string         `json:"error_message"`
	CreatedAt    string         `json:"created_at"`
}

type archiveBackupRecordListResponse struct {
	Items []archiveBackupRecordItem `json:"items"`
	Total int64                     `json:"total"`
}

func TestBackupRecordsFlow(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)
	root := t.TempDir()
	arch := createTaskTestArchive(t, s, admin, root, "记录档案")
	dataDir := filepath.Join(root, "记录档案-data")
	if err := os.WriteFile(filepath.Join(dataDir, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("写入测试文件失败: %v", err)
	}

	// 档案库创建操作不属于备份记录
	resp, data := s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/backup-records", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取档案库备份记录失败: %d %s", resp.StatusCode, data)
	}
	if list := decode[archiveBackupRecordListResponse](t, data); list.Total != 0 {
		t.Fatalf("创建档案库不应产生备份记录: %+v", list)
	}

	// 手动备份两次，产生两个备份创建记录
	for i := 0; i < 2; i++ {
		resp, data = s.do(t, admin, http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/backups", arch.ID), nil, nil, true)
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("触发手动备份失败: %d %s", resp.StatusCode, data)
		}
		if i == 0 {
			waitForVersion(t, s, admin, arch.ID, 1)
		} else {
			waitForVersion(t, s, admin, arch.ID, 2)
		}
	}

	// 手动删除版本 1
	resp = requestVersionDelete(t, s, admin, arch.ID, []int64{1})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("提交删除版本失败: %d", resp.StatusCode)
	}
	waitVersionDeleteDone(t, s, admin, arch.ID)

	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/backup-records", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取档案库备份记录失败: %d %s", resp.StatusCode, data)
	}
	records := decode[archiveBackupRecordListResponse](t, data)
	if records.Total != 3 || len(records.Items) != 3 {
		t.Fatalf("手动备份记录数 = %+v", records)
	}
	if records.Items[0].Action != "backup_delete" || records.Items[0].TriggerType != "manual" ||
		len(records.Items[0].Versions) != 1 || records.Items[0].Versions[0] != 1 {
		t.Fatalf("删除备份记录 = %+v", records.Items[0])
	}
	if records.Items[1].Action != "backup_create" || records.Items[1].TriggerType != "manual" ||
		records.Items[1].Status != "success" {
		t.Fatalf("备份创建记录 = %+v", records.Items[1])
	}

	// 计划任务执行产生独立备份记录及关联档案库备份记录快照
	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks", map[string]any{
		"name": "记录任务", "enabled": true, "trigger_type": "interval", "interval_minutes": 60,
		"archive_ids": []int64{arch.ID},
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建计划任务失败: %d %s", resp.StatusCode, data)
	}

	var run backupRunItem
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		resp, data = s.do(t, admin, http.MethodGet, "/api/v1/backup-runs?query=记录任务", nil, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("读取独立备份记录失败: %d %s", resp.StatusCode, data)
		}
		list := decode[backupRunListResponse](t, data)
		if list.Total >= 1 && list.Items[0].Status != "running" {
			run = list.Items[0]
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if run.ID == 0 {
		t.Fatal("等待计划任务执行记录超时")
	}
	if run.TaskName != "记录任务" || run.Status != "success" || run.ArchiveCount != 1 || run.RecordCount != 1 {
		t.Fatalf("独立备份记录 = %+v", run)
	}

	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/backup-runs/%d", run.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取独立备份记录详情失败: %d %s", resp.StatusCode, data)
	}
	detail := decode[backupRunDetailResponse](t, data)
	if len(detail.Archives) != 1 || detail.Archives[0].ArchiveID != arch.ID || detail.Archives[0].Status != "success" {
		t.Fatalf("独立备份记录关联档案库 = %+v", detail.Archives)
	}
	if len(detail.Archives[0].Records) != 1 {
		t.Fatalf("独立备份记录关联备份记录 = %+v", detail.Archives[0].Records)
	}
	runRecord := detail.Archives[0].Records[0]
	if runRecord.Action != "backup_create" || runRecord.TriggerType != "scheduled" || runRecord.Status != "success" ||
		runRecord.OperatorName != "记录任务" {
		t.Fatalf("独立备份记录快照 = %+v", runRecord)
	}

	// 档案库备份记录包含计划任务创建的备份
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/backup-records", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取档案库备份记录失败: %d %s", resp.StatusCode, data)
	}
	records = decode[archiveBackupRecordListResponse](t, data)
	if records.Total != 4 {
		t.Fatalf("计划备份后档案库备份记录数 = %d, want 4", records.Total)
	}
	scheduledRecord := records.Items[0]
	if scheduledRecord.Action != "backup_create" || scheduledRecord.TriggerType != "scheduled" ||
		scheduledRecord.TaskID == 0 || scheduledRecord.TaskName != "记录任务" || scheduledRecord.TaskRunID != run.ID {
		t.Fatalf("计划任务档案库备份记录 = %+v", scheduledRecord)
	}

	// 普通用户可读取，状态筛选与不存在记录
	resp, data = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/backup-runs/%d", run.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取独立备份记录详情失败: %d %s", resp.StatusCode, data)
	}
	resp, data = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/backup-records", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取档案库备份记录失败: %d %s", resp.StatusCode, data)
	}
	resp, data = s.do(t, admin, http.MethodGet, "/api/v1/backup-runs?status=success", nil, nil, false)
	if resp.StatusCode != http.StatusOK || decode[backupRunListResponse](t, data).Total < 1 {
		t.Fatalf("按成功状态筛选失败: %d %s", resp.StatusCode, data)
	}
	resp, data = s.do(t, admin, http.MethodGet, "/api/v1/backup-runs?status=failed", nil, nil, false)
	if resp.StatusCode != http.StatusOK || decode[backupRunListResponse](t, data).Total != 0 {
		t.Fatalf("按失败状态筛选应无记录: %d %s", resp.StatusCode, data)
	}
	resp, data = s.do(t, admin, http.MethodGet, "/api/v1/backup-runs/99999", nil, nil, false)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "BACKUP_RUN_NOT_FOUND" {
		t.Fatalf("不存在执行记录应 404，实际 %d %s", resp.StatusCode, data)
	}

	// 删除档案库及其备份数据后，独立备份记录仍保留关联快照
	resp, _ = s.do(t, admin, http.MethodDelete, fmt.Sprintf("/api/v1/archives/%d?delete_backup_data=true", arch.ID), nil, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("删除档案库状态码 = %d", resp.StatusCode)
	}
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/backup-runs/%d", run.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("档案库删除后独立备份记录应保留: %d %s", resp.StatusCode, data)
	}
	kept := decode[backupRunDetailResponse](t, data)
	if len(kept.Archives) != 1 || kept.Archives[0].ArchiveName != "记录档案" || len(kept.Archives[0].Records) != 1 {
		t.Fatalf("档案库删除后独立备份记录快照 = %+v", kept.Archives)
	}
}
