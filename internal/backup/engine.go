package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// RunInput 是执行一次备份所需的参数。
type RunInput struct {
	ArchiveID    int64
	ArchiveName  string
	DataDir      string
	BackupDir    string
	OperatorID   int64
	OperatorName string
	TriggerType  string
	TaskID       int64
	TaskName     string
	TaskRunID    int64
}

// RunResult 是一次成功备份的结果。
type RunResult struct {
	VersionNo int64
	DirName   string
	Stats     Stats
}

// Run 执行一次差异备份。失败时保证暂存目录清理、备份数据库回滚并写入失败操作日志。
func Run(ctx context.Context, in RunInput) (*RunResult, error) {
	startedAt := time.Now().UTC()

	repo, err := OpenRepo(in.BackupDir)
	if errors.Is(err, ErrRepoNotFound) {
		if initErr := InitRepo(in.BackupDir); initErr != nil {
			return nil, initErr
		}
		repo, err = OpenRepo(in.BackupDir)
	}
	if err != nil {
		return nil, err
	}
	repoClosed := false
	closeRepo := func() {
		if !repoClosed && repo != nil {
			_ = repo.Close()
			repoClosed = true
		}
	}
	defer closeRepo()

	stagingDir := ""
	rollbackPath := filepath.Join(in.BackupDir, RollbackDBName)
	committed := false

	fail := func(cause error) (*RunResult, error) {
		if stagingDir != "" {
			_ = os.RemoveAll(stagingDir)
		}
		if committed {
			closeRepo()
			if rerr := restoreFile(rollbackPath, BackupDBPath(in.BackupDir)); rerr != nil {
				cause = fmt.Errorf("%w；恢复备份数据库失败: %v", cause, rerr)
			} else if reopened, rerr := OpenRepo(in.BackupDir); rerr == nil {
				repo = reopened
				repoClosed = false
			} else {
				repo = nil
				repoClosed = true
			}
		}
		_ = os.Remove(rollbackPath)
		if repo != nil {
			_ = repo.AppendOperationLog(LogInput{
				OpType:       OpBackupCreate,
				Status:       StatusFailed,
				OperatorID:   in.OperatorID,
				OperatorName: in.OperatorName,
				Detail:       addOperationMeta(map[string]any{}, in.TriggerType, in.TaskID, in.TaskName, in.TaskRunID),
				ErrorMessage: cause.Error(),
				CreatedAt:    time.Now().UTC(),
			})
		}
		return nil, cause
	}

	if err := repo.EnsureUpgraded(); err != nil {
		return fail(err)
	}

	latest, err := repo.LatestVersion()
	if err != nil {
		return fail(fmt.Errorf("读取最新版本失败: %w", err))
	}
	prevFiles, err := repo.LoadFiles()
	if err != nil {
		return fail(fmt.Errorf("加载文件列表失败: %w", err))
	}
	prevMap := make(map[string]*FileRecord, len(prevFiles))
	for i := range prevFiles {
		prevMap[prevFiles[i].RelPath] = &prevFiles[i]
	}

	var versionNo int64 = 1
	var ts int64
	if latest != nil {
		versionNo = latest.VersionNo + 1
		ts = latest.BackupAtMs
	}
	nowMs := time.Now().UnixMilli()
	if ts < nowMs {
		ts = nowMs
	} else {
		ts++
	}
	for {
		if _, statErr := os.Stat(filepath.Join(in.BackupDir, strconv.FormatInt(ts, 10))); os.IsNotExist(statErr) {
			break
		}
		ts++
	}
	dirName := strconv.FormatInt(ts, 10)

	scanned, err := ScanDataDir(ctx, in.DataDir)
	if err != nil {
		return fail(err)
	}
	for i := range scanned {
		if !NeedsHash(prevMap, scanned[i]) {
			continue
		}
		abs := filepath.Join(in.DataDir, filepath.FromSlash(scanned[i].RelPath))
		hash, hashErr := HashFile(ctx, abs)
		if hashErr != nil {
			return fail(fmt.Errorf("计算文件哈希失败 %s: %w", scanned[i].RelPath, hashErr))
		}
		scanned[i].Hash = hash
	}

	plan := BuildDiff(prevFiles, scanned)

	stagingDir = filepath.Join(in.BackupDir, dirName+".tmp")
	if err := os.RemoveAll(stagingDir); err != nil {
		return fail(fmt.Errorf("清理暂存目录失败: %w", err))
	}
	if err := os.MkdirAll(filepath.Join(stagingDir, SnapshotDirName), 0o755); err != nil {
		return fail(fmt.Errorf("创建暂存目录失败: %w", err))
	}

	copyPlanned := func(items []PlannedFile) error {
		for i := range items {
			item := &items[i]
			src := filepath.Join(in.DataDir, filepath.FromSlash(item.Path))
			dst := filepath.Join(stagingDir, filepath.FromSlash(item.Path))
			hash, cerr := copyFileStable(ctx, src, dst, item.Size, item.MtimeNS, item.Mode)
			if cerr != nil {
				return fmt.Errorf("复制文件失败 %s: %w", item.Path, cerr)
			}
			if item.Hash != "" && item.Hash != hash {
				return fmt.Errorf("文件在备份过程中被修改: %s", item.Path)
			}
			item.Hash = hash
		}
		return nil
	}
	if err := copyPlanned(plan.Modified); err != nil {
		return fail(err)
	}
	if err := copyPlanned(plan.Added); err != nil {
		return fail(err)
	}

	finishedAt := time.Now().UTC()
	now := time.Now().UTC()

	files := make([]FileRecord, 0, len(scanned))
	changes := make([]FileChange, 0, len(plan.Added)+len(plan.Modified)+len(plan.Renamed)+len(plan.Deleted)+len(plan.PermissionChanged))

	for _, item := range plan.Unchanged {
		files = append(files, FileRecord{
			RelPath:        item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			BirthTimeNS:    item.BirthTimeNS,
			MtimeNS:        item.MtimeNS,
			Mode:           item.Mode,
			ContentVersion: item.ContentVersion,
			StoragePath:    prevStoragePath(item.Prev),
			CreatedAt:      prevCreatedAt(item.Prev, now),
			UpdatedAt:      now,
		})
	}
	for _, item := range plan.PermissionChanged {
		files = append(files, FileRecord{
			RelPath:        item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			BirthTimeNS:    item.BirthTimeNS,
			MtimeNS:        item.MtimeNS,
			Mode:           item.Mode,
			ContentVersion: item.ContentVersion,
			StoragePath:    prevStoragePath(item.Prev),
			CreatedAt:      prevCreatedAt(item.Prev, now),
			UpdatedAt:      now,
		})
		changes = append(changes, FileChange{
			VersionNo:      versionNo,
			ChangeType:     ChangePermissionChanged,
			Path:           item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			ContentVersion: item.ContentVersion,
			Mode:           item.Mode,
			OldMode:        item.OldMode,
			CreatedAt:      now,
		})
	}
	for _, item := range plan.Modified {
		files = append(files, FileRecord{
			RelPath:        item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			BirthTimeNS:    item.BirthTimeNS,
			MtimeNS:        item.MtimeNS,
			Mode:           item.Mode,
			ContentVersion: versionNo,
			StoragePath:    item.Path,
			CreatedAt:      prevCreatedAt(item.Prev, now),
			UpdatedAt:      now,
		})
		changes = append(changes, FileChange{
			VersionNo:      versionNo,
			ChangeType:     ChangeModified,
			Path:           item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			ContentVersion: versionNo,
			Mode:           item.Mode,
			OldMode:        item.OldMode,
			CreatedAt:      now,
		})
	}
	for _, item := range plan.Added {
		files = append(files, FileRecord{
			RelPath:        item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			BirthTimeNS:    item.BirthTimeNS,
			MtimeNS:        item.MtimeNS,
			Mode:           item.Mode,
			ContentVersion: versionNo,
			StoragePath:    item.Path,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
		changes = append(changes, FileChange{
			VersionNo:      versionNo,
			ChangeType:     ChangeAdded,
			Path:           item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			ContentVersion: versionNo,
			Mode:           item.Mode,
			CreatedAt:      now,
		})
	}
	for _, item := range plan.Renamed {
		files = append(files, FileRecord{
			RelPath:        item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			BirthTimeNS:    item.BirthTimeNS,
			MtimeNS:        item.MtimeNS,
			Mode:           item.Mode,
			ContentVersion: item.ContentVersion,
			StoragePath:    prevStoragePath(item.Prev),
			CreatedAt:      prevCreatedAt(item.Prev, now),
			UpdatedAt:      now,
		})
		changes = append(changes, FileChange{
			VersionNo:      versionNo,
			ChangeType:     ChangeRenamed,
			Path:           item.Path,
			OldPath:        item.OldPath,
			Size:           item.Size,
			FileHash:       item.Hash,
			ContentVersion: item.ContentVersion,
			Mode:           item.Mode,
			OldMode:        item.OldMode,
			CreatedAt:      now,
		})
	}
	for _, item := range plan.Deleted {
		changes = append(changes, FileChange{
			VersionNo:      versionNo,
			ChangeType:     ChangeDeleted,
			Path:           item.Path,
			Size:           item.Size,
			FileHash:       item.Hash,
			ContentVersion: item.ContentVersion,
			Mode:           item.Mode,
			OldMode:        item.OldMode,
			CreatedAt:      now,
		})
	}

	sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
	sort.SliceStable(changes, func(i, j int) bool {
		if changes[i].Path != changes[j].Path {
			return changes[i].Path < changes[j].Path
		}
		return changes[i].ChangeType < changes[j].ChangeType
	})

	stats := Stats{
		TotalFiles:             int64(len(files)),
		AddedCount:             int64(len(plan.Added)),
		ModifiedCount:          int64(len(plan.Modified)),
		DeletedCount:           int64(len(plan.Deleted)),
		RenamedCount:           int64(len(plan.Renamed)),
		PermissionChangedCount: int64(len(plan.PermissionChanged)),
		UnchangedCount:         int64(len(plan.Unchanged)),
	}
	for _, f := range files {
		stats.TotalSize += f.Size
	}

	var physicalCount, physicalSize int64
	for _, item := range plan.Modified {
		physicalCount++
		physicalSize += item.Size
	}
	for _, item := range plan.Added {
		physicalCount++
		physicalSize += item.Size
	}

	// 写入数据库前保留回滚副本。
	_ = os.Remove(rollbackPath)
	if err := copyRawFile(BackupDBPath(in.BackupDir), rollbackPath); err != nil {
		return fail(fmt.Errorf("创建数据库回滚副本失败: %w", err))
	}

	triggerType := in.TriggerType
	if triggerType == "" {
		triggerType = TriggerManual
	}
	version := Version{
		VersionNo:         versionNo,
		DirName:           dirName,
		BackupAtMs:        ts,
		StartedAt:         startedAt,
		FinishedAt:        finishedAt,
		TriggerType:       triggerType,
		OperatorID:        in.OperatorID,
		OperatorName:      in.OperatorName,
		PhysicalFileCount: physicalCount,
		PhysicalFileSize:  physicalSize,
		Stats:             stats,
	}
	logDetail := addOperationMeta(map[string]any{
		"version_no":   versionNo,
		"dir_name":     dirName,
		"backup_at_ms": ts,
		"stats":        stats,
	}, triggerType, in.TaskID, in.TaskName, in.TaskRunID)
	opLog := LogInput{
		OpType:       OpBackupCreate,
		VersionNo:    &versionNo,
		Status:       StatusSuccess,
		OperatorID:   in.OperatorID,
		OperatorName: in.OperatorName,
		Detail:       logDetail,
		CreatedAt:    finishedAt,
	}
	if err := repo.ApplyVersion(version, files, changes, opLog); err != nil {
		return fail(err)
	}
	committed = true

	// 所有数据库变更提交完成后再生成数据库快照。
	snapshotPath := filepath.Join(stagingDir, SnapshotDirName, BackupDBName)
	if err := repo.SnapshotTo(snapshotPath); err != nil {
		return fail(err)
	}

	finalDir := filepath.Join(in.BackupDir, dirName)
	if err := os.Rename(stagingDir, finalDir); err != nil {
		return fail(fmt.Errorf("版本目录生效失败: %w", err))
	}
	stagingDir = ""
	_ = os.Remove(rollbackPath)

	return &RunResult{VersionNo: versionNo, DirName: dirName, Stats: stats}, nil
}

func prevStoragePath(prev *FileRecord) string {
	if prev == nil {
		return ""
	}
	if prev.StoragePath != "" {
		return prev.StoragePath
	}
	return prev.RelPath
}

func prevCreatedAt(prev *FileRecord, fallback time.Time) time.Time {
	if prev != nil && !prev.CreatedAt.IsZero() {
		return prev.CreatedAt
	}
	return fallback
}

// copyFileStable 将 src 复制到 dst，保留权限位与修改时间，并在复制时计算哈希。
func copyFileStable(ctx context.Context, src, dst string, wantSize, wantMtimeNS int64, mode uint32) (string, error) {
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		before, err := os.Stat(src)
		if err != nil {
			return "", err
		}
		if before.Size() != wantSize || before.ModTime().UnixNano() != wantMtimeNS {
			return "", fmt.Errorf("文件在扫描后发生变化")
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		in, err := os.Open(src)
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(mode))
		if err != nil {
			_ = in.Close()
			return "", err
		}
		hasher := sha256.New()
		buf := make([]byte, 128*1024)
		var copyErr error
		for {
			if err = ctx.Err(); err != nil {
				copyErr = err
				break
			}
			n, readErr := in.Read(buf)
			if n > 0 {
				if _, err = out.Write(buf[:n]); err != nil {
					copyErr = err
					break
				}
				_, _ = hasher.Write(buf[:n])
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				copyErr = readErr
				break
			}
		}
		_ = in.Close()
		closeErr := out.Close()
		if copyErr != nil {
			_ = os.Remove(dst)
			return "", copyErr
		}
		if closeErr != nil {
			_ = os.Remove(dst)
			return "", closeErr
		}
		after, err := os.Stat(src)
		if err != nil {
			_ = os.Remove(dst)
			return "", err
		}
		if after.Size() != before.Size() || after.ModTime().UnixNano() != before.ModTime().UnixNano() {
			_ = os.Remove(dst)
			if attempt == 1 {
				return "", fmt.Errorf("复制过程中文件持续变化")
			}
			continue
		}
		if err := os.Chmod(dst, os.FileMode(mode)); err != nil {
			_ = os.Remove(dst)
			return "", err
		}
		mtime := time.Unix(0, wantMtimeNS)
		if err := os.Chtimes(dst, mtime, mtime); err != nil {
			_ = os.Remove(dst)
			return "", err
		}
		return hex.EncodeToString(hasher.Sum(nil)), nil
	}
	return "", fmt.Errorf("复制文件失败")
}

func copyRawFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".copying"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func restoreFile(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return err
	}
	_ = os.Remove(dst + "-journal")
	tmp := dst + ".restoring"
	if err := copyRawFile(src, tmp); err != nil {
		return err
	}
	if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
