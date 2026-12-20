package service

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gitee.com/eastsirius/alchemist-archive/internal/apperr"
	"gitee.com/eastsirius/alchemist-archive/internal/backup"
)

// SourceDirListingView 是源目录当前版本的目录列表视图。
type SourceDirListingView struct {
	Path       string          `json:"path"`
	ParentPath string          `json:"parent_path"`
	Items      []FileEntryView `json:"items"`
}

// resolveSourcePath 解析源目录内相对路径，拒绝路径穿越与路径中的符号链接。
func resolveSourcePath(dataDir, relPath string) (string, error) {
	cleanData := filepath.Clean(dataDir)
	info, err := os.Stat(cleanData)
	if err != nil || !info.IsDir() {
		return "", apperr.ArchivePathInvalid
	}
	full := cleanData
	if relPath != "" {
		full = filepath.Join(cleanData, filepath.FromSlash(relPath))
	}
	rel, err := filepath.Rel(cleanData, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", apperr.ArchivePathInvalid
	}
	if rel == "." {
		return full, nil
	}
	current := cleanData
	for _, segment := range strings.Split(rel, string(os.PathSeparator)) {
		current = filepath.Join(current, segment)
		stat, err := os.Lstat(current)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", apperr.ArchiveFileNotFound
			}
			return "", apperr.ArchivePathInvalid
		}
		if stat.Mode()&os.ModeSymlink != 0 {
			return "", apperr.ArchivePathInvalid
		}
	}
	return full, nil
}

// ListArchiveSourceFiles 实时列出档案库源目录指定目录下的条目。
func (s *Service) ListArchiveSourceFiles(ctx context.Context, archiveID int64, rawPath string) (*SourceDirListingView, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, err
	}
	relPath, err := normalizeArchiveRelPath(rawPath)
	if err != nil {
		return nil, err
	}
	full, err := resolveSourcePath(archive.DataDir, relPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, apperr.ArchiveFileNotFound
		}
		return nil, apperr.ArchivePathInvalid
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, apperr.ArchivePathInvalid
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, apperr.ArchivePathInvalid
	}
	items := make([]FileEntryView, 0, len(entries))
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		relItem := entry.Name()
		if relPath != "" {
			relItem = relPath + "/" + entry.Name()
		}
		if entry.IsDir() {
			items = append(items, FileEntryView{
				Name: entry.Name(),
				Path: relItem,
				Type: fileEntryTypeDir,
			})
			continue
		}
		entryInfo, err := entry.Info()
		if err != nil || !entryInfo.Mode().IsRegular() {
			continue
		}
		size := entryInfo.Size()
		mtime := entryInfo.ModTime().UTC()
		mode := uint32(entryInfo.Mode().Perm())
		items = append(items, FileEntryView{
			Name:  entry.Name(),
			Path:  relItem,
			Type:  fileEntryTypeFile,
			Size:  &size,
			Mtime: &mtime,
			Mode:  &mode,
		})
	}
	parentPath := ""
	if relPath != "" {
		if idx := strings.LastIndex(relPath, "/"); idx >= 0 {
			parentPath = relPath[:idx]
		}
	}
	return &SourceDirListingView{
		Path:       relPath,
		ParentPath: parentPath,
		Items:      items,
	}, nil
}

// OpenArchiveSourceFile 打开源目录当前版本中的普通文件用于下载。
func (s *Service) OpenArchiveSourceFile(ctx context.Context, archiveID int64, rawPath string) (*DownloadFile, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, err
	}
	relPath, err := normalizeArchiveRelPath(rawPath)
	if err != nil {
		return nil, err
	}
	if relPath == "" {
		return nil, apperr.ArchivePathInvalid
	}
	full, err := resolveSourcePath(archive.DataDir, relPath)
	if err != nil {
		return nil, err
	}
	lstat, err := os.Lstat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, apperr.ArchiveFileNotFound
		}
		return nil, apperr.ArchivePathInvalid
	}
	if lstat.Mode()&os.ModeSymlink != 0 || !lstat.Mode().IsRegular() {
		return nil, apperr.ArchivePathInvalid
	}
	f, err := os.Open(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, apperr.ArchiveFileNotFound
		}
		return nil, apperr.ArchivePathInvalid
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, apperr.ArchivePathInvalid
	}
	return &DownloadFile{
		File:    f,
		Name:    path.Base(relPath),
		Size:    info.Size(),
		ModTime: info.ModTime(),
	}, nil
}

// GetArchiveSourceFileHistory 返回源目录当前文件在备份版本中的变更历史。
func (s *Service) GetArchiveSourceFileHistory(ctx context.Context, archiveID int64, rawPath string) (*FileHistoryView, error) {
	archive, err := s.getArchiveModel(ctx, archiveID)
	if err != nil {
		return nil, err
	}
	relPath, err := normalizeArchiveRelPath(rawPath)
	if err != nil {
		return nil, err
	}
	if relPath == "" {
		return nil, apperr.ArchivePathInvalid
	}
	empty := &FileHistoryView{Path: relPath, Items: []FileHistoryItem{}}
	backupDir := s.archiveBackupDir(archive.ID)
	if !backup.RepoExists(backupDir) {
		return empty, nil
	}
	repo, err := backup.OpenRepo(backupDir)
	if err != nil {
		if errors.Is(err, backup.ErrRepoNotFound) {
			return empty, nil
		}
		return nil, err
	}
	defer repo.Close()
	if err := repo.EnsureUpgraded(); err != nil {
		return nil, err
	}
	latest, err := repo.LatestVersion()
	if err != nil {
		return nil, err
	}
	if latest == nil {
		return empty, nil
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
	events := traceFileHistory(changes, latest.VersionNo, relPath)
	return &FileHistoryView{
		Path:  relPath,
		Items: buildFileHistoryItems(events, versionMap),
	}, nil
}

func buildFileHistoryItems(events []backup.FileChange, versionMap map[int64]backup.Version) []FileHistoryItem {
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
	return items
}
