package service

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

var timeOfDayPattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func encodeIntList(values []int) string {
	if len(values) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func decodeIntList(raw string) ([]int, error) {
	if raw == "" {
		return []int{}, nil
	}
	var values []int
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, fmt.Errorf("解析整数列表失败: %w", err)
	}
	return values, nil
}

func normalizeIntSet(values []int, min, max int) ([]int, error) {
	seen := make(map[int]bool, len(values))
	out := make([]int, 0, len(values))
	for _, v := range values {
		if v < min || v > max {
			return nil, fmt.Errorf("数值 %d 超出范围 %d-%d", v, min, max)
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Ints(out)
	return out, nil
}

func containsInt(values []int, target int) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

func parseTimeOfDay(value string) (int, int, error) {
	if !timeOfDayPattern.MatchString(value) {
		return 0, 0, fmt.Errorf("时间格式必须为 HH:MM")
	}
	t, err := time.Parse("15:04", value)
	if err != nil {
		return 0, 0, err
	}
	return t.Hour(), t.Minute(), nil
}

// computeInitialNextRun 计算创建、启用或触发配置变更后的首次执行时间。
func computeInitialNextRun(task *model.BackupTask, now time.Time, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.Local
	}
	switch task.TriggerType {
	case model.TaskTriggerInterval:
		if task.IntervalMinutes < 1 {
			return time.Time{}, fmt.Errorf("定时备份间隔必须大于 0")
		}
		if task.StartAt == nil || !task.StartAt.After(now) {
			return now.UTC(), nil
		}
		return task.StartAt.UTC(), nil
	case model.TaskTriggerDaily, model.TaskTriggerWeekly, model.TaskTriggerMonthly:
		return nextScheduledTime(task, now, loc)
	default:
		return time.Time{}, fmt.Errorf("不支持的触发方式: %s", task.TriggerType)
	}
}

// computeNextRunStrictlyAfter 计算严格晚于当前时间的下一次执行时间。
func computeNextRunStrictlyAfter(task *model.BackupTask, now time.Time, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.Local
	}
	switch task.TriggerType {
	case model.TaskTriggerInterval:
		if task.IntervalMinutes < 1 {
			return time.Time{}, fmt.Errorf("定时备份间隔必须大于 0")
		}
		interval := time.Duration(task.IntervalMinutes) * time.Minute
		if task.StartAt == nil {
			return now.Add(interval).UTC(), nil
		}
		if task.StartAt.After(now) {
			return task.StartAt.UTC(), nil
		}
		elapsed := now.Sub(*task.StartAt)
		steps := elapsed/interval + 1
		return task.StartAt.Add(steps * interval).UTC(), nil
	case model.TaskTriggerDaily, model.TaskTriggerWeekly, model.TaskTriggerMonthly:
		return nextScheduledTime(task, now, loc)
	default:
		return time.Time{}, fmt.Errorf("不支持的触发方式: %s", task.TriggerType)
	}
}

func nextScheduledTime(task *model.BackupTask, now time.Time, loc *time.Location) (time.Time, error) {
	hour, minute, err := parseTimeOfDay(task.TimeOfDay)
	if err != nil {
		return time.Time{}, err
	}
	base := now.In(loc)
	switch task.TriggerType {
	case model.TaskTriggerDaily:
		candidate := time.Date(base.Year(), base.Month(), base.Day(), hour, minute, 0, 0, loc)
		if !candidate.After(base) {
			candidate = candidate.AddDate(0, 0, 1)
		}
		return candidate.UTC(), nil
	case model.TaskTriggerWeekly:
		weekdays, err := decodeIntList(task.Weekdays)
		if err != nil {
			return time.Time{}, err
		}
		if len(weekdays) == 0 {
			return time.Time{}, fmt.Errorf("每周备份必须至少选择一天")
		}
		for offset := 0; offset <= 7; offset++ {
			day := base.AddDate(0, 0, offset)
			iso := int(day.Weekday())
			if iso == 0 {
				iso = 7
			}
			if !containsInt(weekdays, iso) {
				continue
			}
			candidate := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc)
			if candidate.After(base) {
				return candidate.UTC(), nil
			}
		}
		return time.Time{}, fmt.Errorf("无法计算每周备份时间")
	case model.TaskTriggerMonthly:
		monthDays, err := decodeIntList(task.MonthDays)
		if err != nil {
			return time.Time{}, err
		}
		if len(monthDays) == 0 {
			return time.Time{}, fmt.Errorf("每月备份必须至少选择一天")
		}
		firstOfMonth := time.Date(base.Year(), base.Month(), 1, 0, 0, 0, 0, loc)
		for offset := 0; offset <= 2; offset++ {
			monthStart := firstOfMonth.AddDate(0, offset, 0)
			year, month := monthStart.Year(), monthStart.Month()
			lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()
			effective := make(map[int]bool, len(monthDays))
			for _, d := range monthDays {
				if d > lastDay {
					d = lastDay
				}
				effective[d] = true
			}
			days := make([]int, 0, len(effective))
			for d := range effective {
				days = append(days, d)
			}
			sort.Ints(days)
			for _, d := range days {
				candidate := time.Date(year, month, d, hour, minute, 0, 0, loc)
				if candidate.After(base) {
					return candidate.UTC(), nil
				}
			}
		}
		return time.Time{}, fmt.Errorf("无法计算每月备份时间")
	default:
		return time.Time{}, fmt.Errorf("不支持的触发方式: %s", task.TriggerType)
	}
}
