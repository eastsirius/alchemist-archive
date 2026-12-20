package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

const (
	maxTaskNameLength        = 64
	maxTaskDescriptionLength = 512
)

// BackupTaskArchiveView 是备份任务关联的档案库摘要。
type BackupTaskArchiveView struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	DataDir string `json:"data_dir"`
}

// BackupTaskStageView 是备份任务阶段视图。
type BackupTaskStageView struct {
	Position     int `json:"position"`
	DurationDays int `json:"duration_days"`
	IntervalDays int `json:"interval_days"`
}

// BackupTaskView 是备份任务接口视图。
type BackupTaskView struct {
	ID              int64                   `json:"id"`
	Name            string                  `json:"name"`
	Description     string                  `json:"description"`
	Enabled         bool                    `json:"enabled"`
	TriggerType     string                  `json:"trigger_type"`
	IntervalMinutes int                     `json:"interval_minutes"`
	StartAt         *time.Time              `json:"start_at"`
	TimeOfDay       string                  `json:"time_of_day"`
	Weekdays        []int                   `json:"weekdays"`
	MonthDays       []int                   `json:"month_days"`
	Archives        []BackupTaskArchiveView `json:"archives"`
	Stages          []BackupTaskStageView   `json:"stages"`
	NextRunAt       *time.Time              `json:"next_run_at"`
	LastRunAt       *time.Time              `json:"last_run_at"`
	CreatedBy       int64                   `json:"created_by"`
	UpdatedBy       int64                   `json:"updated_by"`
	CreatedAt       time.Time               `json:"created_at"`
	UpdatedAt       time.Time               `json:"updated_at"`
}

// BackupTaskStageInput 是备份任务阶段输入。
type BackupTaskStageInput struct {
	DurationDays int `json:"duration_days"`
	IntervalDays int `json:"interval_days"`
}

// BackupTaskInput 是创建/修改备份任务的输入。
type BackupTaskInput struct {
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	Enabled         *bool                  `json:"enabled"`
	TriggerType     string                 `json:"trigger_type"`
	IntervalMinutes int                    `json:"interval_minutes"`
	StartAt         *time.Time             `json:"start_at"`
	TimeOfDay       string                 `json:"time_of_day"`
	Weekdays        []int                  `json:"weekdays"`
	MonthDays       []int                  `json:"month_days"`
	ArchiveIDs      []int64                `json:"archive_ids"`
	Stages          []BackupTaskStageInput `json:"stages"`
}

type normalizedBackupTask struct {
	Name            string
	Description     string
	TriggerType     string
	IntervalMinutes int
	StartAt         *time.Time
	TimeOfDay       string
	Weekdays        []int
	MonthDays       []int
	ArchiveIDs      []int64
	Stages          []model.BackupTaskStage
}

// ListBackupTasks 分页查询备份任务。
func (s *Service) ListBackupTasks(ctx context.Context, query string, page, pageSize int) ([]BackupTaskView, int64, error) {
	tasks, total, err := s.store.ListBackupTasks(ctx, strings.TrimSpace(query), page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	views, err := s.buildBackupTaskViews(ctx, tasks)
	if err != nil {
		return nil, 0, err
	}
	return views, total, nil
}

// GetBackupTask 返回备份任务详情。
func (s *Service) GetBackupTask(ctx context.Context, id int64) (*BackupTaskView, error) {
	task, err := s.getBackupTaskModel(ctx, id)
	if err != nil {
		return nil, err
	}
	views, err := s.buildBackupTaskViews(ctx, []model.BackupTask{*task})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, apperr.BackupTaskNotFound
	}
	return &views[0], nil
}

// CreateBackupTask 创建备份任务。
func (s *Service) CreateBackupTask(ctx context.Context, actor *model.User, in BackupTaskInput) (*BackupTaskView, error) {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := time.Now().UTC()
	norm, err := normalizeBackupTaskInput(in, now)
	if err != nil {
		return nil, err
	}
	if err := s.validateBackupTaskArchives(ctx, norm.ArchiveIDs); err != nil {
		return nil, err
	}

	actorID := int64(0)
	if actor != nil {
		actorID = actor.ID
	}
	task := &model.BackupTask{
		Name:            norm.Name,
		Description:     norm.Description,
		Enabled:         enabled,
		TriggerType:     norm.TriggerType,
		IntervalMinutes: norm.IntervalMinutes,
		StartAt:         norm.StartAt,
		TimeOfDay:       norm.TimeOfDay,
		Weekdays:        encodeIntList(norm.Weekdays),
		MonthDays:       encodeIntList(norm.MonthDays),
		CreatedBy:       actorID,
		UpdatedBy:       actorID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if task.Enabled {
		next, err := computeInitialNextRun(task, now, time.Local)
		if err != nil {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		task.NextRunAt = &next
	}
	if err := s.store.CreateBackupTask(ctx, task, norm.ArchiveIDs, norm.Stages); err != nil {
		switch {
		case errors.Is(err, store.ErrBackupTaskNameConflict):
			return nil, apperr.BackupTaskNameExists
		case errors.Is(err, store.ErrBackupTaskArchiveConflict):
			return nil, apperr.BackupTaskArchiveConflict
		default:
			return nil, err
		}
	}
	s.wakeTaskScheduler()
	return s.GetBackupTask(ctx, task.ID)
}

// UpdateBackupTask 修改备份任务。
func (s *Service) UpdateBackupTask(ctx context.Context, actor *model.User, id int64, in BackupTaskInput) (*BackupTaskView, error) {
	existing, err := s.getBackupTaskModel(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	norm, err := normalizeBackupTaskInput(in, now)
	if err != nil {
		return nil, err
	}
	if err := s.validateBackupTaskArchives(ctx, norm.ArchiveIDs); err != nil {
		return nil, err
	}

	task := *existing
	task.Name = norm.Name
	task.Description = norm.Description
	task.Enabled = enabled
	task.TriggerType = norm.TriggerType
	task.IntervalMinutes = norm.IntervalMinutes
	task.StartAt = norm.StartAt
	task.TimeOfDay = norm.TimeOfDay
	task.Weekdays = encodeIntList(norm.Weekdays)
	task.MonthDays = encodeIntList(norm.MonthDays)

	triggerChanged := backupTaskTriggerChanged(existing, &task)
	actorID := int64(0)
	if actor != nil {
		actorID = actor.ID
	}
	task.UpdatedBy = actorID
	task.UpdatedAt = now

	if !task.Enabled {
		task.NextRunAt = nil
	} else if triggerChanged || !existing.Enabled || existing.NextRunAt == nil {
		next, err := computeInitialNextRun(&task, now, time.Local)
		if err != nil {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		task.NextRunAt = &next
	}

	if err := s.store.SaveBackupTask(ctx, &task, norm.ArchiveIDs, norm.Stages); err != nil {
		switch {
		case errors.Is(err, store.ErrBackupTaskNameConflict):
			return nil, apperr.BackupTaskNameExists
		case errors.Is(err, store.ErrBackupTaskArchiveConflict):
			return nil, apperr.BackupTaskArchiveConflict
		default:
			return nil, err
		}
	}
	s.wakeTaskScheduler()
	return s.GetBackupTask(ctx, id)
}

// DeleteBackupTask 删除备份任务，不删除已产生的备份版本。
func (s *Service) DeleteBackupTask(ctx context.Context, id int64) error {
	if err := s.store.DeleteBackupTask(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperr.BackupTaskNotFound
		}
		return err
	}
	s.wakeTaskScheduler()
	return nil
}

func (s *Service) getBackupTaskModel(ctx context.Context, id int64) (*model.BackupTask, error) {
	task, err := s.store.BackupTaskByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.BackupTaskNotFound
		}
		return nil, err
	}
	return task, nil
}

func (s *Service) validateBackupTaskArchives(ctx context.Context, archiveIDs []int64) error {
	archives, err := s.store.ArchivesByIDs(ctx, archiveIDs)
	if err != nil {
		return err
	}
	if len(archives) != len(archiveIDs) {
		return apperr.ArchiveNotFound
	}
	return nil
}

func normalizeBackupTaskInput(in BackupTaskInput, now time.Time) (*normalizedBackupTask, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, apperr.NameRequired
	}
	if utf8.RuneCountInString(name) > maxTaskNameLength {
		return nil, apperr.NameTooLong
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > maxTaskDescriptionLength {
		return nil, apperr.InvalidRequest
	}

	archiveIDs, err := normalizeArchiveIDList(in.ArchiveIDs)
	if err != nil {
		return nil, err
	}
	if len(archiveIDs) == 0 {
		return nil, apperr.BackupTaskArchiveRequired
	}

	out := &normalizedBackupTask{
		Name:        name,
		Description: desc,
		TriggerType: strings.TrimSpace(in.TriggerType),
		ArchiveIDs:  archiveIDs,
		Weekdays:    []int{},
		MonthDays:   []int{},
	}

	switch out.TriggerType {
	case model.TaskTriggerInterval:
		if in.IntervalMinutes < 1 {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		out.IntervalMinutes = in.IntervalMinutes
		if in.StartAt != nil && !in.StartAt.IsZero() {
			start := in.StartAt.UTC()
			out.StartAt = &start
		} else {
			start := now.UTC()
			out.StartAt = &start
		}
	case model.TaskTriggerDaily:
		timeOfDay := strings.TrimSpace(in.TimeOfDay)
		if _, _, err := parseTimeOfDay(timeOfDay); err != nil {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		out.TimeOfDay = timeOfDay
	case model.TaskTriggerWeekly:
		timeOfDay := strings.TrimSpace(in.TimeOfDay)
		if _, _, err := parseTimeOfDay(timeOfDay); err != nil {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		weekdays, err := normalizeIntSet(in.Weekdays, 1, 7)
		if err != nil || len(weekdays) == 0 {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		out.TimeOfDay = timeOfDay
		out.Weekdays = weekdays
	case model.TaskTriggerMonthly:
		timeOfDay := strings.TrimSpace(in.TimeOfDay)
		if _, _, err := parseTimeOfDay(timeOfDay); err != nil {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		monthDays, err := normalizeIntSet(in.MonthDays, 1, 31)
		if err != nil || len(monthDays) == 0 {
			return nil, apperr.BackupTaskScheduleInvalid
		}
		out.TimeOfDay = timeOfDay
		out.MonthDays = monthDays
	default:
		return nil, apperr.BackupTaskScheduleInvalid
	}

	if len(in.Stages) == 0 {
		out.Stages = []model.BackupTaskStage{{Position: 1, DurationDays: 30, IntervalDays: 0}}
	} else {
		out.Stages = make([]model.BackupTaskStage, 0, len(in.Stages))
		for i, stage := range in.Stages {
			if stage.DurationDays < 1 {
				return nil, apperr.BackupTaskStageInvalid
			}
			interval := stage.IntervalDays
			if i == 0 {
				interval = 0
			} else if interval < 1 {
				return nil, apperr.BackupTaskStageInvalid
			}
			out.Stages = append(out.Stages, model.BackupTaskStage{
				Position:     i + 1,
				DurationDays: stage.DurationDays,
				IntervalDays: interval,
			})
		}
	}
	return out, nil
}

func normalizeArchiveIDList(ids []int64) ([]int64, error) {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, apperr.InvalidRequest
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

func backupTaskTriggerChanged(oldTask, newTask *model.BackupTask) bool {
	if oldTask.TriggerType != newTask.TriggerType ||
		oldTask.IntervalMinutes != newTask.IntervalMinutes ||
		oldTask.TimeOfDay != newTask.TimeOfDay {
		return true
	}
	if (oldTask.StartAt == nil) != (newTask.StartAt == nil) {
		return true
	}
	if oldTask.StartAt != nil && !oldTask.StartAt.Equal(*newTask.StartAt) {
		return true
	}
	if oldTask.Weekdays != newTask.Weekdays || oldTask.MonthDays != newTask.MonthDays {
		return true
	}
	return false
}

func (s *Service) buildBackupTaskViews(ctx context.Context, tasks []model.BackupTask) ([]BackupTaskView, error) {
	views := make([]BackupTaskView, 0, len(tasks))
	if len(tasks) == 0 {
		return views, nil
	}
	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	archiveMap, err := s.store.BackupTaskArchiveMap(ctx, ids)
	if err != nil {
		return nil, err
	}
	stageMap, err := s.store.BackupTaskStagesMap(ctx, ids)
	if err != nil {
		return nil, err
	}
	allArchiveIDs := make([]int64, 0)
	seenArchive := make(map[int64]bool)
	for _, list := range archiveMap {
		for _, id := range list {
			if !seenArchive[id] {
				seenArchive[id] = true
				allArchiveIDs = append(allArchiveIDs, id)
			}
		}
	}
	archives, err := s.store.ArchivesByIDs(ctx, allArchiveIDs)
	if err != nil {
		return nil, err
	}

	for _, task := range tasks {
		weekdays, _ := decodeIntList(task.Weekdays)
		monthDays, _ := decodeIntList(task.MonthDays)
		if weekdays == nil {
			weekdays = []int{}
		}
		if monthDays == nil {
			monthDays = []int{}
		}
		archiveViews := make([]BackupTaskArchiveView, 0)
		for _, archiveID := range archiveMap[task.ID] {
			if archive, ok := archives[archiveID]; ok {
				archiveViews = append(archiveViews, BackupTaskArchiveView{
					ID:      archive.ID,
					Name:    archive.Name,
					DataDir: archive.DataDir,
				})
			}
		}
		stageViews := make([]BackupTaskStageView, 0, len(stageMap[task.ID]))
		for _, stage := range stageMap[task.ID] {
			stageViews = append(stageViews, BackupTaskStageView{
				Position:     stage.Position,
				DurationDays: stage.DurationDays,
				IntervalDays: stage.IntervalDays,
			})
		}
		views = append(views, BackupTaskView{
			ID:              task.ID,
			Name:            task.Name,
			Description:     task.Description,
			Enabled:         task.Enabled,
			TriggerType:     task.TriggerType,
			IntervalMinutes: task.IntervalMinutes,
			StartAt:         task.StartAt,
			TimeOfDay:       task.TimeOfDay,
			Weekdays:        weekdays,
			MonthDays:       monthDays,
			Archives:        archiveViews,
			Stages:          stageViews,
			NextRunAt:       task.NextRunAt,
			LastRunAt:       task.LastRunAt,
			CreatedBy:       task.CreatedBy,
			UpdatedBy:       task.UpdatedBy,
			CreatedAt:       task.CreatedAt,
			UpdatedAt:       task.UpdatedAt,
		})
	}
	return views, nil
}
