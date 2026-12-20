package service

import (
	"testing"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

func TestComputeInitialNextRunInterval(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, loc)

	task := &model.BackupTask{TriggerType: model.TaskTriggerInterval, IntervalMinutes: 30}
	next, err := computeInitialNextRun(task, now, loc)
	if err != nil {
		t.Fatalf("computeInitialNextRun error = %v", err)
	}
	if !next.Equal(now.UTC()) {
		t.Fatalf("首次时间缺省应立即执行，得到 %v", next)
	}

	future := now.Add(time.Hour)
	task.StartAt = &future
	next, err = computeInitialNextRun(task, now, loc)
	if err != nil {
		t.Fatalf("computeInitialNextRun error = %v", err)
	}
	if !next.Equal(future.UTC()) {
		t.Fatalf("首次时间在未来应使用指定时间，得到 %v", next)
	}

	past := now.Add(-time.Hour)
	task.StartAt = &past
	next, err = computeInitialNextRun(task, now, loc)
	if err != nil {
		t.Fatalf("computeInitialNextRun error = %v", err)
	}
	if !next.Equal(now.UTC()) {
		t.Fatalf("首次时间在过去应立即执行，得到 %v", next)
	}
}

func TestComputeNextRunStrictlyAfterInterval(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, loc).UTC()
	task := &model.BackupTask{
		TriggerType:     model.TaskTriggerInterval,
		IntervalMinutes: 30,
		StartAt:         &start,
	}

	now := start.Add(10 * time.Minute)
	next, err := computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("computeNextRunStrictlyAfter error = %v", err)
	}
	if want := start.Add(30 * time.Minute); !next.Equal(want) {
		t.Fatalf("next = %v, want %v", next, want)
	}

	now = start.Add(30 * time.Minute)
	next, err = computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("computeNextRunStrictlyAfter error = %v", err)
	}
	if want := start.Add(60 * time.Minute); !next.Equal(want) {
		t.Fatalf("整点边界应严格晚于当前时间: next = %v, want %v", next, want)
	}

	now = start.Add(95 * time.Minute)
	next, err = computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("computeNextRunStrictlyAfter error = %v", err)
	}
	if want := start.Add(120 * time.Minute); !next.Equal(want) {
		t.Fatalf("跨多个间隔: next = %v, want %v", next, want)
	}
}

func TestComputeDailyNextRun(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, loc)
	task := &model.BackupTask{TriggerType: model.TaskTriggerDaily, TimeOfDay: "11:00"}

	next, err := computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want := time.Date(2026, 1, 1, 11, 0, 0, 0, loc)
	if !next.Equal(want.UTC()) {
		t.Fatalf("next = %v, want %v", next, want.UTC())
	}

	task.TimeOfDay = "09:00"
	next, err = computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want = time.Date(2026, 1, 2, 9, 0, 0, 0, loc)
	if !next.Equal(want.UTC()) {
		t.Fatalf("next = %v, want %v", next, want.UTC())
	}
}

func TestComputeWeeklyNextRun(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	// 2026-01-01 为星期四
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, loc)
	task := &model.BackupTask{
		TriggerType: model.TaskTriggerWeekly,
		TimeOfDay:   "08:00",
		Weekdays:    encodeIntList([]int{1}),
	}

	next, err := computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want := time.Date(2026, 1, 5, 8, 0, 0, 0, loc)
	if !next.Equal(want.UTC()) {
		t.Fatalf("next = %v, want %v", next, want.UTC())
	}

	task.Weekdays = encodeIntList([]int{4})
	task.TimeOfDay = "09:00"
	next, err = computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want = time.Date(2026, 1, 8, 9, 0, 0, 0, loc)
	if !next.Equal(want.UTC()) {
		t.Fatalf("next = %v, want %v", next, want.UTC())
	}
}

func TestComputeMonthlyNextRunWithClamp(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 1, 31, 10, 0, 0, 0, loc)
	task := &model.BackupTask{
		TriggerType: model.TaskTriggerMonthly,
		TimeOfDay:   "09:00",
		MonthDays:   encodeIntList([]int{31}),
	}

	next, err := computeNextRunStrictlyAfter(task, now, loc)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want := time.Date(2026, 2, 28, 9, 0, 0, 0, loc)
	if !next.Equal(want.UTC()) {
		t.Fatalf("平年 2 月应取最后一天: next = %v, want %v", next.UTC(), want.UTC())
	}

	// 闰年 2 月取 29 日；多个映射到同一天的日期合并为一次
	leapNow := time.Date(2024, 2, 1, 0, 0, 0, 0, loc)
	task.MonthDays = encodeIntList([]int{30, 31})
	next, err = computeNextRunStrictlyAfter(task, leapNow, loc)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want = time.Date(2024, 2, 29, 9, 0, 0, 0, loc)
	if !next.Equal(want.UTC()) {
		t.Fatalf("闰年 2 月应取 29 日: next = %v, want %v", next.UTC(), want.UTC())
	}

	// 多个日期选择当月最早且晚于当前时间的日期
	multiNow := time.Date(2026, 3, 10, 10, 0, 0, 0, loc)
	task.MonthDays = encodeIntList([]int{1, 15, 28})
	next, err = computeNextRunStrictlyAfter(task, multiNow, loc)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want = time.Date(2026, 3, 15, 9, 0, 0, 0, loc)
	if !next.Equal(want.UTC()) {
		t.Fatalf("多日期应取下一个匹配日期: next = %v, want %v", next.UTC(), want.UTC())
	}
}

func TestNormalizeIntSet(t *testing.T) {
	values, err := normalizeIntSet([]int{5, 1, 3, 1}, 1, 7)
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if len(values) != 3 || values[0] != 1 || values[1] != 3 || values[2] != 5 {
		t.Fatalf("normalizeIntSet = %v", values)
	}
	if _, err := normalizeIntSet([]int{0}, 1, 7); err == nil {
		t.Fatal("越界数值应返回错误")
	}
}

func TestParseTimeOfDay(t *testing.T) {
	if h, m, err := parseTimeOfDay("23:59"); err != nil || h != 23 || m != 59 {
		t.Fatalf("parseTimeOfDay = %d:%d, %v", h, m, err)
	}
	for _, bad := range []string{"", "3:04", "24:00", "12:60", "abc"} {
		if _, _, err := parseTimeOfDay(bad); err == nil {
			t.Fatalf("非法时间 %q 应返回错误", bad)
		}
	}
}
