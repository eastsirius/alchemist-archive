package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

// ArchiveBackupRecordView 是档案库备份记录视图。
type ArchiveBackupRecordView struct {
	ID           int64          `json:"id"`
	Action       string         `json:"action"`
	Status       string         `json:"status"`
	TriggerType  string         `json:"trigger_type"`
	VersionNo    *int64         `json:"version_no"`
	Versions     []int64        `json:"versions"`
	TaskID       int64          `json:"task_id,omitempty"`
	TaskName     string         `json:"task_name,omitempty"`
	TaskRunID    int64          `json:"task_run_id,omitempty"`
	OperatorID   int64          `json:"operator_id"`
	OperatorName string         `json:"operator_name"`
	Detail       map[string]any `json:"detail"`
	ErrorMessage string         `json:"error_message"`
	CreatedAt    time.Time      `json:"created_at"`
}

// BackupRunRecordView 是独立备份记录中关联的档案库备份记录快照。
type BackupRunRecordView struct {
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
	CreatedAt      time.Time      `json:"created_at"`
}

// BackupRunArchiveView 是独立备份记录中单个关联档案库的执行情况。
type BackupRunArchiveView struct {
	ID           int64                 `json:"id"`
	ArchiveID    int64                 `json:"archive_id"`
	ArchiveName  string                `json:"archive_name"`
	Status       string                `json:"status"`
	ErrorMessage string                `json:"error_message"`
	Records      []BackupRunRecordView `json:"records"`
}

// BackupRunView 是独立备份记录列表项。
type BackupRunView struct {
	ID           int64      `json:"id"`
	TaskID       int64      `json:"task_id"`
	TaskName     string     `json:"task_name"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	ArchiveCount int64      `json:"archive_count"`
	RecordCount  int64      `json:"record_count"`
	ErrorMessage string     `json:"error_message"`
}

// BackupRunDetailView 是独立备份记录详情。
type BackupRunDetailView struct {
	BackupRunView
	Archives []BackupRunArchiveView `json:"archives"`
}

type operationLogMeta struct {
	TriggerType     string  `json:"trigger_type"`
	TaskID          int64   `json:"task_id"`
	TaskName        string  `json:"task_name"`
	TaskRunID       int64   `json:"task_run_id"`
	DeletedVersions []int64 `json:"deleted_versions"`
}

type normalizedOperationLog struct {
	Action       string
	Status       string
	TriggerType  string
	VersionNo    *int64
	Versions     []int64
	TaskID       int64
	TaskName     string
	TaskRunID    int64
	OperatorID   int64
	OperatorName string
	Detail       map[string]any
	DetailJSON   string
	ErrorMessage string
	CreatedAt    time.Time
}

func normalizeOperationLog(log backup.OperationLog) normalizedOperationLog {
	out := normalizedOperationLog{
		Status:       log.Status,
		VersionNo:    log.VersionNo,
		Versions:     []int64{},
		OperatorID:   log.OperatorID,
		OperatorName: log.OperatorName,
		Detail:       map[string]any{},
		DetailJSON:   "{}",
		ErrorMessage: log.ErrorMessage,
		CreatedAt:    log.CreatedAt,
	}
	switch log.OpType {
	case backup.OpBackupCreate:
		out.Action = model.BackupRecordActionCreate
	case backup.OpBackupDelete:
		out.Action = model.BackupRecordActionDelete
	default:
		out.Action = log.OpType
	}
	if len(log.Detail) > 0 {
		out.DetailJSON = string(log.Detail)
		var detail map[string]any
		if err := json.Unmarshal(log.Detail, &detail); err == nil && detail != nil {
			out.Detail = detail
		}
		var meta operationLogMeta
		if err := json.Unmarshal(log.Detail, &meta); err == nil {
			out.TriggerType = meta.TriggerType
			out.TaskID = meta.TaskID
			out.TaskName = meta.TaskName
			out.TaskRunID = meta.TaskRunID
			if len(meta.DeletedVersions) > 0 {
				out.Versions = append([]int64{}, meta.DeletedVersions...)
			}
		}
	}
	if out.TriggerType == "" {
		if log.OperatorID == 0 {
			out.TriggerType = backup.TriggerScheduled
		} else {
			out.TriggerType = backup.TriggerManual
		}
	}
	return out
}

// ListBackupRuns 分页查询独立备份记录（任务执行记录）。
func (s *Service) ListBackupRuns(ctx context.Context, query, status string, page, pageSize int) ([]BackupRunView, int64, error) {
	runs, total, err := s.store.ListBackupRuns(ctx, strings.TrimSpace(query), strings.TrimSpace(status), page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	views := make([]BackupRunView, 0, len(runs))
	if len(runs) == 0 {
		return views, total, nil
	}
	runIDs := make([]int64, 0, len(runs))
	for _, run := range runs {
		runIDs = append(runIDs, run.ID)
	}
	stats, err := s.store.BackupRunStatsByIDs(ctx, runIDs)
	if err != nil {
		return nil, 0, err
	}
	for _, run := range runs {
		item := buildBackupRunView(run, stats[run.ID])
		views = append(views, item)
	}
	return views, total, nil
}

// GetBackupRun 返回独立备份记录详情及关联档案库备份记录。
func (s *Service) GetBackupRun(ctx context.Context, id int64) (*BackupRunDetailView, error) {
	run, err := s.store.BackupRunByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.BackupRunNotFound
		}
		return nil, err
	}
	statsMap, err := s.store.BackupRunStatsByIDs(ctx, []int64{run.ID})
	if err != nil {
		return nil, err
	}
	archives, err := s.store.BackupRunArchivesByRunID(ctx, run.ID)
	if err != nil {
		return nil, err
	}
	records, err := s.store.BackupRunArchiveRecordsByRunID(ctx, run.ID)
	if err != nil {
		return nil, err
	}
	recordsByArchive := make(map[int64][]BackupRunRecordView)
	for _, record := range records {
		recordView := buildBackupRunRecordView(record)
		recordsByArchive[record.ArchiveID] = append(recordsByArchive[record.ArchiveID], recordView)
	}
	detail := &BackupRunDetailView{
		BackupRunView: buildBackupRunView(*run, statsMap[run.ID]),
		Archives:      make([]BackupRunArchiveView, 0, len(archives)),
	}
	for _, archive := range archives {
		archiveRecords := recordsByArchive[archive.ArchiveID]
		if archiveRecords == nil {
			archiveRecords = []BackupRunRecordView{}
		}
		detail.Archives = append(detail.Archives, BackupRunArchiveView{
			ID:           archive.ID,
			ArchiveID:    archive.ArchiveID,
			ArchiveName:  archive.ArchiveName,
			Status:       archive.Status,
			ErrorMessage: archive.ErrorMessage,
			Records:      archiveRecords,
		})
	}
	return detail, nil
}

func buildBackupRunView(run model.BackupRun, stats store.BackupRunStats) BackupRunView {
	return BackupRunView{
		ID:           run.ID,
		TaskID:       run.TaskID,
		TaskName:     run.TaskName,
		Status:       run.Status,
		StartedAt:    run.StartedAt,
		FinishedAt:   run.FinishedAt,
		ArchiveCount: stats.ArchiveCount,
		RecordCount:  stats.RecordCount,
		ErrorMessage: run.ErrorMessage,
	}
}

func buildBackupRunRecordView(record model.BackupRunArchiveRecord) BackupRunRecordView {
	versions := []int64{}
	if record.VersionsJSON != "" {
		_ = json.Unmarshal([]byte(record.VersionsJSON), &versions)
	}
	if versions == nil {
		versions = []int64{}
	}
	detail := map[string]any{}
	if record.DetailJSON != "" {
		_ = json.Unmarshal([]byte(record.DetailJSON), &detail)
	}
	if detail == nil {
		detail = map[string]any{}
	}
	return BackupRunRecordView{
		ID:             record.ID,
		OperationLogID: record.OperationLogID,
		ArchiveID:      record.ArchiveID,
		Action:         record.Action,
		Status:         record.Status,
		TriggerType:    record.TriggerType,
		VersionNo:      record.VersionNo,
		Versions:       versions,
		OperatorID:     record.OperatorID,
		OperatorName:   record.OperatorName,
		Detail:         detail,
		ErrorMessage:   record.ErrorMessage,
		CreatedAt:      record.CreatedAt,
	}
}

// ListArchiveBackupRecords 查询档案库的备份创建/删除记录（复用 operation_logs）。
func (s *Service) ListArchiveBackupRecords(ctx context.Context, archiveID int64, page, pageSize int) ([]ArchiveBackupRecordView, int64, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, 0, err
	}
	backupDir := s.archiveBackupDir(archive.ID)
	if !backup.RepoExists(backupDir) {
		return []ArchiveBackupRecordView{}, 0, nil
	}
	repo, err := backup.OpenRepo(backupDir)
	if err != nil {
		if errors.Is(err, backup.ErrRepoNotFound) {
			return []ArchiveBackupRecordView{}, 0, nil
		}
		return nil, 0, err
	}
	defer repo.Close()
	if err := repo.EnsureUpgraded(); err != nil {
		return nil, 0, err
	}
	logs, total, err := repo.ListBackupOperations(page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	views := make([]ArchiveBackupRecordView, 0, len(logs))
	for _, log := range logs {
		normalized := normalizeOperationLog(log)
		views = append(views, ArchiveBackupRecordView{
			ID:           log.ID,
			Action:       normalized.Action,
			Status:       normalized.Status,
			TriggerType:  normalized.TriggerType,
			VersionNo:    normalized.VersionNo,
			Versions:     normalized.Versions,
			TaskID:       normalized.TaskID,
			TaskName:     normalized.TaskName,
			TaskRunID:    normalized.TaskRunID,
			OperatorID:   normalized.OperatorID,
			OperatorName: normalized.OperatorName,
			Detail:       normalized.Detail,
			ErrorMessage: normalized.ErrorMessage,
			CreatedAt:    normalized.CreatedAt,
		})
	}
	return views, total, nil
}

func (s *Service) maxOperationLogID(archiveID int64) int64 {
	backupDir := s.archiveBackupDir(archiveID)
	if !backup.RepoExists(backupDir) {
		return 0
	}
	repo, err := backup.OpenRepo(backupDir)
	if err != nil {
		return 0
	}
	defer repo.Close()
	id, err := repo.MaxOperationLogID()
	if err != nil {
		return 0
	}
	return id
}

func (s *Service) captureArchiveOperationRecords(runID, archiveID, afterID int64, opTypes ...string) ([]model.BackupRunArchiveRecord, error) {
	backupDir := s.archiveBackupDir(archiveID)
	if !backup.RepoExists(backupDir) {
		return nil, nil
	}
	repo, err := backup.OpenRepo(backupDir)
	if err != nil {
		return nil, err
	}
	logs, err := repo.OperationLogsAfterID(afterID, opTypes...)
	_ = repo.Close()
	if err != nil {
		return nil, err
	}
	records := make([]model.BackupRunArchiveRecord, 0, len(logs))
	for _, log := range logs {
		normalized := normalizeOperationLog(log)
		versionsJSON, err := json.Marshal(normalized.Versions)
		if err != nil {
			versionsJSON = []byte("[]")
		}
		records = append(records, model.BackupRunArchiveRecord{
			RunID:          runID,
			ArchiveID:      archiveID,
			OperationLogID: log.ID,
			Action:         normalized.Action,
			Status:         normalized.Status,
			TriggerType:    normalized.TriggerType,
			VersionNo:      normalized.VersionNo,
			VersionsJSON:   string(versionsJSON),
			OperatorID:     normalized.OperatorID,
			OperatorName:   normalized.OperatorName,
			DetailJSON:     normalized.DetailJSON,
			ErrorMessage:   normalized.ErrorMessage,
			CreatedAt:      normalized.CreatedAt,
		})
	}
	return records, nil
}
