package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/backup"
	"gitee.com/eastsirius/alchemist-archive/internal/model"
)

const (
	fileEntryTypeDir  = "dir"
	fileEntryTypeFile = "file"
)

// VersionView 是版本详情接口视图。
type VersionView struct {
	VersionNo         int64     `json:"version_no"`
	DirName           string    `json:"dir_name"`
	TriggerType       string    `json:"trigger_type"`
	OperatorID        int64     `json:"operator_id"`
	OperatorName      string    `json:"operator_name"`
	CreatedAt         time.Time `json:"created_at"`
	FinishedAt        time.Time `json:"finished_at"`
	TotalFiles        int64     `json:"total_files"`
	TotalSize         int64     `json:"total_size"`
	PhysicalFileCount int64     `json:"physical_file_count"`
	PhysicalFileSize  int64     `json:"physical_file_size"`
	AddedCount        int64     `json:"added_count"`
	ModifiedCount     int64     `json:"modified_count"`
	DeletedCount      int64     `json:"deleted_count"`
	RenamedCount      int64     `json:"renamed_count"`
	PermissionChanged int64     `json:"permission_changed_count"`
	UnchangedCount    int64     `json:"unchanged_count"`
}

// FileEntryView 是目录列表中的一个条目。
type FileEntryView struct {
	Name           string     `json:"name"`
	Path           string     `json:"path"`
	Type           string     `json:"type"`
	Size           *int64     `json:"size,omitempty"`
	Mtime          *time.Time `json:"mtime,omitempty"`
	Mode           *uint32    `json:"mode,omitempty"`
	FileHash       string     `json:"file_hash,omitempty"`
	ContentVersion *int64     `json:"content_version,omitempty"`
}

// DirListingView 是版本目录列表视图。
type DirListingView struct {
	VersionNo  int64           `json:"version_no"`
	Path       string          `json:"path"`
	ParentPath string          `json:"parent_path"`
	Items      []FileEntryView `json:"items"`
}

// FileHistoryItem 是单个文件的一条版本变更事件。
type FileHistoryItem struct {
	VersionNo      int64     `json:"version_no"`
	DirName        string    `json:"dir_name"`
	VersionTime    time.Time `json:"version_time"`
	ChangeType     string    `json:"change_type"`
	Path           string    `json:"path"`
	OldPath        string    `json:"old_path"`
	Size           int64     `json:"size"`
	FileHash       string    `json:"file_hash"`
	Mode           uint32    `json:"mode"`
	OldMode        uint32    `json:"old_mode"`
	ContentVersion int64     `json:"content_version"`
	Downloadable   bool      `json:"downloadable"`
}

// FileHistoryView 是文件版本历史视图。
type FileHistoryView struct {
	Path  string            `json:"path"`
	Items []FileHistoryItem `json:"items"`
}

// DownloadFile 是下载接口返回的物理文件信息。
type DownloadFile struct {
	File    *os.File
	Name    string
	Size    int64
	ModTime time.Time
}

func versionToView(v *backup.Version) VersionView {
	return VersionView{
		VersionNo:         v.VersionNo,
		DirName:           v.DirName,
		TriggerType:       v.TriggerType,
		OperatorID:        v.OperatorID,
		OperatorName:      v.OperatorName,
		CreatedAt:         v.StartedAt,
		FinishedAt:        v.FinishedAt,
		TotalFiles:        v.TotalFiles,
		TotalSize:         v.TotalSize,
		PhysicalFileCount: v.PhysicalFileCount,
		PhysicalFileSize:  v.PhysicalFileSize,
		AddedCount:        v.AddedCount,
		ModifiedCount:     v.ModifiedCount,
		DeletedCount:      v.DeletedCount,
		RenamedCount:      v.RenamedCount,
		PermissionChanged: v.PermissionChangedCount,
		UnchangedCount:    v.UnchangedCount,
	}
}

// normalizeArchiveRelPath 校验并规范化相对路径；空字符串与 "/" 表示根目录。
func normalizeArchiveRelPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) || strings.Contains(raw, `\`) {
		return "", apperr.ArchivePathInvalid
	}
	trimmed := strings.Trim(raw, "/")
	if trimmed == "" {
		return "", nil
	}
	segments := strings.Split(trimmed, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return "", apperr.ArchivePathInvalid
		}
	}
	return strings.Join(segments, "/"), nil
}

func (s *Service) openArchiveRepoForRead(archive *model.Archive) (*backup.Repo, error) {
	if !backup.RepoExists(s.archiveBackupDir(archive.ID)) {
		return nil, apperr.ArchiveBackupUnavailable
	}
	repo, err := backup.OpenRepo(s.archiveBackupDir(archive.ID))
	if err != nil {
		if errors.Is(err, backup.ErrRepoNotFound) {
			return nil, apperr.ArchiveBackupUnavailable
		}
		return nil, err
	}
	if err := repo.EnsureUpgraded(); err != nil {
		_ = repo.Close()
		return nil, err
	}
	return repo, nil
}

func mapBackupError(err error) error {
	switch {
	case errors.Is(err, backup.ErrRepoNotFound):
		return apperr.ArchiveBackupUnavailable
	case errors.Is(err, backup.ErrVersionNotFound), errors.Is(err, backup.ErrSnapshotMissing):
		return apperr.ArchiveVersionNotFound
	case errors.Is(err, backup.ErrFileNotFound):
		return apperr.ArchiveFileNotFound
	default:
		return err
	}
}

// ListArchiveVersions 分页查询档案库版本列表。
func (s *Service) ListArchiveVersions(ctx context.Context, archiveID int64, page, pageSize int) ([]VersionView, int64, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, 0, err
	}
	if !backup.RepoExists(s.archiveBackupDir(archive.ID)) {
		return []VersionView{}, 0, nil
	}
	repo, err := s.openArchiveRepoForRead(archive)
	if err != nil {
		if errors.Is(err, apperr.ArchiveBackupUnavailable) {
			return []VersionView{}, 0, nil
		}
		return nil, 0, err
	}
	defer repo.Close()

	versions, total, err := repo.ListVersions(page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	items := make([]VersionView, 0, len(versions))
	for i := range versions {
		items = append(items, versionToView(&versions[i]))
	}
	return items, total, nil
}

// GetArchiveVersion 查询单个版本详情。
func (s *Service) GetArchiveVersion(ctx context.Context, archiveID, versionNo int64) (*VersionView, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, err
	}
	repo, err := s.openArchiveRepoForRead(archive)
	if err != nil {
		return nil, err
	}
	defer repo.Close()

	latest, err := repo.LatestVersion()
	if err != nil {
		return nil, err
	}
	if latest == nil {
		return nil, apperr.ArchiveBackupUnavailable
	}
	version, err := repo.VersionByNo(versionNo)
	if err != nil {
		return nil, mapBackupError(err)
	}
	view := versionToView(version)
	return &view, nil
}

func (s *Service) ensureAnyVersion(archive *model.Archive) error {
	repo, err := s.openArchiveRepoForRead(archive)
	if err != nil {
		return err
	}
	defer repo.Close()
	latest, err := repo.LatestVersion()
	if err != nil {
		return err
	}
	if latest == nil {
		return apperr.ArchiveBackupUnavailable
	}
	return nil
}

// ListArchiveVersionFiles 返回指定版本下指定目录的条目列表。
func (s *Service) ListArchiveVersionFiles(ctx context.Context, archiveID, versionNo int64, rawPath string) (*DirListingView, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureAnyVersion(archive); err != nil {
		return nil, err
	}
	relPath, err := normalizeArchiveRelPath(rawPath)
	if err != nil {
		return nil, err
	}

	snap, err := backup.OpenSnapshot(s.archiveBackupDir(archive.ID), versionNo)
	if err != nil {
		return nil, mapBackupError(err)
	}
	defer snap.Close()

	if relPath != "" {
		if _, err := snap.GetFile(relPath); err == nil {
			return nil, apperr.ArchiveFileNotFound
		} else if !errors.Is(err, backup.ErrFileNotFound) {
			return nil, err
		}
	}

	entries, err := snap.ListDir(relPath)
	if err != nil {
		return nil, err
	}
	if relPath != "" && len(entries) == 0 {
		return nil, apperr.ArchiveFileNotFound
	}

	items := make([]FileEntryView, 0, len(entries))
	for _, entry := range entries {
		item := FileEntryView{
			Name: entry.Name,
			Path: entry.Path,
			Type: entry.Type,
		}
		if entry.Type == fileEntryTypeFile {
			size := entry.Size
			mtime := time.Unix(0, entry.MtimeNS).UTC()
			mode := entry.Mode
			contentVersion := entry.ContentVersion
			item.Size = &size
			item.Mtime = &mtime
			item.Mode = &mode
			item.FileHash = entry.FileHash
			item.ContentVersion = &contentVersion
		}
		items = append(items, item)
	}

	parentPath := ""
	if relPath != "" {
		if idx := strings.LastIndex(relPath, "/"); idx >= 0 {
			parentPath = relPath[:idx]
		}
	}
	return &DirListingView{
		VersionNo:  versionNo,
		Path:       relPath,
		ParentPath: parentPath,
		Items:      items,
	}, nil
}

// GetArchiveFileHistory 返回指定文件的版本变更历史（沿重命名链路追踪）。
func (s *Service) GetArchiveFileHistory(ctx context.Context, archiveID int64, rawPath string, versionNo *int64) (*FileHistoryView, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(rawPath) == "" {
		return nil, apperr.ArchivePathInvalid
	}
	relPath, err := normalizeArchiveRelPath(rawPath)
	if err != nil {
		return nil, err
	}
	if relPath == "" {
		return nil, apperr.ArchivePathInvalid
	}
	repo, err := s.openArchiveRepoForRead(archive)
	if err != nil {
		return nil, err
	}
	defer repo.Close()

	latest, err := repo.LatestVersion()
	if err != nil {
		return nil, err
	}
	if latest == nil {
		return nil, apperr.ArchiveBackupUnavailable
	}
	var startVersion int64
	if versionNo != nil {
		if _, err := repo.VersionByNo(*versionNo); err != nil {
			return nil, mapBackupError(err)
		}
		startVersion = *versionNo
	} else {
		startVersion = latest.VersionNo
	}

	snap, err := backup.OpenSnapshot(s.archiveBackupDir(archive.ID), startVersion)
	if err != nil {
		return nil, mapBackupError(err)
	}
	_, getErr := snap.GetFile(relPath)
	_ = snap.Close()
	if getErr != nil {
		return nil, mapBackupError(getErr)
	}

	versions, err := repo.AllVersions()
	if err != nil {
		return nil, err
	}
	versionMap := make(map[int64]backup.Version, len(versions))
	for _, v := range versions {
		versionMap[v.VersionNo] = v
	}
	changes, err := repo.AllChanges()
	if err != nil {
		return nil, err
	}

	events := traceFileHistory(changes, startVersion, relPath)
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].VersionNo != events[j].VersionNo {
			return events[i].VersionNo > events[j].VersionNo
		}
		return events[i].ID > events[j].ID
	})

	items := make([]FileHistoryItem, 0, len(events))
	for _, c := range events {
		item := FileHistoryItem{
			VersionNo:      c.VersionNo,
			ChangeType:     c.ChangeType,
			Path:           c.Path,
			OldPath:        c.OldPath,
			Size:           c.Size,
			FileHash:       c.FileHash,
			Mode:           c.Mode,
			OldMode:        c.OldMode,
			ContentVersion: c.ContentVersion,
			Downloadable:   c.ChangeType != backup.ChangeDeleted,
		}
		if v, ok := versionMap[c.VersionNo]; ok {
			item.DirName = v.DirName
			item.VersionTime = v.StartedAt
		}
		items = append(items, item)
	}
	return &FileHistoryView{Path: relPath, Items: items}, nil
}

// traceFileHistory 从起始版本与路径出发，沿重命名链路汇总全部变更事件（升序）。
func traceFileHistory(changes []backup.FileChange, startVersion int64, startPath string) []backup.FileChange {
	result := make([]backup.FileChange, 0)
	seen := make(map[int64]bool)

	add := func(c backup.FileChange) bool {
		if c.ID != 0 {
			if seen[c.ID] {
				return false
			}
			seen[c.ID] = true
		}
		result = append(result, c)
		return true
	}

	// 向历史回溯：覆盖起始版本及更早的变更，遇重命名则沿旧路径继续。
	curPath := startPath
	curVersion := startVersion
	for {
		idx := -1
		for i := len(changes) - 1; i >= 0; i-- {
			c := changes[i]
			if c.VersionNo > curVersion {
				continue
			}
			if c.Path == curPath {
				idx = i
				break
			}
		}
		if idx < 0 {
			break
		}
		c := changes[idx]
		add(c)
		if c.ChangeType == backup.ChangeAdded {
			break
		}
		curVersion = c.VersionNo - 1
		if c.ChangeType == backup.ChangeRenamed && c.OldPath != "" {
			curPath = c.OldPath
		}
	}

	// 向后追踪：记录起始版本之后的修改、权限变更、重命名与删除。
	curPath = startPath
	curVersion = startVersion
	for {
		idx := -1
		for i := 0; i < len(changes); i++ {
			c := changes[i]
			if c.VersionNo <= curVersion {
				continue
			}
			if c.ChangeType == backup.ChangeRenamed {
				if c.OldPath == curPath {
					idx = i
					break
				}
				continue
			}
			if c.Path == curPath {
				idx = i
				break
			}
		}
		if idx < 0 {
			break
		}
		c := changes[idx]
		add(c)
		curVersion = c.VersionNo
		if c.ChangeType == backup.ChangeRenamed {
			curPath = c.Path
			continue
		}
		if c.ChangeType == backup.ChangeDeleted {
			break
		}
	}
	return result
}

// OpenArchiveFile 打开指定版本中某个文件对应的物理存储文件。
func (s *Service) OpenArchiveFile(ctx context.Context, archiveID, versionNo int64, rawPath string) (*DownloadFile, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureAnyVersion(archive); err != nil {
		return nil, err
	}
	relPath, err := normalizeArchiveRelPath(rawPath)
	if err != nil {
		return nil, err
	}
	if relPath == "" {
		return nil, apperr.ArchivePathInvalid
	}

	snap, err := backup.OpenSnapshot(s.archiveBackupDir(archive.ID), versionNo)
	if err != nil {
		return nil, mapBackupError(err)
	}
	record, err := snap.GetFile(relPath)
	_ = snap.Close()
	if err != nil {
		return nil, mapBackupError(err)
	}

	repo, err := backup.OpenRepo(s.archiveBackupDir(archive.ID))
	if err != nil {
		return nil, mapBackupError(err)
	}
	defer repo.Close()

	contentVersion, err := repo.VersionByNo(record.ContentVersion)
	if err != nil {
		return nil, mapBackupError(err)
	}

	storagePath := record.StoragePath
	if storagePath == "" {
		storagePath = record.RelPath
	}
	f, info, openErr := openPhysicalFile(s.archiveBackupDir(archive.ID), contentVersion.DirName, storagePath)
	if openErr == nil {
		return &DownloadFile{
			File:    f,
			Name:    path.Base(record.RelPath),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		}, nil
	}

	// 旧数据回退：在内容所在版本的快照中按 content_version + file_hash 定位实际存储路径。
	contentSnap, snapErr := backup.OpenSnapshot(s.archiveBackupDir(archive.ID), record.ContentVersion)
	if snapErr == nil {
		files, listErr := contentSnap.ListFiles()
		_ = contentSnap.Close()
		if listErr == nil {
			for _, candidate := range files {
				if candidate.ContentVersion != record.ContentVersion || candidate.FileHash != record.FileHash {
					continue
				}
				f, info, err := openPhysicalFile(s.archiveBackupDir(archive.ID), contentVersion.DirName, candidate.RelPath)
				if err == nil {
					return &DownloadFile{
						File:    f,
						Name:    path.Base(record.RelPath),
						Size:    info.Size(),
						ModTime: info.ModTime(),
					}, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("备份物理文件缺失: %s (版本 %d)", relPath, versionNo)
}

func openPhysicalFile(backupDir, dirName, relPath string) (*os.File, os.FileInfo, error) {
	norm, err := normalizeArchiveRelPath(relPath)
	if err != nil || norm == "" {
		return nil, nil, fmt.Errorf("非法的物理存储路径")
	}
	versionDir := filepath.Join(backupDir, dirName)
	full := filepath.Join(versionDir, filepath.FromSlash(norm))
	rel, err := filepath.Rel(versionDir, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return nil, nil, fmt.Errorf("物理存储路径越界")
	}
	lstat, err := os.Lstat(full)
	if err != nil {
		return nil, nil, err
	}
	if !lstat.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("物理存储路径不是普通文件")
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, fmt.Errorf("物理存储路径不是普通文件")
	}
	return f, info, nil
}

// StartArchiveVersionDelete 校验并启动后台版本删除任务。
func (s *Service) StartArchiveVersionDelete(ctx context.Context, actor *model.User, archiveID int64, versions []int64) error {
	if len(versions) == 0 {
		return apperr.InvalidRequest
	}
	seen := make(map[int64]bool, len(versions))
	unique := make([]int64, 0, len(versions))
	for _, v := range versions {
		if v <= 0 {
			return apperr.InvalidRequest
		}
		if !seen[v] {
			seen[v] = true
			unique = append(unique, v)
		}
	}
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return err
	}

	validate := func() error {
		if !backup.RepoExists(s.archiveBackupDir(archive.ID)) {
			return apperr.ArchiveBackupUnavailable
		}
		repo, err := backup.OpenRepo(s.archiveBackupDir(archive.ID))
		if err != nil {
			return mapBackupError(err)
		}
		defer repo.Close()
		if err := repo.EnsureUpgraded(); err != nil {
			return err
		}
		latest, err := repo.LatestVersion()
		if err != nil {
			return err
		}
		if latest == nil {
			return apperr.ArchiveBackupUnavailable
		}
		for _, v := range unique {
			if _, err := repo.VersionByNo(v); err != nil {
				return mapBackupError(err)
			}
		}
		return nil
	}
	return s.backups.StartDelete(archive, unique, actor, validate)
}
