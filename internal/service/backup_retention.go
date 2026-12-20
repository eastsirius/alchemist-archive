package service

import (
	"sort"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

type retentionBucketKey struct {
	stage  int
	bucket int
}

// retentionVersionsToDelete 根据多阶段保留配置计算需要删除的计划备份版本。
// 仅处理 trigger_type=scheduled 的版本，手动备份始终忽略。
func retentionVersionsToDelete(versions []backup.Version, stages []model.BackupTaskStage, now time.Time) []int64 {
	if len(stages) == 0 {
		return nil
	}
	ordered := append([]model.BackupTaskStage(nil), stages...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Position < ordered[j].Position })

	boundaries := make([]time.Duration, len(ordered))
	var cumulativeDays int
	for i, stage := range ordered {
		cumulativeDays += stage.DurationDays
		boundaries[i] = time.Duration(cumulativeDays) * 24 * time.Hour
	}
	totalRange := boundaries[len(boundaries)-1]

	type scheduledVersion struct {
		version backup.Version
		age     time.Duration
	}
	scheduled := make([]scheduledVersion, 0, len(versions))
	for _, v := range versions {
		if v.TriggerType != backup.TriggerScheduled {
			continue
		}
		age := now.Sub(v.StartedAt)
		if age < 0 {
			age = 0
		}
		scheduled = append(scheduled, scheduledVersion{version: v, age: age})
	}

	keepByBucket := make(map[retentionBucketKey]backup.Version)
	for _, item := range scheduled {
		key, directKeep := retentionKeyForAge(item.age, boundaries, ordered)
		if directKeep {
			continue
		}
		current, ok := keepByBucket[key]
		if !ok {
			keepByBucket[key] = item.version
			continue
		}
		if shouldKeepNewer(item.version, current) {
			keepByBucket[key] = item.version
		}
	}

	toDelete := make([]int64, 0)
	for _, item := range scheduled {
		if item.age >= totalRange {
			toDelete = append(toDelete, item.version.VersionNo)
			continue
		}
		key, directKeep := retentionKeyForAge(item.age, boundaries, ordered)
		if directKeep {
			continue
		}
		if kept, ok := keepByBucket[key]; !ok || kept.VersionNo != item.version.VersionNo {
			toDelete = append(toDelete, item.version.VersionNo)
		}
	}
	sort.Slice(toDelete, func(i, j int) bool { return toDelete[i] < toDelete[j] })
	return toDelete
}

// retentionKeyForAge 返回版本所属的保留窗口；directKeep 为 true 表示该阶段无间隔，全部保留。
func retentionKeyForAge(age time.Duration, boundaries []time.Duration, stages []model.BackupTaskStage) (retentionBucketKey, bool) {
	stageIdx := -1
	for i := range boundaries {
		if age < boundaries[i] {
			stageIdx = i
			break
		}
	}
	if stageIdx < 0 {
		return retentionBucketKey{}, true
	}
	if stages[stageIdx].IntervalDays <= 0 {
		return retentionBucketKey{}, true
	}
	stageStart := time.Duration(0)
	if stageIdx > 0 {
		stageStart = boundaries[stageIdx-1]
	}
	interval := time.Duration(stages[stageIdx].IntervalDays) * 24 * time.Hour
	return retentionBucketKey{
		stage:  stageIdx,
		bucket: int((age - stageStart) / interval),
	}, false
}

func shouldKeepNewer(candidate, current backup.Version) bool {
	if candidate.StartedAt.Equal(current.StartedAt) {
		return candidate.VersionNo > current.VersionNo
	}
	return candidate.StartedAt.After(current.StartedAt)
}
