package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
	"gitee.com/eastsirius/alchemist-archive/internal/store"
)

const (
	maxArchiveNameLength  = 64
	maxArchiveDescLength  = 512
	maxArchiveErrorLength = 1000
)

// ArchiveView 是接口返回的档案库视图。
type ArchiveView struct {
	ID               int64         `json:"id"`
	Name             string        `json:"name"`
	Description      string        `json:"description"`
	DataDir          string        `json:"data_dir"`
	BackupDir        string        `json:"backup_dir"`
	LastVersion      int64         `json:"last_version"`
	LastBackupAt     *time.Time    `json:"last_backup_at"`
	LastBackupStatus string        `json:"last_backup_status"`
	LastBackupError  string        `json:"last_backup_error"`
	BackingUp        bool          `json:"backing_up"`
	DeletingVersions bool          `json:"deleting_versions"`
	LatestDirName    string        `json:"latest_dir_name"`
	Stats            *backup.Stats `json:"stats"`
	CreatedBy        int64         `json:"created_by"`
	UpdatedBy        int64         `json:"updated_by"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// ArchiveCreateInput 是新建档案库的输入。
type ArchiveCreateInput struct {
	Name        string
	Description string
	DataDir     string
	BackupDir   string
}

// ArchiveUpdateInput 是修改档案库的输入。
type ArchiveUpdateInput struct {
	Name        *string
	Description *string
	DataDir     *string
	BackupDir   *string
}

// CreateArchive 创建档案库并初始化备份数据库。
func (s *Service) CreateArchive(ctx context.Context, actor *model.User, in ArchiveCreateInput) (*ArchiveView, error) {
	name, err := validateArchiveName(in.Name)
	if err != nil {
		return nil, err
	}
	desc, err := validateArchiveDescription(in.Description)
	if err != nil {
		return nil, err
	}
	dataDir, err := normalizeArchiveDir(in.DataDir)
	if err != nil {
		return nil, err
	}
	backupDir, err := normalizeArchiveDir(in.BackupDir)
	if err != nil {
		return nil, err
	}
	if pathOverlap(dataDir, backupDir) {
		return nil, apperr.ArchivePathConflict
	}
	if err := checkDataDir(dataDir); err != nil {
		return nil, err
	}
	exists, err := s.store.ArchiveNameExists(ctx, name, 0)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, apperr.ArchiveNameExists
	}
	if err := s.checkPathConflicts(ctx, 0, dataDir, backupDir); err != nil {
		return nil, err
	}
	if err := backup.InitRepo(backupDir); err != nil {
		return nil, apperr.ArchivePathInvalid
	}

	now := time.Now().UTC()
	actorID := int64(0)
	if actor != nil {
		actorID = actor.ID
	}
	archive := &model.Archive{
		Name:        name,
		Description: desc,
		DataDir:     dataDir,
		BackupDir:   backupDir,
		CreatedBy:   actorID,
		UpdatedBy:   actorID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.store.CreateArchive(ctx, archive); err != nil {
		if errors.Is(err, store.ErrArchiveNameConflict) {
			return nil, apperr.ArchiveNameExists
		}
		if errors.Is(err, store.ErrArchiveBackupDirConflict) {
			return nil, apperr.ArchivePathConflict
		}
		return nil, err
	}

	if err := appendArchiveLog(backupDir, backup.LogInput{
		OpType:       backup.OpArchiveCreate,
		Status:       backup.StatusSuccess,
		OperatorID:   actorID,
		OperatorName: displayNameOf(actor),
		Detail: map[string]any{
			"name":        name,
			"description": desc,
			"data_dir":    dataDir,
			"backup_dir":  backupDir,
		},
		CreatedAt: now,
	}); err != nil {
		return nil, err
	}

	view := s.buildArchiveView(archive)
	return &view, nil
}

// UpdateArchive 修改档案库配置。
func (s *Service) UpdateArchive(ctx context.Context, actor *model.User, id int64, in ArchiveUpdateInput) (*ArchiveView, error) {
	archive, err := s.getArchiveModel(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.backups.IsRunning(id) || s.backups.IsDeleting(id) {
		return nil, apperr.ArchiveBusy
	}

	newArchive := *archive
	changed := map[string]any{}

	if in.Name != nil {
		name, err := validateArchiveName(*in.Name)
		if err != nil {
			return nil, err
		}
		if name != newArchive.Name {
			exists, err := s.store.ArchiveNameExists(ctx, name, id)
			if err != nil {
				return nil, err
			}
			if exists {
				return nil, apperr.ArchiveNameExists
			}
			changed["name"] = map[string]any{"old": newArchive.Name, "new": name}
			newArchive.Name = name
		}
	}
	if in.Description != nil {
		desc, err := validateArchiveDescription(*in.Description)
		if err != nil {
			return nil, err
		}
		if desc != newArchive.Description {
			changed["description"] = map[string]any{"old": newArchive.Description, "new": desc}
			newArchive.Description = desc
		}
	}

	backupDirChanged := false
	if in.DataDir != nil {
		dataDir, err := normalizeArchiveDir(*in.DataDir)
		if err != nil {
			return nil, err
		}
		if dataDir != newArchive.DataDir {
			if newArchive.LastVersion > 0 {
				return nil, apperr.ArchivePathImmutable
			}
			if err := checkDataDir(dataDir); err != nil {
				return nil, err
			}
			changed["data_dir"] = map[string]any{"old": newArchive.DataDir, "new": dataDir}
			newArchive.DataDir = dataDir
		}
	}
	if in.BackupDir != nil {
		backupDir, err := normalizeArchiveDir(*in.BackupDir)
		if err != nil {
			return nil, err
		}
		if backupDir != newArchive.BackupDir {
			if newArchive.LastVersion > 0 {
				return nil, apperr.ArchivePathImmutable
			}
			changed["backup_dir"] = map[string]any{"old": newArchive.BackupDir, "new": backupDir}
			newArchive.BackupDir = backupDir
			backupDirChanged = true
		}
	}

	if (in.DataDir != nil || in.BackupDir != nil) &&
		(newArchive.DataDir != archive.DataDir || newArchive.BackupDir != archive.BackupDir) {
		if pathOverlap(newArchive.DataDir, newArchive.BackupDir) {
			return nil, apperr.ArchivePathConflict
		}
		if err := s.checkPathConflicts(ctx, id, newArchive.DataDir, newArchive.BackupDir); err != nil {
			return nil, err
		}
	}
	if len(changed) == 0 {
		view := s.buildArchiveView(archive)
		return &view, nil
	}

	if backupDirChanged {
		if err := backup.InitRepo(newArchive.BackupDir); err != nil {
			return nil, apperr.ArchivePathInvalid
		}
	}

	now := time.Now().UTC()
	actorID := int64(0)
	if actor != nil {
		actorID = actor.ID
	}
	newArchive.UpdatedBy = actorID
	newArchive.UpdatedAt = now
	if err := s.store.SaveArchive(ctx, &newArchive); err != nil {
		if errors.Is(err, store.ErrArchiveNameConflict) {
			return nil, apperr.ArchiveNameExists
		}
		if errors.Is(err, store.ErrArchiveBackupDirConflict) {
			return nil, apperr.ArchivePathConflict
		}
		return nil, err
	}

	if err := appendArchiveLog(newArchive.BackupDir, backup.LogInput{
		OpType:       backup.OpArchiveUpdate,
		Status:       backup.StatusSuccess,
		OperatorID:   actorID,
		OperatorName: displayNameOf(actor),
		Detail: map[string]any{
			"changes": changed,
		},
		CreatedAt: now,
	}); err != nil {
		return nil, err
	}

	view := s.buildArchiveView(&newArchive)
	return &view, nil
}

// DeleteArchive 删除档案库记录，可选同时删除备份数据。
func (s *Service) DeleteArchive(ctx context.Context, id int64, deleteBackupData bool) error {
	archive, err := s.getArchiveModel(ctx, id)
	if err != nil {
		return err
	}
	if s.backups.IsRunning(id) || s.backups.IsDeleting(id) {
		return apperr.ArchiveBusy
	}
	if deleteBackupData {
		if err := s.validateDeleteBackupDir(ctx, archive); err != nil {
			return err
		}
		if err := os.RemoveAll(archive.BackupDir); err != nil {
			return fmt.Errorf("删除备份数据失败: %w", err)
		}
	}
	if err := s.store.DeleteArchive(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return apperr.ArchiveNotFound
		}
		return err
	}
	return nil
}

func (s *Service) validateDeleteBackupDir(ctx context.Context, archive *model.Archive) error {
	dir := filepath.Clean(archive.BackupDir)
	if dir == "" || !filepath.IsAbs(dir) || dir == string(os.PathSeparator) || filepath.Dir(dir) == dir {
		return apperr.ArchivePathInvalid
	}
	if pathOverlap(dir, archive.DataDir) {
		return apperr.ArchivePathConflict
	}
	others, err := s.store.AllArchives(ctx)
	if err != nil {
		return err
	}
	for _, other := range others {
		if other.ID == archive.ID {
			continue
		}
		if pathOverlap(dir, other.DataDir) || pathOverlap(dir, other.BackupDir) {
			return apperr.ArchivePathConflict
		}
	}
	return nil
}

// ListArchives 分页查询档案库。
func (s *Service) ListArchives(ctx context.Context, query string, page, pageSize int) ([]ArchiveView, int64, error) {
	archives, total, err := s.store.ListArchives(ctx, strings.TrimSpace(query), page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	views := make([]ArchiveView, 0, len(archives))
	for i := range archives {
		views = append(views, s.buildArchiveView(&archives[i]))
	}
	return views, total, nil
}

// GetArchive 返回档案库详情。
func (s *Service) GetArchive(ctx context.Context, id int64) (*ArchiveView, error) {
	archive, err := s.getArchiveModel(ctx, id)
	if err != nil {
		return nil, err
	}
	view := s.buildArchiveView(archive)
	return &view, nil
}

// StartArchiveBackup 触发档案库后台备份。
func (s *Service) StartArchiveBackup(ctx context.Context, actor *model.User, id int64) error {
	archive, err := s.getArchiveModel(ctx, id)
	if err != nil {
		return err
	}
	return s.backups.Start(archive, actor)
}

// ListArchiveOperations 分页查询档案库操作历史。
func (s *Service) ListArchiveOperations(ctx context.Context, id int64, page, pageSize int) ([]backup.OperationLog, int64, error) {
	archive, err := s.getArchiveModel(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	if !backup.RepoExists(archive.BackupDir) {
		return []backup.OperationLog{}, 0, nil
	}
	repo, err := backup.OpenRepo(archive.BackupDir)
	if err != nil {
		return nil, 0, err
	}
	defer repo.Close()
	return repo.ListOperations(page, pageSize)
}

func (s *Service) getArchiveModel(ctx context.Context, id int64) (*model.Archive, error) {
	archive, err := s.store.ArchiveByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.ArchiveNotFound
		}
		return nil, err
	}
	return archive, nil
}

func (s *Service) buildArchiveView(archive *model.Archive) ArchiveView {
	view := ArchiveView{
		ID:               archive.ID,
		Name:             archive.Name,
		Description:      archive.Description,
		DataDir:          archive.DataDir,
		BackupDir:        archive.BackupDir,
		LastVersion:      archive.LastVersion,
		LastBackupAt:     archive.LastBackupAt,
		LastBackupStatus: archive.LastBackupStatus,
		LastBackupError:  archive.LastBackupError,
		BackingUp:        s.backups.IsRunning(archive.ID),
		DeletingVersions: s.backups.IsDeleting(archive.ID),
		CreatedBy:        archive.CreatedBy,
		UpdatedBy:        archive.UpdatedBy,
		CreatedAt:        archive.CreatedAt,
		UpdatedAt:        archive.UpdatedAt,
	}
	if latest, err := backup.ReadLatestVersion(archive.BackupDir); err == nil && latest != nil {
		stats := latest.Stats
		view.Stats = &stats
		view.LatestDirName = latest.DirName
	}
	return view
}

func validateArchiveName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", apperr.NameRequired
	}
	if utf8.RuneCountInString(name) > maxArchiveNameLength {
		return "", apperr.NameTooLong
	}
	return name, nil
}

func validateArchiveDescription(raw string) (string, error) {
	desc := strings.TrimSpace(raw)
	if utf8.RuneCountInString(desc) > maxArchiveDescLength {
		return "", apperr.InvalidRequest
	}
	return desc, nil
}

func normalizeArchiveDir(raw string) (string, error) {
	dir := strings.TrimSpace(raw)
	if dir == "" || !filepath.IsAbs(dir) {
		return "", apperr.ArchivePathInvalid
	}
	dir = filepath.Clean(dir)
	if filepath.Dir(dir) == dir {
		return "", apperr.ArchivePathInvalid
	}
	return dir, nil
}

func checkDataDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return apperr.ArchivePathInvalid
	}
	f, err := os.Open(dir)
	if err != nil {
		return apperr.ArchivePathInvalid
	}
	defer f.Close()
	if _, err := f.Readdirnames(1); err != nil && !errors.Is(err, io.EOF) {
		return apperr.ArchivePathInvalid
	}
	return nil
}

func (s *Service) checkPathConflicts(ctx context.Context, excludeID int64, dataDir, backupDir string) error {
	others, err := s.store.AllArchives(ctx)
	if err != nil {
		return err
	}
	for _, other := range others {
		if other.ID == excludeID {
			continue
		}
		if pathOverlap(backupDir, other.BackupDir) || pathOverlap(backupDir, other.DataDir) {
			return apperr.ArchivePathConflict
		}
		if pathOverlap(dataDir, other.BackupDir) {
			return apperr.ArchivePathConflict
		}
	}
	return nil
}

func pathOverlap(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		a = strings.ToLower(a)
		b = strings.ToLower(b)
	}
	if a == b {
		return true
	}
	return strings.HasPrefix(a, withTrailingSep(b)) || strings.HasPrefix(b, withTrailingSep(a))
}

func withTrailingSep(p string) string {
	if strings.HasSuffix(p, string(os.PathSeparator)) {
		return p
	}
	return p + string(os.PathSeparator)
}

func appendArchiveLog(backupDir string, log backup.LogInput) error {
	if !backup.RepoExists(backupDir) {
		if err := backup.InitRepo(backupDir); err != nil {
			return err
		}
	}
	repo, err := backup.OpenRepo(backupDir)
	if err != nil {
		return err
	}
	defer repo.Close()
	return repo.AppendOperationLog(log)
}
