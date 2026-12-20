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

type backupTaskStageView struct {
	Position     int `json:"position"`
	DurationDays int `json:"duration_days"`
	IntervalDays int `json:"interval_days"`
}

type backupTaskArchiveRef struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	DataDir string `json:"data_dir"`
}

type backupTaskView struct {
	ID              int64                  `json:"id"`
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	Enabled         bool                   `json:"enabled"`
	TriggerType     string                 `json:"trigger_type"`
	IntervalMinutes int                    `json:"interval_minutes"`
	StartAt         *string                `json:"start_at"`
	TimeOfDay       string                 `json:"time_of_day"`
	Weekdays        []int                  `json:"weekdays"`
	MonthDays       []int                  `json:"month_days"`
	Archives        []backupTaskArchiveRef `json:"archives"`
	Stages          []backupTaskStageView  `json:"stages"`
	NextRunAt       *string                `json:"next_run_at"`
	LastRunAt       *string                `json:"last_run_at"`
}

type backupTaskListResponse struct {
	Items []backupTaskView `json:"items"`
	Total int64            `json:"total"`
}

func createTaskTestArchive(t *testing.T, s *testServer, admin *http.Client, root, name string) archiveView {
	t.Helper()
	dataDir := filepath.Join(root, name+"-data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("创建数据目录失败: %v", err)
	}
	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/archives", map[string]any{
		"name": name, "data_dir": dataDir,
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建档案库失败: %d %s", resp.StatusCode, data)
	}
	return decode[archiveView](t, data)
}

func TestBackupTaskCRUDAndPermissions(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	alice := setupNormalUser(t, s, admin)
	root := t.TempDir()
	arch1 := createTaskTestArchive(t, s, admin, root, "档案一")
	arch2 := createTaskTestArchive(t, s, admin, root, "档案二")

	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks", map[string]any{
		"name":         "每日备份",
		"description":  "每天凌晨备份",
		"enabled":      true,
		"trigger_type": "daily",
		"time_of_day":  "02:30",
		"archive_ids":  []int64{arch1.ID},
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建备份任务失败: %d %s", resp.StatusCode, data)
	}
	task := decode[backupTaskView](t, data)
	if task.ID == 0 || task.Name != "每日备份" || !task.Enabled || task.TriggerType != "daily" ||
		task.TimeOfDay != "02:30" || task.NextRunAt == nil || task.StartAt != nil {
		t.Fatalf("创建的备份任务 = %+v", task)
	}
	if len(task.Archives) != 1 || task.Archives[0].ID != arch1.ID || task.Archives[0].Name != "档案一" {
		t.Fatalf("关联档案库 = %+v", task.Archives)
	}
	if len(task.Stages) != 1 || task.Stages[0].Position != 1 || task.Stages[0].DurationDays != 30 || task.Stages[0].IntervalDays != 0 {
		t.Fatalf("默认阶段 = %+v", task.Stages)
	}
	if task.Weekdays == nil || len(task.Weekdays) != 0 || task.MonthDays == nil || len(task.MonthDays) != 0 {
		t.Fatalf("非当前触发方式字段应为空数组: weekdays=%v month_days=%v", task.Weekdays, task.MonthDays)
	}

	// 普通用户只读
	resp, data = s.do(t, alice, http.MethodGet, "/api/v1/backup-tasks", nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取任务列表失败: %d %s", resp.StatusCode, data)
	}
	if list := decode[backupTaskListResponse](t, data); list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("普通用户任务列表 = %+v", list)
	}
	resp, _ = s.do(t, alice, http.MethodGet, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("普通用户读取任务详情状态码 = %d", resp.StatusCode)
	}
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, "/api/v1/backup-tasks", map[string]any{"name": "x"}},
		{http.MethodPatch, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), map[string]any{"name": "y"}},
		{http.MethodDelete, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), nil},
	} {
		resp, data := s.do(t, alice, tc.method, tc.path, tc.body, nil, true)
		if resp.StatusCode != http.StatusForbidden || errorCode(t, data) != "NOT_ADMIN" {
			t.Fatalf("普通用户 %s %s 应 403 NOT_ADMIN，实际 %d %s", tc.method, tc.path, resp.StatusCode, data)
		}
	}

	// 校验
	validBase := func() map[string]any {
		return map[string]any{
			"name":         "校验任务",
			"trigger_type": "daily",
			"time_of_day":  "03:00",
			"archive_ids":  []int64{arch2.ID},
		}
	}
	validationCases := []struct {
		name   string
		mutate func(map[string]any)
		code   string
	}{
		{"名称为空", func(b map[string]any) { b["name"] = " " }, "NAME_REQUIRED"},
		{"名称重复", func(b map[string]any) { b["name"] = "每日备份" }, "BACKUP_TASK_NAME_EXISTS"},
		{"缺少档案库", func(b map[string]any) { b["archive_ids"] = []int64{} }, "BACKUP_TASK_ARCHIVE_REQUIRED"},
		{"档案库不存在", func(b map[string]any) { b["archive_ids"] = []int64{99999} }, "ARCHIVE_NOT_FOUND"},
		{"非法触发方式", func(b map[string]any) { b["trigger_type"] = "hourly" }, "BACKUP_TASK_SCHEDULE_INVALID"},
		{"非法时间", func(b map[string]any) { b["time_of_day"] = "25:00" }, "BACKUP_TASK_SCHEDULE_INVALID"},
		{"每周未选星期", func(b map[string]any) {
			b["trigger_type"] = "weekly"
			b["weekdays"] = []int{}
		}, "BACKUP_TASK_SCHEDULE_INVALID"},
		{"每月日期越界", func(b map[string]any) {
			b["trigger_type"] = "monthly"
			b["month_days"] = []int{32}
		}, "BACKUP_TASK_SCHEDULE_INVALID"},
		{"定时间隔为 0", func(b map[string]any) {
			b["trigger_type"] = "interval"
			b["interval_minutes"] = 0
		}, "BACKUP_TASK_SCHEDULE_INVALID"},
		{"阶段时长为 0", func(b map[string]any) {
			b["stages"] = []map[string]any{{"duration_days": 0, "interval_days": 0}}
		}, "BACKUP_TASK_STAGE_INVALID"},
		{"后续阶段缺少间隔", func(b map[string]any) {
			b["stages"] = []map[string]any{
				{"duration_days": 30, "interval_days": 0},
				{"duration_days": 30, "interval_days": 0},
			}
		}, "BACKUP_TASK_STAGE_INVALID"},
	}
	for _, tc := range validationCases {
		body := validBase()
		tc.mutate(body)
		resp, data := s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks", body, nil, true)
		if errorCode(t, data) != tc.code {
			t.Fatalf("%s: 期望错误码 %s，实际 %d %s", tc.name, tc.code, resp.StatusCode, data)
		}
	}

	// 启用任务档案库冲突；停用任务允许关联
	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks", map[string]any{
		"name": "冲突任务", "enabled": true, "trigger_type": "daily", "time_of_day": "04:00",
		"archive_ids": []int64{arch1.ID},
	}, nil, true)
	if resp.StatusCode != http.StatusConflict || errorCode(t, data) != "BACKUP_TASK_ARCHIVE_CONFLICT" {
		t.Fatalf("启用任务冲突应 409，实际 %d %s", resp.StatusCode, data)
	}
	resp, data = s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks", map[string]any{
		"name": "停用任务", "enabled": false, "trigger_type": "daily", "time_of_day": "04:00",
		"archive_ids": []int64{arch1.ID},
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("停用任务允许关联已占用档案库: %d %s", resp.StatusCode, data)
	}
	disabledTask := decode[backupTaskView](t, data)
	if disabledTask.Enabled || disabledTask.NextRunAt != nil {
		t.Fatalf("停用任务应清空下次执行时间: %+v", disabledTask)
	}
	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/backup-tasks/%d", disabledTask.ID), map[string]any{
		"name": "停用任务", "enabled": true, "trigger_type": "daily", "time_of_day": "04:00",
		"archive_ids": []int64{arch1.ID},
	}, nil, true)
	if resp.StatusCode != http.StatusConflict || errorCode(t, data) != "BACKUP_TASK_ARCHIVE_CONFLICT" {
		t.Fatalf("启用停用任务冲突应 409，实际 %d %s", resp.StatusCode, data)
	}

	// 修改阶段与描述，保留原 next_run_at
	oldNext := *task.NextRunAt
	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), map[string]any{
		"name": "每日备份", "description": "已更新", "enabled": true,
		"trigger_type": "daily", "time_of_day": "02:30",
		"archive_ids": []int64{arch1.ID},
		"stages": []map[string]any{
			{"duration_days": 30, "interval_days": 0},
			{"duration_days": 90, "interval_days": 7},
		},
	}, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("修改备份任务失败: %d %s", resp.StatusCode, data)
	}
	updated := decode[backupTaskView](t, data)
	if updated.Description != "已更新" || len(updated.Stages) != 2 || updated.Stages[1].DurationDays != 90 || updated.Stages[1].IntervalDays != 7 {
		t.Fatalf("修改后的任务 = %+v", updated)
	}
	if updated.NextRunAt == nil || *updated.NextRunAt != oldNext {
		t.Fatalf("仅修改描述与阶段不应改变下次执行时间: old=%s new=%v", oldNext, updated.NextRunAt)
	}

	// 停用后清空下次执行时间
	resp, data = s.do(t, admin, http.MethodPatch, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), map[string]any{
		"name": "每日备份", "description": "已更新", "enabled": false,
		"trigger_type": "daily", "time_of_day": "02:30",
		"archive_ids": []int64{arch1.ID},
		"stages":      []map[string]any{{"duration_days": 30, "interval_days": 0}},
	}, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("停用任务失败: %d %s", resp.StatusCode, data)
	}
	if disabled := decode[backupTaskView](t, data); disabled.Enabled || disabled.NextRunAt != nil {
		t.Fatalf("停用后应清空下次执行时间: %+v", disabled)
	}

	// 删除任务后查询 404
	resp, _ = s.do(t, admin, http.MethodDelete, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), nil, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("删除备份任务状态码 = %d", resp.StatusCode)
	}
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), nil, nil, false)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "BACKUP_TASK_NOT_FOUND" {
		t.Fatalf("删除后读取应 404，实际 %d %s", resp.StatusCode, data)
	}
	resp, data = s.do(t, admin, http.MethodDelete, "/api/v1/backup-tasks/9999", nil, nil, true)
	if resp.StatusCode != http.StatusNotFound || errorCode(t, data) != "BACKUP_TASK_NOT_FOUND" {
		t.Fatalf("删除不存在任务应 404，实际 %d %s", resp.StatusCode, data)
	}
}

func TestBackupTaskIntervalAndArchiveDeleteCleanup(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	root := t.TempDir()
	arch := createTaskTestArchive(t, s, admin, root, "定时档案")

	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks", map[string]any{
		"name":             "立即备份",
		"enabled":          true,
		"trigger_type":     "interval",
		"interval_minutes": 60,
		"archive_ids":      []int64{arch.ID},
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建定时备份任务失败: %d %s", resp.StatusCode, data)
	}
	task := decode[backupTaskView](t, data)
	if task.StartAt == nil || task.NextRunAt == nil || task.IntervalMinutes != 60 {
		t.Fatalf("定时任务字段 = %+v", task)
	}

	// 档案库删除后同步移除任务关联
	resp, _ = s.do(t, admin, http.MethodDelete, fmt.Sprintf("/api/v1/archives/%d", arch.ID), nil, nil, true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("删除档案库状态码 = %d", resp.StatusCode)
	}
	resp, data = s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/backup-tasks/%d", task.ID), nil, nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("读取任务失败: %d %s", resp.StatusCode, data)
	}
	if refreshed := decode[backupTaskView](t, data); len(refreshed.Archives) != 0 {
		t.Fatalf("删除档案库后任务关联应被清理: %+v", refreshed.Archives)
	}
}

func TestBackupTaskImmediateScheduleCreatesScheduledVersion(t *testing.T) {
	s := newTestServer(t, config.ModeStandalone)
	admin := setupAdmin(t, s)
	root := t.TempDir()
	arch := createTaskTestArchive(t, s, admin, root, "计划备份档案")
	dataDir := filepath.Join(root, "计划备份档案-data")
	if err := os.WriteFile(filepath.Join(dataDir, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("写入测试文件失败: %v", err)
	}

	resp, data := s.do(t, admin, http.MethodPost, "/api/v1/backup-tasks", map[string]any{
		"name":             "立即计划",
		"enabled":          true,
		"trigger_type":     "interval",
		"interval_minutes": 60,
		"archive_ids":      []int64{arch.ID},
	}, nil, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("创建任务失败: %d %s", resp.StatusCode, data)
	}
	task := decode[backupTaskView](t, data)

	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		resp, data := s.do(t, admin, http.MethodGet, fmt.Sprintf("/api/v1/archives/%d/versions", arch.ID), nil, nil, false)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("读取版本列表失败: %d %s", resp.StatusCode, data)
		}
		list := decode[versionListResponse](t, data)
		if list.Total >= 1 {
			if list.Items[0].TriggerType != "scheduled" || list.Items[0].OperatorName != "立即计划" {
				t.Fatalf("计划备份版本字段错误: %+v", list.Items[0])
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("等待计划备份执行超时（任务 %d）", task.ID)
}
