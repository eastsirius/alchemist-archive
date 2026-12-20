package service

import (
	"testing"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

func TestRetentionVersionsToDelete(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	stages := []model.BackupTaskStage{
		{Position: 1, DurationDays: 30, IntervalDays: 0},
		{Position: 2, DurationDays: 90, IntervalDays: 7},
	}
	makeVersion := func(versionNo int64, ageDays float64, trigger string) backup.Version {
		startedAt := now.Add(-time.Duration(ageDays * float64(24*time.Hour)))
		return backup.Version{
			VersionNo:   versionNo,
			StartedAt:   startedAt,
			TriggerType: trigger,
		}
	}
	versions := []backup.Version{
		makeVersion(1, 200, backup.TriggerScheduled), // 超过全部阶段
		makeVersion(2, 200, backup.TriggerManual),    // 手动备份始终忽略
		makeVersion(3, 10, backup.TriggerScheduled),  // 第一阶段全保留
		makeVersion(4, 31, backup.TriggerScheduled),  // 第二阶段窗口 0 最新
		makeVersion(5, 33, backup.TriggerScheduled),  // 第二阶段窗口 0 删除
		makeVersion(6, 35, backup.TriggerScheduled),  // 第二阶段窗口 0 删除
		makeVersion(7, 38, backup.TriggerScheduled),  // 第二阶段窗口 1 保留
		makeVersion(8, 45, backup.TriggerScheduled),  // 第二阶段窗口 2 保留
		makeVersion(9, 120, backup.TriggerScheduled), // 恰好到总范围边界，删除
		makeVersion(10, 60, backup.TriggerManual),    // 手动备份在范围内也忽略
	}

	got := retentionVersionsToDelete(versions, stages, now)
	want := map[int64]bool{1: true, 5: true, 6: true, 9: true}
	if len(got) != len(want) {
		t.Fatalf("待删除版本 = %v, want %v", got, want)
	}
	for _, v := range got {
		if !want[v] {
			t.Fatalf("待删除版本 = %v, want %v", got, want)
		}
	}
}

func TestRetentionFirstStageKeepsAllAndNonDivisibleStage(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	stages := []model.BackupTaskStage{
		{Position: 1, DurationDays: 10, IntervalDays: 0},
		{Position: 2, DurationDays: 10, IntervalDays: 4},
	}
	makeVersion := func(versionNo int64, ageDays float64) backup.Version {
		return backup.Version{
			VersionNo:   versionNo,
			StartedAt:   now.Add(-time.Duration(ageDays * float64(24*time.Hour))),
			TriggerType: backup.TriggerScheduled,
		}
	}
	versions := []backup.Version{
		makeVersion(1, 1),
		makeVersion(2, 9),
		makeVersion(3, 11),
		makeVersion(4, 12), // 第二个阶段窗口 0，保留最新 3
		makeVersion(5, 15), // 窗口 1，保留
		makeVersion(6, 18), // 窗口 2（不完整窗口），保留
		makeVersion(7, 20), // 超过总范围 20 天，删除
	}
	got := retentionVersionsToDelete(versions, stages, now)
	want := map[int64]bool{4: true, 7: true}
	if len(got) != len(want) {
		t.Fatalf("待删除版本 = %v, want %v", got, want)
	}
	for _, v := range got {
		if !want[v] {
			t.Fatalf("待删除版本 = %v, want %v", got, want)
		}
	}
}
