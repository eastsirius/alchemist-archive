package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/config"
)

type archiveStats struct {
	TotalFiles             int64 `json:"total_files"`
	TotalSize              int64 `json:"total_size"`
	AddedCount             int64 `json:"added_count"`
	ModifiedCount          int64 `json:"modified_count"`
	DeletedCount           int64 `json:"deleted_count"`
	RenamedCount           int64 `json:"renamed_count"`
	PermissionChangedCount int64 `json:"permission_changed_count"`
	UnchangedCount         int64 `json:"unchanged_count"`
}

type archiveView struct {
	ID               int64         `json:"id"`
	Name             string        `json:"name"`
	Description      string        `json:"description"`
	DataDir          string        `json:"data_dir"`
	BackupDir        string        `json:"backup_dir"`
	LastVersion      int64         `json:"last_version"`
	LastBackupAt     *string       `json:"last_backup_at"`
	LastBackupStatus string        `json:"last_backup_status"`
	LastBackupError  string        `json:"last_backup_error"`
	BackingUp        bool          `json:"backing_up"`
	DeletingVersions bool          `json:"deleting_versions"`
	LatestDirName    string        `json:"latest_dir_name"`
	Stats            *archiveStats `json:"stats"`
}

type archiveListResponse struct {
	Items []archiveView `json:"items"`
	Total int64         `json:"total"`
}

type operationView struct {
	ID           int64           `json:"id"`
	OpType       string          `json:"op_type"`
	VersionNo    *int64          `json:"version_no"`
	Status       string          `json:"status"`
	OperatorName string          `json:"operator_name"`
	Detail       json.RawMessage `json:"detail"`
	ErrorMessage string          `json:"error_message"`
}

type operationListResponse struct {
	Items []operationView `json:"items"`
	Total int64           `json:"total"`
}

func setupAdmin(t *testing.T, s *testServer) *http.Client {
	t.Helper()
	admin := newClient(t)
	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/setup/admin", map[string]any{
		"password":     "password123",
		"display_name": "管理员",
	}, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("初始化管理员失败: %d %s", resp.StatusCode, data)
	}
	return admin
}

func setupNormalUser(t *testing.T, s *testServer, admin *http.Client) *http.Client {
	t.Helper()
	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"username": "alice", "display_name": "Alice", "password": "password123", "is_admin": false,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建普通用户失败: %d %s", resp.StatusCode, data)
	}
	client := newClient(t)
	resp, data = s.do(t, client, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "alice", "password": "password123",
	}, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户登录失败: %d %s", resp.StatusCode, data)
	}
	return client
}

func waitBackupDone(t *testing.T, s *testServer, client *http.Client, id int64) archiveView {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, data := s.do(t, client, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d", id), nil, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("读取档案库失败: %d %s", resp.StatusCode, data)
		}
		view := decode[archiveView](t, data)
		if !view.BackingUp {
			return view
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("等待备份完成超时")
	return archiveView{}
}

func TestArchiveCRUDAndPermissions(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)

	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("创建数据目录失败: %v", err)
	}

	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{
		"name":        "文档库",
		"description": "测试档案库",
		"data_dir":    dataDir,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建档案库状态码 = %d, body=%s", resp.StatusCode, data)
	}
	arch := decode[archiveView](t, data)
	backupDir := filepath.Join(s.backupRoot, fmt.Sprintf("%d", arch.ID))
	if arch.ID == 0 || arch.Name != "文档库" || arch.DataDir != filepath.Clean(dataDir) || arch.BackupDir != backupDir {
		t.Fatalf("创建的档案库 = %+v, want backup_dir=%s", arch, backupDir)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "archive.db")); err != nil {
		t.Fatalf("创建后应初始化备份数据库: %v", err)
	}

	// 普通用户只读
	resp, data = s.do(t, alice, http.MethodGet, "/api/v1/archives", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取列表失败: %d %s", resp.StatusCode, data)
	}
	list := decode[archiveListResponse](t, data)
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("档案库列表 = %+v", list)
	}
	resp, _ = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取详情状态码 = %d", resp.StatusCode)
	}
	resp, _ = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/operations", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取操作历史状态码 = %d", resp.StatusCode)
	}
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, "/api/v1/archives", map[string]any{"name": "x"}},
		{http.MethodPatch, fmt.Sprintf("/api/v1/archives/%d", arch.ID), map[string]any{"name": "y"}},
		{http.MethodDelete, fmt.Sprintf("/api/v1/archives/%d", arch.ID), nil},
		{http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/backups", arch.ID), nil},
	} {
		resp, data := s.do(t, alice, tc.method, tc.path, tc.body, nil, true)
		if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "NOT_ADMIN" {
			t.Fatalf("普通用户 %s %s 应 403 NOT_ADMIN，实际 %d %s", tc.method, tc.path, resp.StatusCode, data)
		}
	}

	// 校验
	insideBackup := filepath.Join(s.backupRoot, "nested-data")
	if err := os.MkdirAll(insideBackup, 0o755); err != nil {
		t.Fatalf("创建备份目录内测试目录失败: %v", err)
	}
	validationCases := []struct {
		name string
		body map[string]any
		code string
	}{
		{"名称重复", map[string]any{"name": "文档库", "data_dir": dataDir}, "ARCHIVE_NAME_EXISTS"},
		{"空名称", map[string]any{"name": " ", "data_dir": dataDir}, "NAME_REQUIRED"},
		{"相对路径", map[string]any{"name": "rel", "data_dir": "relative/data"}, "ARCHIVE_PATH_INVALID"},
		{"数据目录不存在", map[string]any{"name": "nodir", "data_dir": filepath.Join(root, "missing")}, "ARCHIVE_PATH_INVALID"},
		{"数据目录为全局备份目录", map[string]any{"name": "same", "data_dir": s.backupRoot}, "ARCHIVE_PATH_CONFLICT"},
		{"数据目录嵌套在全局备份目录", map[string]any{"name": "nested", "data_dir": insideBackup}, "ARCHIVE_PATH_CONFLICT"},
	}
	for _, tc := range validationCases {
		resp, data := s.do(t, admin, http.MethodPost, "/api/v1/archives", tc.body, nil, true)
		if errorCode(t, data) != tc.code {
			t.Fatalf("%s: 期望错误码 %s，实际 %d %s", tc.name, tc.code, resp.StatusCode, data)
		}
	}

	// 修改名称与描述
	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/archives/%d", arch.ID), map[string]any{
		"name": "新名称", "description": "新描述",
	}, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("修改档案库失败: %d %s", resp.StatusCode, data)
	}
	updated := decode[archiveView](t, data)
	if updated.Name != "新名称" || updated.Description != "新描述" {
		t.Fatalf("修改后的档案库 = %+v", updated)
	}

	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/operations", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("操作历史状态码 = %d", resp.StatusCode)
	}
	ops := decode[operationListResponse](t, data)
	if ops.Total != 2 || len(ops.Items) != 2 {
		t.Fatalf("操作历史应有创建与修改两条: %+v", ops)
	}
	if ops.Items[0].OpType != "archive.update" || ops.Items[1].OpType != "archive.create" {
		t.Fatalf("操作历史顺序/类型错误: %+v", ops.Items)
	}

	// 未产生版本前允许修改数据目录；备份目录始终由全局备份目录与档案库 ID 推导
	newDataDir := filepath.Join(root, "data-two")
	if err := os.MkdirAll(newDataDir, 0o755); err != nil {
		t.Fatalf("创建新数据目录失败: %v", err)
	}
	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/archives/%d", arch.ID), map[string]any{
		"data_dir": newDataDir,
	}, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("修改数据目录失败: %d %s", resp.StatusCode, data)
	}
	patched := decode[archiveView](t, data)
	if patched.DataDir != filepath.Clean(newDataDir) || patched.BackupDir != backupDir {
		t.Fatalf("修改数据目录后的档案库 = %+v", patched)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "archive.db")); err != nil {
		t.Fatalf("备份目录应保持不变: %v", err)
	}

	// 删除但保留备份数据
	resp, _ = s.do(t, admin, http.MethodDelete, fmt.Sprintf("/api/v1/archives/%d?delete_backup_data=false", arch.ID), nil, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("删除档案库状态码 = %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(backupDir, "archive.db")); err != nil {
		t.Fatalf("未选择删除备份数据时应保留备份目录: %v", err)
	}
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "ARCHIVE_NOT_FOUND" {
		t.Fatalf("删除后读取应 404，实际 %d %s", resp.StatusCode, data)
	}

	// 重建并选择删除备份数据
	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{
		"name": "待删库", "data_dir": dataDir,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建第二个档案库失败: %d %s", resp.StatusCode, data)
	}
	arch2 := decode[archiveView](t, data)
	backupDir2 := filepath.Join(s.backupRoot, fmt.Sprintf("%d", arch2.ID))
	if arch2.BackupDir != backupDir2 {
		t.Fatalf("第二个档案库备份目录 = %s, want %s", arch2.BackupDir, backupDir2)
	}
	resp, _ = s.do(t, admin, http.MethodDelete, fmt.Sprintf("/api/v1/archives/%d?delete_backup_data=true", arch2.ID), nil, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("删除档案库及备份数据状态码 = %d", resp.StatusCode)
	}
	if _, err := os.Stat(backupDir2); !os.IsNotExist(err) {
		t.Fatalf("选择删除备份数据后备份目录应被删除")
	}
	if _, err := os.Stat(dataDir); err != nil {
		t.Fatalf("删除档案库不得影响数据目录: %v", err)
	}
}

func TestArchiveBackupFlow(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)

	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	for rel, content := range map[string]string{
		"a.txt":     "hello",
		"sub/b.txt": "world",
	} {
		full := filepath.Join(dataDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("创建目录失败: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("写文件失败: %v", err)
		}
	}

	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{
		"name": "备份测试", "data_dir": dataDir,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建档案库失败: %d %s", resp.StatusCode, data)
	}
	arch := decode[archiveView](t, data)
	backupDir := arch.BackupDir

	resp, data = s.do(t, admin, http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/backups", arch.ID), nil, nil, true)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("触发备份状态码 = %d, body=%s", resp.StatusCode, data)
	}

	view := waitBackupDone(t, s, admin, arch.ID)
	if view.LastBackupStatus != "success" || view.LastVersion != 1 {
		t.Fatalf("首次备份结果 = %+v", view)
	}
	if view.Stats == nil || view.Stats.AddedCount != 2 || view.Stats.TotalFiles != 2 || view.Stats.TotalSize != 10 {
		t.Fatalf("首次备份统计 = %+v", view.Stats)
	}
	if view.LatestDirName == "" {
		t.Fatal("首次备份应生成版本目录名")
	}
	if _, err := os.Stat(filepath.Join(backupDir, view.LatestDirName, "a.txt")); err != nil {
		t.Fatalf("版本目录缺少备份文件: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backupDir, view.LatestDirName, ".archive", "archive.db")); err != nil {
		t.Fatalf("版本目录缺少数据库快照: %v", err)
	}

	// 普通用户可查看状态
	aliceView := waitBackupDone(t, s, alice, arch.ID)
	if aliceView.LastVersion != 1 {
		t.Fatalf("普通用户读取版本号 = %d", aliceView.LastVersion)
	}

	// 第二次备份：无变更
	resp, data = s.do(t, admin, http.MethodPost, fmt.Sprintf("/api/v1/archives/%d/backups", arch.ID), nil, nil, true)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("第二次触发备份状态码 = %d, body=%s", resp.StatusCode, data)
	}
	view = waitForVersion(t, s, admin, arch.ID, 2)
	if view.Stats == nil || view.Stats.UnchangedCount != 2 || view.Stats.AddedCount != 0 {
		t.Fatalf("第二次备份统计 = %+v", view.Stats)
	}

	// 已有版本后不能修改目录
	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/archives/%d", arch.ID), map[string]any{
		"data_dir": filepath.Join(root, "other-data"),
	}, nil, true)
	if resp.StatusCode != http.StatusConflict || errorCode(t, data) != "ARCHIVE_PATH_IMMUTABLE" {
		t.Fatalf("已有版本后改目录应 409 ARCHIVE_PATH_IMMUTABLE，实际 %d %s", resp.StatusCode, data)
	}

	// 操作历史：备份两次 + 创建一次
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/operations", arch.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("操作历史状态码 = %d", resp.StatusCode)
	}
	ops := decode[operationListResponse](t, data)
	if ops.Total != 3 {
		t.Fatalf("操作历史总数 = %d, want 3", ops.Total)
	}
	backupSuccess := 0
	for _, op := range ops.Items {
		if op.OpType == "backup.create" && op.Status == "success" && op.VersionNo != nil {
			backupSuccess++
		}
	}
	if backupSuccess != 2 {
		t.Fatalf("成功备份操作记录数 = %d, want 2; items=%+v", backupSuccess, ops.Items)
	}

	// 不存在的档案库
	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/archives/9999/backups", nil, nil, true)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "ARCHIVE_NOT_FOUND" {
		t.Fatalf("不存在档案库触发备份应 404，实际 %d %s", resp.StatusCode, data)
	}
}

func waitForVersion(t *testing.T, s *testServer, client *http.Client, id, version int64) archiveView {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, data := s.do(t, client, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d", id), nil, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("读取档案库失败: %d %s", resp.StatusCode, data)
		}
		view := decode[archiveView](t, data)
		if !view.BackingUp && view.LastVersion >= version && view.LastBackupStatus != "" {
			return view
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("等待版本 %d 完成超时", version)
	return archiveView{}
}
